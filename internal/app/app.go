package app

import (
	"database/sql"
	"io/fs"
	"log/slog"
	"net/http"

	"projecthub/internal/auth"
	"projecthub/internal/backup"
	"projecthub/internal/config"
	"projecthub/internal/groups"
	"projecthub/internal/httpx"
	"projecthub/internal/logs"
	"projecthub/internal/members"
	"projecthub/internal/projects"
	"projecthub/internal/realtime"
	"projecthub/internal/tasks"
	"projecthub/internal/views"
)

// Deps are the dependencies of the HTTP application.
type Deps struct {
	Config          config.Config
	DB              *sql.DB
	Auth            *auth.Service
	Members         *members.Service
	Groups          *groups.Service
	Projects        *projects.Service
	Backups         *backup.Service
	Tasks           *tasks.Service
	Views           *views.Service
	Realtime        *realtime.Hub
	Log             *slog.Logger
	Version         string
	DataUnavailable bool
	Web             fs.FS
}

// New returns the HTTP handler for the service.
func New(deps Deps) http.Handler {
	log := deps.Log
	if log == nil {
		log = slog.Default()
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", httpx.HealthWithData(deps.DB, deps.Version, deps.DataUnavailable))
	service := deps.Auth
	if service == nil && deps.DB != nil {
		service = auth.New(deps.DB)
	}
	if service != nil {
		service.SecureCookies = deps.Config.PublicHTTPS()
	}
	if service != nil && deps.Realtime != nil {
		service.Revoker = deps.Realtime
	}
	registerAuthRoutes(mux, service, log)
	memberService := deps.Members
	if memberService == nil && deps.DB != nil {
		memberService = members.New(deps.DB)
	}
	if memberService != nil && deps.Realtime != nil {
		memberService.Revoker = deps.Realtime
	}
	registerMemberRoutes(mux, memberService, log)
	groupService := deps.Groups
	if groupService == nil && deps.DB != nil {
		groupService = groups.New(deps.DB)
	}
	registerGroupRoutes(mux, groupService, log)
	projectService := deps.Projects
	if projectService == nil && deps.DB != nil {
		projectService = projects.New(deps.DB)
	}
	registerProjectRoutes(mux, projectService, log)
	registerProjectMemberRoutes(mux, projectService, log)
	registerTrashRoutes(mux, projectService, log)
	backupService := deps.Backups
	if backupService == nil && deps.DB != nil && deps.Config.DataDir != "" {
		backupService = backup.New(deps.DB, deps.Config.DataDir, nil, log)
	}
	if backupService != nil {
		registerBackupRoutes(mux, backupService, log)
	}
	taskService := deps.Tasks
	if taskService == nil {
		taskService = tasks.New(deps.DB)
	}
	registerTaskRoutes(mux, taskService, log)
	registerLogRoutes(mux, logs.New(deps.DB), log)
	viewService := deps.Views
	if viewService == nil {
		viewService = views.New(projectService, taskService)
	}
	registerViewRoutes(mux, viewService, log)
	if deps.Realtime != nil {
		registerEventRoutes(mux, deps.Realtime)
	}
	mux.HandleFunc("/api", apiNotFound(deps.DB))
	mux.HandleFunc("/api/", apiNotFound(deps.DB))
	mux.Handle("/", httpx.Static(deps.Web))
	return newHandler(mux, deps, service)
}

func newHandler(mux *http.ServeMux, deps Deps, services ...*auth.Service) http.Handler {
	log := deps.Log
	if log == nil {
		log = slog.Default()
	}
	var authService *auth.Service
	if len(services) > 0 {
		authService = services[0]
	}
	last := httpx.SessionPlaceholder
	if authService != nil {
		last = authService.Middleware
	}
	return httpx.Chain(mux,
		httpx.Recover(log),
		httpx.TraceID,
		httpx.RequestLogger(log),
		httpx.SecurityHeaders(deps.Config.PublicHTTPS()),
		httpx.BodyLimit,
		httpx.OriginCheck(deps.Config.PublicOrigin),
		httpx.DataUnavailable(deps.DataUnavailable),
		last,
	)
}

func apiNotFound(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if db == nil {
			httpx.WriteError(w, r, &httpx.Error{
				Status: http.StatusNotFound, Code: "NOT_FOUND", Message: "该对象已被删除",
			})
			return
		}
		initialized, err := auth.IsInitialized(r.Context(), db)
		if err != nil {
			httpx.WriteError(w, r, err)
			return
		}
		if !initialized {
			httpx.WriteError(w, r, &httpx.Error{
				Status: http.StatusConflict, Code: "NOT_INITIALIZED", Message: "工作区尚未初始化",
			})
			return
		}
		httpx.WriteError(w, r, &httpx.Error{
			Status:  http.StatusNotFound,
			Code:    "NOT_FOUND",
			Message: "该对象已被删除",
		})
	}
}
