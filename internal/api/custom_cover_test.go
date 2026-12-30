package api_test

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// coverServer is a server with one user, "coveruser", and their game ug-cover,
// which has IGDB's cover igdbCover ("" for none).
type coverServer struct {
	http.Handler
	token   string
	storage string
	gameID  int32
}

const igdbCover = "/static/cover_art/co1.jpg"

func newCoverServer(t *testing.T, igdb string) *coverServer {
	t.Helper()
	truncateAllTables(t)
	s := &coverServer{storage: t.TempDir()}
	cfg := testCfg()
	cfg.StoragePath = s.storage
	s.Handler = newTestEcho(t, testDB, cfg)
	insertAuthTestUser(t, testDB, "u-cover", "coveruser", "pass123", true, false)
	s.gameID = insertTestGame(t, testDB, "Cover Game")
	if igdb != "" {
		if _, err := testDB.ExecContext(t.Context(), `UPDATE games SET cover_art_url = ? WHERE id = ?`, igdb, s.gameID); err != nil {
			t.Fatal(err)
		}
	}
	insertTestUserGame(t, testDB, "ug-cover", "u-cover", int(s.gameID))
	s.token = loginAndGetToken(t, s, "coveruser", "pass123")
	return s
}

func (s *coverServer) do(t *testing.T, token, method, path, contentType string, body []byte) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, bytes.NewReader(body))
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if token != "" {
		req.AddCookie(&http.Cookie{Name: "session_id", Value: token})
	}
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	return rec
}

func (s *coverServer) upload(t *testing.T, token string, file []byte) *httptest.ResponseRecorder {
	t.Helper()
	body, contentType := multipartFile(t, file)
	return s.do(t, token, http.MethodPut, "/api/user-games/ug-cover/cover", contentType, body)
}

// coverJSON is what every read says of a game's cover.
type coverJSON struct {
	CoverArtURL *string `json:"cover_art_url"`
	CoverSource string  `json:"cover_source"`
}

type gameCoverJSON struct {
	CoverSource string    `json:"cover_source"`
	Game        coverJSON `json:"game"`
}

func decodeJSON[T any](t *testing.T, rec *httptest.ResponseRecorder, wantStatus int) T {
	t.Helper()
	if rec.Code != wantStatus {
		t.Fatalf("status = %d, want %d: %s", rec.Code, wantStatus, rec.Body)
	}
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode %s: %v", rec.Body, err)
	}
	return v
}

func (s *coverServer) get(t *testing.T) gameCoverJSON {
	t.Helper()
	return decodeJSON[gameCoverJSON](t, s.do(t, s.token, http.MethodGet, "/api/user-games/ug-cover", "", nil), http.StatusOK)
}

// set uploads a cover and returns its URL.
func (s *coverServer) set(t *testing.T) string {
	t.Helper()
	got := decodeJSON[gameCoverJSON](t, s.upload(t, s.token, solidPNG(t, color.RGBA{R: 255, A: 255})), http.StatusOK)
	if got.CoverSource != "custom" || got.Game.CoverArtURL == nil {
		t.Fatalf("cover after the upload = %+v, want a custom one", got)
	}
	return *got.Game.CoverArtURL
}

