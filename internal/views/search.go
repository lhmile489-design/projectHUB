package views

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"projecthub/internal/auth"
)

// Search returns project ids matching the PRJ-02 keyword scope.
func (s *Service) Search(ctx context.Context, q string) ([]int64, error) {
	q = strings.TrimSpace(q)
	if count := utf8.RuneCountInString(q); count == 0 || count > 100 {
		return nil, &auth.ValidationError{Fields: []auth.FieldError{{
			Path: "q", Rule: "length", Message: "关键字需为 1–100 个字符",
		}}}
	}
	pattern := "%" + strings.ToLower(escapeLike(q)) + "%"
	rows, err := s.DB.QueryContext(ctx, `SELECT DISTINCT p.id
		FROM projects p
		JOIN groups g ON g.id = p.group_id
		JOIN users u ON u.id = p.owner_id
		WHERE p.trashed_at IS NULL AND (
			LOWER(p.name) LIKE ? ESCAPE '\'
			OR LOWER(g.name) LIKE ? ESCAPE '\'
			OR LOWER(u.display_name) LIKE ? ESCAPE '\'
			OR LOWER(COALESCE(p.description, '')) LIKE ? ESCAPE '\'
			OR LOWER(p.tags) LIKE ? ESCAPE '\'
			OR LOWER(COALESCE((
				SELECT l.body FROM progress_logs l
				WHERE l.project_id = p.id
				ORDER BY l.created_at DESC, l.id DESC LIMIT 1
			), '')) LIKE ? ESCAPE '\'
			OR EXISTS (
				SELECT 1 FROM tasks t
				WHERE t.project_id = p.id AND t.status <> 'done'
					AND LOWER(t.title) LIKE ? ESCAPE '\'
			)
		)
		ORDER BY p.id`,
		pattern, pattern, pattern, pattern, pattern, pattern, pattern)
	if err != nil {
		return nil, fmt.Errorf("search projects: %w", err)
	}
	defer func() { _ = rows.Close() }()
	ids := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan project search: %w", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate project search: %w", err)
	}
	return ids, nil
}

func escapeLike(value string) string {
	value = strings.ReplaceAll(value, `\`, `\\`)
	value = strings.ReplaceAll(value, `%`, `\%`)
	value = strings.ReplaceAll(value, `_`, `\_`)
	return value
}
