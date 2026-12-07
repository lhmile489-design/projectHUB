package app

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"projecthub/internal/auth"
	"projecthub/internal/httpx"
	"projecthub/internal/members"
)

type createMemberRequest struct {
	RequestID       string `json:"requestId"`
	Username        string `json:"username"`
	DisplayName     string `json:"displayName"`
	Role            string `json:"role"`
	InitialPassword string `json:"initialPassword"`
}

type updateMemberRequest struct {
	BaseVersion int64   `json:"baseVersion"`
	DisplayName *string `json:"displayName"`
	Role        *string `json:"role"`
}

type resetMemberPasswordRequest struct {
	NewPassword string `json:"newPassword"`
}

func registerMemberRoutes(mux *http.ServeMux, service *members.Service, log *slog.Logger) {
	mux.HandleFunc("GET /api/users", func(w http.ResponseWriter, r *http.Request) {
		if _, ok := requireAdmin(w, r); !ok {
			return
		}
		items, err := service.List(r.Context(), r.URL.Query().Get("q"))
		if err != nil {
			writeMemberError(w, r, err, log)
			return
		}
		writeJSON(w, http.StatusOK, struct {
			Items []members.Member `json:"items"`
		}{Items: items})
	})

	mux.HandleFunc("POST /api/users", func(w http.ResponseWriter, r *http.Request) {
		user, ok := requireAdmin(w, r)
		if !ok {
			return
		}
		var req createMemberRequest
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&req); err != nil {
			httpx.WriteError(w, r, &httpx.Error{
				Status: http.StatusBadRequest, Code: "VALIDATION_FAILED", Message: "请求格式不正确",
			})
			return
		}
		member, err := service.Create(r.Context(), members.CreateInput{
			RequestID: req.RequestID, Username: req.Username, DisplayName: req.DisplayName,
			Role: req.Role, InitialPassword: req.InitialPassword,
		}, user.ID)
		if err != nil {
			writeMemberError(w, r, err, log)
			return
		}
		writeJSON(w, http.StatusCreated, member)
	})

	mux.HandleFunc("PATCH /api/users/{id}", func(w http.ResponseWriter, r *http.Request) {
		user, ok := requireAdmin(w, r)
		if !ok {
			return
		}
		targetID, ok := parseMemberID(w, r)
		if !ok {
			return
		}
		var req updateMemberRequest
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&req); err != nil {
			httpx.WriteError(w, r, &httpx.Error{
				Status: http.StatusBadRequest, Code: "VALIDATION_FAILED", Message: "请求格式不正确",
			})
			return
		}
		member, err := service.Update(r.Context(), user.ID, targetID, req.BaseVersion, req.DisplayName, req.Role)
		if err != nil {
			writeMemberError(w, r, err, log)
			return
		}
		writeJSON(w, http.StatusOK, member)
	})

	mux.HandleFunc("POST /api/users/{id}/disable", func(w http.ResponseWriter, r *http.Request) {
		setMemberDisabled(w, r, service, log, true)
	})
	mux.HandleFunc("POST /api/users/{id}/enable", func(w http.ResponseWriter, r *http.Request) {
		setMemberDisabled(w, r, service, log, false)
	})

	mux.HandleFunc("POST /api/users/{id}/reset-password", func(w http.ResponseWriter, r *http.Request) {
		user, ok := requireAdmin(w, r)
		if !ok {
			return
		}
		targetID, ok := parseMemberID(w, r)
		if !ok {
			return
		}
		var req resetMemberPasswordRequest
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&req); err != nil {
			httpx.WriteError(w, r, &httpx.Error{
				Status: http.StatusBadRequest, Code: "VALIDATION_FAILED", Message: "请求格式不正确",
			})
			return
		}
		if err := service.ResetPassword(r.Context(), user.ID, targetID, req.NewPassword); err != nil {
			writeMemberError(w, r, err, log)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})

	mux.HandleFunc("GET /api/directory", func(w http.ResponseWriter, r *http.Request) {
		if _, ok := auth.UserFromContext(r.Context()); !ok {
			httpx.WriteError(w, r, &httpx.Error{
				Status: http.StatusUnauthorized, Code: "SESSION_INVALID", Message: "登录已失效",
			})
			return
		}
		items, err := service.Directory(r.Context())
		if err != nil {
			writeMemberError(w, r, err, log)
			return
		}
		writeJSON(w, http.StatusOK, struct {
			Items []members.DirectoryEntry `json:"items"`
		}{Items: items})
	})
}

func setMemberDisabled(w http.ResponseWriter, r *http.Request, service *members.Service, log *slog.Logger, disabled bool) {
	user, ok := requireAdmin(w, r)
	if !ok {
		return
	}
	targetID, ok := parseMemberID(w, r)
	if !ok {
		return
	}
	member, err := service.SetDisabled(r.Context(), user.ID, targetID, disabled)
	if err != nil {
		writeMemberError(w, r, err, log)
		return
	}
	writeJSON(w, http.StatusOK, member)
}

func requireAdmin(w http.ResponseWriter, r *http.Request) (auth.User, bool) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, r, &httpx.Error{
			Status: http.StatusUnauthorized, Code: "SESSION_INVALID", Message: "登录已失效",
		})
		return auth.User{}, false
	}
	if user.Role != "admin" {
		httpx.WriteError(w, r, &httpx.Error{
			Status: http.StatusForbidden, Code: "FORBIDDEN", Message: "你没有权限执行此操作",
		})
		return auth.User{}, false
	}
	return user, true
}

func parseMemberID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		httpx.WriteError(w, r, &httpx.Error{
			Status: http.StatusNotFound, Code: "NOT_FOUND", Message: "该对象已被删除",
		})
		return 0, false
	}
	return id, true
}

func writeMemberError(w http.ResponseWriter, r *http.Request, err error, log *slog.Logger) {
	var validation *auth.ValidationError
	var nameTaken *members.NameTakenError
	var rule *members.RuleViolationError
	var conflict *members.VersionConflictError
	switch {
	case errors.As(err, &validation):
		httpx.WriteError(w, r, &httpx.Error{
			Status: http.StatusBadRequest, Code: "VALIDATION_FAILED", Message: "请检查输入",
			Details: map[string]any{"fields": validation.Fields},
		})
	case errors.As(err, &nameTaken):
		httpx.WriteError(w, r, &httpx.Error{
			Status: http.StatusConflict, Code: "NAME_TAKEN", Message: "该用户名已被使用",
			Details: map[string]any{"field": nameTaken.Field},
		})
	case errors.As(err, &rule):
		httpx.WriteError(w, r, &httpx.Error{
			Status: http.StatusConflict, Code: "RULE_VIOLATION", Message: "操作违反账号规则",
			Details: map[string]any{"rule": rule.Rule},
		})
	case errors.As(err, &conflict):
		httpx.WriteError(w, r, &httpx.Error{
			Status: http.StatusConflict, Code: "VERSION_CONFLICT", Message: "成员信息已被他人修改",
			Details: map[string]any{"latest": conflict.Latest},
		})
	case errors.Is(err, members.ErrNotFound):
		httpx.WriteError(w, r, &httpx.Error{
			Status: http.StatusNotFound, Code: "NOT_FOUND", Message: "该对象已被删除",
		})
	default:
		log.Error("member request failed", "error", err)
		httpx.WriteError(w, r, err)
	}
}
