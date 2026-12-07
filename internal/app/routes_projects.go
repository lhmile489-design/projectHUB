package app

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"projecthub/internal/auth"
	"projecthub/internal/httpx"
	"projecthub/internal/projects"
)

type createProjectRequest struct {
	RequestID   string   `json:"requestId"`
	Name        string   `json:"name"`
	GroupID     int64    `json:"groupId"`
	Status      string   `json:"status"`
	OwnerID     int64    `json:"ownerId"`
	StartDate   *string  `json:"startDate"`
	DueDate     *string  `json:"dueDate"`
	Progress    int      `json:"progress"`
	Description *string  `json:"description"`
	Link        *string  `json:"link"`
	Tags        []string `json:"tags"`
}

type patchProjectRequest struct {
	BaseVersion      int64                   `json:"baseVersion"`
	Name             *string                 `json:"name"`
	GroupID          *int64                  `json:"groupId"`
	Status           *string                 `json:"status"`
	OwnerID          *int64                  `json:"ownerId"`
	StartDate        projects.OptionalString `json:"startDate"`
	DueDate          projects.OptionalString `json:"dueDate"`
	Progress         *int                    `json:"progress"`
	Description      *string                 `json:"description"`
	Link             *string                 `json:"link"`
	Tags             *[]string               `json:"tags"`
	ConfirmOpenTasks bool                    `json:"confirmOpenTasks"`
}

type quickProjectRequest struct {
	Field            string `json:"field"`
	Value            string `json:"value"`
	ConfirmOpenTasks bool   `json:"confirmOpenTasks"`
}

func registerProjectRoutes(mux *http.ServeMux, service *projects.Service, log *slog.Logger) {
	mux.HandleFunc("GET /api/projects", func(w http.ResponseWriter, r *http.Request) {
		if _, ok := auth.UserFromContext(r.Context()); !ok {
			httpx.WriteError(w, r, &httpx.Error{
				Status: http.StatusUnauthorized, Code: "SESSION_INVALID", Message: "登录已失效",
			})
			return
		}
		result, err := service.List(r.Context())
		if err != nil {
			log.Error("list projects failed", "error", err)
			httpx.WriteError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, result)
	})

	mux.HandleFunc("GET /api/projects/{id}", func(w http.ResponseWriter, r *http.Request) {
		user, ok := auth.UserFromContext(r.Context())
		if !ok {
			httpx.WriteError(w, r, &httpx.Error{
				Status: http.StatusUnauthorized, Code: "SESSION_INVALID", Message: "登录已失效",
			})
			return
		}
		id, ok := parseProjectID(w, r)
		if !ok {
			return
		}
		detail, err := service.GetDetail(r.Context(), projectActor(user), id)
		if err != nil {
			writeProjectError(w, r, err, log)
			return
		}
		writeJSON(w, http.StatusOK, detail)
	})

	mux.HandleFunc("POST /api/projects", func(w http.ResponseWriter, r *http.Request) {
		user, ok := auth.UserFromContext(r.Context())
		if !ok {
			httpx.WriteError(w, r, &httpx.Error{
				Status: http.StatusUnauthorized, Code: "SESSION_INVALID", Message: "登录已失效",
			})
			return
		}
		var req createProjectRequest
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&req); err != nil {
			httpx.WriteError(w, r, &httpx.Error{
				Status: http.StatusBadRequest, Code: "VALIDATION_FAILED", Message: "请求格式不正确",
			})
			return
		}
		detail, err := service.Create(r.Context(), projectActor(user), projects.CreateInput{
			RequestID: req.RequestID, Name: req.Name, GroupID: req.GroupID, Status: req.Status,
			OwnerID: req.OwnerID, StartDate: req.StartDate, DueDate: req.DueDate,
			Progress: req.Progress, Description: req.Description, Link: req.Link, Tags: req.Tags,
		})
		if err != nil {
			writeProjectError(w, r, err, log)
			return
		}
		writeJSON(w, http.StatusCreated, detail)
	})

	mux.HandleFunc("PATCH /api/projects/{id}", func(w http.ResponseWriter, r *http.Request) {
		user, ok := auth.UserFromContext(r.Context())
		if !ok {
			httpx.WriteError(w, r, &httpx.Error{
				Status: http.StatusUnauthorized, Code: "SESSION_INVALID", Message: "登录已失效",
			})
			return
		}
		id, ok := parseProjectID(w, r)
		if !ok {
			return
		}
		var req patchProjectRequest
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&req); err != nil {
			httpx.WriteError(w, r, &httpx.Error{
				Status: http.StatusBadRequest, Code: "VALIDATION_FAILED", Message: "请求格式不正确",
			})
			return
		}
		detail, err := service.Update(r.Context(), projectActor(user), id, projects.PatchInput{
			BaseVersion: req.BaseVersion, Name: req.Name, GroupID: req.GroupID, Status: req.Status,
			OwnerID: req.OwnerID, StartDate: req.StartDate, DueDate: req.DueDate,
			Progress: req.Progress, Description: req.Description, Link: req.Link,
			Tags: req.Tags, ConfirmOpenTasks: req.ConfirmOpenTasks,
		})
		if err != nil {
			writeProjectError(w, r, err, log)
			return
		}
		writeJSON(w, http.StatusOK, detail)
	})

	mux.HandleFunc("POST /api/projects/{id}/quick", func(w http.ResponseWriter, r *http.Request) {
		user, ok := auth.UserFromContext(r.Context())
		if !ok {
			httpx.WriteError(w, r, &httpx.Error{
				Status: http.StatusUnauthorized, Code: "SESSION_INVALID", Message: "登录已失效",
			})
			return
		}
		id, ok := parseProjectID(w, r)
		if !ok {
			return
		}
		var req quickProjectRequest
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&req); err != nil {
			httpx.WriteError(w, r, &httpx.Error{
				Status: http.StatusBadRequest, Code: "VALIDATION_FAILED", Message: "请求格式不正确",
			})
			return
		}
		if req.Field != "status" {
			httpx.WriteError(w, r, &httpx.Error{
				Status: http.StatusBadRequest, Code: "VALIDATION_FAILED", Message: "快捷字段只能是 status",
				Details: map[string]any{"fields": []auth.FieldError{{Path: "field", Rule: "enum", Message: "快捷字段只能是 status"}}},
			})
			return
		}
		summary, err := service.QuickStatus(r.Context(), projectActor(user), id, req.Value, req.ConfirmOpenTasks)
		if err != nil {
			writeProjectError(w, r, err, log)
			return
		}
		writeJSON(w, http.StatusOK, summary)
	})
}

