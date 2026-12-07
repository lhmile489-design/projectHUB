package app

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"projecthub/internal/auth"
	"projecthub/internal/projects"
	"projecthub/internal/store"
	"projecthub/internal/tasks"
	"projecthub/internal/views"

	_ "modernc.org/sqlite"
)

const fixtureSetupRequestID = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"

var (
	fixturePassword    = strings.Repeat("f", 12)
	fixtureNewPassword = strings.Repeat("n", 12)
)

type fixtureFile struct {
	Name    string `json:"name"`
	Given   string `json:"given"`
	Now     string `json:"now"`
	Request struct {
		Method  string            `json:"method"`
		Path    string            `json:"path"`
		Headers map[string]string `json:"headers"`
		Body    any               `json:"body"`
	} `json:"request"`
	Response struct {
		Status  int               `json:"status"`
		Headers map[string]string `json:"headers"`
		Body    any               `json:"body"`
	} `json:"response"`
	Ignore []string `json:"ignore"`
}

func TestContractFixtures(t *testing.T) {
	paths, err := filepath.Glob(filepath.Join("..", "..", "contract", "fixtures", "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) == 0 {
		t.Fatal("no contract fixtures found")
	}
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var fixture fixtureFile
		if err := json.Unmarshal(data, &fixture); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		t.Run(fixture.Name, func(t *testing.T) {
			runFixture(t, fixture)
		})
	}
}

func runFixture(t *testing.T, fixture fixtureFile) {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "app.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := db.Close(); err != nil {
			t.Errorf("close db: %v", err)
		}
	}()
	if _, err := store.Migrate(context.Background(), db, nil); err != nil {
		t.Fatal(err)
	}
	var fixedNow *time.Time
	if fixture.Now != "" {
		parsed, err := time.Parse(time.RFC3339, fixture.Now)
		if err != nil {
			t.Fatalf("parse fixture now: %v", err)
		}
		fixedNow = &parsed
	}
	cookie := seedFixture(t, db, fixture.Given, fixedNow)

	var body io.Reader
	if fixture.Request.Body != nil {
		encoded, err := json.Marshal(substituteFixtureSecrets(fixture.Request.Body))
		if err != nil {
			t.Fatal(err)
		}
		body = bytes.NewReader(encoded)
	}
	request := httptest.NewRequest(fixture.Request.Method, fixture.Request.Path, body)
	for key, value := range fixture.Request.Headers {
		request.Header.Set(key, value)
	}
	if cookie != "" {
		request.Header.Set("Cookie", "ph_sid="+cookie)
	}

	recorder := httptest.NewRecorder()
	deps := Deps{
		DB:      db,
		Log:     slog.New(slog.NewTextHandler(io.Discard, nil)),
		Version: "test",
	}
	if fixedNow != nil {
		now := *fixedNow
		clock := func() time.Time { return now }
		authService := auth.New(db)
		authService.Now = clock
		projectService := projects.New(db)
		projectService.Now = clock
		taskService := tasks.New(db)
		taskService.Now = clock
		viewService := views.New(projectService, taskService)
		viewService.Now = clock
		deps.Auth = authService
		deps.Projects = projectService
		deps.Tasks = taskService
		deps.Views = viewService
	}
	New(deps).ServeHTTP(recorder, request)

	if recorder.Code != fixture.Response.Status {
		t.Fatalf("status = %d, want %d; body=%s", recorder.Code, fixture.Response.Status, recorder.Body.String())
	}
	for name, want := range fixture.Response.Headers {
		got := recorder.Header().Get(name)
		if http.CanonicalHeaderKey(name) == "Set-Cookie" {
			values := recorder.Header().Values(name)
			if len(values) == 0 {
				t.Fatalf("response header %q missing; want %q", name, want)
			}
			got = values[0]
			if hasIgnore(fixture.Ignore, "headers.set-cookie.token") {
				got = normalizeSetCookie(got)
				want = normalizeSetCookie(want)
			}
		}
		if got != want {
			t.Fatalf("response header %q = %q, want %q", name, got, want)
		}
	}

	var actual any
	if recorder.Body.Len() > 0 {
		if err := json.Unmarshal(recorder.Body.Bytes(), &actual); err != nil {
			t.Fatalf("decode actual: %v", err)
		}
	}
	expected := fixture.Response.Body
	for _, path := range fixture.Ignore {
		if strings.HasPrefix(strings.ToLower(path), "headers.") {
			continue
		}
		var ok bool
		actual, ok = removePath(actual, path)
		if !ok {
			t.Fatalf("ignored path %q is missing from actual response", path)
		}
		expected, ok = removePath(expected, path)
		if !ok {
			t.Fatalf("ignored path %q is missing from fixture response", path)
		}
	}
	if !reflect.DeepEqual(expected, actual) {
		t.Fatalf("response differs\nwant: %#v\ngot:  %#v", expected, actual)
	}
}

