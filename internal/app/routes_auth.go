package app

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"projecthub/internal/auth"
	"projecthub/internal/httpx"
)

type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type changePasswordRequest struct {
	CurrentPassword string `json:"currentPassword"`
	NewPassword     string `json:"newPassword"`
}

type updateProfileRequest struct {
	BaseVersion int64  `json:"baseVersion"`
	DisplayName string `json:"displayName"`
}

type setupRequest struct {
	RequestID   string `json:"requestId"`
	TeamName    string `json:"teamName"`
	Username    string `json:"username"`
	DisplayName string `json:"displayName"`
	Password    string `json:"password"`
}

func registerAuthRoutes(mux *http.ServeMux, service *auth.Service, log *slog.Logger) {
	mux.HandleFunc("GET /api/bootstrap", func(w http.ResponseWriter, r *http.Request) {
		token := ""
		if cookie, err := r.Cookie(auth.SessionCookieName); err == nil {
			token = cookie.Value
		}
		result, err := service.Bootstrap(r.Context(), token)
		if err != nil {
			log.Error("bootstrap failed", "error", err)
			httpx.WriteError(w, r, err)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, result)
	})

	mux.HandleFunc("POST /api/auth/login", func(w http.ResponseWriter, r *http.Request) {
		var req loginRequest
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&req); err != nil {
			httpx.WriteError(w, r, &httpx.Error{
				Status: http.StatusBadRequest, Code: "VALIDATION_FAILED", Message: "请求格式不正确",
			})
			return
		}
		result, err := service.Login(r.Context(), req.Username, req.Password, r.UserAgent())
		if err != nil {
			var validation *auth.ValidationError
			var locked *auth.AccountLockedError
			switch {
			case errors.As(err, &validation):
				httpx.WriteError(w, r, &httpx.Error{
					Status: http.StatusBadRequest, Code: "VALIDATION_FAILED", Message: "请检查输入",
					Details: map[string]any{"fields": validation.Fields},
				})
			case errors.As(err, &locked):
				httpx.WriteError(w, r, &httpx.Error{
					Status: http.StatusForbidden, Code: "ACCOUNT_LOCKED", Message: "账号已锁定",
					Details: map[string]any{"retryAfterSeconds": locked.RetryAfterSeconds},
				})
			case errors.Is(err, auth.ErrAccountDisabled):
				httpx.WriteError(w, r, &httpx.Error{
					Status: http.StatusForbidden, Code: "ACCOUNT_DISABLED", Message: "账号已停用，请联系管理员",
				})
			case errors.Is(err, auth.ErrLoginFailed):
				httpx.WriteError(w, r, &httpx.Error{
					Status: http.StatusUnauthorized, Code: "LOGIN_FAILED", Message: "用户名或密码错误",
				})
			default:
				log.Error("login failed", "error", err)
				httpx.WriteError(w, r, err)
			}
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		http.SetCookie(w, service.SessionCookie(result.Token))
		writeJSON(w, http.StatusOK, struct {
			User auth.User `json:"user"`
		}{User: result.User})
	})

	mux.HandleFunc("POST /api/auth/logout", func(w http.ResponseWriter, r *http.Request) {
		token := ""
		if cookie, err := r.Cookie(auth.SessionCookieName); err == nil {
			token = cookie.Value
		}
		if err := service.Logout(r.Context(), token); err != nil {
			log.Error("logout failed", "error", err)
			httpx.WriteError(w, r, err)
			return
		}
		http.SetCookie(w, service.ClearSessionCookie())
		w.WriteHeader(http.StatusNoContent)
	})

	mux.HandleFunc("POST /api/me/password", func(w http.ResponseWriter, r *http.Request) {
		session, ok := auth.SessionFromContext(r.Context())
		if !ok {
			httpx.WriteError(w, r, &httpx.Error{
				Status: http.StatusUnauthorized, Code: "SESSION_INVALID", Message: "登录已失效",
			})
			return
		}
		var req changePasswordRequest
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&req); err != nil {
			httpx.WriteError(w, r, &httpx.Error{
				Status: http.StatusBadRequest, Code: "VALIDATION_FAILED", Message: "请求格式不正确",
			})
			return
		}
		err := service.ChangePassword(r.Context(), session.ID, session.User.ID, req.CurrentPassword, req.NewPassword)
		if err != nil {
			var validation *auth.ValidationError
			if errors.As(err, &validation) {
				httpx.WriteError(w, r, &httpx.Error{
					Status: http.StatusBadRequest, Code: "VALIDATION_FAILED", Message: "请检查输入",
					Details: map[string]any{"fields": validation.Fields},
				})
				return
			}
			if errors.Is(err, auth.ErrSessionInvalid) {
				httpx.WriteError(w, r, &httpx.Error{
					Status: http.StatusUnauthorized, Code: "SESSION_INVALID", Message: "登录已失效",
					Details: map[string]any{"reason": "revoked"},
				})
				return
			}
			log.Error("change password failed", "error", err)
			httpx.WriteError(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})

	mux.HandleFunc("PATCH /api/me", func(w http.ResponseWriter, r *http.Request) {
		session, ok := auth.SessionFromContext(r.Context())
		if !ok {
			httpx.WriteError(w, r, &httpx.Error{
				Status: http.StatusUnauthorized, Code: "SESSION_INVALID", Message: "登录已失效",
			})
			return
		}
		var req updateProfileRequest
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&req); err != nil {
			httpx.WriteError(w, r, &httpx.Error{
				Status: http.StatusBadRequest, Code: "VALIDATION_FAILED", Message: "请求格式不正确",
			})
			return
		}
		user, err := service.UpdateDisplayName(r.Context(), session.User.ID, req.BaseVersion, req.DisplayName)
		if err != nil {
			var validation *auth.ValidationError
			var conflict *auth.VersionConflictError
			switch {
			case errors.As(err, &validation):
				httpx.WriteError(w, r, &httpx.Error{
					Status: http.StatusBadRequest, Code: "VALIDATION_FAILED", Message: "请检查输入",
					Details: map[string]any{"fields": validation.Fields},
				})
			case errors.As(err, &conflict):
				httpx.WriteError(w, r, &httpx.Error{
					Status: http.StatusConflict, Code: "VERSION_CONFLICT", Message: "显示名已被他人修改",
					Details: map[string]any{"latest": conflict.Latest},
				})
			default:
				log.Error("update profile failed", "error", err)
				httpx.WriteError(w, r, err)
			}
			return
		}
		writeJSON(w, http.StatusOK, struct {
			User auth.User `json:"user"`
		}{User: user})
	})

	mux.HandleFunc("POST /api/setup", func(w http.ResponseWriter, r *http.Request) {
		var req setupRequest
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&req); err != nil {
			httpx.WriteError(w, r, &httpx.Error{
				Status: http.StatusBadRequest, Code: "VALIDATION_FAILED", Message: "请求格式不正确",
			})
			return
		}
		result, err := service.Setup(r.Context(), auth.SetupInput{
			TeamName:    req.TeamName,
			Username:    req.Username,
			DisplayName: req.DisplayName,
			Password:    req.Password,
		}, req.RequestID, r.UserAgent())
		if err != nil {
			var validation *auth.ValidationError
			switch {
			case errors.As(err, &validation):
				httpx.WriteError(w, r, &httpx.Error{
					Status:  http.StatusBadRequest,
					Code:    "VALIDATION_FAILED",
					Message: "请检查输入",
					Details: map[string]any{"fields": validation.Fields},
				})
			case errors.Is(err, auth.ErrAlreadyInitialized):
				httpx.WriteError(w, r, &httpx.Error{
					Status: http.StatusConflict, Code: "ALREADY_INITIALIZED", Message: "工作区已被初始化，请登录",
				})
			default:
				log.Error("setup failed", "error", err)
				httpx.WriteError(w, r, err)
			}
			return
		}

		w.Header().Set("Cache-Control", "no-store")
		if result.Token != "" {
			http.SetCookie(w, service.SessionCookie(result.Token))
			writeJSON(w, http.StatusCreated, struct {
				User auth.User `json:"user"`
			}{User: result.User})
			return
		}
		writeJSON(w, http.StatusOK, struct {
			User     auth.User `json:"user"`
			Replayed bool      `json:"replayed"`
		}{User: result.User, Replayed: true})
	})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
