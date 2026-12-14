package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/uptrace/bun"
	"golang.org/x/crypto/bcrypt"

	"github.com/drzero42/nexorious/internal/api"
	"github.com/drzero42/nexorious/internal/auth"
	"github.com/drzero42/nexorious/internal/config"
	"github.com/drzero42/nexorious/internal/migrate"
	"github.com/drzero42/nexorious/internal/testdb"
)

// ─── Test helpers ────────────────────────────────────────────────────────────

// insertAuthTestUser inserts a user with a real bcrypt hash.
func insertAuthTestUser(t *testing.T, db *bun.DB, id, username, password string, isActive, isAdmin bool) {
	t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte(password), auth.BcryptCost)
	if err != nil {
		t.Fatalf("bcrypt: %v", err)
	}
	_, err = db.ExecContext(context.Background(),
		"INSERT INTO users (id, username, password_hash, is_active, is_admin) VALUES (?, ?, ?, ?, ?)",
		id, username, string(hash), isActive, isAdmin,
	)
	if err != nil {
		t.Fatalf("insertAuthTestUser: %v", err)
	}
}

// insertAuthTestSession inserts a session for userID and returns the raw session ID.
func insertAuthTestSession(t *testing.T, db *bun.DB, userID string) string {
	t.Helper()
	sessionID, err := auth.GenerateSessionID()
	if err != nil {
		t.Fatalf("GenerateSessionID: %v", err)
	}
	_, err = db.ExecContext(context.Background(),
		`INSERT INTO user_sessions (id, user_id, session_id_hash, expires_at)
		 VALUES (gen_random_uuid()::text, ?, ?, now() + interval '30 days')`,
		userID, auth.HashToken(sessionID),
	)
	if err != nil {
		t.Fatalf("insertAuthTestSession: %v", err)
	}
	return sessionID
}

// newTestEcho returns an Echo instance wired with a real db and a ready migrator.
func newTestEcho(t *testing.T, db *bun.DB, cfg *config.Config) http.Handler {
	t.Helper()
	m := migrate.NewMigratorForTest(migrate.AppStateReady)
	return api.New(testEncrypter, cfg, m, db, "", nil, nil, "dev", "unknown", nil)
}

// newTestEchoPool returns an Echo instance wired with a real db, ready
// migrator, and a real River client backed by the shared test container so
// handler tests exercise production-realistic enqueue paths.
func newTestEchoPool(t *testing.T, db *bun.DB, cfg *config.Config) http.Handler {
	t.Helper()
	m := migrate.NewMigratorForTest(migrate.AppStateReady)
	rc := testdb.RiverClient(t, testConnStr)
	return api.New(testEncrypter, cfg, m, db, "", nil, nil, "dev", "unknown", nil, api.WithRiverClient(rc))
}

// testCfg returns a minimal config suitable for api_test tests.
func testCfg() *config.Config {
	return &config.Config{
		DBEncryptionKey:   "test-db-encryption-key-32-bytes!!",
		SessionExpireDays: 30,
		Port:              8000,
	}
}

// postJSON fires a POST request with a JSON body and returns the recorder.
func postJSON(t *testing.T, handler http.Handler, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	b, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

// ─── Login tests ─────────────────────────────────────────────────────────────

func TestHandleLogin_ValidCredentials(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	insertAuthTestUser(t, testDB, "user-001", "alice", "password123", true, false)

	rec := postJSON(t, e, "/api/auth/login", map[string]string{
		"username": "alice",
		"password": "password123",
	})

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body: %s", rec.Code, rec.Body)
	}

	var resp map[string]any
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if _, ok := resp["access_token"]; ok {
		t.Error("response must not contain access_token")
	}
	if resp["id"] == nil || resp["id"] == "" {
		t.Error("response must contain non-empty id")
	}
	if resp["username"] != "alice" {
		t.Errorf("username = %q, want %q", resp["username"], "alice")
	}

	var sessionValue string
	for _, c := range rec.Result().Cookies() {
		if c.Name == "session_id" {
			sessionValue = c.Value
		}
	}
	if sessionValue == "" {
		t.Fatal("no session_id cookie set")
	}

	var count int
	if err := testDB.QueryRowContext(context.Background(),
		"SELECT COUNT(*) FROM user_sessions WHERE user_id = ? AND session_id_hash = ?",
		"user-001", auth.HashToken(sessionValue),
	).Scan(&count); err != nil {
		t.Fatalf("session query: %v", err)
	}
	if count != 1 {
		t.Errorf("session count = %d, want 1", count)
	}
}

func TestHandleLogin_WrongPassword(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	insertAuthTestUser(t, testDB, "user-002", "bob", "correctpassword", true, false)

	rec := postJSON(t, e, "/api/auth/login", map[string]string{
		"username": "bob",
		"password": "wrongpassword",
	})
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", rec.Code)
	}
	assertErrorBody(t, rec, "invalid_credentials", "incorrect username or password", nil)
}

func TestHandleLogin_NonExistentUser(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())

	rec := postJSON(t, e, "/api/auth/login", map[string]string{
		"username": "nobody",
		"password": "irrelevant",
	})
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", rec.Code)
	}
	// The same code as a wrong password, so the answer does not tell whether
	// the username exists.
	assertErrorBody(t, rec, "invalid_credentials", "incorrect username or password", nil)
}

