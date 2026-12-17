package api_test

import (
	"bytes"
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/drzero42/nexorious/internal/api"
	"github.com/drzero42/nexorious/internal/migrate"
	"github.com/drzero42/nexorious/internal/notify"
)

const firefoxOnLinuxUA = "Mozilla/5.0 (X11; Linux x86_64; rv:133.0) Gecko/20100101 Firefox/133.0"

// fakePushSender records pushes and fails each with err.
type fakePushSender struct {
	mu   sync.Mutex
	sent []notify.PushMessage
	err  error
}

func (f *fakePushSender) Push(_ context.Context, _ notify.PushSubscription, msg notify.PushMessage) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, msg)
	return f.err
}

func newPushTestEcho(t *testing.T, push notify.PushSender) http.Handler {
	t.Helper()
	m := migrate.NewMigratorForTest(migrate.AppStateReady)
	return api.New(testEncrypter, testCfg(), m, testDB, "", nil, nil, "dev", "unknown", nil, api.WithPushSender(push))
}

// pushRequest sends a request as the session's user, with userAgent.
func pushRequest(t *testing.T, h http.Handler, method, path, session, userAgent string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var raw []byte
	if body != nil {
		var err error
		if raw, err = json.Marshal(body); err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", userAgent)
	req.AddCookie(&http.Cookie{Name: "session_id", Value: session})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// browserSubscription is the body a browser's subscription is posted as.
func browserSubscription(t *testing.T, endpoint string) map[string]any {
	t.Helper()
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return map[string]any{
		"endpoint": endpoint,
		"keys": map[string]string{
			"p256dh": base64.RawURLEncoding.EncodeToString(key.PublicKey().Bytes()),
			"auth":   base64.RawURLEncoding.EncodeToString(make([]byte, 16)),
		},
	}
}

type pushChannelJSON struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func listPushChannels(t *testing.T, h http.Handler, session string) []map[string]any {
	t.Helper()
	rec := pushRequest(t, h, http.MethodGet, "/api/notifications/push/channels", session, firefoxOnLinuxUA, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("list: %d %s", rec.Code, rec.Body)
	}
	var out []map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func subscribeBrowser(t *testing.T, h http.Handler, session, userAgent, endpoint string) pushChannelJSON {
	t.Helper()
	rec := pushRequest(t, h, http.MethodPost, "/api/notifications/push/channels", session, userAgent, browserSubscription(t, endpoint))
	if rec.Code != http.StatusOK {
		t.Fatalf("subscribe: %d %s", rec.Code, rec.Body)
	}
	var ch pushChannelJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &ch); err != nil {
		t.Fatal(err)
	}
	return ch
}

func TestSubscribePushNamesTheBrowserAndDoesNotDuplicate(t *testing.T) {
	truncateAllTables(t)
	h := newPushTestEcho(t, &fakePushSender{})
	insertAuthTestUser(t, testDB, "u-push", "push", "pw", true, false)
	session := insertAuthTestSession(t, testDB, "u-push")

	first := subscribeBrowser(t, h, session, firefoxOnLinuxUA, "https://push.example.com/a")
	if first.Name != "Firefox on Linux" {
		t.Fatalf("name = %q, want Firefox on Linux", first.Name)
	}
	again := subscribeBrowser(t, h, session, firefoxOnLinuxUA, "https://push.example.com/a")
	if again.ID != first.ID {
		t.Fatalf("resubscribe made channel %s, want %s", again.ID, first.ID)
	}

	list := listPushChannels(t, h, session)
	if len(list) != 1 {
		t.Fatalf("channels = %d, want 1", len(list))
	}
	for _, secret := range []string{"endpoint", "p256dh", "auth", "keys"} {
		if _, ok := list[0][secret]; ok {
			t.Errorf("list exposes %q", secret)
		}
	}
}

func TestSubscribePushDeviceNames(t *testing.T) {
	truncateAllTables(t)
	h := newPushTestEcho(t, &fakePushSender{})
	insertAuthTestUser(t, testDB, "u-push", "push", "pw", true, false)
	session := insertAuthTestSession(t, testDB, "u-push")

	cases := map[string]string{
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36":                         "Chrome on Windows",
		"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36 Edg/131.0.0.0":     "Edge on macOS",
		"Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.1 Mobile/15E148 Safari/604.1": "Safari on iPhone",
		"Mozilla/5.0 (Linux; Android 15; Pixel 9) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Mobile Safari/537.36":                   "Chrome on Android",
		"Mozilla/5.0 (Android 15; Mobile; rv:133.0) Gecko/133.0 Firefox/133.0":                                                                    "Firefox on Android",
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36 OPR/115.0.0.0":           "Opera on Windows",
		"curl/8.0":         "Browser",
		"":                 "Browser",
		"Firefox/1 X11; ;": "Firefox",
	}
	i := 0
	for ua, want := range cases {
		i++
		ch := subscribeBrowser(t, h, session, ua, "https://push.example.com/"+string(rune('a'+i)))
		if ch.Name != want {
			t.Errorf("%q: name = %q, want %q", ua, ch.Name, want)
		}
	}
}

func TestSubscribePushRejectsInvalidSubscription(t *testing.T) {
	truncateAllTables(t)
	h := newPushTestEcho(t, &fakePushSender{})
	insertAuthTestUser(t, testDB, "u-push", "push", "pw", true, false)
	session := insertAuthTestSession(t, testDB, "u-push")

	rec := pushRequest(t, h, http.MethodPost, "/api/notifications/push/channels", session, firefoxOnLinuxUA,
		browserSubscription(t, "http://push.example.com/a"))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400: %s", rec.Code, rec.Body)
	}
}

func TestPushKeyIsStable(t *testing.T) {
	truncateAllTables(t)
	h := newPushTestEcho(t, &fakePushSender{})
	insertAuthTestUser(t, testDB, "u-push", "push", "pw", true, false)
	session := insertAuthTestSession(t, testDB, "u-push")

	keys := make([]string, 2)
	for i := range keys {
		rec := pushRequest(t, h, http.MethodGet, "/api/notifications/push/key", session, firefoxOnLinuxUA, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("key: %d %s", rec.Code, rec.Body)
		}
		var body struct {
			PublicKey string `json:"public_key"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		keys[i] = body.PublicKey
	}
	if keys[0] == "" || keys[0] != keys[1] {
		t.Fatalf("keys = %q, want one non-empty key", keys)
	}
}

func TestTestPushChannelSendsTheTestNotification(t *testing.T) {
	truncateAllTables(t)
	push := &fakePushSender{}
	h := newPushTestEcho(t, push)
	insertAuthTestUser(t, testDB, "u-push", "push", "pw", true, false)
	session := insertAuthTestSession(t, testDB, "u-push")
	ch := subscribeBrowser(t, h, session, firefoxOnLinuxUA, "https://push.example.com/a")

	rec := pushRequest(t, h, http.MethodPost, "/api/notifications/push/channels/"+ch.ID+"/test?lang=es", session, firefoxOnLinuxUA, nil)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("test: %d %s", rec.Code, rec.Body)
	}
	title, body := notify.TestNotification("es")
	want := notify.PushMessage{Title: title, Body: body, URL: "/profile#notifications"}
	if len(push.sent) != 1 || push.sent[0] != want {
		t.Fatalf("sent = %+v, want %+v", push.sent, want)
	}
}

func TestTestPushChannelGoneDeletesIt(t *testing.T) {
	truncateAllTables(t)
	h := newPushTestEcho(t, &fakePushSender{err: notify.ErrPushGone})
	insertAuthTestUser(t, testDB, "u-push", "push", "pw", true, false)
	session := insertAuthTestSession(t, testDB, "u-push")
	ch := subscribeBrowser(t, h, session, firefoxOnLinuxUA, "https://push.example.com/a")

	rec := pushRequest(t, h, http.MethodPost, "/api/notifications/push/channels/"+ch.ID+"/test", session, firefoxOnLinuxUA, nil)
	if rec.Code != http.StatusGone {
		t.Fatalf("status = %d, want 410: %s", rec.Code, rec.Body)
	}
	if n := len(listPushChannels(t, h, session)); n != 0 {
		t.Fatalf("channels = %d, want 0", n)
	}
}

func TestRenameAndDeletePushChannelOwnOnly(t *testing.T) {
	truncateAllTables(t)
	h := newPushTestEcho(t, &fakePushSender{})
	insertAuthTestUser(t, testDB, "u-a", "alice", "pw", true, false)
	insertAuthTestUser(t, testDB, "u-b", "bob", "pw", true, false)
	alice := insertAuthTestSession(t, testDB, "u-a")
	bob := insertAuthTestSession(t, testDB, "u-b")
	ch := subscribeBrowser(t, h, alice, firefoxOnLinuxUA, "https://push.example.com/a")

	path := "/api/notifications/push/channels/" + ch.ID
	if rec := pushRequest(t, h, http.MethodPatch, path, bob, "", map[string]string{"name": "x"}); rec.Code != http.StatusNotFound {
		t.Fatalf("bob renaming: %d", rec.Code)
	}
	if rec := pushRequest(t, h, http.MethodDelete, path, bob, "", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("bob deleting: %d", rec.Code)
	}
	rec := pushRequest(t, h, http.MethodPatch, path, alice, "", map[string]string{"name": "  Work laptop "})
	if rec.Code != http.StatusOK {
		t.Fatalf("rename: %d %s", rec.Code, rec.Body)
	}
	if got := listPushChannels(t, h, alice)[0]["name"]; got != "Work laptop" {
		t.Fatalf("name = %v, want Work laptop", got)
	}
	if rec := pushRequest(t, h, http.MethodDelete, path, alice, "", nil); rec.Code != http.StatusNoContent {
		t.Fatalf("delete: %d", rec.Code)
	}
	if n := len(listPushChannels(t, h, alice)); n != 0 {
		t.Fatalf("channels = %d, want 0", n)
	}
}

func TestLogoutDeletesThisBrowsersPushChannel(t *testing.T) {
	truncateAllTables(t)
	h := newPushTestEcho(t, &fakePushSender{})
	insertAuthTestUser(t, testDB, "u-a", "alice", "pw", true, false)
	insertAuthTestUser(t, testDB, "u-b", "bob", "pw", true, false)
	alice := insertAuthTestSession(t, testDB, "u-a")
	aliceOther := insertAuthTestSession(t, testDB, "u-a")
	bob := insertAuthTestSession(t, testDB, "u-b")
	subscribeBrowser(t, h, alice, firefoxOnLinuxUA, "https://push.example.com/this")
	subscribeBrowser(t, h, alice, firefoxOnLinuxUA, "https://push.example.com/other")
	subscribeBrowser(t, h, bob, firefoxOnLinuxUA, "https://push.example.com/bob")

	// Alice cannot remove Bob's browser by naming its endpoint.
	rec := pushRequest(t, h, http.MethodPost, "/api/auth/logout", alice, "", map[string]string{"push_endpoint": "https://push.example.com/bob"})
	if rec.Code != http.StatusOK {
		t.Fatalf("logout: %d %s", rec.Code, rec.Body)
	}
	if n := len(listPushChannels(t, h, bob)); n != 1 {
		t.Fatalf("bob's channels = %d, want 1", n)
	}

	rec = pushRequest(t, h, http.MethodPost, "/api/auth/logout", aliceOther, "", map[string]string{"push_endpoint": "https://push.example.com/this"})
	if rec.Code != http.StatusOK {
		t.Fatalf("logout: %d %s", rec.Code, rec.Body)
	}
	var left []string
	if err := testDB.NewRaw(`SELECT endpoint FROM push_channels WHERE user_id = 'u-a'`).Scan(context.Background(), &left); err != nil {
		t.Fatal(err)
	}
	if len(left) != 1 || left[0] != "https://push.example.com/other" {
		t.Fatalf("alice's channels left = %v, want only the other browser", left)
	}
}

func TestDeletingAUserDeletesTheirPushChannels(t *testing.T) {
	truncateAllTables(t)
	h := newPushTestEcho(t, &fakePushSender{})
	insertAuthTestUser(t, testDB, "u-a", "alice", "pw", true, false)
	alice := insertAuthTestSession(t, testDB, "u-a")
	subscribeBrowser(t, h, alice, firefoxOnLinuxUA, "https://push.example.com/a")

	if _, err := testDB.NewRaw(`DELETE FROM users WHERE id = 'u-a'`).Exec(context.Background()); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := testDB.NewRaw(`SELECT count(*) FROM push_channels`).Scan(context.Background(), &n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("push channels = %d, want 0", n)
	}
}
