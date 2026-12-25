package twofactor

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/crypto"
)

const (
	userID = "u-1"
	pwHash = "stored-password-hash"
)

// fixture is a service whose clock the test moves, with one user.
type fixture struct {
	*Service
	t      *testing.T
	clock  time.Time
	secret string
	codes  []string
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	truncateAllTables(t)
	f := &fixture{t: t, clock: time.Unix(1_800_000_000, 0)}
	f.useKey("first-encryption-key-of-32-bytes!!")
	f.exec(`INSERT INTO users (id, username, password_hash, is_active, is_admin) VALUES (?, 'alice', ?, true, false)`, userID, pwHash)
	return f
}

// newFixtureOn is newFixture with Two-factor sign-in on.
func newFixtureOn(t *testing.T) *fixture {
	t.Helper()
	f := newFixture(t)
	f.turnOn()
	return f
}

func (f *fixture) useKey(key string) {
	f.t.Helper()
	enc, err := crypto.NewEncrypter(key)
	if err != nil {
		f.t.Fatal(err)
	}
	f.Service = New(testDB, enc)
	f.now = func() time.Time { return f.clock }
}

func (f *fixture) exec(query string, args ...any) {
	f.t.Helper()
	if _, err := testDB.ExecContext(context.Background(), query, args...); err != nil {
		f.t.Fatalf("%s: %v", query, err)
	}
}

func (f *fixture) turnOn() {
	f.t.Helper()
	setup, err := f.StartSetup(f.t.Context(), userID)
	if err != nil {
		f.t.Fatalf("StartSetup: %v", err)
	}
	f.secret = setup.Secret
	f.codes, err = f.Confirm(f.t.Context(), userID, f.code(0), noop)
	if err != nil {
		f.t.Fatalf("Confirm: %v", err)
	}
	f.clock = f.clock.Add(time.Minute) // past the code just used
}

func noop(context.Context, bun.Tx) error { return nil }

// code is the Authenticator code steps 30-second steps from now.
func (f *fixture) code(steps int) string {
	f.t.Helper()
	c, err := CodeAt(f.secret, f.clock.Add(time.Duration(steps)*30*time.Second))
	if err != nil {
		f.t.Fatal(err)
	}
	return c
}

// wrongCode is a 6-digit code that no accepted step has.
func (f *fixture) wrongCode() string {
	f.t.Helper()
	for _, c := range []string{"000000", "111111", "222222", "333333"} {
		if c != f.code(-1) && c != f.code(0) && c != f.code(1) {
			return c
		}
	}
	f.t.Fatal("no wrong code")
	return ""
}

func (f *fixture) begin() string {
	f.t.Helper()
	token, err := f.BeginLogin(f.t.Context(), userID, pwHash, func(context.Context, bun.Tx) error {
		f.t.Error("a session was issued before the second factor")
		return nil
	})
	if err != nil || token == "" {
		f.t.Fatalf("BeginLogin = %q, %v; want a token", token, err)
	}
	return token
}

// finish runs the second step and reports whether it issued a session.
func (f *fixture) finish(token, code string) (bool, error) {
	issued := false
	err := f.FinishLogin(f.t.Context(), token, code, func(_ context.Context, _ bun.Tx, id string) error {
		if id != userID {
			f.t.Errorf("session for %q, want %q", id, userID)
		}
		issued = true
		return nil
	})
	return issued, err
}

func (f *fixture) wantAccepted(token, code string) {
	f.t.Helper()
	if issued, err := f.finish(token, code); !issued || err != nil {
		f.t.Fatalf("code %s: issued=%v err=%v, want a session", code, issued, err)
	}
}

func (f *fixture) wantRefused(token, code string, want error) {
	f.t.Helper()
	if issued, err := f.finish(token, code); issued || !errors.Is(err, want) {
		f.t.Fatalf("code %s: issued=%v err=%v, want %v", code, issued, err, want)
	}
}

func (f *fixture) wantBlocked(err error) {
	f.t.Helper()
	var b *BlockedError
	if !errors.As(err, &b) {
		f.t.Fatalf("err = %v, want a block", err)
	}
	if b.Wait <= 0 || b.Wait > 15*time.Minute {
		f.t.Errorf("wait = %v, want within 15 minutes", b.Wait)
	}
}

