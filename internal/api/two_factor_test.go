package api_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/drzero42/nexorious/internal/twofactor"
)

// twoFactorUser is a user of the API with Two-factor sign-in on.
type twoFactorUser struct {
	t        *testing.T
	e        http.Handler
	id, name string
	password string
	secret   string
	session  string
	recovery []string
}

// newTwoFactorUser creates a user and turns Two-factor sign-in on over the API.
func newTwoFactorUser(t *testing.T, e http.Handler, name string, isAdmin bool) *twoFactorUser {
	t.Helper()
	u := &twoFactorUser{t: t, e: e, name: name, password: "pass123"}
	u.id, u.session = loginNewUser(t, e, name, isAdmin)
	u.secret = u.setup()
	u.recovery = decode[struct {
		RecoveryCodes []string `json:"recovery_codes"`
	}](t, u.confirm(nil), http.StatusOK).RecoveryCodes
	return u
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder, status int) T {
	t.Helper()
	var v T
	if rec.Code != status {
		t.Fatalf("status = %d, want %d: %s", rec.Code, status, rec.Body)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode %s: %v", rec.Body, err)
	}
	return v
}

func (u *twoFactorUser) setup() string {
	u.t.Helper()
	return decode[struct {
		Secret string `json:"secret"`
	}](u.t, sessionRequest(u.t, u.e, http.MethodPost, "/api/auth/two-factor/setup", u.session,
		map[string]any{"current_password": u.password}), http.StatusOK).Secret
}

func (u *twoFactorUser) confirm(extra map[string]any) *httptest.ResponseRecorder {
	u.t.Helper()
	body := map[string]any{"code": u.code()}
	for k, v := range extra {
		body[k] = v
	}
	return sessionRequest(u.t, u.e, http.MethodPost, "/api/auth/two-factor/confirm", u.session, body)
}

// code is a current Authenticator code, also when one was just used.
func (u *twoFactorUser) code() string {
	u.t.Helper()
	if _, err := testDB.ExecContext(u.t.Context(), `UPDATE user_two_factor SET last_used_step = 0 WHERE user_id = ?`, u.id); err != nil {
		u.t.Fatal(err)
	}
	c, err := twofactor.CodeAt(u.secret, time.Now())
	if err != nil {
		u.t.Fatal(err)
	}
	return c
}

// pendingToken signs in with the password and returns the pending login.
func (u *twoFactorUser) pendingToken() string {
	u.t.Helper()
	rec := loginFrom(u.t, u.e, "192.0.2.10", u.name, u.password)
	if c := rec.Header().Get("Set-Cookie"); c != "" {
		u.t.Fatalf("the password alone set a cookie: %s", c)
	}
	body := decode[map[string]any](u.t, rec, http.StatusOK)
	token, _ := body["pending_token"].(string)
	if body["two_factor_required"] != true || token == "" || body["id"] != nil {
		u.t.Fatalf("login body = %v, want only a pending login", body)
	}
	return token
}

