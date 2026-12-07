// Package jobs runs the shared daily maintenance task for desktop and headless modes.
package jobs

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"projecthub/internal/backup"
	"projecthub/internal/domain"
	"projecthub/internal/projects"
)

// Result reports what one daily run did.
type Result struct {
	Purged         int `json:"purged"`
	ChangeLog      int `json:"changeLog"`
	ClientRequests int `json:"clientRequests"`
	Sessions       int `json:"sessions"`
}

// Cleaner performs trash purge and 7-day retention cleanup.
type Cleaner struct {
	DB       *sql.DB
	Projects *projects.Service
	Now      func() time.Time
}

// NewCleaner returns a cleaner using the real clock.
func NewCleaner(db *sql.DB, now func() time.Time) *Cleaner {
	if now == nil {
		now = time.Now
	}
	return &Cleaner{DB: db, Projects: projects.New(db), Now: now}
}

// Run executes one cleanup pass.
func (c *Cleaner) Run(ctx context.Context, now time.Time) (Result, error) {
	var result Result
	var errs []error
	purged, err := c.Projects.PurgeExpired(ctx, now)
	result.Purged = purged
	if err != nil {
		errs = append(errs, fmt.Errorf("purge expired trash: %w", err))
	}
	cutoff := now.Add(-7 * 24 * time.Hour).UnixMilli()
	if n, err := execDelete(ctx, c.DB, "DELETE FROM change_log WHERE at < ?", cutoff); err != nil {
		errs = append(errs, err)
	} else {
		result.ChangeLog = n
	}
	if n, err := execDelete(ctx, c.DB, "DELETE FROM client_requests WHERE created_at < ?", cutoff); err != nil {
		errs = append(errs, err)
	} else {
		result.ClientRequests = n
	}
	if n, err := execDelete(ctx, c.DB, "DELETE FROM sessions WHERE last_seen_at < ?", cutoff); err != nil {
		errs = append(errs, err)
	} else {
		result.Sessions = n
	}
	return result, errors.Join(errs...)
}

func execDelete(ctx context.Context, db *sql.DB, query string, args ...any) (int, error) {
	result, err := db.ExecContext(ctx, query, args...)
	if err != nil {
		return 0, fmt.Errorf("cleanup: %w", err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("cleanup rows: %w", err)
	}
	return int(rows), nil
}

// Scheduler runs the daily task at 03:00 server-local time and once at startup.
type Scheduler struct {
	Now    func() time.Time
	Log    *slog.Logger
	Task   func(context.Context, time.Time) (Result, error)
	Backup *backup.Service

	mu      sync.Mutex
	running bool
	lastDay string
}

// New builds the production scheduler with trash/log/session cleanup.
func New(db *sql.DB, backupService *backup.Service, now func() time.Time, log *slog.Logger) *Scheduler {
	if now == nil {
		now = time.Now
	}
	if log == nil {
		log = slog.Default()
	}
	cleaner := NewCleaner(db, now)
	return &Scheduler{Now: now, Log: log, Task: cleaner.Run, Backup: backupService}
}

// Tick runs the daily task only at 03:00 local time.
func (s *Scheduler) Tick(ctx context.Context, now time.Time) (Result, error) {
	if now.Hour() != 3 || now.Minute() != 0 {
		return Result{}, nil
	}
	result, err := s.RunOnce(ctx, now)
	s.runAutoBackup(ctx)
	return result, err
}

// RunOnce executes the task at most once per calendar day and never concurrently.
func (s *Scheduler) RunOnce(ctx context.Context, now time.Time) (Result, error) {
	day := domain.TodayIn(now, time.Local)
	s.mu.Lock()
	if s.running || s.lastDay == day {
		s.mu.Unlock()
		return Result{}, nil
	}
	s.running = true
	s.mu.Unlock()

	result, err := s.Task(ctx, now)
	s.mu.Lock()
	s.running = false
	s.lastDay = day
	s.mu.Unlock()
	if err != nil {
		s.Log.Error("daily maintenance failed", "day", day, "error", err)
		return result, err
	}
	return result, nil
}

// Run blocks until ctx is canceled, running once at startup and then at 03:00.
func (s *Scheduler) Run(ctx context.Context) {
	now := s.Now()
	s.catchUpBackup(ctx, now)
	if now.Hour() >= 3 {
		if _, err := s.RunOnce(ctx, now); err != nil && !errors.Is(err, context.Canceled) {
			s.Log.Error("startup maintenance failed", "error", err)
		}
	}
	for {
		now := s.Now()
		next := time.Date(now.Year(), now.Month(), now.Day(), 3, 0, 0, 0, now.Location())
		if !now.Before(next) {
			next = next.AddDate(0, 0, 1)
		}
		timer := time.NewTimer(next.Sub(now))
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
			if _, err := s.Tick(ctx, s.Now()); err != nil && !errors.Is(err, context.Canceled) {
				s.Log.Error("scheduled maintenance failed", "error", err)
			}
		}
	}
}

func (s *Scheduler) catchUpBackup(ctx context.Context, now time.Time) {
	if s.Backup == nil {
		return
	}
	last := s.Backup.LastSuccessAt(ctx)
	if last != nil && now.Sub(*last) < 24*time.Hour {
		return
	}
	if _, err := s.Backup.Create(ctx, "auto", 0); err != nil {
		s.Log.Error("startup backup failed", "error", err)
	}
}

func (s *Scheduler) runAutoBackup(ctx context.Context) {
	if s.Backup == nil {
		return
	}
	if _, err := s.Backup.Create(ctx, "auto", 0); err != nil {
		s.Log.Error("automatic backup failed", "error", err)
	}
}