func TestBeginLogin_WithoutTwoFactorIssuesTheSession(t *testing.T) {
	f := newFixture(t)
	// A setup that is not confirmed turns nothing on.
	if _, err := f.StartSetup(t.Context(), userID); err != nil {
		t.Fatal(err)
	}
	issued := false
	token, err := f.BeginLogin(t.Context(), userID, pwHash, func(context.Context, bun.Tx) error { issued = true; return nil })
	if err != nil || token != "" || !issued {
		t.Fatalf("token=%q issued=%v err=%v, want a session and no token", token, issued, err)
	}
}

// A password changed, or a user disabled, between checking the password and
// starting the sign-in ends it.
func TestBeginLogin_CredentialsChangedMeanwhile(t *testing.T) {
	for name, change := range map[string]string{
		"password": `UPDATE users SET password_hash = 'other'`,
		"disabled": `UPDATE users SET is_active = false`,
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixtureOn(t)
			f.exec(change)
			if token, err := f.BeginLogin(t.Context(), userID, pwHash, noop); token != "" || !errors.Is(err, ErrCredentialsChanged) {
				t.Fatalf("token=%q err=%v, want ErrCredentialsChanged", token, err)
			}
		})
	}
}

func TestFinishLogin_AcceptsThePreviousAndNextStepOnly(t *testing.T) {
	for steps, ok := range map[int]bool{-2: false, -1: true, 0: true, 1: true, 2: false} {
		f := newFixtureOn(t)
		f.clock = f.clock.Add(10 * time.Minute)
		token := f.begin()
		if ok {
			f.wantAccepted(token, f.code(steps))
		} else {
			f.wantRefused(token, f.code(steps), ErrWrongCode)
		}
	}
}

func TestFinishLogin_ACodeIsAcceptedOnce(t *testing.T) {
	f := newFixtureOn(t)
	code := f.code(0)
	f.wantAccepted(f.begin(), code)
	f.wantRefused(f.begin(), code, ErrWrongCode)
	f.clock = f.clock.Add(30 * time.Second) // still within its window
	f.wantRefused(f.begin(), code, ErrWrongCode)
	f.wantAccepted(f.begin(), f.code(0))
}

func TestFinishLogin_TheConfirmingCodeIsNotAcceptedAgain(t *testing.T) {
	f := newFixtureOn(t)
	f.clock = f.clock.Add(-time.Minute)
	f.wantRefused(f.begin(), f.code(0), ErrWrongCode)
}

func TestFinishLogin_TokenSurvivesAWrongCodeAndIsUsedUpBySuccess(t *testing.T) {
	f := newFixtureOn(t)
	token := f.begin()
	f.wantRefused(token, f.wrongCode(), ErrWrongCode)
	f.wantAccepted(token, f.code(0))
	f.clock = f.clock.Add(time.Minute)
	f.wantRefused(token, f.code(0), ErrNoPendingLogin)
	f.wantRefused("made-up", f.code(0), ErrNoPendingLogin)
}

func TestFinishLogin_TokenExpires(t *testing.T) {
	f := newFixtureOn(t)
	token := f.begin()
	f.exec(`UPDATE pending_logins SET expires_at = expires_at - interval '4 minutes 50 seconds'`)
	if name, err := f.PendingLoginUsername(t.Context(), token); err != nil || name != "alice" {
		t.Fatalf("before 5 minutes: %q, %v", name, err)
	}
	f.exec(`UPDATE pending_logins SET expires_at = expires_at - interval '10 seconds'`)
	f.wantRefused(token, f.code(0), ErrNoPendingLogin)
	if _, err := f.PendingLoginUsername(t.Context(), token); !errors.Is(err, ErrNoPendingLogin) {
		t.Fatalf("after 5 minutes: %v, want ErrNoPendingLogin", err)
	}
}

