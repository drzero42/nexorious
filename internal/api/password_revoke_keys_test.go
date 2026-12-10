package api_test

import (
	"net/http"
	"testing"
)

// keyWorks reports whether key still authenticates.
func keyWorks(t *testing.T, e interface {
	ServeHTTP(http.ResponseWriter, *http.Request)
}, key string) bool {
	t.Helper()
	rec := bearerReq(t, e, http.MethodGet, "/api/auth/me", nil, key)
	switch rec.Code {
	case http.StatusOK:
		return true
	case http.StatusUnauthorized:
		return false
	}
	t.Fatalf("GET /api/auth/me with key: status %d: %s", rec.Code, rec.Body)
	return false
}

// A password change keeps the user's API keys unless asked to revoke them,
// and never touches another user's keys.
func TestHandleChangePassword_RevokeAPIKeys(t *testing.T) {
	for _, tc := range []struct {
		name   string
		revoke any // nil: field omitted
		gone   bool
	}{
		{"omitted keeps keys", nil, false},
		{"false keeps keys", false, false},
		{"true revokes keys", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			truncateAllTables(t)
			e := newTestEcho(t, testDB, testCfg())
			insertAuthTestUser(t, testDB, "user-cp-rk", "cprk", "oldpass123", true, false)
			insertAuthTestUser(t, testDB, "user-cp-other", "cpother", "otherpass1", true, false)
			session := insertAuthTestSession(t, testDB, "user-cp-rk")
			readKey := createAPIKeyWithScope(t, e, session, "read")
			writeKey := createAPIKeyWithScope(t, e, session, "write")
			otherKey := createAPIKeyWithScope(t, e, insertAuthTestSession(t, testDB, "user-cp-other"), "write")

			body := map[string]any{"current_password": "oldpass123", "new_password": "newpass456"}
			if tc.revoke != nil {
				body["revoke_api_keys"] = tc.revoke
			}
			if rec := putJSONAuth(t, e, "/api/auth/change-password", body, session); rec.Code != http.StatusOK {
				t.Fatalf("change password: status %d: %s", rec.Code, rec.Body)
			}

			for name, key := range map[string]string{"read": readKey, "write": writeKey} {
				if works := keyWorks(t, e, key); works == tc.gone {
					t.Errorf("%s key works = %v after change, want %v", name, works, !tc.gone)
				}
			}
			if !keyWorks(t, e, otherKey) {
				t.Error("another user's key was revoked")
			}
		})
	}
}

// An admin password reset keeps the user's API keys unless asked to revoke
// them, and never touches another user's keys, the admin's included.
func TestAdminResetPassword_RevokeAPIKeys(t *testing.T) {
	for _, tc := range []struct {
		name   string
		revoke any
		gone   bool
	}{
		{"omitted keeps keys", nil, false},
		{"true revokes keys", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			truncateAllTables(t)
			e := newTestEcho(t, testDB, testCfg())
			_, adminTok := setupAdminUser(t, testDB, e, "rp-rk")
			adminKey := createAPIKeyWithScope(t, e, adminTok, "write")
			insertAuthTestUser(t, testDB, "u-rp-rk", "rprk", "oldpassword", true, false)
			userKey := createAPIKeyWithScope(t, e, insertAuthTestSession(t, testDB, "u-rp-rk"), "write")

			body := map[string]any{"new_password": "newpassword456"}
			if tc.revoke != nil {
				body["revoke_api_keys"] = tc.revoke
			}
			if rec := putJSONAuth(t, e, "/api/auth/admin/users/u-rp-rk/password", body, adminTok); rec.Code != http.StatusOK {
				t.Fatalf("reset password: status %d: %s", rec.Code, rec.Body)
			}

			if works := keyWorks(t, e, userKey); works == tc.gone {
				t.Errorf("user's key works = %v after reset, want %v", works, !tc.gone)
			}
			if !keyWorks(t, e, adminKey) {
				t.Error("the admin's own key was revoked")
			}
		})
	}
}
