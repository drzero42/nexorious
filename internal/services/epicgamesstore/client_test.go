package epicgamesstore

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/services/epicgamesstore/epictest"
	"github.com/drzero42/nexorious/internal/services/storefrontadapter"
)

// epicAccount is the account the fake legendary signs in as.
var epicAccount = epictest.Account{DisplayName: "Player", AccountID: "acct"}

func openTestSession(t *testing.T) *session {
	t.Helper()
	s, err := NewClient(t.TempDir()).openSession()
	if err != nil {
		t.Fatalf("openSession: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

// sessionDirs lists the session directories left under workDir.
func sessionDirs(t *testing.T, workDir string) []string {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join(workDir, sessionPrefix+"*"))
	if err != nil {
		t.Fatal(err)
	}
	return matches
}

// Files from an earlier sign-in (the legacy per-user dir, or a session a crash
// left behind) must never end up in a new sign-in's snapshot.
func TestAuthenticate_IgnoresStaleFiles(t *testing.T) {
	epictest.Install(t, epicAccount)
	workDir := t.TempDir()
	for _, dir := range []string{
		filepath.Join(workDir, "user-1", "legendary"),
		filepath.Join(workDir, sessionPrefix+"crashed", "legendary"),
	} {
		if err := os.MkdirAll(dir, 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "stale.json"), []byte("old"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	displayName, snapshot, err := NewClient(workDir).Authenticate(context.Background(), epictest.CodeGood)
	if err != nil {
		t.Fatalf("Authenticate: %v", err)
	}
	if displayName != epicAccount.DisplayName {
		t.Errorf("display name = %q, want %q", displayName, epicAccount.DisplayName)
	}
	if _, ok := snapshot["stale.json"]; ok || len(snapshot) != 1 {
		t.Errorf("snapshot = %v, want only user.json", snapshot)
	}
}

// The sign-in's session dir holds credentials, so it goes whether or not the
// sign-in succeeded.
func TestAuthenticate_RemovesSessionDir(t *testing.T) {
	epictest.Install(t, epicAccount)
	for _, code := range []string{epictest.CodeGood, epictest.CodeRefused, epictest.CodeCrash} {
		t.Run(code, func(t *testing.T) {
			workDir := t.TempDir()
			_, _, err := NewClient(workDir).Authenticate(context.Background(), code)
			if (err != nil) != (code != epictest.CodeGood) {
				t.Fatalf("Authenticate(%s) err = %v", code, err)
			}
			if left := sessionDirs(t, workDir); len(left) != 0 {
				t.Errorf("session dirs left behind: %v", left)
			}
		})
	}
}

// legendary refuses a code by logging and exiting 0, and exits non-zero only
// when it crashes, so the exit status splits the user's fault from the
// server's the opposite way to what it suggests (#1532).
func TestAuthenticate_ClassifiesFailures(t *testing.T) {
	epictest.Install(t, epicAccount)

	t.Run("refused code", func(t *testing.T) {
		_, _, err := NewClient(t.TempDir()).Authenticate(context.Background(), "secret-bad-code")
		if !errors.Is(err, ErrCodeRejected) {
			t.Fatalf("err = %v, want %v", err, ErrCodeRejected)
		}
		msg := err.Error()
		for _, want := range []string{"authorization_code_not_found", "Login attempt failed"} {
			if !strings.Contains(msg, want) {
				t.Errorf("err %q lacks legendary's reason %q", msg, want)
			}
		}
		if strings.Contains(msg, "INFO") {
			t.Errorf("err %q carries legendary's INFO lines", msg)
		}
		if strings.Contains(msg, "secret-bad-code") {
			t.Errorf("err %q carries the auth code (#1528)", msg)
		}
	})

	t.Run("crash", func(t *testing.T) {
		_, _, err := NewClient(t.TempDir()).Authenticate(context.Background(), epictest.CodeCrash)
		if err == nil || errors.Is(err, ErrCodeRejected) {
			t.Fatalf("err = %v, want a server-side error", err)
		}
	})

	t.Run("missing", func(t *testing.T) {
		t.Setenv("PATH", t.TempDir())
		_, _, err := NewClient(t.TempDir()).Authenticate(context.Background(), epictest.CodeGood)
		if err == nil || errors.Is(err, ErrCodeRejected) {
			t.Fatalf("err = %v, want a server-side error", err)
		}
	})
}

// Two operations for the same user must not share files: one's restore must
// not show up in the other's capture.
func TestOpenSession_IsolatesOperations(t *testing.T) {
	c := NewClient(t.TempDir())
	a, err := c.openSession()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = a.Close() }()
	b, err := c.openSession()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = b.Close() }()

	if err := a.RestoreSnapshot(map[string]string{"user.json": "a"}); err != nil {
		t.Fatal(err)
	}
	got, err := b.CaptureSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Errorf("second session sees the first one's files: %v", got)
	}
}

func TestSessionClose_RemovesCredentials(t *testing.T) {
	workDir := t.TempDir()
	s, err := NewClient(workDir).openSession()
	if err != nil {
		t.Fatal(err)
	}
	if err := s.RestoreSnapshot(map[string]string{"user.json": "secret"}); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if left := sessionDirs(t, workDir); len(left) != 0 {
		t.Errorf("session dirs left behind: %v", left)
	}
}

func TestCleanup_RemovesLegacyUserDirOnly(t *testing.T) {
	workDir := t.TempDir()
	c := NewClient(workDir)
	legacy := filepath.Join(workDir, "user-1", "legendary")
	if err := os.MkdirAll(legacy, 0o750); err != nil {
		t.Fatal(err)
	}
	running, err := c.openSession()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = running.Close() }()

	if err := c.Cleanup(context.Background(), "user-1"); err != nil {
		t.Fatalf("Cleanup: %v", err)
	}
	if _, err := os.Stat(filepath.Join(workDir, "user-1")); !os.IsNotExist(err) {
		t.Errorf("legacy dir still present (stat err %v)", err)
	}
	if _, err := os.Stat(running.dir); err != nil {
		t.Errorf("Cleanup removed a running session's dir: %v", err)
	}
}

