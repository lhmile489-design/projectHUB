package httpx

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"time"
)

// Health returns the SYS-01 health check handler.
func Health(db *sql.DB, version string) http.HandlerFunc {
	return HealthWithData(db, version, false)
}

// HealthWithData also reports a startup integrity failure as unavailable.
func HealthWithData(db *sql.DB, version string, dataUnavailable bool) http.HandlerFunc {
	if version == "" {
		version = "dev"
	}
	return func(w http.ResponseWriter, r *http.Request) {
		dbStatus := "unavailable"
		status := "degraded"
		var lastBackupAt *string
		if !dataUnavailable && db != nil {
			ctx, cancel := context.WithTimeout(r.Context(), time.Second)
			err := db.PingContext(ctx)
			cancel()
			if err == nil {
				dbStatus = "ok"
				status = "ok"
				var at sql.NullInt64
				queryCtx, queryCancel := context.WithTimeout(r.Context(), time.Second)
				if err := db.QueryRowContext(queryCtx,
					"SELECT MAX(finished_at) FROM backup_runs WHERE status = 'ok'").Scan(&at); err == nil && at.Valid {
					value := time.UnixMilli(at.Int64).In(time.Local).Format(time.RFC3339)
					lastBackupAt = &value
				}
				queryCancel()
			}
		}

		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(struct {
			Status       string  `json:"status"`
			Version      string  `json:"version"`
			DB           string  `json:"db"`
			LastBackupAt *string `json:"lastBackupAt"`
		}{
			Status:       status,
			Version:      version,
			DB:           dbStatus,
			LastBackupAt: lastBackupAt,
		})
	}
}
