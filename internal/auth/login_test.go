package auth

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"
)

func TestLoginSucceedsAndResetsFailures(t *testing.T) {
	svc, db := newTestService(t)
	ctx := context.Background()
	if _, err := svc.Setup(ctx, validSetupInput(), testRequestID, "agent"); err != nil {
		t.Fatal(err)
	}
	result, err := svc.Login(ctx, "  ADMIN  ", testPassword, "test-agent")
	if err != nil {
		t.Fatal(err)
	}
	if result.User.Username != "Admin" || result.User.Role != "admin" {
		t.Fatalf("user = %#v", result.User)
	}
	if len(result.Token) != 64 {
		t.Fatalf("token length = %d, want 64", len(result.Token))
	}
	var failed int
	var locked any
	if err := db.QueryRow("SELECT failed_logins, locked_until FROM users WHERE id = 1").Scan(&failed, &locked); err != nil {
		t.Fatal(err)
	}
	if failed != 0 || locked != nil {
		t.Fatalf("failed_logins/locked_until = %d/%v, want 0/null", failed, locked)
	}
}

func TestLoginLocksOnFifthFailureAndExpires(t *testing.T) {
	svc, db := newTestService(t)
	ctx := context.Background()
	if _, err := svc.Setup(ctx, validSetupInput(), testRequestID, "agent"); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 4; i++ {
		_, err := svc.Login(ctx, "admin", "wrong-password", "agent")
		if !errors.Is(err, ErrLoginFailed) {
			t.Fatalf("attempt %d err = %v, want ErrLoginFailed", i, err)
		}
	}
	_, err := svc.Login(ctx, "admin", "wrong-password", "agent")
	var locked *AccountLockedError
	if !errors.As(err, &locked) {
		t.Fatalf("fifth err = %v, want AccountLockedError", err)
	}
	if locked.RetryAfterSeconds != 600 {
		t.Fatalf("retryAfterSeconds = %d, want 600", locked.RetryAfterSeconds)
	}
	var failed int
	var lockedUntil sql.NullInt64
	if err := db.QueryRow("SELECT failed_logins, locked_until FROM users WHERE id = 1").Scan(&failed, &lockedUntil); err != nil {
		t.Fatal(err)
	}
	if failed != 0 || !lockedUntil.Valid {
		t.Fatalf("failed_logins/locked_until = %d/%v, want 0/valid", failed, lockedUntil)
	}

	base := svc.Now()
	svc.Now = func() time.Time { return base.Add(5 * time.Minute) }
	_, err = svc.Login(ctx, "admin", testPassword, "agent")
	if !errors.As(err, &locked) {
		t.Fatalf("locked correct-password err = %v, want AccountLockedError", err)
	}
	if locked.RetryAfterSeconds != 300 {
		t.Fatalf("retryAfterSeconds after 5m = %d, want 300", locked.RetryAfterSeconds)
	}

	svc.Now = func() time.Time { return base.Add(10*time.Minute + time.Second) }
	result, err := svc.Login(ctx, "admin", testPassword, "agent")
	if err != nil {
		t.Fatal(err)
	}
	if result.User.ID != 1 {
		t.Fatalf("user id = %d", result.User.ID)
	}
	if err := db.QueryRow("SELECT failed_logins, locked_until FROM users WHERE id = 1").Scan(&failed, &lockedUntil); err != nil {
		t.Fatal(err)
	}
	if failed != 0 || lockedUntil.Valid {
		t.Fatalf("after unlock failed/locked = %d/%v", failed, lockedUntil)
	}
}

func TestLoginDoesNotRevealUnknownUser(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	if _, err := svc.Setup(ctx, validSetupInput(), testRequestID, "agent"); err != nil {
		t.Fatal(err)
	}
	_, unknownErr := svc.Login(ctx, "nobody", testPassword, "agent")
	_, wrongErr := svc.Login(ctx, "admin", "wrong-password", "agent")
	if !errors.Is(unknownErr, ErrLoginFailed) || !errors.Is(wrongErr, ErrLoginFailed) {
		t.Fatalf("unknown/wrong = %v/%v, want ErrLoginFailed", unknownErr, wrongErr)
	}
}

func TestLoginDisabledAccountOnlyAfterCorrectPassword(t *testing.T) {
	svc, db := newTestService(t)
	ctx := context.Background()
	if _, err := svc.Setup(ctx, validSetupInput(), testRequestID, "agent"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("UPDATE users SET disabled_at = ? WHERE id = 1", svc.Now().UnixMilli()); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Login(ctx, "admin", "wrong-password", "agent"); !errors.Is(err, ErrLoginFailed) {
		t.Fatalf("disabled wrong err = %v, want ErrLoginFailed", err)
	}
	if _, err := svc.Login(ctx, "admin", testPassword, "agent"); !errors.Is(err, ErrAccountDisabled) {
		t.Fatalf("disabled correct err = %v, want ErrAccountDisabled", err)
	}
}

func TestLookupSessionExpiryAndRevocation(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	result, err := svc.Setup(ctx, validSetupInput(), testRequestID, "agent")
	if err != nil {
		t.Fatal(err)
	}
	base := svc.Now()

	svc.Now = func() time.Time { return base.Add(6*24*time.Hour + 23*time.Hour) }
	session, err := svc.LookupSession(ctx, result.Token)
	if err != nil {
		t.Fatal(err)
	}
	if session.User.ID != 1 || session.ID == 0 {
		t.Fatalf("session = %#v", session)
	}

	svc.Now = func() time.Time { return base.Add(7*24*time.Hour + time.Minute) }
	_, err = svc.LookupSession(ctx, result.Token)
	var invalid *SessionInvalidError
	if !errors.As(err, &invalid) || invalid.Reason != "expired" {
		t.Fatalf("expired err = %#v", err)
	}

	_, err = svc.LookupSession(ctx, "not-a-real-token")
	if !errors.As(err, &invalid) || invalid.Reason != "revoked" {
		t.Fatalf("revoked err = %#v", err)
	}

	_, err = svc.LookupSession(ctx, "")
	if !errors.As(err, &invalid) || invalid.Reason != "missing" {
		t.Fatalf("missing err = %#v", err)
	}
}

func TestLogoutDeletesSession(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	result, err := svc.Setup(ctx, validSetupInput(), testRequestID, "agent")
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.Logout(ctx, result.Token); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.LookupSession(ctx, result.Token); err == nil {
		t.Fatal("session still valid after logout")
	}
	if err := svc.Logout(ctx, "invalid-token"); err != nil {
		t.Fatalf("logout invalid = %v, want nil", err)
	}
}

func TestTouchSessionUpdatesLastSeen(t *testing.T) {
	svc, db := newTestService(t)
	ctx := context.Background()
	result, err := svc.Setup(ctx, validSetupInput(), testRequestID, "agent")
	if err != nil {
		t.Fatal(err)
	}
	session, err := svc.LookupSession(ctx, result.Token)
	if err != nil {
		t.Fatal(err)
	}
	base := svc.Now()
	next := base.Add(time.Minute)
	if err := svc.TouchSession(ctx, session.ID, next); err != nil {
		t.Fatal(err)
	}
	var lastSeen int64
	if err := db.QueryRow("SELECT last_seen_at FROM sessions WHERE id = ?", session.ID).Scan(&lastSeen); err != nil {
		t.Fatal(err)
	}
	if lastSeen != next.UnixMilli() {
		t.Fatalf("last_seen_at = %d, want %d", lastSeen, next.UnixMilli())
	}
}