func TestHandleLogin_DisabledUser(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	insertAuthTestUser(t, testDB, "user-003", "carol", "password123", false, false)

	rec := postJSON(t, e, "/api/auth/login", map[string]string{
		"username": "carol",
		"password": "password123",
	})
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", rec.Code)
	}
}

func TestHandleLogin_MissingFields(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())

	rec := postJSON(t, e, "/api/auth/login", map[string]string{"username": "", "password": "pw"})
	if rec.Code != http.StatusBadRequest {
		t.Errorf("missing username: status = %d, want 400", rec.Code)
	}
	rec = postJSON(t, e, "/api/auth/login", map[string]string{"username": "alice", "password": ""})
	if rec.Code != http.StatusBadRequest {
		t.Errorf("missing password: status = %d, want 400", rec.Code)
	}
}

func TestHandleLogin_MalformedJSON(t *testing.T) {
	truncateAllTables(t)
	cfg := testCfg()
	m := migrate.NewMigratorForTest(migrate.AppStateReady)
	e := api.New(testEncrypter, cfg, m, testDB, "", nil, nil, "dev", "unknown", nil)

	req := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader("{not-json"))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", rec.Code)
	}
}

// ─── Logout tests ─────────────────────────────────────────────────────────────

func TestHandleLogout_Valid(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	insertAuthTestUser(t, testDB, "user-020", "ivan", "pw", true, false)
	sessionID := insertAuthTestSession(t, testDB, "user-020")

	rec := sessionRequest(t, e, http.MethodPost, "/api/auth/logout", sessionID)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body: %s", rec.Code, rec.Body)
	}

	var count int
	_ = testDB.QueryRowContext(context.Background(),
		"SELECT COUNT(*) FROM user_sessions WHERE user_id = ?", "user-020",
	).Scan(&count)
	if count != 0 {
		t.Errorf("session count = %d, want 0 after logout", count)
	}

	for _, c := range rec.Result().Cookies() {
		if c.Name == "session_id" && c.MaxAge == 0 {
			return
		}
	}
	t.Error("expected session_id cookie with MaxAge=0")
}

func TestHandleLogout_NoSession(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())

	req := httptest.NewRequest(http.MethodPost, "/api/auth/logout", nil)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401 (no session cookie)", rec.Code)
	}
}

// ─── GetMe tests ─────────────────────────────────────────────────────────────

func TestGetMe_Success(t *testing.T) {
	truncateAllTables(t)
	userID := "user-me-001"
	insertAuthTestUser(t, testDB, userID, "admin", "password123", true, true)

	e := echo.New()
	ah := api.NewAuthHandler(testDB, testCfg())
	req := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	c.Set("user_id", userID)

	if err := ah.HandleGetMe(c); err != nil {
		t.Fatalf("HandleGetMe: %v", err)
	}
	if rec.Code != http.StatusOK {
		t.Errorf("expected 200, got %d: %s", rec.Code, rec.Body)
	}

	raw := rec.Body.Bytes()
	var body struct {
		ID        string `json:"id"`
		Username  string `json:"username"`
		IsAdmin   bool   `json:"is_admin"`
		IsActive  bool   `json:"is_active"`
		CreatedAt string `json:"created_at"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.ID != userID {
		t.Errorf("id mismatch: got %q want %q", body.ID, userID)
	}
	if body.Username != "admin" {
		t.Errorf("username mismatch: got %q want %q", body.Username, "admin")
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatalf("decode map: %v", err)
	}
	if _, ok := fields["preferences"]; ok {
		t.Error("response leaked dropped preferences field")
	}
}

// ─── ChangePassword tests ──────────────────────────────────────────────────

func TestHandleChangePassword_Success(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	insertAuthTestUser(t, testDB, "user-cp-001", "pwduser", "oldpass123", true, false)
	sessionID := insertAuthTestSession(t, testDB, "user-cp-001")

	rec := sessionRequest(t, e, http.MethodPut, "/api/auth/change-password", sessionID, map[string]any{
		"current_password": "oldpass123",
		"new_password":     "newpass456",
	})

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body)
	}

	var hash string
	_ = testDB.QueryRowContext(context.Background(),
		"SELECT password_hash FROM users WHERE id = ?", "user-cp-001",
	).Scan(&hash)
	if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte("newpass456")); err != nil {
		t.Error("new password does not match stored hash")
	}
}

func TestHandleChangePassword_WrongCurrentPassword(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	insertAuthTestUser(t, testDB, "user-cp-002", "pwduser2", "oldpass123", true, false)
	sessionID := insertAuthTestSession(t, testDB, "user-cp-002")

	rec := sessionRequest(t, e, http.MethodPut, "/api/auth/change-password", sessionID, map[string]any{
		"current_password": "wrongpass",
		"new_password":     "newpass456",
	})
	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d: %s", rec.Code, rec.Body)
	}
}

func TestHandleChangePassword_SamePassword(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	insertAuthTestUser(t, testDB, "user-cp-003", "pwduser3", "samepass1", true, false)
	sessionID := insertAuthTestSession(t, testDB, "user-cp-003")

	rec := sessionRequest(t, e, http.MethodPut, "/api/auth/change-password", sessionID, map[string]any{
		"current_password": "samepass1",
		"new_password":     "samepass1",
	})
	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d: %s", rec.Code, rec.Body)
	}
}

func TestHandleChangePassword_TooShort(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	insertAuthTestUser(t, testDB, "user-cp-004", "pwduser4", "oldpass123", true, false)
	sessionID := insertAuthTestSession(t, testDB, "user-cp-004")

	rec := sessionRequest(t, e, http.MethodPut, "/api/auth/change-password", sessionID, map[string]any{
		"current_password": "oldpass123",
		"new_password":     "short",
	})
	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d: %s", rec.Code, rec.Body)
	}
	// The limits travel as params, and the English message is the one the
	// API has always answered with.
	assertErrorBody(t, rec, "password_length", "new password must be at least 8 characters and at most 72 bytes",
		map[string]any{"min": float64(8), "max": float64(72)})
}

func TestHandleChangePassword_TooLong(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	insertAuthTestUser(t, testDB, "user-cp-005", "pwduser5", "oldpass123", true, false)
	sessionID := insertAuthTestSession(t, testDB, "user-cp-005")

	rec := sessionRequest(t, e, http.MethodPut, "/api/auth/change-password", sessionID, map[string]any{
		"current_password": "oldpass123",
		"new_password":     strings.Repeat("a", auth.MaxPasswordLen+1),
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400: %s", rec.Code, rec.Body)
	}
	assertErrorBody(t, rec, "password_length", "new password must be at least 8 characters and at most 72 bytes",
		map[string]any{"min": float64(8), "max": float64(72)})
}

// assertErrorBody fails unless the response body is a coded error with the
// given code, English message and params.
func assertErrorBody(t *testing.T, rec *httptest.ResponseRecorder, code, message string, params map[string]any) {
	t.Helper()
	var body struct {
		Message string         `json:"message"`
		Code    string         `json:"code"`
		Params  map[string]any `json:"params"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("body %q: %v", rec.Body.String(), err)
	}
	if body.Code != code || body.Message != message {
		t.Errorf("body = %s, want code %q and message %q", rec.Body.String(), code, message)
	}
	if !maps.Equal(body.Params, params) {
		t.Errorf("params = %v, want %v", body.Params, params)
	}
}

