package auth

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"projecthub/internal/domain"
)

// IsInitialized reports whether the single workspace row exists.
func IsInitialized(ctx context.Context, db *sql.DB) (bool, error) {
	var count int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM workspace").Scan(&count); err != nil {
		return false, fmt.Errorf("check workspace: %w", err)
	}
	return count > 0, nil
}

// Bootstrap reads workspace metadata, today's calendar range and the current
// user when a valid session cookie is present.
func (s *Service) Bootstrap(ctx context.Context, token string) (Bootstrap, error) {
	now := s.now()
	today := domain.TodayIn(now, time.Local)
	weekStart, weekEnd, err := domain.WeekRange(today)
	if err != nil {
		return Bootstrap{}, fmt.Errorf("week range: %w", err)
	}
	result := Bootstrap{
		Today:     today,
		WeekStart: weekStart,
		WeekEnd:   weekEnd,
	}

	var teamName string
	err = s.DB.QueryRowContext(ctx, "SELECT team_name FROM workspace WHERE id = 1").Scan(&teamName)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return result, nil
	case err != nil:
		return Bootstrap{}, fmt.Errorf("load workspace: %w", err)
	}
	result.Initialized = true
	result.TeamName = &teamName

	if token != "" {
		user, err := s.UserForToken(ctx, token)
		if err == nil {
			result.User = &user
		} else if !errors.Is(err, ErrSessionInvalid) {
			return Bootstrap{}, err
		}
	}
	return result, nil
}
