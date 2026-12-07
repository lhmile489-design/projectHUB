package auth

import (
	"context"
	"errors"
	"testing"
)

func TestChangePasswordKeepsCurrentSessionAndDropsOthers(t *testing.T) {
	svc, db := newTestService(t)
	ctx := context.Background()
	setup, err := svc.Setup(ctx, validSetupInput(), testRequestID, "agent")
	if err != nil {
		t.Fatal(err)
	}
	current, err := svc.LookupSession(ctx, setup.Token)
	if err != nil {
		t.Fatal(err)
	}
	other, err := svc.Login(ctx, "admin", testPassword, "other-agent")
	if err != nil {
		t.Fatal(err)
	}

	const newPassword = "new-password-123"
	if err := svc.ChangePassword(ctx, current.ID, current.User.ID, testPassword, newPassword); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.LookupSession(ctx, setup.Token); err != nil {
		t.Fatalf("current session invalid: %v", err)
	}
	if _, err := svc.LookupSession(ctx, other.Token); err == nil {
		t.Fatal("other session still valid")
	}
	if _, err := svc.Login(ctx, "admin", testPassword, "agent"); !errors.Is(err, ErrLoginFailed) {
		t.Fatalf("old password err = %v, want ErrLoginFailed", err)
	}
	if _, err := svc.Login(ctx, "admin", newPassword, "agent"); err != nil {
		t.Fatalf("new password login: %v", err)
	}

	var mustChange int
	var version int
	if err := db.QueryRow("SELECT must_change_password, version FROM users WHERE id = 1").Scan(&mustChange, &version); err != nil {
		t.Fatal(err)
	}
	if mustChange != 0 || version != 1 {
		t.Fatalf("must_change/version = %d/%d, want 0/1", mustChange, version)
	}
}

func TestChangePasswordValidationDoesNotTouchLoginFailures(t *testing.T) {
	svc, db := newTestService(t)
	ctx := context.Background()
	input := validSetupInput()
	input.Username = "LongAdmin"
	setup, err := svc.Setup(ctx, input, testRequestID, "agent")
	if err != nil {
		t.Fatal(err)
	}
	session, err := svc.LookupSession(ctx, setup.Token)
	if err != nil {
		t.Fatal(err)
	}

	err = svc.ChangePassword(ctx, session.ID, session.User.ID, "wrong-password", "new-password-123")
	var validation *ValidationError
	if !errors.As(err, &validation) {
		t.Fatalf("wrong current err = %v, want ValidationError", err)
	}
	if len(validation.Fields) != 1 || validation.Fields[0].Path != "currentPassword" || validation.Fields[0].Rule != "incorrect" {
		t.Fatalf("fields = %#v", validation.Fields)
	}
	var failed int
	if err := db.QueryRow("SELECT failed_logins FROM users WHERE id = 1").Scan(&failed); err != nil {
		t.Fatal(err)
	}
	if failed != 0 {
		t.Fatalf("failed_logins = %d, want 0", failed)
	}

	err = svc.ChangePassword(ctx, session.ID, session.User.ID, testPassword, testPassword)
	if !errors.As(err, &validation) || validation.Fields[0].Path != "newPassword" || validation.Fields[0].Rule != "same_as_current" {
		t.Fatalf("same current err = %#v", err)
	}

	err = svc.ChangePassword(ctx, session.ID, session.User.ID, testPassword, "LongAdmin")
	if !errors.As(err, &validation) || validation.Fields[0].Path != "newPassword" || validation.Fields[0].Rule != "same_as_username" {
		t.Fatalf("same username err = %#v", err)
	}
}

func TestUpdateDisplayNameIncrementsVersionAndConflicts(t *testing.T) {
	svc, db := newTestService(t)
	ctx := context.Background()
	if _, err := svc.Setup(ctx, validSetupInput(), testRequestID, "agent"); err != nil {
		t.Fatal(err)
	}
	user, err := svc.UpdateDisplayName(ctx, 1, 1, "新管理员")
	if err != nil {
		t.Fatal(err)
	}
	if user.DisplayName != "新管理员" || user.Version != 2 {
		t.Fatalf("user = %#v", user)
	}
	var changes int
	if err := db.QueryRow("SELECT count(*) FROM change_log WHERE entity = 'user' AND entity_id = 1 AND op = 'update'").Scan(&changes); err != nil {
		t.Fatal(err)
	}
	if changes != 1 {
		t.Fatalf("user/update changes = %d, want 1", changes)
	}

	_, err = svc.UpdateDisplayName(ctx, 1, 1, "过期版本")
	var conflict *VersionConflictError
	if !errors.As(err, &conflict) {
		t.Fatalf("stale err = %v, want VersionConflictError", err)
	}
	if conflict.Latest.DisplayName != "新管理员" || conflict.Latest.Version != 2 {
		t.Fatalf("latest = %#v", conflict.Latest)
	}

	_, err = svc.UpdateDisplayName(ctx, 1, 2, "")
	var validation *ValidationError
	if !errors.As(err, &validation) || validation.Fields[0].Path != "displayName" {
		t.Fatalf("empty display name err = %#v", err)
	}
}

type fakeRevoker struct {
	calls int
	user  int64
	keep  int64
	why   string
}

func (f *fakeRevoker) RevokeOtherSessions(userID, keepSessionID int64, reason string) {
	f.calls++
	f.user = userID
	f.keep = keepSessionID
	f.why = reason
}

func TestChangePasswordCallsRevokerOnlyAfterCommit(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	setup, err := svc.Setup(ctx, validSetupInput(), testRequestID, "agent")
	if err != nil {
		t.Fatal(err)
	}
	current, err := svc.LookupSession(ctx, setup.Token)
	if err != nil {
		t.Fatal(err)
	}
	fake := &fakeRevoker{}
	svc.Revoker = fake
	if err := svc.ChangePassword(ctx, current.ID, current.User.ID, testPassword, "new-password-123"); err != nil {
		t.Fatal(err)
	}
	if fake.calls != 1 || fake.user != current.User.ID || fake.keep != current.ID || fake.why != "password_changed" {
		t.Fatalf("revoker = %#v", fake)
	}

	fake.calls = 0
	err = svc.ChangePassword(ctx, current.ID, current.User.ID, "wrong-password", "new-password-123")
	if err == nil {
		t.Fatal("wrong current password accepted")
	}
	if fake.calls != 0 {
		t.Fatalf("revoker called on rejected change: %d", fake.calls)
	}
}