func TestHandleChangePassword_InvalidatesOtherSessions(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	insertAuthTestUser(t, testDB, "user-cp-005", "pwduser5", "oldpass123", true, false)
	currentSession := insertAuthTestSession(t, testDB, "user-cp-005")
	_ = insertAuthTestSession(t, testDB, "user-cp-005")

	rec := sessionRequest(t, e, http.MethodPut, "/api/auth/change-password", currentSession, map[string]any{
		"current_password": "oldpass123",
		"new_password":     "newpass456",
	})

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body)
	}

	var count int
	_ = testDB.QueryRowContext(context.Background(),
		"SELECT COUNT(*) FROM user_sessions WHERE user_id = ?", "user-cp-005",
	).Scan(&count)
	if count != 1 {
		t.Errorf("session count = %d, want 1 (current session preserved)", count)
	}
}

// ─── CheckUsername tests ───────────────────────────────────────────────────

func TestHandleCheckUsername_Available(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())

	userID := "user-chkusr-001"
	insertAuthTestUser(t, testDB, userID, "existinguser", "password123", true, false)
	sessionID := insertAuthTestSession(t, testDB, userID)

	rec := sessionRequest(t, e, http.MethodGet, "/api/auth/username/check/newname", sessionID)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body)
	}

	var body struct {
		Available bool   `json:"available"`
		Username  string `json:"username"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !body.Available {
		t.Error("expected available=true")
	}
	if body.Username != "newname" {
		t.Errorf("username: got %q want %q", body.Username, "newname")
	}
}

func TestHandleCheckUsername_Taken(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())

	userID := "user-chkusr-002"
	insertAuthTestUser(t, testDB, userID, "takenname", "password123", true, false)
	sessionID := insertAuthTestSession(t, testDB, userID)

	rec := sessionRequest(t, e, http.MethodGet, "/api/auth/username/check/takenname", sessionID)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body)
	}

	var body struct {
		Available bool `json:"available"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.Available {
		t.Error("expected available=false for taken username")
	}
}

func TestHandleCheckUsername_TooShort(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())

	userID := "user-chkusr-003"
	insertAuthTestUser(t, testDB, userID, "someuser", "password123", true, false)
	sessionID := insertAuthTestSession(t, testDB, userID)

	rec := sessionRequest(t, e, http.MethodGet, "/api/auth/username/check/ab", sessionID)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d: %s", rec.Code, rec.Body)
	}
}

func TestHandleCheckUsername_TooLong(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	insertAuthTestUser(t, testDB, "user-chkusr-004", "someuser", "password123", true, false)
	sessionID := insertAuthTestSession(t, testDB, "user-chkusr-004")

	rec := sessionRequest(t, e, http.MethodGet, "/api/auth/username/check/%20"+strings.Repeat("a", 101)+"%20", sessionID)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body)
	}
	assertErrorBody(t, rec, "username_length", "username must be between 3 and 100 characters",
		map[string]any{"min": float64(3), "max": float64(100)})
}