// finish sends the second step from the client address addr.
func (u *twoFactorUser) finish(addr, token, code string) *httptest.ResponseRecorder {
	u.t.Helper()
	b, err := json.Marshal(map[string]string{"pending_token": token, "code": code})
	if err != nil {
		u.t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/auth/login/code", bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = addr + ":40000"
	rec := httptest.NewRecorder()
	u.e.ServeHTTP(rec, req)
	return rec
}

func assertErrorCode(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if got := decode[map[string]any](t, rec, status)["code"]; got != code {
		t.Fatalf("code = %v, want %s: %s", got, code, rec.Body)
	}
}

func sessionWorks(t *testing.T, e http.Handler, session string) bool {
	t.Helper()
	return sessionRequest(t, e, http.MethodGet, "/api/auth/me", session).Code == http.StatusOK
}

const wrongRecoveryCode = "AAAA-AAAA-AAAA-AAAA"

func TestTwoFactor_SignInNeedsBothFactors(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	u := newTwoFactorUser(t, e, "tf-both", false)
	token := u.pendingToken()

	// The pending login is not a session, nor a key.
	if sessionWorks(t, e, token) || keyWorks(t, e, token) {
		t.Fatal("the pending login authenticates")
	}
	assertErrorCode(t, u.finish("192.0.2.10", token, wrongRecoveryCode), http.StatusUnauthorized, "two_factor_code_incorrect")

	rec := u.finish("192.0.2.10", token, u.code())
	if me := decode[map[string]any](t, rec, http.StatusOK); me["username"] != "tf-both" {
		t.Errorf("body = %v, want the user", me)
	}
	cookies := rec.Result().Cookies()
	if len(cookies) != 1 || !sessionWorks(t, e, cookies[0].Value) {
		t.Fatalf("cookies = %v, want a working session", cookies)
	}
	assertErrorCode(t, u.finish("192.0.2.10", token, u.code()), http.StatusUnauthorized, "pending_login_expired")
	decode[map[string]any](t, u.finish("192.0.2.10", u.pendingToken(), u.recovery[0]), http.StatusOK)
}

// A wrong password answers the same with and without Two-factor sign-in.
func TestTwoFactor_WrongPasswordDoesNotTell(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	u := newTwoFactorUser(t, e, "tf-pw", false)
	assertErrorCode(t, loginFrom(t, e, "192.0.2.10", u.name, "wrong"), http.StatusUnauthorized, "invalid_credentials")
}

func TestTwoFactor_WrongCodesBlock(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	u := newTwoFactorUser(t, e, "tf-block", false)
	token := u.pendingToken()
	for range 5 {
		assertErrorCode(t, u.finish("192.0.2.10", token, wrongRecoveryCode), http.StatusUnauthorized, "two_factor_code_incorrect")
	}
	rec := u.finish("192.0.2.10", u.pendingToken(), u.recovery[0])
	assertErrorCode(t, rec, http.StatusTooManyRequests, "too_many_wrong_codes")
	if rec.Header().Get("Retry-After") == "" {
		t.Error("no Retry-After")
	}
	assertErrorCode(t, sessionRequest(t, e, http.MethodPost, "/api/auth/two-factor/disable", u.session,
		map[string]any{"current_password": u.password, "code": u.code()}), http.StatusTooManyRequests, "too_many_wrong_codes")
}

// A wrong code counts against the login limit as a wrong password does; a
// right one, and a token that is no pending login, do not.
func TestTwoFactor_WrongCodesCountAgainstTheLoginLimit(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	u := newTwoFactorUser(t, e, "tf-limit", false)
	const addr = "203.0.113.7"
	for i := range 19 {
		loginFrom(t, e, addr, fmt.Sprintf("guess%d", i), "wrong")
	}
	token := u.pendingToken()
	assertErrorCode(t, u.finish(addr, "made-up", u.code()), http.StatusUnauthorized, "pending_login_expired")
	decode[map[string]any](t, u.finish(addr, u.pendingToken(), u.code()), http.StatusOK)
	assertErrorCode(t, u.finish(addr, token, wrongRecoveryCode), http.StatusUnauthorized, "two_factor_code_incorrect")
	assertLimited(t, u.finish(addr, token, u.code()))
	assertLimited(t, loginFrom(t, e, addr, u.name, u.password))
	decode[map[string]any](t, u.finish("203.0.113.8", token, u.code()), http.StatusOK)
}

// Whatever changes the password, disables the user or turns Two-factor sign-in
// off voids the pending logins; a password change leaves Two-factor sign-in on.
func TestTwoFactor_PendingLoginsAreVoided(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	_, admin := loginNewUser(t, e, "tf-void-admin", true)
	for i, tc := range []struct {
		name    string
		stillOn bool
		do      func(u *twoFactorUser) *httptest.ResponseRecorder
	}{
		{"password change", true, func(u *twoFactorUser) *httptest.ResponseRecorder {
			return sessionRequest(t, e, http.MethodPut, "/api/auth/change-password", u.session,
				map[string]any{"current_password": u.password, "new_password": "newpass456"})
		}},
		{"admin password reset", true, func(u *twoFactorUser) *httptest.ResponseRecorder {
			return sessionRequest(t, e, http.MethodPut, "/api/auth/admin/users/"+u.id+"/password", admin,
				map[string]any{"new_password": "newpass456"})
		}},
		{"disabling the user", true, func(u *twoFactorUser) *httptest.ResponseRecorder {
			return sessionRequest(t, e, http.MethodPut, "/api/auth/admin/users/"+u.id, admin, map[string]any{"is_active": false})
		}},
		{"turning it off", false, func(u *twoFactorUser) *httptest.ResponseRecorder {
			return sessionRequest(t, e, http.MethodPost, "/api/auth/two-factor/disable", u.session,
				map[string]any{"current_password": u.password, "code": u.recovery[0]})
		}},
		{"admin reset", false, func(u *twoFactorUser) *httptest.ResponseRecorder {
			return sessionRequest(t, e, http.MethodDelete, "/api/auth/admin/users/"+u.id+"/two-factor", admin)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			u := newTwoFactorUser(t, e, fmt.Sprintf("tf-void-%d", i), false)
			token := u.pendingToken()
			if rec := tc.do(u); rec.Code != http.StatusOK && rec.Code != http.StatusNoContent {
				t.Fatalf("status %d: %s", rec.Code, rec.Body)
			}
			assertErrorCode(t, u.finish("192.0.2.10", token, u.recovery[1]), http.StatusUnauthorized, "pending_login_expired")
			if on := adminSeesTwoFactor(t, e, admin, u.id); on != tc.stillOn {
				t.Errorf("Two-factor sign-in on = %v, want %v", on, tc.stillOn)
			}
		})
	}
}

// adminSeesTwoFactor reads whether a user has it on, from the admin user page
// and from the list, which must agree.
func adminSeesTwoFactor(t *testing.T, e http.Handler, admin, id string) bool {
	t.Helper()
	type user struct {
		ID string `json:"id"`
		On *bool  `json:"two_factor_enabled"`
	}
	one := decode[user](t, sessionRequest(t, e, http.MethodGet, "/api/auth/admin/users/"+id, admin), http.StatusOK)
	if one.On == nil {
		t.Fatal("no two_factor_enabled on the user")
	}
	for _, u := range decode[[]user](t, sessionRequest(t, e, http.MethodGet, "/api/auth/admin/users", admin), http.StatusOK) {
		if u.ID == id && (u.On == nil || *u.On != *one.On) {
			t.Errorf("list says %v, user says %v", u.On, *one.On)
		}
	}
	return *one.On
}

func TestTwoFactor_TurningItOn(t *testing.T) {
	for _, revoke := range []bool{false, true} {
		t.Run(fmt.Sprintf("revoke keys %v", revoke), func(t *testing.T) {
			truncateAllTables(t)
			e := newTestEcho(t, testDB, testCfg())
			u := &twoFactorUser{t: t, e: e, name: "tf-on", password: "pass123"}
			u.id, u.session = loginNewUser(t, e, u.name, false)
			other := insertAuthTestSession(t, testDB, u.id)
			key := createAPIKeyWithScope(t, e, u.session, "write")
			isOn := func() bool {
				return decode[struct {
					Enabled bool `json:"enabled"`
				}](t, sessionRequest(t, e, http.MethodGet, "/api/auth/two-factor", u.session), http.StatusOK).Enabled
			}

			assertErrorCode(t, sessionRequest(t, e, http.MethodPost, "/api/auth/two-factor/confirm", u.session, map[string]any{"code": "123456"}),
				http.StatusConflict, "two_factor_no_setup")
			assertErrorCode(t, sessionRequest(t, e, http.MethodPost, "/api/auth/two-factor/setup", u.session, map[string]any{"current_password": "wrong"}),
				http.StatusBadRequest, "current_password_incorrect")
			u.secret = u.setup()
			assertErrorCode(t, sessionRequest(t, e, http.MethodPost, "/api/auth/two-factor/confirm", u.session, map[string]any{"code": "not-it"}),
				http.StatusBadRequest, "two_factor_code_incorrect")
			if isOn() || !sessionWorks(t, e, other) {
				t.Fatal("something changed before the code was confirmed")
			}
			if rec := loginFrom(t, e, "192.0.2.10", u.name, u.password); len(rec.Result().Cookies()) != 1 {
				t.Fatalf("sign-in asked for a code before it was on: %s", rec.Body)
			}

			rec := u.confirm(map[string]any{"revoke_api_keys": revoke})
			codes := decode[struct {
				RecoveryCodes []string `json:"recovery_codes"`
			}](t, rec, http.StatusOK).RecoveryCodes
			if len(codes) != 10 || !isOn() {
				t.Errorf("%d Recovery codes, on = %v", len(codes), isOn())
			}
			if sessionWorks(t, e, other) || !sessionWorks(t, e, u.session) {
				t.Error("want the other session signed out and this one kept")
			}
			if keyWorks(t, e, key) == revoke {
				t.Errorf("key works = %v with revoke_api_keys %v", !revoke, revoke)
			}
			assertErrorCode(t, sessionRequest(t, e, http.MethodPost, "/api/auth/two-factor/setup", u.session, map[string]any{"current_password": u.password}),
				http.StatusConflict, "two_factor_already_on")
		})
	}
}

// Turning it off and new Recovery codes both need the password and a code.
func TestTwoFactor_TurnOffAndNewRecoveryCodesNeedBothFactors(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	u := newTwoFactorUser(t, e, "tf-off", false)
	post := func(path, password, code string) *httptest.ResponseRecorder {
		return sessionRequest(t, e, http.MethodPost, "/api/auth/two-factor/"+path, u.session,
			map[string]any{"current_password": password, "code": code})
	}
	for _, path := range []string{"recovery-codes", "disable"} {
		assertErrorCode(t, post(path, "wrong", u.recovery[0]), http.StatusBadRequest, "current_password_incorrect")
		assertErrorCode(t, post(path, u.password, wrongRecoveryCode), http.StatusBadRequest, "two_factor_code_incorrect")
	}
	fresh := decode[struct {
		RecoveryCodes []string `json:"recovery_codes"`
	}](t, post("recovery-codes", u.password, u.recovery[0]), http.StatusOK).RecoveryCodes
	assertErrorCode(t, post("disable", u.password, u.recovery[1]), http.StatusBadRequest, "two_factor_code_incorrect")
	if rec := post("disable", u.password, fresh[0]); rec.Code != http.StatusNoContent {
		t.Fatalf("disable: status %d: %s", rec.Code, rec.Body)
	}
	if !sessionWorks(t, e, u.session) {
		t.Error("turning it off signed the user out")
	}
	if rec := loginFrom(t, e, "192.0.2.10", u.name, u.password); len(rec.Result().Cookies()) != 1 {
		t.Errorf("sign-in after turning it off: %s", rec.Body)
	}
	assertErrorCode(t, post("disable", u.password, fresh[1]), http.StatusConflict, "two_factor_not_on")
}

func TestTwoFactor_AdminReset(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	admin := newTwoFactorUser(t, e, "tf-admin", true)
	u := newTwoFactorUser(t, e, "tf-user", false)
	key := createAPIKeyWithScope(t, e, u.session, "write")
	reset := func(session, id string) *httptest.ResponseRecorder {
		return sessionRequest(t, e, http.MethodDelete, "/api/auth/admin/users/"+id+"/two-factor", session)
	}

	assertErrorCode(t, reset(admin.session, admin.id), http.StatusBadRequest, "cannot_reset_own_two_factor")
	if !adminSeesTwoFactor(t, e, admin.session, admin.id) {
		t.Error("the refused reset turned the admin's own off")
	}
	assertErrorCode(t, reset(u.session, admin.id), http.StatusForbidden, "forbidden")
	assertErrorCode(t, reset(admin.session, "nobody"), http.StatusNotFound, "not_found")

	if rec := reset(admin.session, u.id); rec.Code != http.StatusOK {
		t.Fatalf("reset: status %d: %s", rec.Code, rec.Body)
	}
	if adminSeesTwoFactor(t, e, admin.session, u.id) || sessionWorks(t, e, u.session) {
		t.Error("want it off and the user signed out")
	}
	if !keyWorks(t, e, key) || !sessionWorks(t, e, admin.session) {
		t.Error("the reset touched an API key or another user's session")
	}
	assertErrorCode(t, reset(admin.session, u.id), http.StatusConflict, "two_factor_not_on")
}

// API keys are outside Two-factor sign-in (ADR 0021): one made before keeps
// working, and a session makes one without a code.
func TestTwoFactor_APIKeysNeedNoCode(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	u := newTwoFactorUser(t, e, "tf-key", false)
	if !keyWorks(t, e, createAPIKeyWithScope(t, e, u.session, "read")) {
		t.Error("the API key does not work")
	}
}
