// Package epictest puts a stand-in legendary on PATH for tests in any package.
//
// The fake behaves like legendary 0.21.1 does for the commands nexorious runs.
// Every run must be given a --config-file that turns the update check off.
// `legendary --version` names 0.21.1. For `legendary auth --code <code>`,
// legendary refuses a code by logging to stderr and exiting 0 without writing
// user.json, and exits non-zero only when it crashes. For `legendary list
// --json` and `legendary list-installed --check-updates --json`, which carry no
// code, the fake picks its answer from the refresh_token in the restored
// user.json (TokenGood, TokenRefused, TokenCrash); a refused sign-in logs
// legendary's refusal and deletes user.json, then `list` exits 1 and
// `list-installed` exits 0, and a user.json legendary cannot read a refresh
// token from crashes it. With TokenGood, `list-installed` writes the one game's
// asset to assets.json and `list` lists it; the fake writes no metadata, so
// legendary's batching is not modelled here. When legendary's behaviour
// changes, change it here, so every test runs against the same legendary. It
// is meant for test code only; nothing enforces that.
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

// The refresh tokens `list` answers, read from the restored user.json.
const (
	// TokenGood lists Library. A good code signs in with it.
	TokenGood = "token-good"
	// TokenRefused is refused by Epic: legendary logs its refusal, deletes
	// user.json, leaves its other files and exits 1.
	TokenRefused = "token-refused"
	// TokenCrash crashes legendary after it logs that it re-uses the login
	// session: a traceback on stderr and exit 1, user.json left as it was.
	TokenCrash = "token-crash"
)

// LibraryAppName is the app_name of the one game TokenGood lists, and
// LibraryDLCAppName that of the one DLC nested in its "dlcs", as legendary
// lists a game's DLC.
const (
	LibraryAppName    = "fake-app"
	LibraryDLCAppName = "fake-dlc"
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

// script is the fake. A leading --config-file <file> must turn legendary's
// update check off; after it, $1 is the subcommand. For `auth --code X`, $3 is the
// code; `list --json` reads the refresh token from the restored user.json.
// The account's user.json and the call log sit next to the script.
const script = `#!/bin/sh
here=$(dirname "$0")
if [ "$1" = --config-file ]; then
  grep -q '^disable_update_check = true$' "$2" || { echo "update check not disabled" >&2; exit 1; }
  shift 2
fi
echo "$@" >> "$here/calls"
cfg="$XDG_CONFIG_HOME/legendary"
if [ "$1" = --version ]; then
  echo 'legendary version "0.21.1", codename "Lowlife"'
  exit 0
fi
if [ "$1" = list ] || [ "$1" = list-installed ]; then
  echo "[cli] INFO: Logging in..." >&2
  token=$(sed -n 's/.*"refresh_token": *"\([^"]*\)".*/\1/p' "$cfg/user.json" 2>/dev/null)
  case "$token" in
  ` + TokenGood + `)
    if [ "$1" = list-installed ]; then
      echo '{"Windows":[{"app_name":"` + LibraryAppName + `","build_version":"1","namespace":"fake-ns","sidecar_rev":0}]}' > "$cfg/assets.json"
      echo '[]'
      exit 0
    fi
    echo "[Core] INFO: Fetching metadata for 1 app(s)." >&2
    echo '[{"app_name":"` + LibraryAppName + `","app_title":"Fake Game","metadata":{"namespace":"fake-ns"},"dlcs":[{"app_name":"` + LibraryDLCAppName + `","app_title":"Fake Game - Expansion","metadata":{"namespace":"fake-ns","mainGameItem":{"id":"fake-catalog-item"}}}]}]'
    exit 0
    ;;
  ` + TokenRefused + `)
    echo "[Core] INFO: Logging in..." >&2
    echo "[EPCAPI] ERROR: Login to EGS API failed with errorCode: errors.com.epicgames.account.auth_token.invalid_refresh_token" >&2
    echo "[Core] ERROR: Stored credentials are no longer valid! Please login again." >&2
    rm -f "$cfg/user.json"
    echo '{"data":{}}' > "$cfg/version.json"
    if [ "$1" = list-installed ]; then
      echo "[cli] ERROR: Login failed! Not checking for updates." >&2
      echo '[]'
      exit 0
    fi
    echo "[cli] ERROR: Login failed, cannot continue!" >&2
    exit 1
    ;;
  ` + TokenCrash + `)
    echo "[Core] INFO: Trying to re-use existing login session..." >&2
    echo "Traceback (most recent call last):" >&2
    echo "requests.exceptions.ConnectionError: library-service.live.use1a.on.epicgames.com unreachable" >&2
    exit 1
    ;;
  esac
  echo "Traceback (most recent call last):" >&2
  echo "ValueError: No saved credentials" >&2
  exit 1
fi
if [ "$1" != auth ]; then
  echo "unsupported" >&2
  exit 1
fi
if [ "$3" = ` + CodeGood + ` ]; then
  mkdir -p "$cfg"
  cp "$here/user.json" "$cfg/user.json"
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
// as account, with refresh token TokenGood, on CodeGood. It skips the test on
// Windows, where the fake, a shell script, cannot run.
func Install(t testing.TB, account Account) *Legendary {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("fake legendary is a shell script")
	}
	bin := t.TempDir()
	user, err := json.Marshal(map[string]string{
		"displayName":   account.DisplayName,
		"account_id":    account.AccountID,
		"refresh_token": TokenGood,
		"expires_at":    "2099-01-01T00:00:00.000000Z",
	})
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
// in order, without the --config-file every run is given; nil if it never ran. It fails the test on a read error, so call it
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
