package app

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"strconv"

	"projecthub/internal/auth"
	"projecthub/internal/httpx"
	"projecthub/internal/projects"
)

type addMembersRequest struct {
	UserIDs []int64 `json:"userIds"`
}

type transferOwnerRequest struct {
	UserID int64 `json:"userId"`
}

func registerProjectMemberRoutes(mux *http.ServeMux, service *projects.Service, log *slog.Logger) {
	mux.HandleFunc("POST /api/projects/{id}/members", func(w http.ResponseWriter, r *http.Request) {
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
		var req addMembersRequest
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&req); err != nil {
			httpx.WriteError(w, r, &httpx.Error{
				Status: http.StatusBadRequest, Code: "VALIDATION_FAILED", Message: "请求格式不正确",
			})
			return
		}
		members, err := service.AddMembers(r.Context(), projectActor(user), id, req.UserIDs)
		if err != nil {
			writeProjectError(w, r, err, log)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"members": members})
	})

	mux.HandleFunc("DELETE /api/projects/{id}/members/{userId}", func(w http.ResponseWriter, r *http.Request) {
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
		memberID, err := strconv.ParseInt(r.PathValue("userId"), 10, 64)
		if err != nil || memberID <= 0 {
			httpx.WriteError(w, r, &httpx.Error{
				Status: http.StatusNotFound, Code: "NOT_FOUND", Message: "该对象已被删除",
				Details: map[string]any{"entity": "user"},
			})
			return
		}
		if err := service.RemoveMember(r.Context(), projectActor(user), id, memberID); err != nil {
			writeProjectError(w, r, err, log)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})

	mux.HandleFunc("POST /api/projects/{id}/owner", func(w http.ResponseWriter, r *http.Request) {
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
		var req transferOwnerRequest
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&req); err != nil {
			httpx.WriteError(w, r, &httpx.Error{
				Status: http.StatusBadRequest, Code: "VALIDATION_FAILED", Message: "请求格式不正确",
			})
			return
		}
		detail, err := service.TransferOwner(r.Context(), projectActor(user), id, req.UserID)
		if err != nil {
			writeProjectError(w, r, err, log)
			return
		}
		writeJSON(w, http.StatusOK, detail)
	})

	mux.HandleFunc("POST /api/projects/{id}/trash", func(w http.ResponseWriter, r *http.Request) {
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
		if err := service.Trash(r.Context(), projectActor(user), id); err != nil {
			writeProjectError(w, r, err, log)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}
