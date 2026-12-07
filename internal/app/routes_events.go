package app

import (
	"net/http"

	"projecthub/internal/auth"
	"projecthub/internal/httpx"
	"projecthub/internal/realtime"
)

func registerEventRoutes(mux *http.ServeMux, hub *realtime.Hub) {
	mux.HandleFunc("GET /api/events", func(w http.ResponseWriter, r *http.Request) {
		user, ok := auth.UserFromContext(r.Context())
		if !ok {
			httpx.WriteError(w, r, &httpx.Error{
				Status: http.StatusUnauthorized, Code: "SESSION_INVALID", Message: "登录已失效",
			})
			return
		}
		session, ok := auth.SessionFromContext(r.Context())
		if !ok {
			httpx.WriteError(w, r, &httpx.Error{
				Status: http.StatusUnauthorized, Code: "SESSION_INVALID", Message: "登录已失效",
			})
			return
		}
		hub.ServeHTTP(w, r, user.ID, session.ID)
	})
}