func solidPNG(t *testing.T, c color.Color) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 30, 40))
	for y := range 40 {
		for x := range 30 {
			img.Set(x, y, c)
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestCustomCover_SetServeReplaceRemove(t *testing.T) {
	s := newCoverServer(t, igdbCover)
	if got := s.get(t); got.CoverSource != "igdb" || *got.Game.CoverArtURL != igdbCover {
		t.Fatalf("cover before = %+v, want IGDB's", got)
	}

	first := s.set(t)
	rec := s.do(t, s.token, http.MethodGet, first, "", nil)
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/jpeg" {
		t.Fatalf("GET cover = %d %q", rec.Code, rec.Header().Get("Content-Type"))
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "private, no-cache" {
		t.Errorf("Cache-Control = %q; a shared cache must not keep a cover, nor a browser past sign-out", cc)
	}
	if img, err := jpeg.Decode(rec.Body); err != nil || img.Bounds().Size() != image.Pt(30, 40) {
		t.Errorf("served cover: %v", err)
	}

	second := s.set(t)
	if second == first {
		t.Error("a replaced cover kept its URL, so browsers would show the old one")
	}
	if got := s.get(t); *got.Game.CoverArtURL != second {
		t.Errorf("cover = %s, want the new one", *got.Game.CoverArtURL)
	}

	got := decodeJSON[gameCoverJSON](t, s.do(t, s.token, http.MethodDelete, "/api/user-games/ug-cover/cover", "", nil), http.StatusOK)
	if got.CoverSource != "igdb" || *got.Game.CoverArtURL != igdbCover {
		t.Errorf("cover after removing = %+v, want IGDB's", got)
	}
	if rec := s.do(t, s.token, http.MethodGet, second, "", nil); rec.Code != http.StatusNotFound {
		t.Errorf("GET a removed cover = %d, want 404", rec.Code)
	}
	var shared string
	if err := testDB.QueryRowContext(t.Context(), `SELECT cover_art_url FROM games WHERE id = ?`, s.gameID).Scan(&shared); err != nil || shared != igdbCover {
		t.Errorf("the shared games row's cover = %q, %v", shared, err)
	}
}

func TestCustomCover_GameWithoutIGDBCover(t *testing.T) {
	s := newCoverServer(t, "")
	if got := s.get(t); got.CoverSource != "none" || got.Game.CoverArtURL != nil {
		t.Errorf("cover = %+v, want none", got)
	}
	s.set(t)
}

func TestCustomCover_OnlyTheOwner(t *testing.T) {
	s := newCoverServer(t, igdbCover)
	url := s.set(t)
	insertAuthTestUser(t, testDB, "u-other", "otheruser", "pass123", true, true)
	insertTestUserGame(t, testDB, "ug-other", "u-other", int(s.gameID))
	other := loginAndGetToken(t, s, "otheruser", "pass123")

	img := solidPNG(t, color.White)
	for who, tc := range map[string]struct {
		token string
		want  int
	}{"another user, an admin": {other, http.StatusNotFound}, "nobody": {"", http.StatusUnauthorized}} {
		if rec := s.do(t, tc.token, http.MethodGet, url, "", nil); rec.Code != tc.want {
			t.Errorf("%s: GET = %d, want %d", who, rec.Code, tc.want)
		}
		if rec := s.upload(t, tc.token, img); rec.Code != tc.want {
			t.Errorf("%s: PUT = %d, want %d", who, rec.Code, tc.want)
		}
		if rec := s.do(t, tc.token, http.MethodDelete, "/api/user-games/ug-cover/cover", "", nil); rec.Code != tc.want {
			t.Errorf("%s: DELETE = %d, want %d", who, rec.Code, tc.want)
		}
	}
	if got := s.get(t); *got.Game.CoverArtURL != url {
		t.Error("another user changed the cover")
	}
	theirs := decodeJSON[gameCoverJSON](t, s.do(t, other, http.MethodGet, "/api/user-games/ug-other", "", nil), http.StatusOK)
	if theirs.CoverSource != "igdb" || *theirs.Game.CoverArtURL != igdbCover {
		t.Errorf("another user sees %+v, want IGDB's cover", theirs)
	}
	// Not served as a public file either.
	files, err := filepath.Glob(filepath.Join(s.storage, "custom_covers", "*"))
	if err != nil || len(files) != 1 {
		t.Fatalf("stored covers = %v, %v; want one", files, err)
	}
	for _, p := range []string{"", "..%2fcustom_covers%2f", "../custom_covers/"} {
		rec := s.do(t, "", http.MethodGet, "/static/cover_art/"+p+filepath.Base(files[0]), "", nil)
		if rec.Code == http.StatusOK && rec.Header().Get("Content-Type") == "image/jpeg" {
			t.Errorf("the cover is public through %q", p)
		}
	}
}

func TestCustomCover_ReadScopedKeyMayOnlyLoad(t *testing.T) {
	s := newCoverServer(t, igdbCover)
	url := s.set(t)
	key := createAPIKeyWithScope(t, s, s.token, "read")
	body, contentType := multipartFile(t, solidPNG(t, color.White))
	for _, tc := range []struct {
		method, path string
		want         int
	}{
		{http.MethodGet, url, http.StatusOK},
		{http.MethodPut, "/api/user-games/ug-cover/cover", http.StatusForbidden},
		{http.MethodDelete, "/api/user-games/ug-cover/cover", http.StatusForbidden},
	} {
		req := httptest.NewRequest(tc.method, tc.path, bytes.NewReader(body))
		req.Header.Set("Content-Type", contentType)
		req.Header.Set("Authorization", "Bearer "+key)
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, req)
		if rec.Code != tc.want {
			t.Errorf("%s = %d, want %d", tc.method, rec.Code, tc.want)
		}
	}
}

func TestCustomCover_RefusedUploadChangesNothing(t *testing.T) {
	s := newCoverServer(t, igdbCover)
	for name, tc := range map[string]struct {
		file   []byte
		status int
		code   string
	}{
		"not an image": {[]byte("<html>"), http.StatusBadRequest, "unsupported_cover_image"},
		"over 10 MB":   {make([]byte, 10<<20+1), http.StatusRequestEntityTooLarge, "file_too_large"},
		"far over":     {make([]byte, 12<<20), http.StatusRequestEntityTooLarge, "file_too_large"},
	} {
		rec := s.upload(t, s.token, tc.file)
		if rec.Code != tc.status {
			t.Errorf("%s: status = %d, want %d", name, rec.Code, tc.status)
		}
		assertCode(t, rec, tc.code)
	}
	rec := s.do(t, s.token, http.MethodPut, "/api/user-games/ug-cover/cover", "application/json", []byte("{}"))
	if rec.Code != http.StatusBadRequest {
		t.Errorf("no file: status = %d, want 400", rec.Code)
	}
	assertCode(t, rec, "cover_file_required")
	if got := s.get(t); got.CoverSource != "igdb" {
		t.Errorf("cover = %+v, want IGDB's still", got)
	}
	if files, err := os.ReadDir(filepath.Join(s.storage, "custom_covers")); err == nil && len(files) > 0 {
		t.Errorf("a refused upload left %d files", len(files))
	}
}

// Every other read of the user's own games sends the custom cover too.
func TestCustomCover_InEveryRead(t *testing.T) {
	s := newCoverServer(t, igdbCover)
	url := s.set(t)
	// Cover Game is a DLC of, and by turns a version of, Base Game.
	base := insertTestGame(t, testDB, "Base Game")
	insertTestUserGame(t, testDB, "ug-base", "u-cover", int(base))
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := testDB.ExecContext(t.Context(), q, args...); err != nil {
			t.Fatal(err)
		}
	}
	insertPool(t, testDB, "p-cover", "u-cover", "Pool", 0)
	insertPoolGame(t, testDB, "p-cover", "ug-cover", nil)

	check := func(name, path string) {
		t.Helper()
		rec := s.do(t, s.token, http.MethodGet, path, "", nil)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"cover_art_url":"`+url+`"`) ||
			!strings.Contains(rec.Body.String(), `"cover_source":"custom"`) {
			t.Errorf("%s does not send the custom cover: %d %s", name, rec.Code, rec.Body)
		}
	}
	check("the list", "/api/user-games")
	check("a pool", "/api/pools/p-cover")
	check("search", "/api/search?q=Cover")
	check("library health", "/api/library/smells/orphan-game")
	exec(`UPDATE games SET igdb_parent_game_id = ?, igdb_game_type = 1 WHERE id = ?`, base, s.gameID)
	check("DLC", "/api/user-games/ug-base/dlc")
	exec(`UPDATE games SET igdb_parent_game_id = NULL, igdb_game_type = 0, igdb_original_game_id = ? WHERE id = ?`, base, s.gameID)
	check("versions", "/api/user-games/ug-base/versions")
}

// A restore loads user_games.custom_cover as the Backup has it, so the name is
// not always one the server made (GHSA-3cw6-qm3h-8vw2).
func TestCustomCover_ANameFromARestoreNeverLeavesTheCoverDirectory(t *testing.T) {
	s := newCoverServer(t, igdbCover)
	const secret = "not a cover"
	outside := filepath.Join(s.storage, "secret.txt")
	if err := os.WriteFile(outside, []byte(secret), 0o600); err != nil {
		t.Fatal(err)
	}
	covers := filepath.Join(s.storage, "custom_covers")
	if err := os.MkdirAll(filepath.Join(covers, "sub"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(covers, "sub", "inside.txt"), []byte(secret), 0o600); err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{"../secret.txt", outside, "sub/../../secret.txt", "sub/inside.txt", "sub", "..", ".", ""} {
		if _, err := testDB.ExecContext(t.Context(), `UPDATE user_games SET custom_cover = ? WHERE id = 'ug-cover'`, name); err != nil {
			t.Fatal(err)
		}
		rec := s.do(t, s.token, http.MethodGet, "/api/user-games/ug-cover/cover/x", "", nil)
		if rec.Code != http.StatusNotFound || strings.Contains(rec.Body.String(), secret) {
			t.Errorf("GET the cover named %q = %d %q, want 404", name, rec.Code, rec.Body)
		}
	}
}