// TestHandleCheckUsername_Trims pins that the availability check looks up
// the name a rename would store: without its surrounding spaces.
func TestHandleCheckUsername_Trims(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	insertAuthTestUser(t, testDB, "user-chkusr-005", "takenname", "password123", true, false)
	sessionID := insertAuthTestSession(t, testDB, "user-chkusr-005")

	rec := sessionRequest(t, e, http.MethodGet, "/api/auth/username/check/%20%20takenname%20", sessionID)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body)
	}
	var body struct {
		Available bool   `json:"available"`
		Username  string `json:"username"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.Available || body.Username != "takenname" {
		t.Errorf("body = %+v, want takenname, not available", body)
	}
}

// ─── ChangeUsername tests ──────────────────────────────────────────────────

func TestHandleChangeUsername_Success(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())

	userID := "user-chusr-001"
	insertAuthTestUser(t, testDB, userID, "oldname", "password123", true, false)
	sessionID := insertAuthTestSession(t, testDB, userID)

	rec := sessionRequest(t, e, http.MethodPut, "/api/auth/username", sessionID, map[string]any{
		"new_username": "newname",
	})

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body)
	}

	var body struct {
		ID       string `json:"id"`
		Username string `json:"username"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.Username != "newname" {
		t.Errorf("username: got %q want %q", body.Username, "newname")
	}
}

func TestHandleChangeUsername_SameAsCurrent(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())

	userID := "user-chusr-002"
	insertAuthTestUser(t, testDB, userID, "samename", "password123", true, false)
	sessionID := insertAuthTestSession(t, testDB, userID)

	rec := sessionRequest(t, e, http.MethodPut, "/api/auth/username", sessionID, map[string]any{
		"new_username": "samename",
	})

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d: %s", rec.Code, rec.Body)
	}
}

func TestHandleChangeUsername_AlreadyTaken(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())

	userID := "user-chusr-003"
	insertAuthTestUser(t, testDB, userID, "myname", "password123", true, false)
	insertAuthTestUser(t, testDB, "user-chusr-004", "othername", "password123", true, false)
	sessionID := insertAuthTestSession(t, testDB, userID)

	rec := sessionRequest(t, e, http.MethodPut, "/api/auth/username", sessionID, map[string]any{
		"new_username": "othername",
	})

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d: %s", rec.Code, rec.Body)
	}
}

func TestHandleChangeUsername_TooShort(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())

	userID := "user-chusr-005"
	insertAuthTestUser(t, testDB, userID, "validname", "password123", true, false)
	sessionID := insertAuthTestSession(t, testDB, userID)

	rec := sessionRequest(t, e, http.MethodPut, "/api/auth/username", sessionID, map[string]any{
		"new_username": "ab",
	})

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d: %s", rec.Code, rec.Body)
	}
}

func TestHandleChangeUsername_TooLong(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	insertAuthTestUser(t, testDB, "user-chusr-006", "validname", "password123", true, false)
	sessionID := insertAuthTestSession(t, testDB, "user-chusr-006")

	rec := sessionRequest(t, e, http.MethodPut, "/api/auth/username", sessionID, map[string]any{
		"new_username": " " + strings.Repeat("a", 101) + " ",
	})

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body)
	}
	assertErrorBody(t, rec, "username_length", "username must be between 3 and 100 characters",
		map[string]any{"min": float64(3), "max": float64(100)})
}

func TestHandleChangeUsername_StoresTrimmed(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	insertAuthTestUser(t, testDB, "user-chusr-007", "oldname", "password123", true, false)
	sessionID := insertAuthTestSession(t, testDB, "user-chusr-007")

	rec := sessionRequest(t, e, http.MethodPut, "/api/auth/username", sessionID, map[string]any{
		"new_username": "  newname\t",
	})

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body)
	}
	var stored string
	if err := testDB.QueryRowContext(context.Background(),
		"SELECT username FROM users WHERE id = ?", "user-chusr-007",
	).Scan(&stored); err != nil {
		t.Fatalf("select username: %v", err)
	}
	if stored != "newname" {
		t.Errorf("stored username = %q, want %q", stored, "newname")
	}
}

// TestHandleChangeUsername_SameAsCurrentWithSpaces pins that the current
// name with surrounding spaces is the same name, refused as unchanged rather
// than stored again.
func TestHandleChangeUsername_SameAsCurrentWithSpaces(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	insertAuthTestUser(t, testDB, "user-chusr-008", "samename", "password123", true, false)
	sessionID := insertAuthTestSession(t, testDB, "user-chusr-008")

	rec := sessionRequest(t, e, http.MethodPut, "/api/auth/username", sessionID, map[string]any{
		"new_username": "  samename ",
	})

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body)
	}
	assertErrorBody(t, rec, "username_unchanged", "new username must be different from current username", nil)
}

// ─── Session management test helpers ──────────────────────────────────────────

