package members

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"projecthub/internal/auth"
	"projecthub/internal/store"
)

const (
	adminPassword  = "admin-password-123"
	memberPassword = "member-password-123"
)

func newTestService(t *testing.T) (*Service, *auth.Service, *sql.DB) {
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
	now := func() time.Time { return time.Date(2026, 12, 5, 9, 30, 0, 0, time.Local) }
	authService := auth.New(db)
	authService.Now = now
	if _, err := authService.Setup(context.Background(), auth.SetupInput{
		TeamName: "测试团队", Username: "admin", DisplayName: "管理员", Password: adminPassword,
	}, "11111111-1111-4111-8111-111111111111", "test"); err != nil {
		t.Fatal(err)
	}
	service := New(db)
	service.Now = now
	return service, authService, db
}

func createMember(t *testing.T, service *Service, requestID, username string) Member {
	t.Helper()
	member, err := service.Create(context.Background(), CreateInput{
		RequestID: requestID, Username: username, DisplayName: strings.ToUpper(username),
		Role: "member", InitialPassword: memberPassword,
	}, 1)
	if err != nil {
		t.Fatal(err)
	}
	return member
}

func TestCreateIsIdempotentAndUnique(t *testing.T) {
	service, _, db := newTestService(t)
	ctx := context.Background()
	input := CreateInput{
		RequestID: "22222222-2222-4222-8222-222222222222",
		Username:  "lisi", DisplayName: "李四", Role: "member", InitialPassword: memberPassword,
	}
	first, err := service.Create(ctx, input, 1)
	if err != nil {
		t.Fatal(err)
	}
	if first.ID != 2 || first.Disabled || first.Version != 1 || first.Role != "member" {
		t.Fatalf("member = %#v", first)
	}
	var mustChange int
	if err := db.QueryRow("SELECT must_change_password FROM users WHERE id = 2").Scan(&mustChange); err != nil {
		t.Fatal(err)
	}
	if mustChange != 1 {
		t.Fatalf("must_change_password = %d, want 1", mustChange)
	}

	replay, err := service.Create(ctx, input, 1)
	if err != nil {
		t.Fatal(err)
	}
	if replay.ID != first.ID {
		t.Fatalf("replay id = %d, want %d", replay.ID, first.ID)
	}
	var users int
	if err := db.QueryRow("SELECT count(*) FROM users").Scan(&users); err != nil {
		t.Fatal(err)
	}
	if users != 2 {
		t.Fatalf("users = %d, want 2", users)
	}

	input.RequestID = "33333333-3333-4333-8333-333333333333"
	input.Username = "LISI"
	_, err = service.Create(ctx, input, 1)
	var taken *NameTakenError
	if !errors.As(err, &taken) || taken.Field != "username" {
		t.Fatalf("duplicate err = %#v", err)
	}
}

