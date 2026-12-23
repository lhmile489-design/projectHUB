package auth

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"projecthub/internal/store"
)

// writeProbe tries a write transaction while a password is being verified. It
// fails when the caller still holds the database write lock.
func writeProbe(db *sql.DB) error {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	return store.Tx(ctx, db, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, "UPDATE workspace SET version = version WHERE id = 1")
		return err
	})
}

func setupForHashing(t *testing.T) (*Service, *sql.DB) {
	t.Helper()
	svc, db := newTestService(t)
	if _, err := svc.Setup(context.Background(), validSetupInput(), testRequestID, "agent"); err != nil {
		t.Fatal(err)
	}
	return svc, db
}

func TestLoginDoesNotHoldWriteLockWhileVerifying(t *testing.T) {
	svc, db := setupForHashing(t)
	var probeErrs []error
	svc.verify = func(ctx context.Context, encoded, password string) (bool, error) {
		probeErrs = append(probeErrs, writeProbe(db))
		return VerifyPassword(encoded, password)
	}

	if _, err := svc.Login(context.Background(), "admin", testPassword, "a"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Login(context.Background(), "nobody", "wrong-password", "a"); !errors.Is(err, ErrLoginFailed) {
		t.Fatalf("unknown user = %v", err)
	}
	if len(probeErrs) != 2 {
		t.Fatalf("verify calls = %d, want 2", len(probeErrs))
	}
	for i, err := range probeErrs {
		if err != nil {
			t.Fatalf("write blocked during verification %d: %v", i, err)
		}
	}
}

func TestChangePasswordDoesNotHoldWriteLockWhileVerifying(t *testing.T) {
	svc, db := setupForHashing(t)
	login, err := svc.Login(context.Background(), "admin", testPassword, "a")
	if err != nil {
		t.Fatal(err)
	}
	session, err := svc.LookupSession(context.Background(), login.Token)
	if err != nil {
		t.Fatal(err)
	}
	var probeErrs []error
	svc.verify = func(ctx context.Context, encoded, password string) (bool, error) {
		probeErrs = append(probeErrs, writeProbe(db))
		return VerifyPassword(encoded, password)
	}
	if err := svc.ChangePassword(context.Background(), session.ID, session.User.ID, testPassword, "another-password-1"); err != nil {
		t.Fatal(err)
	}
	if len(probeErrs) == 0 {
		t.Fatal("verify was not called")
	}
	for i, err := range probeErrs {
		if err != nil {
			t.Fatalf("write blocked during verification %d: %v", i, err)
		}
	}
}

func TestLoginRefusesPasswordChangedDuringVerification(t *testing.T) {
	svc, db := setupForHashing(t)
	newHash, err := HashPassword("reset-password-123")
	if err != nil {
		t.Fatal(err)
	}
	var reset sync.Once
	svc.verify = func(ctx context.Context, encoded, password string) (bool, error) {
		ok, err := VerifyPassword(encoded, password)
		reset.Do(func() {
			if _, execErr := db.Exec("UPDATE users SET password_hash = ? WHERE id = 1", newHash); execErr != nil {
				t.Errorf("reset: %v", execErr)
			}
		})
		return ok, err
	}
	if _, err := svc.Login(context.Background(), "admin", testPassword, "a"); !errors.Is(err, ErrLoginFailed) {
		t.Fatalf("login with a password reset mid-flight = %v, want ErrLoginFailed", err)
	}
	var sessions int
	if err := db.QueryRow("SELECT count(*) FROM sessions").Scan(&sessions); err != nil {
		t.Fatal(err)
	}
	if sessions != 1 {
		t.Fatalf("sessions = %d, want only the setup session", sessions)
	}
}

func TestConcurrentWrongPasswordsStillLockAfterFive(t *testing.T) {
	svc, _ := setupForHashing(t)
	const attempts = 16
	results := make(chan error, attempts)
	for range attempts {
		go func() {
			_, err := svc.Login(context.Background(), "admin", "definitely-wrong", "a")
			results <- err
		}()
	}
	failed, locked := 0, 0
	for range attempts {
		err := <-results
		var lockedErr *AccountLockedError
		switch {
		case errors.As(err, &lockedErr):
			locked++
		case errors.Is(err, ErrLoginFailed):
			failed++
		default:
			t.Fatalf("unexpected result: %v", err)
		}
	}
	if failed != maxLoginFailures-1 || locked != attempts-failed {
		t.Fatalf("failed/locked = %d/%d, want %d/%d", failed, locked, maxLoginFailures-1, attempts-maxLoginFailures+1)
	}
}

func TestPasswordHashingConcurrencyIsBounded(t *testing.T) {
	original := scryptKeyFunc
	t.Cleanup(func() { scryptKeyFunc = original })
	var current, peak atomic.Int32
	scryptKeyFunc = func(_, _ []byte, _, _, _, keyLen int) ([]byte, error) {
		n := current.Add(1)
		for {
			old := peak.Load()
			if n <= old || peak.CompareAndSwap(old, n) {
				break
			}
		}
		time.Sleep(20 * time.Millisecond)
		current.Add(-1)
		return make([]byte, keyLen), nil
	}

	var wg sync.WaitGroup
	for range 24 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := VerifyPassword(dummyPasswordHash(), "x"); err != nil {
				t.Errorf("verify: %v", err)
			}
		}()
	}
	wg.Wait()
	if limit := int32(cap(hashSlots)); limit < 2 || limit > 4 || peak.Load() > limit {
		t.Fatalf("peak = %d, limit = %d (want 2..4 and peak within it)", peak.Load(), limit)
	}
}