func seedFixture(t *testing.T, db *sql.DB, given string, fixedNow *time.Time) string {
	t.Helper()
	seedNow := time.Now()
	if fixedNow != nil {
		seedNow = *fixedNow
	}
	switch given {
	case "", "empty":
		return ""
	case "initialized", "admin-session", "admin-locked", "admin-disabled", "admin-and-member", "admin-and-member-disabled", "admin-project", "admin-project-trashed", "admin-project-trashed-conflict", "member-session", "member-must-change", "m4-sample":
	default:
		t.Fatalf("unknown fixture given state %q", given)
	}

	svc := auth.New(db)
	svc.Now = func() time.Time { return seedNow }
	result, err := svc.Setup(context.Background(), auth.SetupInput{
		TeamName:    "测试团队",
		Username:    "admin",
		DisplayName: "管理员",
		Password:    fixturePassword,
	}, fixtureSetupRequestID, "fixture")
	if err != nil {
		t.Fatalf("seed setup: %v", err)
	}
	if given == "m4-sample" {
		seedM4Sample(t, db, seedNow)
		return result.Token
	}
	if given == "admin-session" {
		return result.Token
	}
	if given == "admin-project" {
		now := time.Now().UnixMilli()
		if _, err := db.Exec(`INSERT INTO projects
			(group_id, owner_id, name, name_key, status, progress, tags, created_at, created_by, updated_at, updated_by)
			VALUES (1, 1, '测试项目', '测试项目', 'active', 0, '[]', ?, 1, ?, 1)`, now, now); err != nil {
			t.Fatalf("seed project: %v", err)
		}
		if _, err := db.Exec("INSERT INTO project_members (project_id, user_id, added_at, added_by) VALUES (1, 1, ?, 1)", now); err != nil {
			t.Fatalf("seed project member: %v", err)
		}
		return result.Token
	}
	if given == "admin-project-trashed" || given == "admin-project-trashed-conflict" {
		now := time.Now().UnixMilli()
		trashedAt := seedNow.AddDate(0, 0, -6).UnixMilli()
		if _, err := db.Exec(`INSERT INTO projects
			(group_id, owner_id, name, name_key, status, progress, tags, created_at, created_by, updated_at, updated_by, trashed_at, trashed_by)
			VALUES (1, 1, '测试项目', '测试项目', 'active', 0, '[]', ?, 1, ?, 1, ?, 1)`, now, now, trashedAt); err != nil {
			t.Fatalf("seed trashed project: %v", err)
		}
		if _, err := db.Exec("INSERT INTO project_members (project_id, user_id, added_at, added_by) VALUES (1, 1, ?, 1)", now); err != nil {
			t.Fatalf("seed trashed project member: %v", err)
		}
		if given == "admin-project-trashed-conflict" {
			if _, err := db.Exec(`INSERT INTO projects
				(group_id, owner_id, name, name_key, status, progress, tags, created_at, created_by, updated_at, updated_by)
				VALUES (1, 1, '测试项目', '测试项目', 'active', 0, '[]', ?, 1, ?, 1)`, now, now); err != nil {
				t.Fatalf("seed conflicting project: %v", err)
			}
		}
		return result.Token
	}
	if given == "admin-and-member" || given == "admin-and-member-disabled" {
		hash, err := auth.HashPassword(fixturePassword)
		if err != nil {
			t.Fatal(err)
		}
		now := time.Now().UnixMilli()
		if _, err := db.Exec(`INSERT INTO users
			(id, username, username_key, display_name, role, password_hash,
			 must_change_password, created_at, created_by, updated_at, updated_by, version)
			VALUES (2, 'member', 'member', '成员', 'member', ?, 0, ?, 1, ?, 1, 1)`,
			hash, now, now,
		); err != nil {
			t.Fatalf("seed admin member: %v", err)
		}
		if given == "admin-and-member-disabled" {
			if _, err := db.Exec("UPDATE users SET disabled_at = ? WHERE id = 2", now); err != nil {
				t.Fatalf("seed disabled member: %v", err)
			}
		}
		return result.Token
	}
	if given == "admin-locked" {
		if _, err := db.Exec("UPDATE users SET locked_until = ? WHERE id = 1", time.Now().Add(10*time.Minute).UnixMilli()); err != nil {
			t.Fatalf("seed locked admin: %v", err)
		}
		return ""
	}
	if given == "admin-disabled" {
		if _, err := db.Exec("UPDATE users SET disabled_at = ? WHERE id = 1", time.Now().UnixMilli()); err != nil {
			t.Fatalf("seed disabled admin: %v", err)
		}
		return ""
	}
	if given == "initialized" {
		return ""
	}
	if given == "member-session" || given == "member-must-change" {
		mustChange := 0
		if given == "member-must-change" {
			mustChange = 1
		}
		hash, err := auth.HashPassword(fixturePassword)
		if err != nil {
			t.Fatal(err)
		}
		now := time.Now().UnixMilli()
		if _, err := db.Exec(`INSERT INTO users
			(id, username, username_key, display_name, role, password_hash,
			 must_change_password, created_at, created_by, updated_at, updated_by, version)
			VALUES (2, 'member', 'member', '成员', 'member', ?, ?, ?, 1, ?, 1, 1)`,
			hash, mustChange, now, now,
		); err != nil {
			t.Fatalf("seed member: %v", err)
		}
		var token string
		if err := store.Tx(context.Background(), db, func(tx *sql.Tx) error {
			var err error
			token, err = auth.CreateSession(context.Background(), tx, 2, "fixture", time.Now())
			return err
		}); err != nil {
			t.Fatalf("seed member session: %v", err)
		}
		return token
	}
	return ""
}

