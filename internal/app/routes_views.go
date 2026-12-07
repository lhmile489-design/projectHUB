package app

import (
	"errors"
	"log/slog"
	"net/http"

	"projecthub/internal/auth"
	"projecthub/internal/httpx"
	"projecthub/internal/views"
)

func registerViewRoutes(mux *http.ServeMux, service *views.Service, log *slog.Logger) {
	mux.HandleFunc("GET /api/overview", func(w http.ResponseWriter, r *http.Request) {
		user, ok := auth.UserFromContext(r.Context())
		if !ok {
			httpx.WriteError(w, r, &httpx.Error{
				Status: http.StatusUnauthorized, Code: "SESSION_INVALID", Message: "登录已失效",
			})
			return
		}
		result, err := service.Overview(r.Context(), projectActor(user))
		if err != nil {
			log.Error("overview failed", "error", err)
			httpx.WriteError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, result)
	})

	mux.HandleFunc("GET /api/projects/search", func(w http.ResponseWriter, r *http.Request) {
		if _, ok := auth.UserFromContext(r.Context()); !ok {
			httpx.WriteError(w, r, &httpx.Error{
				Status: http.StatusUnauthorized, Code: "SESSION_INVALID", Message: "登录已失效",
			})
			return
		}
		ids, err := service.Search(r.Context(), r.URL.Query().Get("q"))
		if err != nil {
			var validation *auth.ValidationError
			if errors.As(err, &validation) {
				httpx.WriteError(w, r, &httpx.Error{
					Status: http.StatusBadRequest, Code: "VALIDATION_FAILED", Message: "请检查输入",
					Details: map[string]any{"fields": validation.Fields},
				})
				return
			}
			log.Error("project search failed", "error", err)
			httpx.WriteError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ids": ids})
	})
}
