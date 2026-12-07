package views

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"

	"projecthub/internal/auth"
)

func seedSearchProject(t *testing.T, db *sql.DB, id int64, groupID int64, name, description string, tags string, trashed bool) {
	t.Helper()
	insertOverviewProject(t, db, id, 1, name, "active", 0, stringPtr("2026-11-20"), stringPtr("2026-12-20"), trashed)
	if _, err := db.Exec("UPDATE projects SET description = ?, tags = ? WHERE id = ?", description, tags, id); err != nil {
		t.Fatal(err)
	}
	if groupID != 1 {
		if _, err := db.Exec("UPDATE projects SET group_id = ? WHERE id = ?", groupID, id); err != nil {
			t.Fatal(err)
		}
	}
}

func seedSearchLog(t *testing.T, db *sql.DB, projectID int64, body string, createdAt int64) {
	t.Helper()
	if _, err := db.Exec(`INSERT INTO progress_logs (project_id, author_id, kind, body, created_at)
		VALUES (?, 1, 'note', ?, ?)`, projectID, body, createdAt); err != nil {
		t.Fatal(err)
	}
}

func TestSearchScope(t *testing.T) {
	service, db, _ := newTestViews(t)
	seedSearchProject(t, db, 1, 1, "Alpha Platform", "订单对账平台", `["billing","CDC"]`, false)
	seedSearchProject(t, db, 2, 2, "Beta Project", "", `[]`, false)
	seedSearchProject(t, db, 3, 1, "100% Done", "", `[]`, false)
	seedSearchProject(t, db, 4, 1, "a_b Project", "", `[]`, false)
	seedSearchProject(t, db, 5, 1, "Trashed Project", "", `[]`, true)
	seedSearchLog(t, db, 1, "旧进展：Redis 迁移", 1000)
	seedSearchLog(t, db, 1, "最新进展：Kafka 审批", 2000)
	insertOverviewTask(t, db, 1, 1, "Gateway 连接池优化", "todo", stringPtr("2026-12-10"), false)
	insertOverviewTask(t, db, 1, 1, "Legacy done task", "done", stringPtr("2026-12-01"), true)

	cases := []struct {
		name string
		q    string
		want []int64
	}{
		{"project name", "alpha", []int64{1}},
		{"project name upper", "ALPHA", []int64{1}},
		{"group name", "日常工作", []int64{2}},
		{"owner name", "管理员", []int64{1, 2, 3, 4}},
		{"description", "对账", []int64{1}},
		{"tag", "billing", []int64{1}},
		{"latest log", "Kafka", []int64{1}},
		{"older log ignored", "Redis", []int64{}},
		{"open task title", "Gateway", []int64{1}},
		{"done task ignored", "Legacy", []int64{}},
		{"literal percent", "%", []int64{3}},
		{"literal underscore", "_", []int64{4}},
		{"trashed excluded", "Trashed", []int64{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ids, err := service.Search(context.Background(), tc.q)
			if err != nil {
				t.Fatal(err)
			}
			if len(ids) != len(tc.want) {
				t.Fatalf("Search(%q) = %v, want %v", tc.q, ids, tc.want)
			}
			for i := range tc.want {
				if ids[i] != tc.want[i] {
					t.Fatalf("Search(%q) = %v, want %v", tc.q, ids, tc.want)
				}
			}
		})
	}
}

func TestSearchValidation(t *testing.T) {
	service, _, _ := newTestViews(t)
	for _, q := range []string{"", "   "} {
		_, err := service.Search(context.Background(), q)
		var validation *auth.ValidationError
		if !errors.As(err, &validation) {
			t.Fatalf("Search(%q) error = %v, want ValidationError", q, err)
		}
		if len(validation.Fields) != 1 || validation.Fields[0].Path != "q" {
			t.Fatalf("fields = %#v", validation.Fields)
		}
	}
	_, err := service.Search(context.Background(), strings.Repeat("字", 101))
	var validation *auth.ValidationError
	if !errors.As(err, &validation) {
		t.Fatalf("101 chars error = %v, want ValidationError", err)
	}
	if len(validation.Fields) != 1 || validation.Fields[0].Path != "q" {
		t.Fatalf("fields = %#v", validation.Fields)
	}
}