// sessionRequest sends method to path with the session cookie token. An
// optional body is sent as JSON: a json.RawMessage as is, anything else
// marshalled.
func sessionRequest(t *testing.T, handler http.Handler, method, path, token string, body ...any) *httptest.ResponseRecorder {
	t.Helper()
	var bodyReader io.Reader
	if len(body) > 0 {
		raw, ok := body[0].(json.RawMessage)
		if !ok {
			var err error
			if raw, err = json.Marshal(body[0]); err != nil {
				t.Fatalf("marshal: %v", err)
			}
		}
		bodyReader = bytes.NewReader(raw)
	}
	req := httptest.NewRequest(method, path, bodyReader)
	if bodyReader != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.AddCookie(&http.Cookie{Name: "session_id", Value: token})
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

// loginNewUser inserts an active user named name (id "u-"+name, password
// "pass123"), logs them in through handler and returns (userID, token).
func loginNewUser(t *testing.T, handler http.Handler, name string, isAdmin bool) (string, string) {
	t.Helper()
	userID := "u-" + name
	insertAuthTestUser(t, testDB, userID, name, "pass123", true, isAdmin)
	return userID, loginAndGetToken(t, handler, name, "pass123")
}

// ─── Session management tests ─────────────────────────────────────────────

func TestHandleListSessions_ReturnsSessions(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	insertAuthTestUser(t, testDB, "user-sess-001", "sesuser", "pw", true, false)
	sessionID := insertAuthTestSession(t, testDB, "user-sess-001")
	_ = insertAuthTestSession(t, testDB, "user-sess-001")

	rec := sessionRequest(t, e, http.MethodGet, "/api/auth/sessions", sessionID)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body: %s", rec.Code, rec.Body)
	}

	var sessions []map[string]any
	if err := json.NewDecoder(rec.Body).Decode(&sessions); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(sessions) != 2 {
		t.Errorf("len(sessions) = %d, want 2", len(sessions))
	}
	currentCount := 0
	for _, s := range sessions {
		if s["is_current"] == true {
			currentCount++
		}
	}
	if currentCount != 1 {
		t.Errorf("is_current count = %d, want 1", currentCount)
	}
}

func TestHandleRevokeSession_DeletesSession(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	insertAuthTestUser(t, testDB, "user-sess-002", "sesuser2", "pw", true, false)
	sessionID := insertAuthTestSession(t, testDB, "user-sess-002")
	otherSession := insertAuthTestSession(t, testDB, "user-sess-002")

	var otherID string
	_ = testDB.QueryRowContext(context.Background(),
		"SELECT id FROM user_sessions WHERE session_id_hash = ?",
		auth.HashToken(otherSession),
	).Scan(&otherID)

	rec := sessionRequest(t, e, http.MethodDelete, "/api/auth/sessions/"+otherID, sessionID)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204; body: %s", rec.Code, rec.Body)
	}

	var count int
	_ = testDB.QueryRowContext(context.Background(),
		"SELECT COUNT(*) FROM user_sessions WHERE user_id = ?", "user-sess-002",
	).Scan(&count)
	if count != 1 {
		t.Errorf("session count = %d, want 1 after revoke", count)
	}
}

func TestHandleRevokeSession_OtherUserForbidden(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	insertAuthTestUser(t, testDB, "user-sess-003", "sesuser3", "pw", true, false)
	insertAuthTestUser(t, testDB, "user-sess-004", "sesuser4", "pw", true, false)
	mySession := insertAuthTestSession(t, testDB, "user-sess-003")
	theirSession := insertAuthTestSession(t, testDB, "user-sess-004")

	var theirID string
	_ = testDB.QueryRowContext(context.Background(),
		"SELECT id FROM user_sessions WHERE session_id_hash = ?",
		auth.HashToken(theirSession),
	).Scan(&theirID)

	rec := sessionRequest(t, e, http.MethodDelete, "/api/auth/sessions/"+theirID, mySession)
	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404 (other user's session)", rec.Code)
	}
}

func TestHandleRevokeAllOtherSessions(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	insertAuthTestUser(t, testDB, "user-sess-010", "sesuser10", "pw", true, false)
	currentSession := insertAuthTestSession(t, testDB, "user-sess-010")
	_ = insertAuthTestSession(t, testDB, "user-sess-010")
	_ = insertAuthTestSession(t, testDB, "user-sess-010")

	rec := sessionRequest(t, e, http.MethodDelete, "/api/auth/sessions", currentSession)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204; body: %s", rec.Code, rec.Body)
	}

	var count int
	_ = testDB.QueryRowContext(context.Background(),
		"SELECT COUNT(*) FROM user_sessions WHERE user_id = ?", "user-sess-010",
	).Scan(&count)
	if count != 1 {
		t.Errorf("session count = %d, want 1 (current session preserved)", count)
	}
}

// ─── API key tests ────────────────────────────────────────────────────────────

// A body that cannot be read is answered as one, not as a missing name: the
// SPA would otherwise show "Enter a name." for a request it built wrongly.
func TestHandleCreateAPIKey_BodyErrors(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	insertAuthTestUser(t, testDB, "user-key-bad", "keybad", "pw", true, false)
	sessionID := insertAuthTestSession(t, testDB, "user-key-bad")

	tests := []struct {
		name    string
		body    map[string]any
		code    string
		message string
	}{
		{"unreadable body", map[string]any{"name": 42}, "invalid_body", "invalid request body"},
		{"missing name", map[string]any{"scopes": "read"}, "name_required", "name is required"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := sessionRequest(t, e, http.MethodPost, "/api/auth/api-keys", sessionID, tt.body)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400; body: %s", rec.Code, rec.Body)
			}
			assertErrorBody(t, rec, tt.code, tt.message, nil)
		})
	}
}