func TestPasswordHashingWaitHonoursCancellation(t *testing.T) {
	for range cap(hashSlots) {
		hashSlots <- struct{}{}
	}
	t.Cleanup(func() {
		for range cap(hashSlots) {
			<-hashSlots
		}
	})
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, err := verifyPassword(ctx, dummyPasswordHash(), "x"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want deadline exceeded", err)
	}
}

func TestChangePasswordRefusesAccountRevokedDuringVerification(t *testing.T) {
	cases := map[string]string{
		"account disabled": "UPDATE users SET disabled_at = 1 WHERE id = 1",
		"session removed":  "DELETE FROM sessions WHERE user_id = 1",
	}
	for name, revoke := range cases {
		t.Run(name, func(t *testing.T) {
			svc, db := setupForHashing(t)
			login, err := svc.Login(context.Background(), "admin", testPassword, "a")
			if err != nil {
				t.Fatal(err)
			}
			session, err := svc.LookupSession(context.Background(), login.Token)
			if err != nil {
				t.Fatal(err)
			}
			var before string
			if err := db.QueryRow("SELECT password_hash FROM users WHERE id = 1").Scan(&before); err != nil {
				t.Fatal(err)
			}
			var once sync.Once
			svc.verify = func(_ context.Context, encoded, password string) (bool, error) {
				ok, err := VerifyPassword(encoded, password)
				once.Do(func() {
					if _, execErr := db.Exec(revoke); execErr != nil {
						t.Errorf("revoke: %v", execErr)
					}
				})
				return ok, err
			}

			err = svc.ChangePassword(context.Background(), session.ID, session.User.ID, testPassword, "another-password-1")
			if !errors.Is(err, ErrSessionInvalid) {
				t.Fatalf("err = %v, want ErrSessionInvalid", err)
			}
			var after string
			if err := db.QueryRow("SELECT password_hash FROM users WHERE id = 1").Scan(&after); err != nil {
				t.Fatal(err)
			}
			if after != before {
				t.Fatal("password changed although the account or session was revoked")
			}
		})
	}
}

func TestLoginRejectsOverlongInputWithoutHashing(t *testing.T) {
	svc, _ := setupForHashing(t)
	calls := 0
	svc.verify = func(_ context.Context, encoded, password string) (bool, error) {
		calls++
		return VerifyPassword(encoded, password)
	}
	long := []struct{ username, password string }{
		{"admin", strings.Repeat("a", 65)},
		{"nobody", strings.Repeat("密", 65)},
		{strings.Repeat("u", 33), "wrong-password"},
	}
	for _, input := range long {
		if _, err := svc.Login(context.Background(), input.username, input.password, "a"); !errors.Is(err, ErrLoginFailed) {
			t.Fatalf("overlong input = %v, want ErrLoginFailed", err)
		}
	}
	if calls != 0 {
		t.Fatalf("hashed %d overlong inputs", calls)
	}
	if _, err := svc.Login(context.Background(), "admin", strings.Repeat("a", 64), "a"); !errors.Is(err, ErrLoginFailed) {
		t.Fatalf("64 characters = %v", err)
	}
	if calls != 1 {
		t.Fatalf("64 characters must still be verified, calls = %d", calls)
	}
}
