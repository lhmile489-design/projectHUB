package app

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"projecthub/internal/auth"
	"projecthub/internal/groups"
	"projecthub/internal/httpx"
)

type createGroupRequest struct {
	RequestID string `json:"requestId"`
	Name      string `json:"name"`
}

type renameGroupRequest struct {
	BaseVersion int64  `json:"baseVersion"`
	Name        string `json:"name"`
}

type reorderGroupsRequest struct {
	IDs []int64 `json:"ids"`
}

func registerGroupRoutes(mux *http.ServeMux, service *groups.Service, log *slog.Logger) {
	mux.HandleFunc("GET /api/groups", func(w http.ResponseWriter, r *http.Request) {
		if _, ok := auth.UserFromContext(r.Context()); !ok {
			httpx.WriteError(w, r, &httpx.Error{
				Status: http.StatusUnauthorized, Code: "SESSION_INVALID", Message: "登录已失效",
			})
			return
		}
		items, err := service.List(r.Context())
		if err != nil {
			writeGroupError(w, r, err, log)
			return
		}
		writeJSON(w, http.StatusOK, struct {
			Items []groups.Group `json:"items"`
		}{Items: items})
	})

	mux.HandleFunc("POST /api/groups", func(w http.ResponseWriter, r *http.Request) {
		user, ok := requireAdmin(w, r)
		if !ok {
			return
		}
		var req createGroupRequest
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&req); err != nil {
			httpx.WriteError(w, r, &httpx.Error{
				Status: http.StatusBadRequest, Code: "VALIDATION_FAILED", Message: "请求格式不正确",
			})
			return
		}
		group, err := service.Create(r.Context(), req.RequestID, req.Name, user.ID)
		if err != nil {
			writeGroupError(w, r, err, log)
			return
		}
		writeJSON(w, http.StatusCreated, group)
	})

	mux.HandleFunc("PATCH /api/groups/{id}", func(w http.ResponseWriter, r *http.Request) {
		user, ok := requireAdmin(w, r)
		if !ok {
			return
		}
		groupID, ok := parseGroupID(w, r)
		if !ok {
			return
		}
		var req renameGroupRequest
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&req); err != nil {
			httpx.WriteError(w, r, &httpx.Error{
				Status: http.StatusBadRequest, Code: "VALIDATION_FAILED", Message: "请求格式不正确",
			})
			return
		}
		group, err := service.Rename(r.Context(), groupID, req.BaseVersion, req.Name, user.ID)
		if err != nil {
			writeGroupError(w, r, err, log)
			return
		}
		writeJSON(w, http.StatusOK, group)
	})

	mux.HandleFunc("PUT /api/groups/order", func(w http.ResponseWriter, r *http.Request) {
		user, ok := requireAdmin(w, r)
		if !ok {
			return
		}
		var req reorderGroupsRequest
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&req); err != nil {
			httpx.WriteError(w, r, &httpx.Error{
				Status: http.StatusBadRequest, Code: "VALIDATION_FAILED", Message: "请求格式不正确",
			})
			return
		}
		items, err := service.Reorder(r.Context(), req.IDs, user.ID)
		if err != nil {
			writeGroupError(w, r, err, log)
			return
		}
		writeJSON(w, http.StatusOK, struct {
			Items []groups.Group `json:"items"`
		}{Items: items})
	})

	mux.HandleFunc("DELETE /api/groups/{id}", func(w http.ResponseWriter, r *http.Request) {
		user, ok := requireAdmin(w, r)
		if !ok {
			return
		}
		groupID, ok := parseGroupID(w, r)
		if !ok {
			return
		}
		var moveTo *int64
		if raw := r.URL.Query().Get("moveTo"); raw != "" {
			value, err := strconv.ParseInt(raw, 10, 64)
			if err != nil || value <= 0 {
				httpx.WriteError(w, r, &httpx.Error{
					Status: http.StatusBadRequest, Code: "VALIDATION_FAILED", Message: "moveTo 不合法",
					Details: map[string]any{"fields": []auth.FieldError{{
						Path: "moveTo", Rule: "invalid", Message: "moveTo 不合法",
					}}},
				})
				return
			}
			moveTo = &value
		}
		if err := service.Delete(r.Context(), groupID, moveTo, user.ID); err != nil {
			writeGroupError(w, r, err, log)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}

func parseGroupID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		httpx.WriteError(w, r, &httpx.Error{
			Status: http.StatusNotFound, Code: "NOT_FOUND", Message: "该对象已被删除",
		})
		return 0, false
	}
	return id, true
}

func writeGroupError(w http.ResponseWriter, r *http.Request, err error, log *slog.Logger) {
	var validation *auth.ValidationError
	var nameTaken *groups.NameTakenError
	var rule *groups.RuleViolationError
	var conflict *groups.VersionConflictError
	switch {
	case errors.As(err, &validation):
		httpx.WriteError(w, r, &httpx.Error{
			Status: http.StatusBadRequest, Code: "VALIDATION_FAILED", Message: "请检查输入",
			Details: map[string]any{"fields": validation.Fields},
		})
	case errors.As(err, &nameTaken):
		httpx.WriteError(w, r, &httpx.Error{
			Status: http.StatusConflict, Code: "NAME_TAKEN", Message: "该分组名已被使用",
			Details: map[string]any{"field": nameTaken.Field},
		})
	case errors.As(err, &rule):
		details := map[string]any{"rule": rule.Rule}
		if rule.ProjectCount > 0 {
			details["projectCount"] = rule.ProjectCount
		}
		httpx.WriteError(w, r, &httpx.Error{
			Status: http.StatusConflict, Code: "RULE_VIOLATION", Message: "操作违反分组规则",
			Details: details,
		})
	case errors.As(err, &conflict):
		httpx.WriteError(w, r, &httpx.Error{
			Status: http.StatusConflict, Code: "VERSION_CONFLICT", Message: "分组信息已被他人修改",
			Details: map[string]any{"latest": conflict.Latest},
		})
	case errors.Is(err, groups.ErrNotFound):
		httpx.WriteError(w, r, &httpx.Error{
			Status: http.StatusNotFound, Code: "NOT_FOUND", Message: "该对象已被删除",
		})
	default:
		log.Error("group request failed", "error", err)
		httpx.WriteError(w, r, err)
	}
}
