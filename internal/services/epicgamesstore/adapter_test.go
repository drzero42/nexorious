package epicgamesstore

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"reflect"
	"strings"
	"testing"

	"github.com/drzero42/nexorious/internal/logging"
	"github.com/drzero42/nexorious/internal/services/storefrontadapter"
)

// fakeEpicClient satisfies clientInterface without invoking legendary.
type fakeEpicClient struct {
	configured      bool
	restoreErr      error
	getLibraryErr   error
	captureSnapshot map[string]string
	captureErr      error
	library         []ExternalGameEntry
	extras          []storefrontadapter.OwnedExtra

	openErr error

	// unlocked answers FetchUnlocked; nil answers every namespace with no
	// player record.
	unlocked func(namespace, appName string) (*int, error)
	// offers answers NamespaceOffers; nil answers every namespace with none.
	offers func(namespace string) ([]catalogOffer, error)
	// offerCalls logs the namespaces NamespaceOffers was asked for, in order.
	offerCalls []string
	// events logs "capture" and "run <namespace> <app>" in order.
	events []string

	opened               bool
	restoreCalled        bool
	getLibraryCalled     bool
	getLibraryCalls      int
	captureCalled        bool
	closed               bool
	persistedBeforeClose bool
	restoredSnapshot     map[string]string
}

func (f *fakeEpicClient) Configured() bool { return f.configured }

// newSession hands back the fake itself as the session.
func (f *fakeEpicClient) newSession() (librarySession, error) {
	f.opened = true
	if f.openErr != nil {
		return nil, f.openErr
	}
	return f, nil
}

func (f *fakeEpicClient) Close() error {
	f.closed = true
	return nil
}

func (f *fakeEpicClient) RestoreSnapshot(snapshot map[string]string) error {
	f.restoreCalled = true
	f.restoredSnapshot = snapshot
	return f.restoreErr
}

func (f *fakeEpicClient) GetLibrary(context.Context) ([]ExternalGameEntry, []storefrontadapter.OwnedExtra, error) {
	f.getLibraryCalled = true
	f.getLibraryCalls++
	if f.getLibraryErr != nil {
		return nil, nil, f.getLibraryErr
	}
	return f.library, f.extras, nil
}

func (f *fakeEpicClient) FetchUnlocked(_ context.Context, namespace, appName string) (*int, error) {
	f.events = append(f.events, "run "+namespace+" "+appName)
	if f.unlocked == nil {
		return nil, nil
	}
	return f.unlocked(namespace, appName)
}

func (f *fakeEpicClient) NamespaceOffers(_ context.Context, namespace string) ([]catalogOffer, error) {
	f.offerCalls = append(f.offerCalls, namespace)
	if f.offers == nil {
		return nil, nil
	}
	return f.offers(namespace)
}

func (f *fakeEpicClient) CaptureSnapshot() (map[string]string, error) {
	f.captureCalled = true
	f.events = append(f.events, "capture")
	return f.captureSnapshot, f.captureErr
}

// signInWith is a stored sign-in whose user.json holds refresh token token.
func signInWith(token string) map[string]string {
	return map[string]string{"user.json": `{"displayName":"Player","refresh_token":"` + token + `"}`}
}

// signedIn is a stored sign-in that passes the refresh-token pre-check.
func signedIn() map[string]string { return signInWith("stored") }

// refreshed is a captured snapshot that still holds a refresh token.
func refreshed() map[string]string {
	return map[string]string{"user.json": `{"displayName":"Updated","refresh_token":"new"}`, "version.json": "{}"}
}

// refused is what legendary leaves behind when Epic refuses the sign-in: it
// deletes user.json and keeps its other files.
func refused() map[string]string {
	return map[string]string{"version.json": "{}"}
}