func TestListSearchAndDirectory(t *testing.T) {
	service, _, _ := newTestService(t)
	ctx := context.Background()
	createMember(t, service, "22222222-2222-4222-8222-222222222222", "lisi")
	wangwu := createMember(t, service, "33333333-3333-4333-8333-333333333333", "wangwu")
	display := "王五"
	if _, err := service.Update(ctx, 1, wangwu.ID, 1, &display, nil); err != nil {
		t.Fatal(err)
	}

	list, err := service.List(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 3 || list[0].Username != "admin" || list[1].Username != "lisi" {
		t.Fatalf("list = %#v", list)
	}
	found, err := service.List(ctx, "LI")
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 1 || found[0].Username != "lisi" {
		t.Fatalf("search LI = %#v", found)
	}
	byDisplay, err := service.List(ctx, "王")
	if err != nil {
		t.Fatal(err)
	}
	if len(byDisplay) != 1 || byDisplay[0].Username != "wangwu" {
		t.Fatalf("search display = %#v", byDisplay)
	}

	directory, err := service.Directory(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(directory) != 3 || directory[2].DisplayName != "王五" {
		t.Fatalf("directory = %#v", directory)
	}
}

func TestUpdateDisplayNameAndLastAdmin(t *testing.T) {
	service, _, db := newTestService(t)
	ctx := context.Background()
	member := createMember(t, service, "22222222-2222-4222-8222-222222222222", "lisi")

	display := "李四改"
	updated, err := service.Update(ctx, 1, member.ID, 1, &display, nil)
	if err != nil {
		t.Fatal(err)
	}
	if updated.DisplayName != display || updated.Version != 2 {
		t.Fatalf("updated = %#v", updated)
	}
	var changes int
	if err := db.QueryRow("SELECT count(*) FROM change_log WHERE entity = 'user' AND entity_id = ? AND op = 'update'", member.ID).Scan(&changes); err != nil {
		t.Fatal(err)
	}
	if changes != 1 {
		t.Fatalf("change logs = %d, want 1", changes)
	}

	_, err = service.Update(ctx, 1, member.ID, 1, &display, nil)
	var conflict *VersionConflictError
	if !errors.As(err, &conflict) || conflict.Latest.DisplayName != display || conflict.Latest.Version != 2 {
		t.Fatalf("conflict = %#v", err)
	}

	role := "member"
	_, err = service.Update(ctx, 1, 1, 1, nil, &role)
	var rule *RuleViolationError
	if !errors.As(err, &rule) || rule.Rule != "last_admin" {
		t.Fatalf("last admin demote = %#v", err)
	}
}

func TestConcurrentAdminDemotion(t *testing.T) {
	service, _, _ := newTestService(t)
	ctx := context.Background()
	admin2, err := service.Create(ctx, CreateInput{
		RequestID: "22222222-2222-4222-8222-222222222222",
		Username:  "admin2", DisplayName: "管理员二", Role: "admin", InitialPassword: memberPassword,
	}, 1)
	if err != nil {
		t.Fatal(err)
	}
	role := "member"
	results := make(chan error, 2)
	var wg sync.WaitGroup
	for _, item := range []struct{ actor, target int64 }{{1, admin2.ID}, {admin2.ID, 1}} {
		item := item
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := service.Update(ctx, item.actor, item.target, 1, nil, &role)
			results <- err
		}()
	}
	wg.Wait()
	close(results)
	var success, lastAdmin int
	for err := range results {
		var rule *RuleViolationError
		switch {
		case err == nil:
			success++
		case errors.As(err, &rule) && rule.Rule == "last_admin":
			lastAdmin++
		default:
			t.Fatalf("unexpected err: %v", err)
		}
	}
	if success != 1 || lastAdmin != 1 {
		t.Fatalf("success/last_admin = %d/%d, want 1/1", success, lastAdmin)
	}
}

func TestDisableEnableAndSessions(t *testing.T) {
	service, authService, db := newTestService(t)
	ctx := context.Background()
	member := createMember(t, service, "22222222-2222-4222-8222-222222222222", "lisi")
	login, err := authService.Login(ctx, "lisi", memberPassword, "agent")
	if err != nil {
		t.Fatal(err)
	}

	disabled, err := service.SetDisabled(ctx, 1, member.ID, true)
	if err != nil {
		t.Fatal(err)
	}
	if !disabled.Disabled || disabled.Version != 2 {
		t.Fatalf("disabled = %#v", disabled)
	}
	if _, err := authService.LookupSession(ctx, login.Token); err == nil {
		t.Fatal("session still valid after disable")
	}
	again, err := service.SetDisabled(ctx, 1, member.ID, true)
	if err != nil {
		t.Fatal(err)
	}
	if again.Version != disabled.Version {
		t.Fatalf("idempotent disable version = %d, want %d", again.Version, disabled.Version)
	}

	enabled, err := service.SetDisabled(ctx, 1, member.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	if enabled.Disabled || enabled.Version != 3 {
		t.Fatalf("enabled = %#v", enabled)
	}

	_, err = service.SetDisabled(ctx, 1, 1, true)
	var rule *RuleViolationError
	if !errors.As(err, &rule) || rule.Rule != "self_disable" {
		t.Fatalf("self disable = %#v", err)
	}

	// A non-admin actor cannot disable the only enabled admin.
	_, err = service.SetDisabled(ctx, member.ID, 1, true)
	if !errors.As(err, &rule) || rule.Rule != "last_admin" {
		t.Fatalf("last admin disable = %#v", err)
	}

	var updates int
	if err := db.QueryRow("SELECT count(*) FROM change_log WHERE entity = 'user' AND entity_id = ? AND op = 'update'", member.ID).Scan(&updates); err != nil {
		t.Fatal(err)
	}
	if updates != 2 {
		t.Fatalf("disable/enable logs = %d, want 2", updates)
	}
}

func TestResetPassword(t *testing.T) {
	service, authService, db := newTestService(t)
	ctx := context.Background()
	member := createMember(t, service, "22222222-2222-4222-8222-222222222222", "lisi")
	login, err := authService.Login(ctx, "lisi", memberPassword, "agent")
	if err != nil {
		t.Fatal(err)
	}
	if err := service.ResetPassword(ctx, 1, member.ID, "{{SECRET_5s3o2jny}}"); err != nil {
		t.Fatal(err)
	}
	if _, err := authService.LookupSession(ctx, login.Token); err == nil {
		t.Fatal("session still valid after reset")
	}
	var mustChange, version int
	if err := db.QueryRow("SELECT must_change_password, version FROM users WHERE id = ?", member.ID).Scan(&mustChange, &version); err != nil {
		t.Fatal(err)
	}
	if mustChange != 1 || version != 1 {
		t.Fatalf("must_change/version = %d/%d, want 1/1", mustChange, version)
	}
	if _, err := authService.Login(ctx, "lisi", "{{SECRET_5s3o2jny}}", "agent"); err != nil {
		t.Fatal(err)
	}
	var logs int
	if err := db.QueryRow("SELECT count(*) FROM change_log WHERE entity = 'user' AND entity_id = ? AND op = 'update'", member.ID).Scan(&logs); err != nil {
		t.Fatal(err)
	}
	if logs != 1 {
		t.Fatalf("reset change logs = %d, want 1", logs)
	}
}

type fakeMemberRevoker struct {
	calls  int
	user   int64
	reason string
}

func (f *fakeMemberRevoker) RevokeUser(userID int64, reason string) {
	f.calls++
	f.user = userID
	f.reason = reason
}

func TestMemberRevokerOnlyAfterCommit(t *testing.T) {
	service, _, _ := newTestService(t)
	ctx := context.Background()
	member := createMember(t, service, "22222222-2222-4222-8222-222222222222", "lisi")
	fake := &fakeMemberRevoker{}
	service.Revoker = fake
	if _, err := service.SetDisabled(ctx, 1, member.ID, true); err != nil {
		t.Fatal(err)
	}
	if fake.calls != 1 || fake.user != member.ID || fake.reason != "disabled" {
		t.Fatalf("disable revoker = %#v", fake)
	}

	fake.calls = 0
	if _, err := service.SetDisabled(ctx, 1, member.ID, true); err != nil {
		t.Fatal(err)
	}
	if fake.calls != 0 {
		t.Fatalf("idempotent disable called revoker %d times", fake.calls)
	}

	fake.calls = 0
	if _, err := service.SetDisabled(ctx, 1, 1, true); err == nil {
		t.Fatal("self disable accepted")
	}
	if fake.calls != 0 {
		t.Fatalf("self disable called revoker %d times", fake.calls)
	}

	if err := service.ResetPassword(ctx, 1, member.ID, "{{SECRET_5s3o2jny}}"); err != nil {
		t.Fatal(err)
	}
	if fake.calls != 1 || fake.reason != "password_reset" {
		t.Fatalf("reset revoker = %#v", fake)
	}

	fake.calls = 0
	if err := service.ResetPassword(ctx, 1, member.ID, "short"); err == nil {
		t.Fatal("short reset password accepted")
	}
	if fake.calls != 0 {
		t.Fatalf("invalid reset called revoker %d times", fake.calls)
	}
}
