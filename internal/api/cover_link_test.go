package api_test

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image/color"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/drzero42/nexorious/internal/logging"
)

type coverLinkJSON struct {
	UploadURL string    `json:"upload_url"`
	ExpiresAt time.Time `json:"expires_at"`
}

// link makes an upload link for ug-cover and returns its path.
func (s *coverServer) link(t *testing.T) string {
	t.Helper()
	got := decodeJSON[coverLinkJSON](t, s.do(t, s.token, http.MethodPost, "/api/user-games/ug-cover/cover/upload-link", "", nil), http.StatusOK)
	if left := time.Until(got.ExpiresAt); left < 9*time.Minute || left > 10*time.Minute {
		t.Errorf("the link works for %s, want about 10 minutes", left)
	}
	u, err := url.Parse(got.UploadURL)
	if err != nil {
		t.Fatal(err)
	}
	return u.Path
}

// uploadTo sends an image to a link, signed in as nobody.
func (s *coverServer) uploadTo(t *testing.T, path string, file []byte) *httptest.ResponseRecorder {
	t.Helper()
	body, contentType := multipartFile(t, file)
	return s.do(t, "", http.MethodPost, path, contentType, body)
}

func coverToken(claims string) string {
	enc := base64.RawURLEncoding
	return enc.EncodeToString([]byte(claims)) + "." +
		enc.EncodeToString(testEncrypter.Sign("cover-upload-link", []byte(claims)))
}

func TestCoverLink_SetsTheCoverOfItsGameOnly(t *testing.T) {
	s := newCoverServer(t, igdbCover)
	second := insertTestGame(t, testDB, "Second Game")
	insertTestUserGame(t, testDB, "ug-second", "u-cover", int(second))

	link := s.link(t)
	if rec := s.uploadTo(t, link, solidPNG(t, color.White)); rec.Code != http.StatusOK {
		t.Fatalf("upload = %d: %s", rec.Code, rec.Body)
	}
	if got := s.get(t); got.CoverSource != "custom" {
		t.Errorf("cover = %+v, want custom", got)
	}
	other := decodeJSON[gameCoverJSON](t, s.do(t, s.token, http.MethodGet, "/api/user-games/ug-second", "", nil), http.StatusOK)
	if other.CoverSource != "none" {
		t.Errorf("the link changed another game's cover: %+v", other)
	}

	// The same checks as any other upload.
	assertCode(t, s.uploadTo(t, link, []byte("<html>")), "unsupported_cover_image")
	assertCode(t, s.uploadTo(t, link, make([]byte, 10<<20+1)), "file_too_large")
}

func TestCoverLink_Refused(t *testing.T) {
	s := newCoverServer(t, igdbCover)
	second := insertTestGame(t, testDB, "Second Game")
	insertTestUserGame(t, testDB, "ug-second", "u-cover", int(second))
	img := solidPNG(t, color.White)

	link := s.link(t)
	_, sig, _ := strings.Cut(link, ".")
	claims := func(game string, expires time.Time) string {
		return fmt.Sprintf(`{"u":"u-cover","g":%q,"e":%d}`, game, expires.Unix())
	}
	later := time.Now().Add(time.Minute)
	prefix := "/api/cover-uploads/"
	encode := base64.RawURLEncoding.EncodeToString

	// The token this test makes itself is one the server takes, so the expired
	// one below is refused for its age.
	if rec := s.uploadTo(t, prefix+coverToken(claims("ug-second", later)), img); rec.Code != http.StatusOK {
		t.Fatalf("a valid token = %d: %s", rec.Code, rec.Body)
	}
	for name, path := range map[string]string{
		"expired":              prefix + coverToken(claims("ug-cover", time.Now().Add(-time.Second))),
		"for another game":     prefix + encode([]byte(claims("ug-second", later))) + "." + sig,
		"altered signature":    link[:len(link)-4] + "AAAA",
		"no signature":         prefix + encode([]byte(claims("ug-cover", later))),
		"empty signature":      prefix + encode([]byte(claims("ug-cover", later))) + ".",
		"not a token":          prefix + "x",
		"for another purpose":  prefix + encode([]byte(claims("ug-cover", later))) + "." + encode(testEncrypter.Sign("other", []byte(claims("ug-cover", later)))),
		"a user who isn't one": prefix + coverToken(fmt.Sprintf(`{"u":"nobody","g":"ug-cover","e":%d}`, later.Unix())),
	} {
		rec := s.uploadTo(t, path, img)
		if rec.Code != http.StatusForbidden {
			t.Errorf("%s: status = %d, want 403", name, rec.Code)
			continue
		}
		assertCode(t, rec, "cover_link_invalid")
	}

	// A user disabled since.
	if _, err := testDB.ExecContext(t.Context(), `UPDATE users SET is_active = false WHERE id = 'u-cover'`); err != nil {
		t.Fatal(err)
	}
	if rec := s.uploadTo(t, link, img); rec.Code != http.StatusForbidden {
		t.Errorf("a disabled user's link = %d, want 403", rec.Code)
	}
	if _, err := testDB.ExecContext(t.Context(), `UPDATE users SET is_active = true WHERE id = 'u-cover'`); err != nil {
		t.Fatal(err)
	}
	if got := s.get(t); got.CoverSource != "igdb" {
		t.Errorf("a refused link set the cover: %+v", got)
	}

	// A game removed since.
	if _, err := testDB.ExecContext(t.Context(), `DELETE FROM user_games WHERE id = 'ug-cover'`); err != nil {
		t.Fatal(err)
	}
	if rec := s.uploadTo(t, link, img); rec.Code != http.StatusNotFound {
		t.Errorf("a removed game's link = %d, want 404", rec.Code)
	}
}

