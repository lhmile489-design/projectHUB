package app

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"projecthub/internal/auth"
	"projecthub/internal/httpx"
	"projecthub/internal/logs"
)

type appendLogRequest struct {
	RequestID string `json:"requestId"`
	Kind      string `json:"kind"`
	Body      string `json:"body"`
}

func registerLogRoutes(mux *http.ServeMux, service *logs.Service, log *slog.Logger) {
	mux.HandleFunc("GET /api/projects/{id}/logs", func(w http.ResponseWriter, r *http.Request) {
		user, ok := auth.UserFromContext(r.Context())
		if !ok {
			httpx.WriteError(w, r, &httpx.Error{
				Status: http.StatusUnauthorized, Code: "SESSION_INVALID", Message: "登录已失效",
			})
			return
		}
		projectID, ok := parseProjectID(w, r)
		if !ok {
			return
		}
		limit := 50
		if raw := r.URL.Query().Get("limit"); raw != "" {
			parsed, err := strconv.Atoi(raw)
			if err != nil {
				httpx.WriteError(w, r, &httpx.Error{
					Status: http.StatusBadRequest, Code: "VALIDATION_FAILED", Message: "limit 格式不正确",
					Details: map[string]any{"fields": []auth.FieldError{{Path: "limit", Rule: "format", Message: "limit 格式不正确"}}},
				})
				return
			}
			limit = parsed
		}
		page, err := service.List(r.Context(), projectActor(user), projectID, r.URL.Query().Get("before"), limit)
		if err != nil {
			writeLogError(w, r, err, log)
			return
		}
		writeJSON(w, http.StatusOK, page)
	})

	mux.HandleFunc("POST /api/projects/{id}/logs", func(w http.ResponseWriter, r *http.Request) {
		user, ok := auth.UserFromContext(r.Context())
		if !ok {
			httpx.WriteError(w, r, &httpx.Error{
				Status: http.StatusUnauthorized, Code: "SESSION_INVALID", Message: "登录已失效",
			})
			return
		}
		projectID, ok := parseProjectID(w, r)
		if !ok {
			return
		}
		var req appendLogRequest
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&req); err != nil {
			httpx.WriteError(w, r, &httpx.Error{
				Status: http.StatusBadRequest, Code: "VALIDATION_FAILED", Message: "请求格式不正确",
			})
			return
		}
		item, err := service.Append(r.Context(), projectActor(user), projectID, req.Kind, req.Body, req.RequestID)
		if err != nil {
			writeLogError(w, r, err, log)
			return
		}
		writeJSON(w, http.StatusCreated, item)
	})

	mux.HandleFunc("DELETE /api/logs/{id}", func(w http.ResponseWriter, r *http.Request) {
		user, ok := auth.UserFromContext(r.Context())
		if !ok {
			httpx.WriteError(w, r, &httpx.Error{
				Status: http.StatusUnauthorized, Code: "SESSION_INVALID", Message: "登录已失效",
			})
			return
		}
		logID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil || logID <= 0 {
			httpx.WriteError(w, r, &httpx.Error{
				Status: http.StatusNotFound, Code: "NOT_FOUND", Message: "该对象已被删除",
				Details: map[string]any{"entity": "log"},
			})
			return
		}
		if err := service.Delete(r.Context(), projectActor(user), logID); err != nil {
			writeLogError(w, r, err, log)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}

func writeLogError(w http.ResponseWriter, r *http.Request, err error, log *slog.Logger) {
	var validation *auth.ValidationError
	switch {
	case errors.As(err, &validation):
		httpx.WriteError(w, r, &httpx.Error{
			Status: http.StatusBadRequest, Code: "VALIDATION_FAILED", Message: "请检查输入",
			Details: map[string]any{"fields": validation.Fields},
		})
	case errors.Is(err, logs.ErrForbidden):
		httpx.WriteError(w, r, &httpx.Error{
			Status: http.StatusForbidden, Code: "FORBIDDEN", Message: "你没有权限执行此操作",
		})
	case errors.Is(err, logs.ErrNotFound):
		httpx.WriteError(w, r, &httpx.Error{
			Status: http.StatusNotFound, Code: "NOT_FOUND", Message: "该对象已被删除",
			Details: map[string]any{"entity": "log"},
		})
	default:
		log.Error("log request failed", "error", err)
		httpx.WriteError(w, r, err)
	}
}