func TestCleanup_RejectsUnsafeUserID(t *testing.T) {
	c := NewClient(t.TempDir())
	for _, id := range []string{"", ".", "..", "../x", "a/b", sessionPrefix + "x"} {
		if err := c.Cleanup(context.Background(), id); err == nil {
			t.Errorf("Cleanup(%q) = nil, want error", id)
		}
	}
}

// Tests use package epic (not epic_test) so they can verify unexported behaviour
// indirectly through the exported CaptureSnapshot / RestoreSnapshot methods.

func TestCaptureSnapshot_ExcludesLocksAndDirs(t *testing.T) {
	s := openTestSession(t)

	legendaryDir := s.legendaryDir()
	if err := os.MkdirAll(legendaryDir, 0o750); err != nil {
		t.Fatal(err)
	}

	// Write files that should be included and files that should be excluded.
	files := map[string]string{
		"user.json":              `{"displayName":"TestUser","account_id":"abc123"}`,
		"config.ini":             "[Legendary]\n",
		"version.json":           `{"version":"3.0.0"}`,
		"metadata/GameName.json": `{"title":"A Game"}`,
		// excluded:
		"tmp/progress.tmp":        "should be excluded",
		"manifests/game.manifest": "should be excluded",
		"legendary.lock":          "should be excluded",
	}
	for relPath, content := range files {
		fullPath := filepath.Join(legendaryDir, relPath)
		if err := os.MkdirAll(filepath.Dir(fullPath), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(fullPath, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	snapshot, err := s.CaptureSnapshot()
	if err != nil {
		t.Fatalf("CaptureSnapshot: %v", err)
	}

	for _, want := range []string{"user.json", "config.ini", "version.json", "metadata/GameName.json"} {
		if _, ok := snapshot[want]; !ok {
			t.Errorf("expected %q in snapshot", want)
		}
	}
	for _, notWant := range []string{"tmp/progress.tmp", "manifests/game.manifest", "legendary.lock"} {
		if _, ok := snapshot[notWant]; ok {
			t.Errorf("expected %q to be excluded from snapshot, but it was included", notWant)
		}
	}
}

func TestCaptureSnapshot_EmptyWhenDirMissing(t *testing.T) {
	s := openTestSession(t)

	snapshot, err := s.CaptureSnapshot()
	if err != nil {
		t.Fatalf("expected nil error for missing dir, got: %v", err)
	}
	if len(snapshot) != 0 {
		t.Errorf("expected empty snapshot, got %d entries", len(snapshot))
	}
}

func TestRestoreSnapshot_WritesFiles(t *testing.T) {
	s := openTestSession(t)

	snapshot := map[string]string{
		"user.json":              `{"displayName":"Tester","account_id":"xyz"}`,
		"config.ini":             "[Legendary]\nlog_level = warning\n",
		"metadata/SomeGame.json": `{"title":"Some Game"}`,
	}

	if err := s.RestoreSnapshot(snapshot); err != nil {
		t.Fatalf("RestoreSnapshot: %v", err)
	}

	legendaryDir := s.legendaryDir()
	for relPath, want := range snapshot {
		got, err := os.ReadFile(filepath.Join(legendaryDir, relPath))
		if err != nil {
			t.Errorf("expected file %q to exist: %v", relPath, err)
			continue
		}
		if string(got) != want {
			t.Errorf("file %q: got %q, want %q", relPath, string(got), want)
		}
	}
}

func TestRestoreAndCapture_RoundTrip(t *testing.T) {
	s := openTestSession(t)

	original := map[string]string{
		"user.json":           `{"displayName":"Player","account_id":"p123"}`,
		"metadata/Game1.json": `{"title":"Game 1"}`,
		"metadata/Game2.json": `{"title":"Game 2"}`,
	}

	if err := s.RestoreSnapshot(original); err != nil {
		t.Fatalf("RestoreSnapshot: %v", err)
	}
	restored, err := s.CaptureSnapshot()
	if err != nil {
		t.Fatalf("CaptureSnapshot: %v", err)
	}
	for k, v := range original {
		if restored[k] != v {
			t.Errorf("round-trip %q: got %q, want %q", k, restored[k], v)
		}
	}
	if len(restored) != len(original) {
		t.Errorf("snapshot length mismatch: got %d, want %d", len(restored), len(original))
	}
}

func TestRestoreSnapshot_RejectsUnsafePaths(t *testing.T) {
	s := openTestSession(t)

	cases := []struct {
		name string
		key  string
	}{
		{"absolute path", "/etc/passwd"},
		{"parent traversal", "../../etc/passwd"},
		{"embedded parent", "metadata/../../escape"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			snap := map[string]string{tc.key: "evil"}
			if err := s.RestoreSnapshot(snap); err == nil {
				t.Fatalf("expected error for unsafe path %q, got nil", tc.key)
			}
		})
	}
}

// TestParseLegendaryList_NamespaceFromMetadata verifies namespace is read from
// metadata.namespace (legendary's actual location), not a top-level key — the
// value Epic store-link resolution depends on.
func TestParseLegendaryList_NamespaceFromMetadata(t *testing.T) {
	// Shape mirrors `legendary list --json`: catalog fields nested under metadata,
	// no top-level "namespace".
	out := []byte(`[
	  {"app_name":"abc123","app_title":"A Plague Tale: Innocence","metadata":{"namespace":"ns-plague"}},
	  {"app_name":"def456","app_title":"Other Game","metadata":{"namespace":"ns-other"}}
	]`)
	entries, _, err := parseLegendaryList(out)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("got %d entries, want 2", len(entries))
	}
	if entries[0].ExternalID != "abc123" || entries[0].Title != "A Plague Tale: Innocence" {
		t.Fatalf("unexpected entry[0]: %+v", entries[0])
	}
	if entries[0].Namespace != "ns-plague" {
		t.Fatalf("entry[0].Namespace = %q, want ns-plague (from metadata.namespace)", entries[0].Namespace)
	}
	if entries[1].Namespace != "ns-other" {
		t.Fatalf("entry[1].Namespace = %q, want ns-other", entries[1].Namespace)
	}
}

// legendary nests each game's DLC in its "dlcs" array and never lists a DLC
// at the top level. Each entry is an Owned extra keyed by its own app_name,
// with the game it is nested under as its parent, and is not a game.
func TestParseLegendaryList_OwnedExtrasFromNestedDLCs(t *testing.T) {
	out := []byte(`[
	  {"app_name":"main123","app_title":"Main Game","metadata":{"namespace":"ns-main"},"dlcs":[
	    {"app_name":"dlc456","app_title":"Main Game - Expansion","metadata":{"namespace":"ns-main","mainGameItem":{"id":"cat-main"}}},
	    {"app_name":"dlc789","app_title":"Main Game - Skin Pack","metadata":{"namespace":"ns-main","mainGameItem":{"id":"cat-main"}}}
	  ]},
	  {"app_name":"solo","app_title":"Solo Game","metadata":{"namespace":"ns-solo"},"dlcs":[]}
	]`)
	entries, extras, err := parseLegendaryList(out)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	var games []string
	for _, e := range entries {
		games = append(games, e.ExternalID)
	}
	if !slices.Equal(games, []string{"main123", "solo"}) {
		t.Fatalf("games = %v, want [main123 solo]", games)
	}
	want := []storefrontadapter.OwnedExtra{
		{ExternalID: "dlc456", Title: "Main Game - Expansion", Platforms: []string{"pc-windows"},
			OwnershipStatus: enum.OwnershipOwned, ParentExternalID: "main123", ParentTitle: "Main Game"},
		{ExternalID: "dlc789", Title: "Main Game - Skin Pack", Platforms: []string{"pc-windows"},
			OwnershipStatus: enum.OwnershipOwned, ParentExternalID: "main123", ParentTitle: "Main Game"},
	}
	if !reflect.DeepEqual(extras, want) {
		t.Fatalf("extras = %+v\nwant %+v", extras, want)
	}
}

// TestParseLegendaryList_LeavesOutNotGames: Epic's catalog categories say
// which titles are not games (#2104). `software` marks an app and
// `digitalextras` an extra, even beside `games`; `applications` is on every
// entry, so it marks nothing. An entry with no categories, such as one with
// placeholder metadata, is kept. A left-out entry's Owned extras are still
// returned: DLC is imported as before. Categories are as Epic gave them on
// 2026-12-23 (docs/research/epic-games-store-library-sync.md).
func TestParseLegendaryList_LeavesOutNotGames(t *testing.T) {
	out := []byte(`[
	  {"app_name":"humble","app_title":"Humble","metadata":{"categories":[{"path":"public"},{"path":"software"},{"path":"applications"}]}},
	  {"app_name":"rpginabox","app_title":"RPG in a Box","metadata":{"categories":[{"path":"software"},{"path":"applications"}]},"dlcs":[{"app_name":"rpgdlc","app_title":"RPG in a Box DLC"}]},
	  {"app_name":"dscontent","app_title":"Death Stranding Content","metadata":{"categories":[{"path":"public"},{"path":"digitalextras"},{"path":"games"},{"path":"applications"}]}},
	  {"app_name":"game","app_title":"A Game","metadata":{"categories":[{"path":"games"},{"path":"applications"}]}},
	  {"app_name":"publicgame","app_title":"A Public Game","metadata":{"categories":[{"path":"public"},{"path":"games"},{"path":"applications"}]}},
	  {"app_name":"nocategories","app_title":"No Categories","metadata":{"namespace":"ns"}},
	  {"app_name":"placeholder","app_title":"Placeholder","metadata":{}}
	]`)
	entries, extras, err := parseLegendaryList(out)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	var got []string
	for _, e := range entries {
		got = append(got, e.ExternalID)
	}
	want := []string{"game", "publicgame", "nocategories", "placeholder"}
	if !slices.Equal(got, want) {
		t.Errorf("kept %v, want %v", got, want)
	}
	if len(extras) != 1 || extras[0].ExternalID != "rpgdlc" || extras[0].ParentExternalID != "rpginabox" {
		t.Errorf("extras = %+v, want the one DLC of rpginabox", extras)
	}
}

// A session left by a crash still holds credentials, so startup removes it;
// a recent one may belong to another server sharing workDir and is kept.
func TestRemoveStaleSessions(t *testing.T) {
	workDir := t.TempDir()
	old := time.Now().Add(-2 * time.Hour)
	mk := func(name string, mtime time.Time) string {
		dir := filepath.Join(workDir, name)
		if err := os.MkdirAll(filepath.Join(dir, "legendary"), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "legendary", "user.json"), []byte("secret"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(dir, mtime, mtime); err != nil {
			t.Fatal(err)
		}
		return dir
	}
	stale := mk(sessionPrefix+"stale", old)
	recent := mk(sessionPrefix+"recent", time.Now())
	legacy := mk("user-1", old)
	if err := os.WriteFile(filepath.Join(workDir, sessionPrefix+"file"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(filepath.Join(workDir, sessionPrefix+"file"), old, old); err != nil {
		t.Fatal(err)
	}

	if n := NewClient(workDir).RemoveStaleSessions(context.Background(), time.Hour); n != 1 {
		t.Errorf("removed %d, want 1", n)
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Errorf("stale session still present (stat err %v)", err)
	}
	for _, keep := range []string{recent, legacy, filepath.Join(workDir, sessionPrefix+"file")} {
		if _, err := os.Stat(keep); err != nil {
			t.Errorf("%s was removed: %v", keep, err)
		}
	}
}

func TestRemoveStaleSessions_NoWorkDir(t *testing.T) {
	if n := NewClient("").RemoveStaleSessions(context.Background(), time.Hour); n != 0 {
		t.Errorf("unset work dir: removed %d", n)
	}
	missing := filepath.Join(t.TempDir(), "absent")
	if n := NewClient(missing).RemoveStaleSessions(context.Background(), time.Hour); n != 0 {
		t.Errorf("missing work dir: removed %d", n)
	}
	if _, err := os.Stat(missing); !os.IsNotExist(err) {
		t.Error("sweep created the missing work dir")
	}
}

// legendary 0.20.34's stderr when `list` fails. Only refusals of the stored
// sign-in are credentials failures; an INFO line, a traceback or an Epic
// legendary cannot reach never is (#1533). The corrective-action and
// no-errorCode lines are built from the format strings in legendary's
// api/egs.py; the rest are legendary's actual output.
func TestRefusedSignIn(t *testing.T) {
	cases := []struct {
		name   string
		stderr string
		want   bool
	}{
		{"invalid refresh token", `[cli] INFO: Logging in...
[Core] INFO: Logging in...
[EPCAPI] ERROR: Login to EGS API failed with errorCode: errors.com.epicgames.account.auth_token.invalid_refresh_token
[Core] ERROR: Stored credentials are no longer valid! Please login again.
[cli] ERROR: Login failed, cannot continue!`, true},
		{"corrective action required", `[cli] INFO: Logging in...
[Core] INFO: Logging in...
[EPCAPI] ERROR: You must accept the EULA (EULA_ACCEPTANCE), open the following URL to take action: https://www.epicgames.com/id/login/eula
[Core] ERROR: Stored credentials are no longer valid! Please login again.
[cli] ERROR: Login failed, cannot continue!`, true},
		{"4xx without errorCode", `[cli] INFO: Logging in...
[Core] INFO: Logging in...
[EPCAPI] ERROR: EGS API responded with status 403 but no error in response: {'message': 'Forbidden'}
[Core] ERROR: Stored credentials are no longer valid! Please login again.
[cli] ERROR: Login failed, cannot continue!`, true},
		{"Epic unreachable, session expired", `[cli] INFO: Logging in...
[Core] WARNING: Checking for Legendary updates failed: ProxyError('Unable to connect to proxy')
[Core] INFO: Logging in...
[Core] ERROR: HTTP request for login failed: ProxyError('Unable to connect to proxy'), please try again later.
[cli] ERROR: Login failed, cannot continue!`, false},
		{"Epic unreachable, session live", `[cli] INFO: Logging in...
[Core] WARNING: Checking for Legendary updates failed: ProxyError('Unable to connect to proxy')
[Core] INFO: Trying to re-use existing login session...
[Core] WARNING: Resuming failed for unknown reason: ProxyError('Unable to connect to proxy')
[Core] INFO: Falling back to using refresh token...
[Core] INFO: Logging in...
[Core] ERROR: HTTP request for login failed: ProxyError('Unable to connect to proxy'), please try again later.
[cli] ERROR: Login failed, cannot continue!`, false},
		{"crash after re-using the session", `[cli] INFO: Logging in...
[Core] INFO: Trying to re-use existing login session...
[cli] INFO: Getting game list... (this may take a while)
Traceback (most recent call last):
requests.exceptions.ConnectionError: HTTPSConnectionPool(host='library-service.live.use1a.on.epicgames.com', port=443)`, false},
		{"bare traceback", `Traceback (most recent call last):
  File "legendary/core.py", line 190, in _login
ValueError: No saved credentials`, false},
		{"killed before an ERROR line", `[cli] INFO: Logging in...
[Core] INFO: Trying to re-use existing login session...`, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := &legendaryExitError{subcommand: "list", stderr: tc.stderr}
			if got := isSignInRefused(err); got != tc.want {
				t.Errorf("isSignInRefused = %v, want %v", got, tc.want)
			}
			if got := isSignInRefused(fmt.Errorf("wrapped: %w", err)); got != tc.want {
				t.Errorf("isSignInRefused(wrapped) = %v, want %v", got, tc.want)
			}
		})
	}

	t.Run("not legendary's output", func(t *testing.T) {
		err := errors.New("epic: legendary list: Stored credentials are no longer valid! Please login again.")
		if isSignInRefused(err) {
			t.Error("an error that is not a *legendaryExitError was classified as a refusal")
		}
	})
}

// fakeSession opens a session with the fake legendary's user.json for token.
func fakeSession(t *testing.T, token string) *session {
	t.Helper()
	s := openTestSession(t)
	if err := s.RestoreSnapshot(signInWith(token)); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestSessionGetLibrary_ClassifiesFailures(t *testing.T) {
	epictest.Install(t, epicAccount)

	t.Run("library", func(t *testing.T) {
		got, extras, err := fakeSession(t, epictest.TokenGood).GetLibrary(context.Background())
		if err != nil || len(got) != 1 || got[0].ExternalID != epictest.LibraryAppName {
			t.Fatalf("err = %v, entries = %v; want the fake's one game", err, got)
		}
		if len(extras) != 1 || extras[0].ExternalID != epictest.LibraryDLCAppName || extras[0].ParentExternalID != epictest.LibraryAppName {
			t.Fatalf("extras = %+v; want the fake's one DLC, its game as parent", extras)
		}
	})

	t.Run("refused sign-in", func(t *testing.T) {
		_, _, err := fakeSession(t, epictest.TokenRefused).GetLibrary(context.Background())
		if !errors.Is(err, ErrAuthFailed) {
			t.Fatalf("err = %v, want %v", err, ErrAuthFailed)
		}
	})

	for _, token := range []string{epictest.TokenCrash, "no-such-token"} {
		t.Run("crash "+token, func(t *testing.T) {
			_, _, err := fakeSession(t, token).GetLibrary(context.Background())
			if err == nil || errors.Is(err, ErrAuthFailed) {
				t.Fatalf("err = %v, want a plain failure", err)
			}
		})
	}

	t.Run("legendary missing", func(t *testing.T) {
		s := fakeSession(t, epictest.TokenRefused)
		t.Setenv("PATH", t.TempDir())
		_, _, err := s.GetLibrary(context.Background())
		if err == nil || errors.Is(err, ErrAuthFailed) {
			t.Fatalf("err = %v, want a plain failure", err)
		}
	})

	t.Run("context cancelled before the run", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		_, _, err := fakeSession(t, epictest.TokenRefused).GetLibrary(ctx)
		if err == nil || errors.Is(err, ErrAuthFailed) {
			t.Fatalf("err = %v, want a plain failure", err)
		}
	})
}

// Legendary deletes user.json when Epic refuses the sign-in. Persisting that
// capture lost the sign-in for good and made every later sync crash
// legendary (#1533), so the refused sign-in must stay stored.
func TestAdapter_RealClient_KeepsRefusedSignIn(t *testing.T) {
	epictest.Install(t, epicAccount)

	t.Run("refused", func(t *testing.T) {
		var persisted map[string]string
		a := NewAdapter(NewClient(t.TempDir()), "user1", MetadataCache{}, signInWith(epictest.TokenRefused), func(s map[string]string) error { persisted = s; return nil })
		err := a.GetLibrary(context.Background(), 10, noBatch)
		if !errors.Is(err, storefrontadapter.ErrCredentials) {
			t.Fatalf("err = %v, want ErrCredentials", err)
		}
		if persisted != nil {
			t.Errorf("persisted %v, want the refused sign-in kept", persisted)
		}
	})

	t.Run("crash", func(t *testing.T) {
		var persisted map[string]string
		a := NewAdapter(NewClient(t.TempDir()), "user1", MetadataCache{}, signInWith(epictest.TokenCrash), func(s map[string]string) error { persisted = s; return nil })
		err := a.GetLibrary(context.Background(), 10, noBatch)
		if err == nil || errors.Is(err, storefrontadapter.ErrCredentials) {
			t.Fatalf("err = %v, want a plain failure", err)
		}
		if !strings.Contains(persisted["user.json"], epictest.TokenCrash) {
			t.Errorf("persisted %v, want the capture with user.json", persisted)
		}
	})
}