func substituteFixtureSecrets(value any) any {
	switch node := value.(type) {
	case map[string]any:
		for key, child := range node {
			node[key] = substituteFixtureSecrets(child)
		}
		return node
	case []any:
		for i, child := range node {
			node[i] = substituteFixtureSecrets(child)
		}
		return node
	case string:
		switch node {
		case "$TEST_PASSWORD":
			return fixturePassword
		case "$TEST_NEW_PASSWORD":
			return fixtureNewPassword
		default:
			return node
		}
	default:
		return value
	}
}

func hasIgnore(ignore []string, path string) bool {
	for _, item := range ignore {
		if strings.EqualFold(item, path) {
			return true
		}
	}
	return false
}

func normalizeSetCookie(value string) string {
	name, rest, ok := strings.Cut(value, "=")
	if !ok {
		return value
	}
	_, attributes, hasAttributes := strings.Cut(rest, ";")
	if !hasAttributes {
		return name + "=<token>"
	}
	return fmt.Sprintf("%s=<token>;%s", name, attributes)
}

func removePath(value any, path string) (any, bool) {
	return removePathParts(value, strings.Split(path, "."))
}

func removePathParts(value any, parts []string) (any, bool) {
	switch node := value.(type) {
	case map[string]any:
		key := parts[0]
		child, exists := node[key]
		if !exists {
			return value, false
		}
		if len(parts) == 1 {
			delete(node, key)
			return node, true
		}
		updated, ok := removePathParts(child, parts[1:])
		if !ok {
			return value, false
		}
		node[key] = updated
		return node, true
	case []any:
		if parts[0] == "*" {
			if len(parts) == 1 {
				return value, false
			}
			for index := range node {
				updated, ok := removePathParts(node[index], parts[1:])
				if !ok {
					return value, false
				}
				node[index] = updated
			}
			return node, true
		}
		index, err := strconv.Atoi(parts[0])
		if err != nil || index < 0 || index >= len(node) {
			return value, false
		}
		if len(parts) == 1 {
			return append(node[:index], node[index+1:]...), true
		}
		updated, ok := removePathParts(node[index], parts[1:])
		if !ok {
			return value, false
		}
		node[index] = updated
		return node, true
	default:
		return value, false
	}
}

func m4Date(value string) *string { return &value }

func m4Nullable(value *string) any {
	if value == nil {
		return nil
	}
	return *value
}