func projectActor(user auth.User) projects.Actor {
	return projects.Actor{ID: user.ID, Admin: user.Role == "admin"}
}

func parseProjectID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		httpx.WriteError(w, r, &httpx.Error{
			Status: http.StatusNotFound, Code: "NOT_FOUND", Message: "该对象已被删除",
		})
		return 0, false
	}
	return id, true
}

func writeProjectError(w http.ResponseWriter, r *http.Request, err error, log *slog.Logger) {
	var validation *auth.ValidationError
	var nameTaken *projects.NameTakenError
	var needs *projects.NeedsConfirmError
	var rule *projects.RuleViolationError
	var conflict *projects.VersionConflictError
	var trashed *projects.TrashedError
	switch {
	case errors.As(err, &validation):
		httpx.WriteError(w, r, &httpx.Error{
			Status: http.StatusBadRequest, Code: "VALIDATION_FAILED", Message: "请检查输入",
			Details: map[string]any{"fields": validation.Fields},
		})
	case errors.As(err, &nameTaken):
		httpx.WriteError(w, r, &httpx.Error{
			Status: http.StatusConflict, Code: "NAME_TAKEN", Message: "已有同名项目",
			Details: map[string]any{"field": nameTaken.Field},
		})
	case errors.As(err, &needs):
		httpx.WriteError(w, r, &httpx.Error{
			Status: http.StatusConflict, Code: "NEEDS_CONFIRM", Message: "还有未完成任务，仍要标记完成吗？",
			Details: map[string]any{"reason": "open_tasks", "openTaskCount": needs.OpenTaskCount},
		})
	case errors.As(err, &rule):
		httpx.WriteError(w, r, &httpx.Error{
			Status: http.StatusConflict, Code: "RULE_VIOLATION", Message: "操作违反项目规则",
			Details: map[string]any{"rule": rule.Rule},
		})
	case errors.As(err, &conflict):
		httpx.WriteError(w, r, &httpx.Error{
			Status: http.StatusConflict, Code: "VERSION_CONFLICT", Message: "项目已被他人修改",
			Details: map[string]any{"latest": conflict.Latest},
		})
	case errors.Is(err, projects.ErrForbidden):
		httpx.WriteError(w, r, &httpx.Error{
			Status: http.StatusForbidden, Code: "FORBIDDEN", Message: "你没有权限执行此操作",
		})
	case errors.As(err, &trashed):
		httpx.WriteError(w, r, &httpx.Error{
			Status: http.StatusNotFound, Code: "NOT_FOUND", Message: "该项目已被移入回收站",
			Details: map[string]any{"entity": "project", "trashedBy": trashed.By},
		})
	case errors.Is(err, projects.ErrNotFound):
		httpx.WriteError(w, r, &httpx.Error{
			Status: http.StatusNotFound, Code: "NOT_FOUND", Message: "该对象已被删除",
			Details: map[string]any{"entity": "project"},
		})
	default:
		log.Error("project request failed", "error", err)
		httpx.WriteError(w, r, err)
	}
}