func TestHandleCreateAPIKey_ReturnsRawKey(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	insertAuthTestUser(t, testDB, "user-key-001", "keyuser", "pw", true, false)
	sessionID := insertAuthTestSession(t, testDB, "user-key-001")

	rec := sessionRequest(t, e, http.MethodPost, "/api/auth/api-keys", sessionID, map[string]any{
		"name": "my-cli-key",
	})

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body: %s", rec.Code, rec.Body)
	}

	var resp map[string]any
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	rawKey, _ := resp["key"].(string)
	if !strings.HasPrefix(rawKey, "nxr_") {
		t.Errorf("key = %q, want prefix nxr_", rawKey)
	}
	if resp["id"] == nil || resp["id"] == "" {
		t.Error("response must contain id")
	}

	var count int
	_ = testDB.QueryRowContext(context.Background(),
		"SELECT COUNT(*) FROM api_keys WHERE user_id = ? AND key_hash = ?",
		"user-key-001", auth.HashToken(rawKey),
	).Scan(&count)
	if count != 1 {
		t.Errorf("api_keys count = %d, want 1", count)
	}
}

func TestHandleListAPIKeys_HidesRawKey(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	insertAuthTestUser(t, testDB, "user-key-002", "keyuser2", "pw", true, false)
	sessionID := insertAuthTestSession(t, testDB, "user-key-002")

	sessionRequest(t, e, http.MethodPost, "/api/auth/api-keys", sessionID, map[string]any{"name": "test-key"})

	rec := sessionRequest(t, e, http.MethodGet, "/api/auth/api-keys", sessionID)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body: %s", rec.Code, rec.Body)
	}

	var keys []map[string]any
	if err := json.NewDecoder(rec.Body).Decode(&keys); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(keys) != 1 {
		t.Errorf("len(keys) = %d, want 1", len(keys))
	}
	if _, ok := keys[0]["key"]; ok {
		t.Error("list must not include raw key")
	}
	if _, ok := keys[0]["key_hash"]; ok {
		t.Error("list must not include key_hash")
	}
}

func TestHandleRevokeAPIKey(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	insertAuthTestUser(t, testDB, "user-key-003", "keyuser3", "pw", true, false)
	sessionID := insertAuthTestSession(t, testDB, "user-key-003")

	createRec := sessionRequest(t, e, http.MethodPost, "/api/auth/api-keys", sessionID, map[string]any{"name": "revoke-me"})
	var createResp map[string]any
	_ = json.NewDecoder(createRec.Body).Decode(&createResp)
	keyID, _ := createResp["id"].(string)

	rec := sessionRequest(t, e, http.MethodDelete, "/api/auth/api-keys/"+keyID, sessionID)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204; body: %s", rec.Code, rec.Body)
	}

	var revokedAt *time.Time
	_ = testDB.QueryRowContext(context.Background(),
		"SELECT revoked_at FROM api_keys WHERE id = ?", keyID,
	).Scan(&revokedAt)
	if revokedAt == nil {
		t.Error("revoked_at is nil, want a timestamp")
	}
}

func TestAPIKeyAuth_BearerToken(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	insertAuthTestUser(t, testDB, "user-key-010", "keyuser10", "pw", true, false)
	sessionID := insertAuthTestSession(t, testDB, "user-key-010")

	createRec := sessionRequest(t, e, http.MethodPost, "/api/auth/api-keys", sessionID, map[string]any{"name": "bearer-test"})
	var createResp map[string]any
	_ = json.NewDecoder(createRec.Body).Decode(&createResp)
	rawKey, _ := createResp["key"].(string)

	req := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
	req.Header.Set("Authorization", "Bearer "+rawKey)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("API key auth: status = %d, want 200; body: %s", rec.Code, rec.Body)
	}
}

// ─── API key scope enforcement (issue #1049) ───────────────────────────────

// createAPIKeyWithScope creates a key with the given scope via the real
// endpoint and returns the raw key value.
func createAPIKeyWithScope(t *testing.T, e http.Handler, sessionID, scope string) string {
	t.Helper()
	rec := sessionRequest(t, e, http.MethodPost, "/api/auth/api-keys", sessionID, map[string]any{
		"name":   "key-" + scope,
		"scopes": scope,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("create %s key: status = %d; body: %s", scope, rec.Code, rec.Body)
	}
	var resp map[string]any
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("decode create-key resp: %v", err)
	}
	key, _ := resp["key"].(string)
	if key == "" {
		t.Fatalf("create %s key: empty key in response", scope)
	}
	return key
}

// bearerReq fires a request authenticated with a Bearer API key and an optional
// JSON body, returning the recorder.
func bearerReq(t *testing.T, e http.Handler, method, path string, body any, key string) *httptest.ResponseRecorder {
	t.Helper()
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		r = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, path, r)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Authorization", "Bearer "+key)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	return rec
}

func TestAPIKeyScope_ReadKeyBlockedOnWrite(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	insertAuthTestUser(t, testDB, "scope-u1", "scopeu1", "pw", true, false)
	sessionID := insertAuthTestSession(t, testDB, "scope-u1")
	readKey := createAPIKeyWithScope(t, e, sessionID, "read")

	rec := bearerReq(t, e, http.MethodPost, "/api/tags", map[string]any{"name": "blocked"}, readKey)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("read key POST /api/tags: status = %d, want 403; body: %s", rec.Code, rec.Body)
	}

	// The write must not have happened.
	var count int
	_ = testDB.QueryRowContext(context.Background(),
		"SELECT COUNT(*) FROM tags WHERE user_id = ?", "scope-u1",
	).Scan(&count)
	if count != 0 {
		t.Errorf("tags created by read key = %d, want 0", count)
	}
}