// A session that cannot be issued uses up neither the code nor the token.
func TestFinishLogin_FailedSessionUsesNothingUp(t *testing.T) {
	f := newFixtureOn(t)
	token, boom := f.begin(), errors.New("boom")
	err := f.FinishLogin(t.Context(), token, f.codes[0], func(context.Context, bun.Tx, string) error { return boom })
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want boom", err)
	}
	f.wantAccepted(token, f.codes[0])
}

func TestRecoveryCode_WorksOnceHoweverItIsTyped(t *testing.T) {
	f := newFixtureOn(t)
	if len(f.codes) != 10 {
		t.Fatalf("%d Recovery codes, want 10", len(f.codes))
	}
	f.wantAccepted(f.begin(), " "+strings.ToLower(strings.ReplaceAll(f.codes[0], "-", " ")))
	f.wantRefused(f.begin(), f.codes[0], ErrWrongCode)
	f.wantAccepted(f.begin(), f.codes[1])
}

// Five wrong codes in a row block the second step for 15 minutes: for a right
// code, a Recovery code and a token issued before the block alike.
func TestBlock(t *testing.T) {
	f := newFixtureOn(t)
	earlier := f.begin()
	for range 5 {
		f.wantRefused(f.begin(), f.wrongCode(), ErrWrongCode)
	}
	for _, code := range []string{f.code(0), f.codes[0]} {
		for _, token := range []string{earlier, f.begin()} {
			issued, err := f.finish(token, code)
			if issued {
				t.Fatal("a session was issued during the block")
			}
			f.wantBlocked(err)
		}
	}
	f.wantBlocked(f.TurnOff(t.Context(), userID, f.code(0)))
	_, err := f.NewRecoveryCodes(t.Context(), userID, f.codes[0])
	f.wantBlocked(err)

	f.exec(`UPDATE user_two_factor SET blocked_until = blocked_until - interval '15 minutes'`)
	// Counting starts over once the block has passed.
	for range 4 {
		f.wantRefused(earlier, f.wrongCode(), ErrWrongCode)
	}
	f.wantAccepted(earlier, f.codes[0])
}

func TestBlock_ACorrectCodeResetsTheCount(t *testing.T) {
	f := newFixtureOn(t)
	for range 3 {
		for range 4 {
			f.wantRefused(f.begin(), f.wrongCode(), ErrWrongCode)
		}
		f.wantAccepted(f.begin(), f.code(0))
		f.clock = f.clock.Add(time.Minute)
	}
}

// Wrong codes in the settings and at sign-in count towards the same block.
func TestBlock_CountsSettingsAndSignInTogether(t *testing.T) {
	f := newFixtureOn(t)
	for range 2 {
		if err := f.TurnOff(t.Context(), userID, f.wrongCode()); !errors.Is(err, ErrWrongCode) {
			t.Fatalf("TurnOff: %v", err)
		}
	}
	for range 2 {
		if _, err := f.NewRecoveryCodes(t.Context(), userID, f.wrongCode()); !errors.Is(err, ErrWrongCode) {
			t.Fatalf("NewRecoveryCodes: %v", err)
		}
	}
	f.wantRefused(f.begin(), f.wrongCode(), ErrWrongCode)
	_, err := f.finish(f.begin(), f.code(0))
	f.wantBlocked(err)
}

// inParallel runs do n times at once and returns the errors.
func inParallel(n int, do func(i int) error) []error {
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() { errs[i] = do(i) })
	}
	wg.Wait()
	return errs
}

func count(errs []error, match func(error) bool) int {
	n := 0
	for _, err := range errs {
		if match(err) {
			n++
		}
	}
	return n
}

func TestParallel_WrongCodesCannotPassTheBlock(t *testing.T) {
	f := newFixtureOn(t)
	token, wrong := f.begin(), f.wrongCode()
	errs := inParallel(20, func(int) error { _, err := f.finish(token, wrong); return err })
	checked := count(errs, func(err error) bool { return errors.Is(err, ErrWrongCode) })
	blocked := count(errs, func(err error) bool { var b *BlockedError; return errors.As(err, &b) })
	if checked != 5 || blocked != 15 {
		t.Errorf("%d codes checked and %d blocked, want 5 and 15: %v", checked, blocked, errs)
	}
}

