package main

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/crypto"
	"github.com/drzero42/nexorious/internal/twofactor"
)

// turnOnTwoFactor turns Two-factor sign-in on for userID and returns the
// Recovery codes.
func turnOnTwoFactor(t *testing.T, svc *twofactor.Service, userID string) []string {
	t.Helper()
	setup, err := svc.StartSetup(t.Context(), userID)
	if err != nil {
		t.Fatal(err)
	}
	code, err := twofactor.CodeAt(setup.Secret, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	codes, err := svc.Confirm(t.Context(), userID, code, func(context.Context, bun.Tx) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	return codes
}

func newTwoFactorService(t *testing.T) *twofactor.Service {
	t.Helper()
	enc, err := crypto.NewEncrypter("test-db-encryption-key-32-bytes!!")
	if err != nil {
		t.Fatal(err)
	}
	return twofactor.New(testDB, enc)
}

func countSessions(t *testing.T, userID string) (n int) {
	t.Helper()
	if err := testDB.QueryRowContext(t.Context(), "SELECT COUNT(*) FROM user_sessions WHERE user_id = ?", userID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestResetUserTwoFactor(t *testing.T) {
	truncateAllTables(t)
	svc := newTwoFactorService(t)
	id := seedResetUser(t, "alice", "oldpassword", true)
	other := seedResetUser(t, "bob", "oldpassword", false)
	turnOnTwoFactor(t, svc, id)
	turnOnTwoFactor(t, svc, other)
	seedResetSession(t, id)
	seedResetSession(t, other)

	if err := resetUserTwoFactor(t.Context(), testDB, "alice"); err != nil {
		t.Fatalf("resetUserTwoFactor: %v", err)
	}
	if on, err := twofactor.IsOn(t.Context(), testDB, id); err != nil || on {
		t.Errorf("alice: on = %v, %v", on, err)
	}
	if n := countSessions(t, id); n != 0 {
		t.Errorf("alice has %d sessions, want none", n)
	}
	if on, err := twofactor.IsOn(t.Context(), testDB, other); err != nil || !on || countSessions(t, other) != 1 {
		t.Errorf("bob was touched: on = %v, %v", on, err)
	}

	if err := resetUserTwoFactor(t.Context(), testDB, "alice"); !errors.Is(err, errTwoFactorNotOn) {
		t.Errorf("when off: %v, want errTwoFactorNotOn", err)
	}
	if err := resetUserTwoFactor(t.Context(), testDB, "ghost"); !errors.Is(err, errUserNotFound) {
		t.Errorf("unknown user: %v, want errUserNotFound", err)
	}
}

// reset-password leaves Two-factor sign-in on, and ends a sign-in that waits
// for its code.
func TestResetUserPassword_TwoFactorStaysOn(t *testing.T) {
	truncateAllTables(t)
	svc := newTwoFactorService(t)
	id := seedResetUser(t, "alice", "oldpassword", true)
	codes := turnOnTwoFactor(t, svc, id)
	var hash string
	if err := testDB.QueryRowContext(t.Context(), "SELECT password_hash FROM users WHERE id = ?", id).Scan(&hash); err != nil {
		t.Fatal(err)
	}
	token, err := svc.BeginLogin(t.Context(), id, hash, func(context.Context, bun.Tx) error { return nil })
	if err != nil || token == "" {
		t.Fatalf("BeginLogin = %q, %v", token, err)
	}

	if err := resetUserPassword(t.Context(), testDB, "alice", "newpassword"); err != nil {
		t.Fatal(err)
	}
	if on, err := twofactor.IsOn(t.Context(), testDB, id); err != nil || !on {
		t.Errorf("on = %v, %v after a password reset", on, err)
	}
	err = svc.FinishLogin(t.Context(), token, codes[0], func(context.Context, bun.Tx, string) error { return nil })
	if !errors.Is(err, twofactor.ErrNoPendingLogin) {
		t.Errorf("the pending login survived: %v", err)
	}
}
