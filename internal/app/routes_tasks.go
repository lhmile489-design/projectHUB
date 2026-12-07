package app

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"projecthub/internal/auth"
	"projecthub/internal/httpx"
	"projecthub/internal/tasks"
)

type createTaskRequest struct {
	RequestID   string  `json:"requestId"`
	Title       string  `json:"title"`
	Description *string `json:"description"`
	AssigneeID  *int64  `json:"assigneeId"`
	DueDate     *string `json:"dueDate"`
	Priority    string  `json:"priority"`
	Status      string  `json:"status"`
}

type patchTaskRequest struct {
	BaseVersion int64                `json:"baseVersion"`
	Title       *string              `json:"title"`
	Description tasks.OptionalString `json:"description"`
	AssigneeID  tasks.OptionalInt64  `json:"assigneeId"`
	DueDate     tasks.OptionalString `json:"dueDate"`
	Priority    *string              `json:"priority"`
	Status      *string              `json:"status"`
}

type quickTaskRequest struct {
	Field string          `json:"field"`
	Value json.RawMessage `json:"value"`
}

func registerTaskRoutes(mux *http.ServeMux, service *tasks.Service, log *slog.Logger) {
	mux.HandleFunc("GET /api/me/tasks", func(w http.ResponseWriter, r *http.Request) {
		user, ok := auth.UserFromContext(r.Context())
		if !ok {
			httpx.WriteError(w, r, &httpx.Error{
				Status: http.StatusUnauthorized, Code: "SESSION_INVALID", Message: "登录已失效",
			})
			return
		}
		view := r.URL.Query().Get("view")
		if view == "" {
			view = "open"
		}
		result, err := service.Mine(r.Context(), projectActor(user), view)
		if err != nil {
			writeTaskError(w, r, err, log)
			return
		}
		writeJSON(w, http.StatusOK, result)
	})

	mux.HandleFunc("POST /api/projects/{id}/tasks", func(w http.ResponseWriter, r *http.Request) {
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
		var req createTaskRequest
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&req); err != nil {
			httpx.WriteError(w, r, &httpx.Error{
				Status: http.StatusBadRequest, Code: "VALIDATION_FAILED", Message: "请求格式不正确",
			})
			return
		}
		task, err := service.Create(r.Context(), projectActor(user), projectID, tasks.CreateInput{
			Title: req.Title, Description: req.Description, AssigneeID: req.AssigneeID,
			DueDate: req.DueDate, Priority: req.Priority, Status: req.Status,
		}, req.RequestID)
		if err != nil {
			writeTaskError(w, r, err, log)
			return
		}
		writeJSON(w, http.StatusCreated, task)
	})

	mux.HandleFunc("PATCH /api/tasks/{id}", func(w http.ResponseWriter, r *http.Request) {
		user, ok := auth.UserFromContext(r.Context())
		if !ok {
			httpx.WriteError(w, r, &httpx.Error{
				Status: http.StatusUnauthorized, Code: "SESSION_INVALID", Message: "登录已失效",
			})
			return
		}
		taskID, ok := parseTaskID(w, r)
		if !ok {
			return
		}
		var req patchTaskRequest
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&req); err != nil {
			httpx.WriteError(w, r, &httpx.Error{
				Status: http.StatusBadRequest, Code: "VALIDATION_FAILED", Message: "请求格式不正确",
			})
			return
		}
		task, err := service.Update(r.Context(), projectActor(user), taskID, tasks.PatchInput{
			BaseVersion: req.BaseVersion, Title: req.Title, Description: req.Description,
			AssigneeID: req.AssigneeID, DueDate: req.DueDate, Priority: req.Priority, Status: req.Status,
		})
		if err != nil {
			writeTaskError(w, r, err, log)
			return
		}
		writeJSON(w, http.StatusOK, task)
	})

	mux.HandleFunc("POST /api/tasks/{id}/quick", func(w http.ResponseWriter, r *http.Request) {
		user, ok := auth.UserFromContext(r.Context())
		if !ok {
			httpx.WriteError(w, r, &httpx.Error{
				Status: http.StatusUnauthorized, Code: "SESSION_INVALID", Message: "登录已失效",
			})
			return
		}
		taskID, ok := parseTaskID(w, r)
		if !ok {
			return
		}
		var req quickTaskRequest
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&req); err != nil {
			httpx.WriteError(w, r, &httpx.Error{
				Status: http.StatusBadRequest, Code: "VALIDATION_FAILED", Message: "请求格式不正确",
			})
			return
		}
		var value any
		if len(req.Value) > 0 {
			if err := json.Unmarshal(req.Value, &value); err != nil {
				httpx.WriteError(w, r, &httpx.Error{
					Status: http.StatusBadRequest, Code: "VALIDATION_FAILED", Message: "value 格式不正确",
				})
				return
			}
		}
		task, err := service.Quick(r.Context(), projectActor(user), taskID, req.Field, value)
		if err != nil {
			writeTaskError(w, r, err, log)
			return
		}
		writeJSON(w, http.StatusOK, task)
	})

	mux.HandleFunc("DELETE /api/tasks/{id}", func(w http.ResponseWriter, r *http.Request) {
		user, ok := auth.UserFromContext(r.Context())
		if !ok {
			httpx.WriteError(w, r, &httpx.Error{
				Status: http.StatusUnauthorized, Code: "SESSION_INVALID", Message: "登录已失效",
			})
			return
		}
		taskID, ok := parseTaskID(w, r)
		if !ok {
			return
		}
		if err := service.Delete(r.Context(), projectActor(user), taskID); err != nil {
			writeTaskError(w, r, err, log)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}

func parseTaskID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		httpx.WriteError(w, r, &httpx.Error{
			Status: http.StatusNotFound, Code: "NOT_FOUND", Message: "该对象已被删除",
			Details: map[string]any{"entity": "task"},
		})
		return 0, false
	}
	return id, true
}

func writeTaskError(w http.ResponseWriter, r *http.Request, err error, log *slog.Logger) {
	var validation *auth.ValidationError
	var conflict *tasks.VersionConflictError
	switch {
	case errors.As(err, &validation):
		httpx.WriteError(w, r, &httpx.Error{
			Status: http.StatusBadRequest, Code: "VALIDATION_FAILED", Message: "请检查输入",
			Details: map[string]any{"fields": validation.Fields},
		})
	case errors.As(err, &conflict):
		httpx.WriteError(w, r, &httpx.Error{
			Status: http.StatusConflict, Code: "VERSION_CONFLICT", Message: "任务已被他人修改",
			Details: map[string]any{"latest": conflict.Latest},
		})
	case errors.Is(err, tasks.ErrForbidden):
		httpx.WriteError(w, r, &httpx.Error{
			Status: http.StatusForbidden, Code: "FORBIDDEN", Message: "你没有权限执行此操作",
		})
	case errors.Is(err, tasks.ErrNotFound):
		httpx.WriteError(w, r, &httpx.Error{
			Status: http.StatusNotFound, Code: "NOT_FOUND", Message: "该对象已被删除",
			Details: map[string]any{"entity": "task"},
		})
	default:
		log.Error("task request failed", "error", err)
		httpx.WriteError(w, r, err)
	}
}
