package auth

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"projecthub/internal/httpx"
)

type (
	userContextKey    struct{}
	sessionContextKey struct{}
)

// WithUser stores the authenticated user in a request context.
func WithUser(ctx context.Context, user User) context.Context {
	return context.WithValue(ctx, userContextKey{}, user)
}

// UserFromContext returns the authenticated user, when present.
func UserFromContext(ctx context.Context) (User, bool) {
	user, ok := ctx.Value(userContextKey{}).(User)
	return user, ok
}

// WithSession stores the authenticated session in a request context.
func WithSession(ctx context.Context, session Session) context.Context {
	return context.WithValue(ctx, sessionContextKey{}, session)
}

// SessionFromContext returns the authenticated session, when present.
func SessionFromContext(ctx context.Context) (Session, bool) {
	session, ok := ctx.Value(sessionContextKey{}).(Session)
	return session, ok
}

// Middleware enforces initialization, session validity and forced password
// changes for API routes. It replaces httpx.SessionPlaceholder in the chain.
func (s *Service) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		if !strings.HasPrefix(path, "/api") || r.Method == http.MethodOptions {
			next.ServeHTTP(w, r)
			return
		}
		switch path {
		case "/api/health", "/api/bootstrap", "/api/setup":
			next.ServeHTTP(w, r)
			return
		}

		initialized, err := IsInitialized(r.Context(), s.DB)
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
		if path == "/api/auth/login" || path == "/api/auth/logout" {
			next.ServeHTTP(w, r)
			return
		}

		token := ""
		if cookie, err := r.Cookie(SessionCookieName); err == nil {
			token = cookie.Value
		}
		session, err := s.LookupSession(r.Context(), token)
		if err != nil {
			var invalid *SessionInvalidError
			if !errors.As(err, &invalid) {
				httpx.WriteError(w, r, err)
				return
			}
			httpx.WriteError(w, r, &httpx.Error{
				Status: http.StatusUnauthorized, Code: "SESSION_INVALID", Message: "登录已失效",
				Details: map[string]any{"reason": invalid.Reason},
			})
			return
		}

		now := s.now()
		if now.Sub(session.LastSeen) >= time.Minute {
			if err := s.TouchSession(r.Context(), session.ID, now); err != nil {
				httpx.WriteError(w, r, err)
				return
			}
			session.LastSeen = now
			http.SetCookie(w, s.SessionCookie(token))
		}

		if session.User.MustChangePassword && path != "/api/me/password" {
			httpx.WriteError(w, r, &httpx.Error{
				Status: http.StatusForbidden, Code: "PASSWORD_CHANGE_REQUIRED", Message: "请先修改密码",
			})
			return
		}

		ctx := WithUser(r.Context(), session.User)
		ctx = WithSession(ctx, session)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}
