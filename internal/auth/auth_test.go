package auth

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"projecthub/internal/store"
)

const (
	testRequestID = "11111111-1111-4111-8111-111111111111"
)

var testPassword = strings.Repeat("x", 12)

func newTestService(t *testing.T) (*Service, *sql.DB) {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "app.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("close db: %v", err)
		}
	})
	if _, err := store.Migrate(context.Background(), db, nil); err != nil {
		t.Fatal(err)
	}
	svc := New(db)
	svc.Now = func() time.Time {
		return time.Date(2026, 12, 5, 9, 30, 0, 0, time.Local)
	}
	return svc, db
}

func validSetupInput() SetupInput {
	return SetupInput{
		TeamName:    "测试团队",
		Username:    "Admin",
		DisplayName: "管理员",
		Password:    testPassword,
	}
}

func TestSetupCreatesWorkspaceAdminGroupsAndSession(t *testing.T) {
	svc, db := newTestService(t)
	ctx := context.Background()
	result, err := svc.Setup(ctx, validSetupInput(), testRequestID, "test-agent")
	if err != nil {
		t.Fatal(err)
	}
	if result.Replayed {
		t.Fatal("first setup must not be a replay")
	}
	if result.User.Role != "admin" || result.User.MustChangePassword {
		t.Fatalf("user = %#v", result.User)
	}
	if len(result.Token) != 64 {
		t.Fatalf("token length = %d, want 64", len(result.Token))
	}

	var groups int
	if err := db.QueryRow("SELECT count(*) FROM groups").Scan(&groups); err != nil {
		t.Fatal(err)
	}
	if groups != 3 {
		t.Fatalf("groups = %d, want 3", groups)
	}
	rows, err := db.Query("SELECT name, sort_order FROM groups ORDER BY sort_order")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := rows.Close(); err != nil {
			t.Errorf("close groups rows: %v", err)
		}
	}()
	want := []struct {
		name  string
		order int
	}{{"公司项目", 1}, {"日常工作", 2}, {"其他项目", 3}}
	i := 0
	for rows.Next() {
		var name string
		var order int
		if err := rows.Scan(&name, &order); err != nil {
			t.Fatal(err)
		}
		if name != want[i].name || order != want[i].order {
			t.Fatalf("group %d = %s/%d, want %s/%d", i, name, order, want[i].name, want[i].order)
		}
		i++
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}

	var projects int
	if err := db.QueryRow("SELECT count(*) FROM projects").Scan(&projects); err != nil {
		t.Fatal(err)
	}
	if projects != 0 {
		t.Fatalf("projects = %d, want 0", projects)
	}

	var changes int
	if err := db.QueryRow("SELECT count(*) FROM change_log").Scan(&changes); err != nil {
		t.Fatal(err)
	}
	if changes != 5 {
		t.Fatalf("change_log = %d, want 5", changes)
	}
	for _, entity := range []string{"workspace", "user"} {
		var n int
		if err := db.QueryRow("SELECT count(*) FROM change_log WHERE entity = ? AND op = 'create'", entity).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != 1 {
			t.Fatalf("%s/create = %d, want 1", entity, n)
		}
	}
	var groupChanges int
	if err := db.QueryRow("SELECT count(*) FROM change_log WHERE entity = 'group' AND op = 'create'").Scan(&groupChanges); err != nil {
		t.Fatal(err)
	}
	if groupChanges != 3 {
		t.Fatalf("group/create = %d, want 3", groupChanges)
	}
	wantAt := time.Date(2026, 12, 5, 9, 30, 0, 0, time.Local).UnixMilli()
	for table, column := range map[string]string{
		"change_log":      "at",
		"client_requests": "created_at",
		"sessions":        "created_at",
	} {
		var got int64
		if err := db.QueryRow("SELECT " + column + " FROM " + table + " LIMIT 1").Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != wantAt {
			t.Fatalf("%s.%s = %d, want injected clock %d", table, column, got, wantAt)
		}
	}

	var storedHash string
	if err := db.QueryRow("SELECT token_hash FROM sessions").Scan(&storedHash); err != nil {
		t.Fatal(err)
	}
	if storedHash == result.Token {
		t.Fatal("database stores the raw session token")
	}
	if storedHash != HashToken(result.Token) {
		t.Fatalf("stored hash = %q, want SHA-256 of token", storedHash)
	}
}

func TestSetupReplayDoesNotIssueSession(t *testing.T) {
	svc, db := newTestService(t)
	ctx := context.Background()
	first, err := svc.Setup(ctx, validSetupInput(), testRequestID, "agent")
	if err != nil {
		t.Fatal(err)
	}
	second, err := svc.Setup(ctx, validSetupInput(), testRequestID, "agent")
	if err != nil {
		t.Fatal(err)
	}
	if !second.Replayed || second.Token != "" {
		t.Fatalf("replay = %#v, want replayed without token", second)
	}
	if second.User.ID != first.User.ID {
		t.Fatalf("replay user id = %d, want %d", second.User.ID, first.User.ID)
	}
	var users, sessions int
	if err := db.QueryRow("SELECT count(*) FROM users").Scan(&users); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("SELECT count(*) FROM sessions").Scan(&sessions); err != nil {
		t.Fatal(err)
	}
	if users != 1 || sessions != 1 {
		t.Fatalf("users/sessions = %d/%d, want 1/1", users, sessions)
	}
}