func TestParallel_OneCodeAndOneTokenSignInOnce(t *testing.T) {
	t.Run("one code, many tokens", func(t *testing.T) {
		f := newFixtureOn(t)
		tokens := []string{f.begin(), f.begin(), f.begin(), f.begin()}
		for _, code := range []string{f.code(0), f.codes[0]} {
			errs := inParallel(len(tokens), func(i int) error { _, err := f.finish(tokens[i], code); return err })
			if n := count(errs, func(err error) bool { return err == nil }); n != 1 {
				t.Errorf("code %s signed in %d times, want once: %v", code, n, errs)
			}
			for i := range tokens {
				tokens[i] = f.begin()
			}
		}
	})
	t.Run("one token, many codes", func(t *testing.T) {
		f := newFixtureOn(t)
		token := f.begin()
		errs := inParallel(8, func(i int) error { _, err := f.finish(token, f.codes[i]); return err })
		if n := count(errs, func(err error) bool { return err == nil }); n != 1 {
			t.Errorf("the token signed in %d times, want once: %v", n, errs)
		}
	})
}

func TestSetup(t *testing.T) {
	f := newFixture(t)
	setup, err := f.StartSetup(t.Context(), userID)
	if err != nil {
		t.Fatal(err)
	}
	f.secret = setup.Secret
	u, err := url.Parse(setup.URI)
	if err != nil || u.Scheme != "otpauth" || u.Host != "totp" || u.Path != "/Nexorious:alice" ||
		u.Query().Get("secret") != setup.Secret || u.Query().Get("issuer") != "Nexorious" {
		t.Errorf("URI = %q (%v)", setup.URI, err)
	}

	// Wrong codes confirm nothing, and do not count: nothing is on yet.
	for range 6 {
		if _, err := f.Confirm(t.Context(), userID, f.wrongCode(), noop); !errors.Is(err, ErrWrongCode) {
			t.Fatalf("Confirm with a wrong code: %v", err)
		}
	}
	if on, err := IsOn(t.Context(), testDB, userID); err != nil || on {
		t.Fatalf("on = %v, %v before it is confirmed", on, err)
	}
	// Starting again replaces the secret.
	old := f.code(0)
	if setup, err = f.StartSetup(t.Context(), userID); err != nil {
		t.Fatal(err)
	}
	f.secret = setup.Secret
	if _, err := f.Confirm(t.Context(), userID, old, noop); !errors.Is(err, ErrWrongCode) {
		t.Fatalf("Confirm with the replaced secret's code: %v", err)
	}
	if _, err := f.Confirm(t.Context(), userID, f.code(0), noop); err != nil {
		t.Fatalf("Confirm: %v", err)
	}
	if on, err := IsOn(t.Context(), testDB, userID); err != nil || !on {
		t.Fatalf("on = %v, %v after it is confirmed", on, err)
	}
	// Once on, a new setup cannot replace the secret.
	if _, err := f.StartSetup(t.Context(), userID); !errors.Is(err, ErrAlreadyOn) {
		t.Errorf("StartSetup when on: %v", err)
	}
	if _, err := f.Confirm(t.Context(), userID, f.code(1), noop); !errors.Is(err, ErrNoSetup) {
		t.Errorf("Confirm when on: %v", err)
	}
}

func TestSecretAndCodesAreNotStoredReadable(t *testing.T) {
	f := newFixtureOn(t)
	token := f.begin()
	var dump string
	if err := testDB.QueryRowContext(t.Context(), `
		SELECT (SELECT string_agg(x::text, ' ') FROM user_two_factor x) || (SELECT string_agg(x::text, ' ') FROM recovery_codes x)
			|| (SELECT string_agg(x::text, ' ') FROM pending_logins x)`).Scan(&dump); err != nil {
		t.Fatal(err)
	}
	for _, s := range append(f.codes, f.secret, token) {
		if strings.Contains(dump, s) || strings.Contains(dump, strings.ReplaceAll(s, "-", "")) {
			t.Errorf("%q is stored readable", s)
		}
	}
}

