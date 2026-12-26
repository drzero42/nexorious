package api_test

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/drzero42/nexorious/internal/auth"
)

// loginFrom posts a login from the client address addr.
func loginFrom(t *testing.T, e http.Handler, addr, username, password string) *httptest.ResponseRecorder {
	t.Helper()
	return loginVia(t, e, addr, "", username, password)
}

// assertLimited checks rec is the login limit's answer: 429, Retry-After in
// whole seconds within the 15-minute window, and its error code.
func assertLimited(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("status = %d, want 429: %s", rec.Code, rec.Body)
	}
	secs, err := strconv.Atoi(rec.Header().Get("Retry-After"))
	if err != nil || secs < 1 || secs > 15*60 {
		t.Errorf("Retry-After = %q, want whole seconds in [1, 900]", rec.Header().Get("Retry-After"))
	}
	var body struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.Code != "too_many_login_attempts" {
		t.Errorf("body = %s, want code too_many_login_attempts", rec.Body)
	}
}

func newLoginTestEcho(t *testing.T) http.Handler {
	t.Helper()
	truncateAllTables(t)
	return newTestEcho(t, testDB, testCfg())
}

// 20 failed logins from one address block every login from it, a correct
// password included; another address is not blocked.
func TestLogin_AddressLimit(t *testing.T) {
	e := newLoginTestEcho(t)
	insertAuthTestUser(t, testDB, "u-ll-1", "carol", "rightpass1", true, false)

	for i := range 20 {
		if rec := loginFrom(t, e, "203.0.113.7", fmt.Sprintf("guess%d", i), "wrong"); rec.Code != http.StatusUnauthorized {
			t.Fatalf("failure %d: status %d, want 401", i+1, rec.Code)
		}
	}
	assertLimited(t, loginFrom(t, e, "203.0.113.7", "carol", "rightpass1"))
	if rec := loginFrom(t, e, "203.0.113.8", "carol", "rightpass1"); rec.Code != http.StatusOK {
		t.Errorf("another address: status %d, want 200: %s", rec.Code, rec.Body)
	}
}

// 50 failed logins for a username block it from every address. A username
// with no user behind it is blocked the same way, so a 429 does not tell
// which usernames exist.
func TestLogin_UsernameLimit_SameWhetherOrNotTheUserExists(t *testing.T) {
	e := newLoginTestEcho(t)
	insertAuthTestUser(t, testDB, "u-ll-2", "dave", "rightpass1", true, false)

	for _, username := range []string{"dave", "nobody"} {
		for i := range 50 {
			addr := fmt.Sprintf("198.51.100.%d", i%10) // 5 failures each: under the address limit
			if rec := loginFrom(t, e, addr, username, "wrong"); rec.Code != http.StatusUnauthorized {
				t.Fatalf("%s failure %d: status %d, want 401", username, i+1, rec.Code)
			}
		}
	}
	assertLimited(t, loginFrom(t, e, "192.0.2.99", "dave", "rightpass1"))
	assertLimited(t, loginFrom(t, e, "192.0.2.99", "nobody", "whatever"))
}

// Only failures count: a successful login in between resets nothing.
func TestLogin_SuccessResetsNothing(t *testing.T) {
	e := newLoginTestEcho(t)
	insertAuthTestUser(t, testDB, "u-ll-3", "erin", "rightpass1", true, false)

	for range 19 {
		loginFrom(t, e, "203.0.113.7", "erin", "wrong")
	}
	if rec := loginFrom(t, e, "203.0.113.7", "erin", "rightpass1"); rec.Code != http.StatusOK {
		t.Fatalf("login after 19 failures: status %d, want 200", rec.Code)
	}
	if rec := loginFrom(t, e, "203.0.113.7", "erin", "wrong"); rec.Code != http.StatusUnauthorized {
		t.Fatalf("20th failure: status %d, want 401: the successful login was counted", rec.Code)
	}
	assertLimited(t, loginFrom(t, e, "203.0.113.7", "erin", "rightpass1"))
}

// An unknown username is answered no faster than a wrong password, so the
// time taken does not tell which usernames exist.
func TestLogin_UnknownUsernameTakesAsLongAsWrongPassword(t *testing.T) {
	orig := auth.BcryptCost
	auth.BcryptCost = 10 // ~50 ms per check: far above the noise of a database query
	t.Cleanup(func() { auth.BcryptCost = orig })
	if bcrypt.MinCost >= auth.BcryptCost {
		t.Fatal("cost not raised")
	}
	e := newLoginTestEcho(t)
	insertAuthTestUser(t, testDB, "u-ll-4", "frank", "rightpass1", true, false)

	attempt := func(addr, username string) time.Duration {
		start := time.Now()
		rec := loginFrom(t, e, addr, username, "wrong")
		took := time.Since(start)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("%s: status %d, want 401", username, rec.Code)
		}
		return took
	}
	// The two alternate, so load that comes and goes slows both alike.
	wrongPassword, unknownUser := time.Duration(math.MaxInt64), time.Duration(math.MaxInt64)
	for i := range 3 {
		addr := fmt.Sprintf("192.0.2.%d", 10+i)
		wrongPassword = min(wrongPassword, attempt(addr, "frank"))
		unknownUser = min(unknownUser, attempt(addr, "no-such-user"))
	}
	// A quarter leaves room for a busy CI runner, which can still slow one
	// more than the other. Without the password check the unknown username
	// takes about a fiftieth as long, so the low cutoff still catches that.
	if unknownUser < wrongPassword/4 {
		t.Errorf("unknown username took %v, wrong password %v: the difference tells them apart", unknownUser, wrongPassword)
	}
}
