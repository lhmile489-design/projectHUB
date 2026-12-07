package app

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"projecthub/internal/backup"
	"projecthub/internal/httpx"
)

func registerBackupRoutes(mux *http.ServeMux, service *backup.Service, log *slog.Logger) {
	mux.HandleFunc("GET /api/backups", func(w http.ResponseWriter, r *http.Request) {
		user, ok := requireAdmin(w, r)
		if !ok {
			return
		}
		_ = user
		result, err := service.List(r.Context())
		if err != nil {
			log.Error("list backups failed", "error", err)
			httpx.WriteError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, result)
	})

	mux.HandleFunc("POST /api/backups", func(w http.ResponseWriter, r *http.Request) {
		user, ok := requireAdmin(w, r)
		if !ok {
			return
		}
		item, err := service.Create(r.Context(), "manual", user.ID)
		if err != nil {
			var runErr *backup.RunError
			if errors.As(err, &runErr) {
				httpx.WriteError(w, r, &httpx.Error{
					Status: http.StatusInternalServerError, Code: "BACKUP_FAILED",
					Message: runErr.Message, Details: map[string]any{"reason": runErr.Reason},
				})
				return
			}
			log.Error("manual backup failed", "error", err)
			httpx.WriteError(w, r, err)
			return
		}
		writeJSON(w, http.StatusCreated, item)
	})

	mux.HandleFunc("GET /api/backups/{id}/file", func(w http.ResponseWriter, r *http.Request) {
		if _, ok := requireAdmin(w, r); !ok {
			return
		}
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil || id <= 0 {
			httpx.WriteError(w, r, &httpx.Error{
				Status: http.StatusNotFound, Code: "NOT_FOUND", Message: "备份文件不存在",
			})
			return
		}
		file, item, err := service.Open(r.Context(), id)
		if errors.Is(err, backup.ErrNotFound) {
			httpx.WriteError(w, r, &httpx.Error{
				Status: http.StatusNotFound, Code: "NOT_FOUND", Message: "备份文件不存在",
			})
			return
		}
		if err != nil {
			log.Error("open backup failed", "error", err)
			httpx.WriteError(w, r, err)
			return
		}
		defer func() { _ = file.Close() }()
		info, err := file.Stat()
		if err != nil {
			log.Error("stat backup failed", "error", err)
			httpx.WriteError(w, r, err)
			return
		}
		w.Header().Set("Content-Type", "application/vnd.sqlite3")
		w.Header().Set("Content-Disposition", `attachment; filename="`+item.FileName+`"`)
		http.ServeContent(w, r, item.FileName, info.ModTime(), file)
	})
}