func TestSetupDifferentRequestReturnsAlreadyInitialized(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	if _, err := svc.Setup(ctx, validSetupInput(), testRequestID, "agent"); err != nil {
		t.Fatal(err)
	}
	_, err := svc.Setup(ctx, validSetupInput(), "22222222-2222-4222-8222-222222222222", "agent")
	if !errors.Is(err, ErrAlreadyInitialized) {
		t.Fatalf("err = %v, want ErrAlreadyInitialized", err)
	}
}

func TestSetupConcurrentOnlyOneWins(t *testing.T) {
	svc, db := newTestService(t)
	ctx := context.Background()
	type outcome struct {
		err error
	}
	results := make(chan outcome, 2)
	var wg sync.WaitGroup
	for _, id := range []string{
		"33333333-3333-4333-8333-333333333333",
		"44444444-4444-4444-8444-444444444444",
	} {
		id := id
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := svc.Setup(ctx, validSetupInput(), id, "agent")
			results <- outcome{err: err}
		}()
	}
	wg.Wait()
	close(results)
	var ok, already int
	for item := range results {
		switch {
		case item.err == nil:
			ok++
		case errors.Is(item.err, ErrAlreadyInitialized):
			already++
		default:
			t.Fatalf("unexpected error: %v", item.err)
		}
	}
	if ok != 1 || already != 1 {
		t.Fatalf("ok/already = %d/%d, want 1/1", ok, already)
	}
	var users int
	if err := db.QueryRow("SELECT count(*) FROM users").Scan(&users); err != nil {
		t.Fatal(err)
	}
	if users != 1 {
		t.Fatalf("users = %d, want 1", users)
	}
}

func TestSetupValidation(t *testing.T) {
	svc, _ := newTestService(t)
	tests := []struct {
		name  string
		input SetupInput
		path  string
	}{
		{"password short", SetupInput{TeamName: "团队", Username: "alice", DisplayName: "爱丽丝", Password: "1234567"}, "password"},
		{"password long", SetupInput{TeamName: "团队", Username: "alice", DisplayName: "爱丽丝", Password: strings.Repeat("x", 65)}, "password"},
		{"password equals username", SetupInput{TeamName: "团队", Username: "Alice", DisplayName: "爱丽丝", Password: "alice"}, "password"},
		{"username short", SetupInput{TeamName: "团队", Username: "ab", DisplayName: "爱丽丝", Password: testPassword}, "username"},
		{"username space", SetupInput{TeamName: "团队", Username: "a b", DisplayName: "爱丽丝", Password: testPassword}, "username"},
		{"username long", SetupInput{TeamName: "团队", Username: strings.Repeat("a", 33), DisplayName: "爱丽丝", Password: testPassword}, "username"},
		{"team long", SetupInput{TeamName: strings.Repeat("团", 31), Username: "alice", DisplayName: "爱丽丝", Password: testPassword}, "teamName"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := svc.Setup(context.Background(), tt.input, testRequestID, "agent")
			var validation *ValidationError
			if !errors.As(err, &validation) {
				t.Fatalf("err = %v, want ValidationError", err)
			}
			found := false
			for _, field := range validation.Fields {
				if field.Path == tt.path {
					found = true
				}
			}
			if !found {
				t.Fatalf("fields = %#v, want path %q", validation.Fields, tt.path)
			}
		})
	}
}

func TestHashPasswordAndVerify(t *testing.T) {
	first, err := HashPassword("same-password")
	if err != nil {
		t.Fatal(err)
	}
	second, err := HashPassword("same-password")
	if err != nil {
		t.Fatal(err)
	}
	if first == second {
		t.Fatal("two hashes of the same password must differ")
	}
	if !strings.HasPrefix(first, "scrypt$") || strings.Count(first, "$") != 5 {
		t.Fatalf("hash = %q", first)
	}
	ok, err := VerifyPassword(first, "same-password")
	if err != nil || !ok {
		t.Fatalf("VerifyPassword correct = %v, %v", ok, err)
	}
	ok, err = VerifyPassword(first, "wrong-password")
	if err != nil || ok {
		t.Fatalf("VerifyPassword wrong = %v, %v", ok, err)
	}
}

func TestBootstrapStates(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	before, err := svc.Bootstrap(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	if before.Initialized || before.TeamName != nil || before.User != nil {
		t.Fatalf("bootstrap before setup = %#v", before)
	}

	result, err := svc.Setup(ctx, validSetupInput(), testRequestID, "agent")
	if err != nil {
		t.Fatal(err)
	}
	withCookie, err := svc.Bootstrap(ctx, result.Token)
	if err != nil {
		t.Fatal(err)
	}
	if !withCookie.Initialized || withCookie.TeamName == nil || *withCookie.TeamName != "测试团队" {
		t.Fatalf("bootstrap initialized = %#v", withCookie)
	}
	if withCookie.User == nil || withCookie.User.ID != 1 {
		t.Fatalf("bootstrap user = %#v", withCookie.User)
	}
	withoutCookie, err := svc.Bootstrap(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	if withoutCookie.User != nil {
		t.Fatalf("bootstrap without cookie user = %#v", withoutCookie.User)
	}
}

func BenchmarkHashPassword(b *testing.B) {
	for i := 0; i < b.N; i++ {
		if _, err := HashPassword("benchmark-password"); err != nil {
			b.Fatal(err)
		}
	}
}
