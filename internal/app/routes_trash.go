package app

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"projecthub/internal/auth"
	"projecthub/internal/httpx"
	"projecthub/internal/projects"
)

type restoreTrashRequest struct {
	NewName *string `json:"newName"`
}

func registerTrashRoutes(mux *http.ServeMux, service *projects.Service, log *slog.Logger) {
	mux.HandleFunc("GET /api/trash", func(w http.ResponseWriter, r *http.Request) {
		user, ok := auth.UserFromContext(r.Context())
		if !ok {
			httpx.WriteError(w, r, &httpx.Error{
				Status: http.StatusUnauthorized, Code: "SESSION_INVALID", Message: "登录已失效",
			})
			return
		}
		result, err := service.ListTrash(r.Context(), projectActor(user))
		if err != nil {
			writeTrashError(w, r, err, log)
			return
		}
		writeJSON(w, http.StatusOK, result)
	})

	mux.HandleFunc("POST /api/trash/{id}/restore", func(w http.ResponseWriter, r *http.Request) {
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
		var req restoreTrashRequest
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&req); err != nil && !errors.Is(err, io.EOF) {
			httpx.WriteError(w, r, &httpx.Error{
				Status: http.StatusBadRequest, Code: "VALIDATION_FAILED", Message: "请求格式不正确",
			})
			return
		}
		detail, err := service.Restore(r.Context(), projectActor(user), id, req.NewName)
		if err != nil {
			writeTrashError(w, r, err, log)
			return
		}
		writeJSON(w, http.StatusOK, detail)
	})

	mux.HandleFunc("DELETE /api/trash/{id}", func(w http.ResponseWriter, r *http.Request) {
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
		if err := service.Purge(r.Context(), projectActor(user), id); err != nil {
			writeTrashError(w, r, err, log)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}

func writeTrashError(w http.ResponseWriter, r *http.Request, err error, log *slog.Logger) {
	var validation *auth.ValidationError
	var nameTaken *projects.NameTakenError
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
	case errors.Is(err, projects.ErrForbidden):
		httpx.WriteError(w, r, &httpx.Error{
			Status: http.StatusForbidden, Code: "FORBIDDEN", Message: "你没有权限执行此操作",
		})
	case errors.Is(err, projects.ErrNotFound):
		httpx.WriteError(w, r, &httpx.Error{
			Status: http.StatusNotFound, Code: "NOT_FOUND", Message: "该对象已被删除",
		})
	default:
		log.Error("trash request failed", "error", err)
		httpx.WriteError(w, r, err)
	}
}