func TestCoverLink_MadeOnlyByTheOwnerWithAWriteKey(t *testing.T) {
	s := newCoverServer(t, igdbCover)
	insertAuthTestUser(t, testDB, "u-other", "otheruser", "pass123", true, true)
	other := loginAndGetToken(t, s, "otheruser", "pass123")
	const path = "/api/user-games/ug-cover/cover/upload-link"
	if rec := s.do(t, other, http.MethodPost, path, "", nil); rec.Code != http.StatusNotFound {
		t.Errorf("another user = %d, want 404", rec.Code)
	}
	if rec := s.do(t, "", http.MethodPost, path, "", nil); rec.Code != http.StatusUnauthorized {
		t.Errorf("nobody = %d, want 401", rec.Code)
	}
	req := httptest.NewRequest(http.MethodPost, path, nil)
	req.Header.Set("Authorization", "Bearer "+createAPIKeyWithScope(t, s, s.token, "read"))
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("a read key = %d, want 403", rec.Code)
	}
}

// The token is a secret while it works, so the request log leaves it out.
func TestCoverLink_NotLogged(t *testing.T) {
	s := newCoverServer(t, igdbCover)
	link := s.link(t)
	logs := &syncBuffer{}
	prev := slog.Default()
	slog.SetDefault(slog.New(logging.NewContextHandler(slog.NewJSONHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug}))))
	t.Cleanup(func() { slog.SetDefault(prev) })
	s.uploadTo(t, link, solidPNG(t, color.White))
	s.uploadTo(t, link, []byte("<html>"))
	// Opened in a browser, which no route of its own answers.
	s.do(t, "", http.MethodGet, link, "", nil)
	if out := logs.String(); !strings.Contains(out, `"route":"/api/cover-uploads/:token"`) || strings.Contains(out, strings.TrimPrefix(link, "/api/cover-uploads/")) {
		t.Errorf("want the uploads logged without the token:\n%s", out)
	}
}

// The link leads to the server as the MCP client reaches it.
func TestMCP_GameCoverSetLinksToTheCallersHost(t *testing.T) {
	for name, tc := range map[string]struct {
		proto  string
		secure bool
		want   string
	}{
		"plain HTTP":                    {"", false, "http"},
		"secure cookies":                {"", true, "https"},
		"the proxy says https":          {"https", false, "https"},
		"the proxy says http":           {"http", true, "http"},
		"the first of several proxies":  {"https, http", false, "https"},
		"a scheme that is not for HTTP": {"javascript", false, "http"},
	} {
		t.Run(name, func(t *testing.T) {
			truncateAllTables(t)
			cfg := mcpTestCfg(true)
			cfg.StoragePath = t.TempDir()
			cfg.SessionCookieSecure = tc.secure
			insertAuthTestUser(t, testDB, "u-mcp", "mcpuser", "password123", true, false)
			insertTestUserGame(t, testDB, "ug-mcp", "u-mcp", int(insertTestGame(t, testDB, "Shizuku")))
			srv := httptest.NewServer(newTestEcho(t, testDB, cfg))
			t.Cleanup(srv.Close)
			headers := map[string]string{"Authorization": "Bearer " + insertMCPTestKey(t, testDB, "u-mcp", "write")}
			if tc.proto != "" {
				headers["X-Forwarded-Proto"] = tc.proto
			}
			session := connectMCP(t, srv.URL, headers)

			call := func(tool string) string {
				res, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: tool, Arguments: map[string]any{"ref": "shizuku"}})
				if err != nil || res.IsError {
					t.Fatalf("%s: err=%v result=%+v", tool, err, res)
				}
				out, err := json.Marshal(res.StructuredContent)
				if err != nil {
					t.Fatal(err)
				}
				return string(out)
			}
			var set struct {
				UploadURL string `json:"upload_url"`
			}
			if err := json.Unmarshal([]byte(call("game_cover_set")), &set); err != nil {
				t.Fatal(err)
			}
			scheme, rest, _ := strings.Cut(set.UploadURL, "://")
			if host := strings.TrimPrefix(srv.URL, "http://"); scheme != tc.want || !strings.HasPrefix(rest, host+"/") {
				t.Fatalf("upload_url = %s, want %s://%s/…", set.UploadURL, tc.want, host)
			}

			body, contentType := multipartFile(t, solidPNG(t, color.White))
			resp, err := http.Post("http://"+rest, contentType, strings.NewReader(string(body)))
			if err != nil {
				t.Fatal(err)
			}
			_ = resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("upload = %d", resp.StatusCode)
			}
			if out := call("game_show"); !strings.Contains(out, `"cover":"custom"`) {
				t.Errorf("game_show after the upload = %s", out)
			}
			if out := call("game_cover_rm"); !strings.Contains(out, `"cover":"none"`) {
				t.Errorf("game_cover_rm = %s", out)
			}
		})
	}
}