func TestTurnOff(t *testing.T) {
	f := newFixtureOn(t)
	token := f.begin()
	if err := f.TurnOff(t.Context(), userID, f.codes[0]); err != nil {
		t.Fatalf("TurnOff: %v", err)
	}
	if on, err := IsOn(t.Context(), testDB, userID); err != nil || on {
		t.Fatalf("on = %v, %v after turning it off", on, err)
	}
	f.wantRefused(token, f.codes[1], ErrNoPendingLogin)
	if err := f.TurnOff(t.Context(), userID, f.codes[1]); !errors.Is(err, ErrNotOn) {
		t.Errorf("TurnOff when off: %v", err)
	}
	if _, err := f.NewRecoveryCodes(t.Context(), userID, f.codes[1]); !errors.Is(err, ErrNotOn) {
		t.Errorf("NewRecoveryCodes when off: %v", err)
	}
	// Turning it on again does not bring back the old Recovery codes.
	old := f.codes[1]
	f.turnOn()
	f.wantRefused(f.begin(), old, ErrWrongCode)
}

func TestNewRecoveryCodes_ReplacesTheOldOnes(t *testing.T) {
	f := newFixtureOn(t)
	codes, err := f.NewRecoveryCodes(t.Context(), userID, f.code(0))
	if err != nil || len(codes) != 10 {
		t.Fatalf("NewRecoveryCodes = %d codes, %v", len(codes), err)
	}
	f.wantRefused(f.begin(), f.codes[0], ErrWrongCode)
	f.wantAccepted(f.begin(), codes[0])
}

// With a changed DB_ENCRYPTION_KEY the second factor is still asked for:
// Authenticator codes fail, Recovery codes and a reset work.
func TestUndecryptableSecret(t *testing.T) {
	f := newFixtureOn(t)
	f.useKey("second-encryption-key-of-32-bytes!")
	token := f.begin()
	f.wantRefused(token, f.code(0), ErrWrongCode)
	f.wantAccepted(token, f.codes[0])
	if on, err := Reset(t.Context(), testDB, userID); err != nil || !on {
		t.Fatalf("Reset = %v, %v", on, err)
	}
	f.turnOn()
}

func TestReset_SignsOutEverywhere(t *testing.T) {
	f := newFixtureOn(t)
	token := f.begin()
	session := func(id string) {
		f.exec(`INSERT INTO user_sessions (id, user_id, session_id_hash, expires_at) VALUES (?, ?, ?, now() + interval '1 day')`, id, userID, id)
	}
	sessions := func() (n int) {
		if err := testDB.QueryRowContext(t.Context(), `SELECT count(*) FROM user_sessions`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	session("s1")
	session("s2")
	if on, err := Reset(t.Context(), testDB, userID); err != nil || !on {
		t.Fatalf("Reset = %v, %v", on, err)
	}
	if n := sessions(); n != 0 {
		t.Errorf("%d sessions left, want none", n)
	}
	f.wantRefused(token, f.codes[0], ErrNoPendingLogin)

	// With nothing to turn off, nobody is signed out.
	session("s3")
	if on, err := Reset(t.Context(), testDB, userID); err != nil || on {
		t.Fatalf("Reset when off = %v, %v", on, err)
	}
	if n := sessions(); n != 1 {
		t.Errorf("%d sessions left, want the one", n)
	}
}

func TestVoidPendingLogins(t *testing.T) {
	f := newFixtureOn(t)
	token := f.begin()
	if err := VoidPendingLogins(t.Context(), testDB, userID); err != nil {
		t.Fatal(err)
	}
	f.wantRefused(token, f.code(0), ErrNoPendingLogin)
}

func TestDeleteExpired(t *testing.T) {
	f := newFixtureOn(t)
	f.begin()
	f.exec(`UPDATE pending_logins SET expires_at = now()`)
	live := f.begin()
	if n, err := DeleteExpired(t.Context(), testDB); err != nil || n != 1 {
		t.Fatalf("DeleteExpired = %d, %v; want 1", n, err)
	}
	f.wantAccepted(live, f.code(0))
}