func TestAPIKeyScope_ReadKeyAllowedOnGet(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	insertAuthTestUser(t, testDB, "scope-u2", "scopeu2", "pw", true, false)
	sessionID := insertAuthTestSession(t, testDB, "scope-u2")
	readKey := createAPIKeyWithScope(t, e, sessionID, "read")

	rec := bearerReq(t, e, http.MethodGet, "/api/tags", nil, readKey)
	if rec.Code != http.StatusOK {
		t.Fatalf("read key GET /api/tags: status = %d, want 200; body: %s", rec.Code, rec.Body)
	}
}

func TestAPIKeyScope_WriteKeyAllowedOnWrite(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	insertAuthTestUser(t, testDB, "scope-u3", "scopeu3", "pw", true, false)
	sessionID := insertAuthTestSession(t, testDB, "scope-u3")
	writeKey := createAPIKeyWithScope(t, e, sessionID, "write")

	rec := bearerReq(t, e, http.MethodPost, "/api/tags", map[string]any{"name": "allowed"}, writeKey)
	if rec.Code == http.StatusForbidden {
		t.Fatalf("write key POST /api/tags: got 403, want success; body: %s", rec.Body)
	}
}

func TestAPIKeyScope_DefaultScopeIsWrite(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	insertAuthTestUser(t, testDB, "scope-u4", "scopeu4", "pw", true, false)
	sessionID := insertAuthTestSession(t, testDB, "scope-u4")
	// Omit "scopes" entirely → server defaults to "write".
	rec := sessionRequest(t, e, http.MethodPost, "/api/auth/api-keys", sessionID, map[string]any{"name": "default-key"})
	var resp map[string]any
	_ = json.NewDecoder(rec.Body).Decode(&resp)
	key, _ := resp["key"].(string)

	w := bearerReq(t, e, http.MethodPost, "/api/tags", map[string]any{"name": "ok"}, key)
	if w.Code == http.StatusForbidden {
		t.Fatalf("default-scope key POST /api/tags: got 403, want success; body: %s", w.Body)
	}
}

func TestAPIKeyScope_ReadKeyAllowedOnAllowlistedSearch(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	insertAuthTestUser(t, testDB, "scope-u5", "scopeu5", "pw", true, false)
	sessionID := insertAuthTestSession(t, testDB, "scope-u5")
	readKey := createAPIKeyWithScope(t, e, sessionID, "read")
	writeKey := createAPIKeyWithScope(t, e, sessionID, "write")

	// POST /api/games/search/igdb is allowlisted: a read key must pass the scope
	// gate exactly like a write key. The handler's own status (IGDB is not
	// configured in this test) is irrelevant — what matters is that the read key
	// is NOT rejected by the scope gate, i.e. it behaves identically to a write key.
	body := map[string]any{"query": "zelda"}
	readRec := bearerReq(t, e, http.MethodPost, "/api/games/search/igdb", body, readKey)
	writeRec := bearerReq(t, e, http.MethodPost, "/api/games/search/igdb", body, writeKey)
	if readRec.Code == http.StatusForbidden {
		t.Fatalf("read key on allowlisted search: got 403, want not-forbidden; body: %s", readRec.Body)
	}
	if readRec.Code != writeRec.Code {
		t.Errorf("allowlisted search: read key status %d != write key status %d", readRec.Code, writeRec.Code)
	}
}

func TestAPIKeyScope_ReadKeyBlockedOnUpload(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	insertAuthTestUser(t, testDB, "scope-u6", "scopeu6", "pw", true, false)
	sessionID := insertAuthTestSession(t, testDB, "scope-u6")
	readKey := createAPIKeyWithScope(t, e, sessionID, "read")

	// csv/inspect is a POST but is intentionally NOT allowlisted (it requires a
	// file upload). The scope gate fires before any body parsing, so a bodyless
	// POST is enough to assert the rejection.
	rec := bearerReq(t, e, http.MethodPost, "/api/import/csv/inspect", nil, readKey)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("read key POST /api/import/csv/inspect: status = %d, want 403; body: %s", rec.Code, rec.Body)
	}
}

func TestAPIKeyScope_SessionCookieImpliesWrite(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	insertAuthTestUser(t, testDB, "scope-u7", "scopeu7", "pw", true, false)
	sessionID := insertAuthTestSession(t, testDB, "scope-u7")

	rec := sessionRequest(t, e, http.MethodPost, "/api/tags", sessionID, map[string]any{"name": "session-write"})
	if rec.Code == http.StatusForbidden {
		t.Fatalf("session cookie POST /api/tags: got 403, want success; body: %s", rec.Body)
	}
}

func TestAPIKeyScope_AdminReadKeyBlockedOnAdminWrite(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	insertAuthTestUser(t, testDB, "scope-admin1", "scopeadmin1", "pw", true, true) // admin
	sessionID := insertAuthTestSession(t, testDB, "scope-admin1")
	readKey := createAPIKeyWithScope(t, e, sessionID, "read")

	// Admin user's READ key on an admin WRITE endpoint → 403 from the scope gate
	// (which runs before AdminMiddleware). Body is irrelevant.
	rec := bearerReq(t, e, http.MethodPut, "/api/admin/backups/config", map[string]any{}, readKey)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("admin read key PUT admin config: status = %d, want 403; body: %s", rec.Code, rec.Body)
	}
}