// seedM4Sample inserts the fixed dataset shared by overview-200 and
// projects-list-m4-sample-200. The fixture files pin "now" to 2026-12-04.
func seedM4Sample(t *testing.T, db *sql.DB, now time.Time) {
	t.Helper()
	millis := now.UnixMilli()
	hash, err := auth.HashPassword(fixturePassword)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO users
		(id, username, username_key, display_name, role, password_hash, must_change_password,
		 created_at, created_by, updated_at, updated_by, version)
		VALUES (2, 'member', 'member', '成员', 'member', ?, 0, ?, 1, ?, 1, 1)`,
		hash, millis, millis); err != nil {
		t.Fatalf("seed m4 member: %v", err)
	}

	projects := []struct {
		id       int64
		name     string
		status   string
		progress int
		start    *string
		due      *string
		trashed  bool
	}{
		{1, "Overdue A", "active", 30, m4Date("2026-11-20"), m4Date("2026-12-02"), false},
		{2, "Blocked B", "blocked", 20, m4Date("2026-11-20"), m4Date("2026-12-20"), false},
		{3, "Urgent C", "active", 70, m4Date("2026-11-30"), m4Date("2026-12-04"), false},
		{4, "Slipping D", "active", 10, m4Date("2026-11-14"), m4Date("2026-12-14"), false},
		{5, "Soon E", "active", 60, m4Date("2026-11-20"), m4Date("2026-12-10"), false},
		{6, "Unscheduled F", "active", 0, m4Date("2026-11-20"), nil, false},
		{7, "Normal G", "active", 50, m4Date("2026-12-01"), m4Date("2026-12-24"), false},
		{8, "Done H", "done", 100, m4Date("2026-11-01"), m4Date("2026-12-03"), false},
		{10, "Normal I", "active", 40, m4Date("2026-11-30"), m4Date("2026-12-30"), false},
		{11, "Done J", "done", 100, m4Date("2026-11-01"), m4Date("2026-12-01"), false},
		{12, "Done K", "done", 100, m4Date("2026-11-05"), m4Date("2026-12-05"), false},
		{13, "Normal L", "active", 20, m4Date("2026-12-02"), m4Date("2026-12-31"), false},
		{9, "Trashed I", "active", 0, m4Date("2026-11-20"), m4Date("2026-12-02"), true},
	}
	for _, project := range projects {
		var trashedAt, trashedBy any
		if project.trashed {
			trashedAt = millis
			trashedBy = 1
		}
		if _, err := db.Exec(`INSERT INTO projects
			(id, group_id, owner_id, name, name_key, status, progress, start_date, due_date, tags,
			 trashed_at, trashed_by, created_at, created_by, updated_at, updated_by, version)
			VALUES (?, 1, 1, ?, ?, ?, ?, ?, ?, '[]', ?, ?, ?, 1, ?, 1, 1)`,
			project.id, project.name, strings.ToLower(project.name), project.status, project.progress,
			m4Nullable(project.start), m4Nullable(project.due), trashedAt, trashedBy, millis, millis); err != nil {
			t.Fatalf("seed m4 project %s: %v", project.name, err)
		}
		if _, err := db.Exec("INSERT INTO project_members (project_id, user_id, added_at, added_by) VALUES (?, 1, ?, 1)",
			project.id, millis); err != nil {
			t.Fatalf("seed m4 project member %s: %v", project.name, err)
		}
	}
	if _, err := db.Exec("INSERT INTO project_members (project_id, user_id, added_at, added_by) VALUES (2, 2, ?, 1)", millis); err != nil {
		t.Fatalf("seed m4 second member: %v", err)
	}

	tasks := []struct {
		project  int64
		title    string
		assignee int64
		status   string
		due      *string
		done     bool
	}{
		{1, "Mine Overdue", 1, "todo", m4Date("2026-12-02"), false},
		{3, "Mine Today", 1, "doing", m4Date("2026-12-04"), false},
		{7, "Mine Later", 1, "todo", m4Date("2026-12-20"), false},
		{6, "Mine Unscheduled", 1, "todo", nil, false},
		{2, "Member Overdue", 2, "todo", m4Date("2026-12-01"), false},
		{9, "Trashed Overdue", 1, "todo", m4Date("2026-12-02"), false},
		{1, "Done Overdue", 1, "done", m4Date("2026-12-01"), true},
	}
	for index, task := range tasks {
		var completedAt, completedBy any
		if task.done {
			completedAt = millis
			completedBy = task.assignee
		}
		createdAt := millis + int64(index)
		if _, err := db.Exec(`INSERT INTO tasks
			(project_id, title, assignee_id, due_date, priority, status, completed_at, completed_by,
			 created_at, created_by, updated_at, updated_by, version)
			VALUES (?, ?, ?, ?, 'medium', ?, ?, ?, ?, 1, ?, 1, 1)`,
			task.project, task.title, task.assignee, m4Nullable(task.due), task.status,
			completedAt, completedBy, createdAt, createdAt); err != nil {
			t.Fatalf("seed m4 task %s: %v", task.title, err)
		}
	}
}
