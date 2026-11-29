// Package epictest puts a stand-in legendary on PATH for tests in any package.
//
// The fake behaves like legendary 0.20.34 does for `legendary auth --code
// <code>`, the only command the sign-in runs: legendary refuses a code by
// logging to stderr and exiting 0 without writing user.json, and exits
// non-zero only when it crashes. When legendary's behaviour changes, change it
// here, so every test runs against the same legendary. It is meant for test
// code only; nothing enforces that.
package epictest

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// The codes the fake answers. Any code but CodeGood, CodeCrash and CodeHang is
// refused, so a test may use its own refused code, e.g. to check the code is
// not echoed.
const (
	// CodeGood signs in as the Account passed to Install.
	CodeGood = "good"
	// CodeCrash crashes legendary: a traceback on stderr and a non-zero exit.
	CodeCrash = "crash"
	// CodeHang never returns; legendary runs until it is killed.
	CodeHang = "hang"
	// CodeRefused is refused the way legendary refuses a code: its failure
	// lines on stderr, exit 0, no user.json.
	CodeRefused = "refused"
)

// Account is the Epic account a good code signs in as.
type Account struct {
	DisplayName string
	AccountID   string
}

// Legendary is a fake legendary installed on PATH.
type Legendary struct {
	tb    testing.TB
	calls string
}

// script is the fake. $1 is the subcommand and $3 the code (`auth --code X`);
// the account's user.json and the call log sit next to the script.
const script = `#!/bin/sh
here=$(dirname "$0")
echo "$@" >> "$here/calls"
if [ "$1" != auth ]; then
  echo "unsupported" >&2
  exit 1
fi
if [ "$3" = ` + CodeGood + ` ]; then
  mkdir -p "$XDG_CONFIG_HOME/legendary"
  cp "$here/user.json" "$XDG_CONFIG_HOME/legendary/user.json"
  exit 0
fi
if [ "$3" = ` + CodeHang + ` ]; then
  exec sleep 30
fi
if [ "$3" = ` + CodeCrash + ` ]; then
  echo "Traceback (most recent call last):" >&2
  echo "requests.exceptions.ConnectionError: api.legendary.gl unreachable" >&2
  exit 1
fi
echo "[cli] INFO: Testing existing login data if present..." >&2
echo "[EPCAPI] ERROR: Login to EGS API failed with errorCode: errors.com.epicgames.account.oauth.authorization_code_not_found" >&2
echo "[Core] ERROR: Logging in failed with InvalidCredentialsError('errors.com.epicgames.account.oauth.authorization_code_not_found'), please try again." >&2
echo "[cli] ERROR: Login attempt failed, please see log for details." >&2
exit 0
`

// Install puts a fake legendary on PATH for the rest of the test, signing in
// as account on CodeGood. It skips the test on Windows, where the fake, a
// shell script, cannot run.
func Install(t testing.TB, account Account) *Legendary {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("fake legendary is a shell script")
	}
	bin := t.TempDir()
	user, err := json.Marshal(map[string]string{"displayName": account.DisplayName, "account_id": account.AccountID})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "user.json"), user, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "legendary"), []byte(script), 0o700); err != nil { //nolint:gosec // test fixture must be executable
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return &Legendary{tb: t, calls: filepath.Join(bin, "calls")}
}

// Ran reports whether legendary has been run. Unlike Calls it never fails the
// test, so it is safe to call from another goroutine.
func (l *Legendary) Ran() bool {
	_, err := os.Stat(l.calls)
	return err == nil
}

// Calls returns the argument list of each run of legendary, joined by spaces,
// in order; nil if it never ran. It fails the test on a read error, so call it
// from the test's goroutine.
func (l *Legendary) Calls() []string {
	l.tb.Helper()
	data, err := os.ReadFile(l.calls)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		l.tb.Fatal(err)
	}
	return strings.Split(strings.TrimSpace(string(data)), "\n")
}