func TestAPIKeyScope_AdminReadKeyAllowedOnAdminGet(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	insertAuthTestUser(t, testDB, "scope-admin2", "scopeadmin2", "pw", true, true) // admin
	sessionID := insertAuthTestSession(t, testDB, "scope-admin2")
	readKey := createAPIKeyWithScope(t, e, sessionID, "read")

	// Admin's read key on an admin GET → allowed (GET passes scope; admin passes).
	rec := bearerReq(t, e, http.MethodGet, "/api/admin/events", nil, readKey)
	if rec.Code != http.StatusOK {
		t.Fatalf("admin read key GET /api/admin/events: status = %d, want 200; body: %s", rec.Code, rec.Body)
	}
}

func TestAPIKeyScope_NonAdminKeyBlockedOnAdminGet(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	insertAuthTestUser(t, testDB, "scope-nonadmin", "scopenonadmin", "pw", true, false) // not admin
	sessionID := insertAuthTestSession(t, testDB, "scope-nonadmin")
	writeKey := createAPIKeyWithScope(t, e, sessionID, "write")

	// Even a WRITE key from a non-admin must be blocked by the admin gate
	// (admin-guarding is unchanged and auth-method-agnostic).
	rec := bearerReq(t, e, http.MethodGet, "/api/admin/events", nil, writeKey)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("non-admin write key GET /api/admin/events: status = %d, want 403; body: %s", rec.Code, rec.Body)
	}
}

// createAPIKeyWithScopeAndID is createAPIKeyWithScope that also returns the
// key's server-side id.
func createAPIKeyWithScopeAndID(t *testing.T, e http.Handler, sessionID, scope string) (id, key string) {
	t.Helper()
	rec := sessionRequest(t, e, http.MethodPost, "/api/auth/api-keys", sessionID, map[string]any{
		"name":   "key-" + scope,
		"scopes": scope,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("create %s key: status = %d; body: %s", scope, rec.Code, rec.Body)
	}
	var resp struct {
		ID  string `json:"id"`
		Key string `json:"key"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("decode create-key resp: %v", err)
	}
	if resp.ID == "" || resp.Key == "" {
		t.Fatalf("create %s key: empty id or key in response", scope)
	}
	return resp.ID, resp.Key
}

// apiKeyRevoked reports whether the key with the given id is revoked.
func apiKeyRevoked(t *testing.T, id string) bool {
	t.Helper()
	var revoked bool
	if err := testDB.QueryRowContext(context.Background(),
		"SELECT revoked_at IS NOT NULL FROM api_keys WHERE id = ?", id,
	).Scan(&revoked); err != nil {
		t.Fatalf("read api key %s: %v", id, err)
	}
	return revoked
}

// A read key may revoke itself (nexctl account logout on a read profile, #1286):
// revoking only removes access, so it is exempt from the read-scope DELETE ban.
func TestAPIKeyScope_ReadKeyMayRevokeItself(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	insertAuthTestUser(t, testDB, "scope-self", "scopeself", "pw", true, false)
	sessionID := insertAuthTestSession(t, testDB, "scope-self")
	readID, readKey := createAPIKeyWithScopeAndID(t, e, sessionID, "read")

	rec := bearerReq(t, e, http.MethodDelete, "/api/auth/api-keys/"+readID, nil, readKey)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("read key revoking itself: status = %d, want 204; body: %s", rec.Code, rec.Body)
	}
	if !apiKeyRevoked(t, readID) {
		t.Error("read key not revoked after self-revoke")
	}
}

// The self-revoke exemption covers only the key's own id: a read key must not
// revoke any other key, even one of the same user.
func TestAPIKeyScope_ReadKeyCannotRevokeOtherKey(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	insertAuthTestUser(t, testDB, "scope-other", "scopeother", "pw", true, false)
	sessionID := insertAuthTestSession(t, testDB, "scope-other")
	_, readKey := createAPIKeyWithScopeAndID(t, e, sessionID, "read")
	writeID, _ := createAPIKeyWithScopeAndID(t, e, sessionID, "write")

	rec := bearerReq(t, e, http.MethodDelete, "/api/auth/api-keys/"+writeID, nil, readKey)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("read key revoking another key: status = %d, want 403; body: %s", rec.Code, rec.Body)
	}
	if apiKeyRevoked(t, writeID) {
		t.Error("other key revoked by a read key")
	}
}

// A write key keeps revoking any of the user's keys.
func TestAPIKeyScope_WriteKeyMayRevokeOtherKey(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	insertAuthTestUser(t, testDB, "scope-wrev", "scopewrev", "pw", true, false)
	sessionID := insertAuthTestSession(t, testDB, "scope-wrev")
	readID, _ := createAPIKeyWithScopeAndID(t, e, sessionID, "read")
	_, writeKey := createAPIKeyWithScopeAndID(t, e, sessionID, "write")

	rec := bearerReq(t, e, http.MethodDelete, "/api/auth/api-keys/"+readID, nil, writeKey)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("write key revoking another key: status = %d, want 204; body: %s", rec.Code, rec.Body)
	}
	if !apiKeyRevoked(t, readID) {
		t.Error("read key not revoked by write key")
	}
}