// captureLogs routes the default logger through the production
// ContextHandler into a buffer for the rest of the test, and returns a
// function that decodes the JSON lines whose msg is msg.
func captureLogs(t *testing.T) (lines func(msg string) []map[string]any, raw *bytes.Buffer) {
	t.Helper()
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(logging.NewContextHandler(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return func(msg string) []map[string]any {
		t.Helper()
		var out []map[string]any
		for l := range strings.SplitSeq(strings.TrimSpace(buf.String()), "\n") {
			if l == "" {
				continue
			}
			var m map[string]any
			if err := json.Unmarshal([]byte(l), &m); err != nil {
				t.Fatalf("log line %q: %v", l, err)
			}
			if m["msg"] == msg {
				out = append(out, m)
			}
		}
		return out
	}, &buf
}

// planted marks snapshot content the logs must never carry (#1540). The
// logging tests put it in every token, account name and file body, so one
// plain substring search catches a leak however it is formatted.
const planted = "PLANTED-8d2f61"

// plantedSnapshot returns m with planted as the body of a sibling file, so
// even a snapshot without a usable user.json has content that must not leak.
func plantedSnapshot(m map[string]string) map[string]string {
	out := map[string]string{"version.json": planted}
	maps.Copy(out, m)
	return out
}

// assertNoLeak fails if any snapshot content reached the log.
func assertNoLeak(t *testing.T, raw string) {
	t.Helper()
	if strings.Contains(raw, planted) {
		t.Errorf("log carries snapshot content:\n%s", raw)
	}
}

// assertSkipLine checks the one warn line the adapter logs for an unusable
// snapshot: its reason, its user_id from ctx, its category, and that no part
// of any snapshot reached the log (#1540).
func assertSkipLine(t *testing.T, lines []map[string]any, raw string, wantReason string) {
	t.Helper()
	if len(lines) != 1 {
		t.Fatalf("got %d lines, want 1; log:\n%s", len(lines), raw)
	}
	l := lines[0]
	want := map[string]any{
		"level":    "WARN",
		"reason":   wantReason,
		"user_id":  "user1",
		"source":   "epic-games-store",
		"category": "auth",
	}
	for k, v := range want {
		if l[k] != v {
			t.Errorf("%s = %v, want %v", k, l[k], v)
		}
	}
	assertNoLeak(t, raw)
}

func noBatch([]storefrontadapter.ExternalGameEntry) error { return nil }

func TestEpicAdapter_NotConfigured_ReturnsError(t *testing.T) {
	fake := &fakeEpicClient{configured: false}
	a := NewAdapter(fake, "user1", MetadataCache{}, map[string]string{"k": "v"}, nil)

	err := a.GetLibrary(context.Background(), 10, noBatch)
	if err == nil {
		t.Fatal("expected error when legendary not configured, got nil")
	}
	// The snapshot fails the refresh-token pre-check too: a server
	// misconfiguration must not flag the user's sign-in.
	if errors.Is(err, storefrontadapter.ErrCredentials) {
		t.Errorf("err = %v, want a plain failure, not ErrCredentials", err)
	}
	if fake.restoreCalled || fake.getLibraryCalled || fake.captureCalled {
		t.Error("expected no client calls when not configured")
	}
}

func TestEpicAdapter_RestoresSnapshotBeforeFetch(t *testing.T) {
	snapshot := signedIn()
	fake := &fakeEpicClient{configured: true, captureSnapshot: map[string]string{}}
	a := NewAdapter(fake, "user1", MetadataCache{}, snapshot, nil)

	if err := a.GetLibrary(context.Background(), 10, noBatch); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !fake.restoreCalled {
		t.Error("expected RestoreSnapshot to be called")
	}
	if fake.restoredSnapshot["user.json"] != snapshot["user.json"] {
		t.Errorf("snapshot mismatch: got %v, want %v", fake.restoredSnapshot, snapshot)
	}
}

func TestEpicAdapter_PersistsNewSnapshotAfterSuccess(t *testing.T) {
	newSnapshot := refreshed()
	fake := &fakeEpicClient{configured: true, captureSnapshot: newSnapshot}

	var capturedSnapshot map[string]string
	onSnapshot := func(s map[string]string) error {
		capturedSnapshot = s
		return nil
	}
	a := NewAdapter(fake, "user1", MetadataCache{}, signedIn(), onSnapshot)

	if err := a.GetLibrary(context.Background(), 10, noBatch); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if capturedSnapshot == nil {
		t.Fatal("expected onSnapshot to be called")
	}
	if capturedSnapshot["user.json"] != newSnapshot["user.json"] {
		t.Errorf("snapshot content mismatch: got %v, want %v", capturedSnapshot, newSnapshot)
	}
}

func TestEpicAdapter_PersistsSnapshotEvenOnFetchError(t *testing.T) {
	newSnapshot := refreshed()
	fetchErr := errors.New("library fetch failed")
	fake := &fakeEpicClient{
		configured:      true,
		getLibraryErr:   fetchErr,
		captureSnapshot: newSnapshot,
	}
	var onSnapshotCalled bool
	onSnapshot := func(map[string]string) error {
		onSnapshotCalled = true
		return nil
	}
	a := NewAdapter(fake, "user1", MetadataCache{}, signedIn(), onSnapshot)

	err := a.GetLibrary(context.Background(), 10, noBatch)
	if !errors.Is(err, fetchErr) {
		t.Errorf("expected fetchErr, got %v", err)
	}
	if !onSnapshotCalled {
		t.Error("expected onSnapshot to be called even on fetch error")
	}
}

// A session whose placeholder metadata could not be removed holds files the
// snapshot must never store (#1702).
func TestEpicAdapter_SkipsPersistWhenSnapshotTainted(t *testing.T) {
	fetchErr := errors.Join(storefrontadapter.ErrRateLimited, errSnapshotTainted)
	fake := &fakeEpicClient{configured: true, getLibraryErr: fetchErr, captureSnapshot: refreshed()}
	persisted := false
	a := NewAdapter(fake, "user1", MetadataCache{}, signedIn(), func(map[string]string) error { persisted = true; return nil })

	err := a.GetLibrary(context.Background(), 10, noBatch)
	if !errors.Is(err, storefrontadapter.ErrRateLimited) {
		t.Errorf("err = %v, want the fetch error", err)
	}
	if persisted {
		t.Error("a snapshot holding placeholders was persisted")
	}
}

func TestEpicAdapter_SkipsPersistWhenSnapshotEmpty(t *testing.T) {
	fake := &fakeEpicClient{configured: true, captureSnapshot: map[string]string{}}
	var onSnapshotCalled bool
	onSnapshot := func(map[string]string) error {
		onSnapshotCalled = true
		return nil
	}
	a := NewAdapter(fake, "user1", MetadataCache{}, signedIn(), onSnapshot)

	if err := a.GetLibrary(context.Background(), 10, noBatch); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if onSnapshotCalled {
		t.Error("expected onSnapshot NOT to be called when captured snapshot is empty")
	}
}

func TestEpicAdapter_LegendaryAuthFailure_ReturnsErrCredentials(t *testing.T) {
	fake := &fakeEpicClient{
		configured:      true,
		getLibraryErr:   ErrAuthFailed,
		captureSnapshot: map[string]string{},
	}
	a := NewAdapter(fake, "user1", MetadataCache{}, signedIn(), nil)

	err := a.GetLibrary(context.Background(), 10, noBatch)
	if !errors.Is(err, storefrontadapter.ErrCredentials) {
		t.Errorf("expected storefrontadapter.ErrCredentials, got %v", err)
	}
}

func TestEpicAdapter_MapsEntriesToStorefrontFormat(t *testing.T) {
	fake := &fakeEpicClient{
		configured: true,
		library: []ExternalGameEntry{
			{ExternalID: "fortnite", Title: "Fortnite", OwnershipStatus: "owned"},
		},
		captureSnapshot: map[string]string{},
	}
	a := NewAdapter(fake, "user1", MetadataCache{}, signedIn(), nil)

	var received []storefrontadapter.ExternalGameEntry
	if err := a.GetLibrary(context.Background(), 10, func(batch []storefrontadapter.ExternalGameEntry) error {
		received = append(received, batch...)
		return nil
	}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(received) != 1 {
		t.Fatalf("expected 1 entry, got %d", len(received))
	}
	got := received[0]
	if got.ExternalID != "fortnite" || got.Title != "Fortnite" {
		t.Errorf("unexpected entry: %+v", got)
	}
	if len(got.Platforms) != 1 || got.Platforms[0] != "pc-windows" {
		t.Errorf("expected [pc-windows], got %v", got.Platforms)
	}
	if got.PlaytimeHours != 0 {
		t.Errorf("expected 0 playtime, got %v", got.PlaytimeHours)
	}
}

// TestEpicAdapter_MarksNotAGameByName: Epic tags some extras only as games,
// so a title whose name says it is not a game is handed on marked NotAGame,
// for the sync to skip when IGDB has no match for it (#2104).
func TestEpicAdapter_MarksNotAGameByName(t *testing.T) {
	fake := &fakeEpicClient{
		configured: true,
		library: []ExternalGameEntry{
			{ExternalID: "qube2ost", Title: "Q.U.B.E. 2 Soundtrack", OwnershipStatus: "owned"},
			{ExternalID: "qube2", Title: "Q.U.B.E. 2", OwnershipStatus: "owned"},
		},
		captureSnapshot: map[string]string{},
	}
	a := NewAdapter(fake, "user1", MetadataCache{}, signedIn(), nil)

	got := map[string]bool{} // ExternalID → NotAGame
	if err := a.GetLibrary(context.Background(), 10, func(batch []storefrontadapter.ExternalGameEntry) error {
		for _, e := range batch {
			got[e.ExternalID] = e.NotAGame
		}
		return nil
	}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := map[string]bool{"qube2ost": true, "qube2": false}
	if !maps.Equal(got, want) {
		t.Errorf("library (ExternalID → NotAGame) = %v, want %v", got, want)
	}
}

// TestEpicAdapter_ChunksLibraryIntoBatches covers the spec invariant from
// docs/sync.md § Epic: the adapter must re-chunk the client's single big
// batch into chunks of ≤10 before invoking the outer onBatch.
func TestEpicAdapter_ChunksLibraryIntoBatches(t *testing.T) {
	// A library of 25 entries.
	big := make([]ExternalGameEntry, 25)
	for i := range big {
		big[i] = ExternalGameEntry{
			ExternalID:      fmt.Sprintf("game-%02d", i),
			Title:           fmt.Sprintf("Game %02d", i),
			OwnershipStatus: "owned",
		}
	}
	fake := &fakeEpicClient{
		configured:      true,
		library:         big,
		captureSnapshot: map[string]string{},
	}
	a := NewAdapter(fake, "user1", MetadataCache{}, signedIn(), nil)

	var receivedSizes []int
	if err := a.GetLibrary(context.Background(), 10, func(batch []storefrontadapter.ExternalGameEntry) error {
		receivedSizes = append(receivedSizes, len(batch))
		return nil
	}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	wantSizes := []int{10, 10, 5}
	if len(receivedSizes) != len(wantSizes) {
		t.Fatalf("expected %d outer onBatch calls, got %d (sizes=%v)", len(wantSizes), len(receivedSizes), receivedSizes)
	}
	for i, got := range receivedSizes {
		if got != wantSizes[i] {
			t.Errorf("batch %d size: want %d, got %d", i, wantSizes[i], got)
		}
	}
}

// The session directory holds the user's Epic credentials, so it must be
// removed after every sync — and only after the refreshed snapshot is saved.
func TestEpicAdapter_ClosesSessionAfterSync(t *testing.T) {
	cases := []struct {
		name        string
		fake        *fakeEpicClient
		wantPersist bool
	}{
		{"success", &fakeEpicClient{configured: true, captureSnapshot: refreshed()}, true},
		{"fetch error", &fakeEpicClient{configured: true, getLibraryErr: errors.New("boom"), captureSnapshot: refreshed()}, true},
		// legendary deletes user.json when Epic refuses the sign-in.
		{"auth failure", &fakeEpicClient{configured: true, getLibraryErr: ErrAuthFailed, captureSnapshot: refused()}, false},
		{"restore error", &fakeEpicClient{configured: true, restoreErr: errors.New("disk full")}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fake := tc.fake
			persisted := false
			onSnapshot := func(map[string]string) error {
				persisted = true
				fake.persistedBeforeClose = !fake.closed
				return nil
			}
			a := NewAdapter(fake, "user1", MetadataCache{}, signedIn(), onSnapshot)
			_ = a.GetLibrary(context.Background(), 10, noBatch)
			if !fake.closed {
				t.Fatal("session was not closed")
			}
			if persisted != tc.wantPersist {
				t.Errorf("persisted = %v, want %v", persisted, tc.wantPersist)
			}
			if persisted && !fake.persistedBeforeClose {
				t.Error("snapshot was persisted after the session was closed")
			}
		})
	}
}

func TestEpicAdapter_SessionOpenError(t *testing.T) {
	openErr := errors.New("read-only fs")
	fake := &fakeEpicClient{configured: true, openErr: openErr}
	a := NewAdapter(fake, "user1", MetadataCache{}, signedIn(), nil)
	err := a.GetLibrary(context.Background(), 10, noBatch)
	if !errors.Is(err, openErr) || fake.restoreCalled {
		t.Fatalf("want open error before restore; err=%v restoreCalled=%v", err, fake.restoreCalled)
	}
}

// Legendary cannot sign in without a refresh token and crashes with a
// traceback that reads as an outage, so a stored sign-in without one is a
// credentials failure decided before legendary runs (#1533).
func TestEpicAdapter_PreCheckRefreshToken(t *testing.T) {
	fails := map[string]map[string]string{
		"no user.json":          {"version.json": "{}"},
		"empty file":            {"user.json": ""},
		"empty object":          {"user.json": "{}"},
		"null":                  {"user.json": "null"},
		"not JSON":              {"user.json": "{not json " + planted},
		"not an object":         {"user.json": `["refresh_token"]`},
		"no refresh_token":      {"user.json": `{"displayName":"` + planted + `","expires_at":"2099-01-01T00:00:00Z"}`},
		"empty refresh_token":   {"user.json": `{"refresh_token":""}`},
		"null refresh_token":    {"user.json": `{"refresh_token":null}`},
		"numeric refresh_token": {"user.json": `{"refresh_token":42}`},
	}
	for name, snapshot := range fails {
		t.Run(name, func(t *testing.T) {
			lines, raw := captureLogs(t)
			fake := &fakeEpicClient{configured: true, captureSnapshot: refreshed()}
			persisted := false
			a := NewAdapter(fake, "user1", MetadataCache{}, plantedSnapshot(snapshot), func(map[string]string) error { persisted = true; return nil })
			err := a.GetLibrary(context.Background(), 10, noBatch)
			wantReason := "user.json has no refresh token"
			if name == "no user.json" {
				wantReason = "no user.json"
			}
			assertSkipLine(t, lines("epic: stored sign-in unusable; legendary not run"), raw.String(), wantReason)
			if !errors.Is(err, storefrontadapter.ErrCredentials) {
				t.Errorf("err = %v, want ErrCredentials", err)
			}
			if fake.opened {
				t.Error("a session was opened for a sign-in with no refresh token")
			}
			if persisted {
				t.Error("onSnapshot was called")
			}
		})
	}

	t.Run("only a refresh token", func(t *testing.T) {
		lines, raw := captureLogs(t)
		fake := &fakeEpicClient{configured: true, captureSnapshot: refreshed()}
		a := NewAdapter(fake, "user1", MetadataCache{}, plantedSnapshot(map[string]string{"user.json": `{"refresh_token":"` + planted + `"}`}), nil)
		if err := a.GetLibrary(context.Background(), 10, noBatch); err != nil {
			t.Fatalf("err = %v, want nil", err)
		}
		if got := lines("epic: stored sign-in unusable; legendary not run"); len(got) != 0 {
			t.Errorf("usable sign-in logged as unusable:\n%s", raw)
		}
		assertNoLeak(t, raw.String())
		if !fake.getLibraryCalled {
			t.Error("legendary was not run")
		}
	})
}

// A capture with no refresh token is never persisted, whatever the fetch
// returned: saving it would replace the stored sign-in with one legendary
// cannot use (#1533). One that has a refresh token is persisted as before.
func TestEpicAdapter_PersistsOnlyCaptureWithRefreshToken(t *testing.T) {
	outcomes := map[string]error{
		"success":             nil,
		"plain failure":       errors.New("boom"),
		"credentials failure": ErrAuthFailed,
	}
	captures := map[string]struct {
		snapshot    map[string]string
		wantPersist bool
		wantReason  string // the not-persisted line's reason; "" when persisted
	}{
		"refresh token":    {plantedSnapshot(map[string]string{"user.json": `{"displayName":"` + planted + `","refresh_token":"` + planted + `"}`}), true, ""},
		"no user.json":     {plantedSnapshot(nil), false, "no user.json"},
		"user.json cut":    {plantedSnapshot(map[string]string{"user.json": `{"refresh_token":"` + planted}), false, "user.json has no refresh token"},
		"empty capture":    {map[string]string{}, false, "no user.json"},
		"no refresh_token": {plantedSnapshot(map[string]string{"user.json": `{"displayName":"` + planted + `","expires_at":"x"}`}), false, "user.json has no refresh token"},
	}
	for outcome, fetchErr := range outcomes {
		for capture, c := range captures {
			t.Run(outcome+"/"+capture, func(t *testing.T) {
				lines, raw := captureLogs(t)
				fake := &fakeEpicClient{configured: true, getLibraryErr: fetchErr, captureSnapshot: c.snapshot}
				var got map[string]string
				a := NewAdapter(fake, "user1", MetadataCache{}, plantedSnapshot(signInWith(planted)), func(s map[string]string) error { got = s; return nil })
				err := a.GetLibrary(context.Background(), 10, noBatch)
				if (err == nil) != (fetchErr == nil) {
					t.Fatalf("err = %v, want fetch error %v", err, fetchErr)
				}
				if (got != nil) != c.wantPersist {
					t.Errorf("persisted = %v, want %v", got != nil, c.wantPersist)
				}
				dropped := lines("epic: captured sign-in not persisted; stored sign-in kept")
				if c.wantReason == "" {
					if len(dropped) != 0 {
						t.Errorf("persisted capture logged as dropped:\n%s", raw)
					}
					assertNoLeak(t, raw.String())
					return
				}
				assertSkipLine(t, dropped, raw.String(), c.wantReason)
			})
		}
	}
}

// The Owned extras come from the library fetch the sync already ran, so a
// sync runs legendary list no more often than before, and from a fetch that
// completed only: otherwise the sync would remove imported DLC missing from a
// partial list.
func TestAdapter_GetOwnedExtras(t *testing.T) {
	extras := []storefrontadapter.OwnedExtra{{ExternalID: "dlc456", Title: "Expansion",
		Platforms: []string{"pc-windows"}, ParentExternalID: "main123", ParentTitle: "Main Game"}}
	game := []ExternalGameEntry{{ExternalID: "main123", Title: "Main Game"}}
	noop := func([]storefrontadapter.ExternalGameEntry) error { return nil }

	newLister := func(fake *fakeEpicClient) (*Adapter, *Adapter) {
		a := NewAdapter(fake, "user1", MetadataCache{}, signedIn(), nil)
		return a, a
	}

	t.Run("from the completed fetch, without another run", func(t *testing.T) {
		fake := &fakeEpicClient{configured: true, library: game, extras: extras, captureSnapshot: refreshed()}
		a, lister := newLister(fake)
		if err := a.GetLibrary(context.Background(), 10, noop); err != nil {
			t.Fatal(err)
		}
		got, err := lister.GetOwnedExtras(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, extras) {
			t.Fatalf("extras = %+v, want %+v", got, extras)
		}
		if fake.getLibraryCalls != 1 {
			t.Fatalf("legendary list ran %d times, want 1", fake.getLibraryCalls)
		}
	})

	t.Run("an error before any fetch", func(t *testing.T) {
		_, lister := newLister(&fakeEpicClient{configured: true})
		if got, err := lister.GetOwnedExtras(context.Background()); err == nil {
			t.Fatalf("extras = %+v, want an error", got)
		}
	})

	failures := []struct {
		name    string
		fake    *fakeEpicClient
		onBatch func([]storefrontadapter.ExternalGameEntry) error
	}{
		{"the list failed", &fakeEpicClient{configured: true, getLibraryErr: errors.New("boom")}, noop},
		{"a batch failed", &fakeEpicClient{configured: true, library: game, extras: extras},
			func([]storefrontadapter.ExternalGameEntry) error { return errors.New("write failed") }},
	}
	for _, tc := range failures {
		t.Run("an error when "+tc.name, func(t *testing.T) {
			a, lister := newLister(tc.fake)
			if err := a.GetLibrary(context.Background(), 10, tc.onBatch); err == nil {
				t.Fatal("GetLibrary succeeded, want its failure")
			}
			if got, err := lister.GetOwnedExtras(context.Background()); err == nil {
				t.Fatalf("extras = %+v, want an error", got)
			}
		})
	}

	t.Run("an error after a later fetch failed", func(t *testing.T) {
		fake := &fakeEpicClient{configured: true, library: game, extras: extras, captureSnapshot: refreshed()}
		a, lister := newLister(fake)
		if err := a.GetLibrary(context.Background(), 10, noop); err != nil {
			t.Fatal(err)
		}
		fake.getLibraryErr = errors.New("boom")
		if err := a.GetLibrary(context.Background(), 10, noop); err == nil {
			t.Fatal("GetLibrary succeeded, want its failure")
		}
		if got, err := lister.GetOwnedExtras(context.Background()); err == nil {
			t.Fatalf("extras = %+v, want an error, not the earlier fetch's list", got)
		}
	})
}
