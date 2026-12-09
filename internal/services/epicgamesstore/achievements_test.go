package epicgamesstore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/drzero42/nexorious/internal/logging"
	"github.com/drzero42/nexorious/internal/services/storefrontadapter"
)

func intp(n int) *int { return &n }

// game is a library entry in namespace ns with total achievements (nil: none),
// whose definitions legendary holds when total is above 0.
func game(app, ns string, total *int) ExternalGameEntry {
	return ExternalGameEntry{
		ExternalID: app, Title: "Title " + app, Namespace: ns, OwnershipStatus: "owned",
		AchievementsTotal: total, achievementDefs: total != nil,
	}
}

// counts is a game's emitted counts, "-" for none.
func counts(e storefrontadapter.ExternalGameEntry) string {
	if e.AchievementsUnlocked == nil && e.AchievementsTotal == nil {
		return "-"
	}
	if e.AchievementsUnlocked == nil || e.AchievementsTotal == nil {
		return "half"
	}
	return fmt.Sprintf("%d/%d", *e.AchievementsUnlocked, *e.AchievementsTotal)
}

// syncAchievements runs a sync on fake with the runs in listed order, and
// returns each game's counts and the order games were emitted in.
func syncAchievements(t *testing.T, ctx context.Context, fake *fakeEpicClient) (got map[string]string, order []string, err error) {
	t.Helper()
	fake.configured = true
	if fake.captureSnapshot == nil {
		fake.captureSnapshot = refreshed()
	}
	a := NewAdapter(fake, "user1", MetadataCache{}, signedIn(), func(map[string]string) error { return nil }).(*Adapter)
	a.shuffle = func(int, func(i, j int)) {}
	got = map[string]string{}
	err = a.GetLibrary(ctx, 10, func(batch []storefrontadapter.ExternalGameEntry) error {
		for _, e := range batch {
			if _, dup := got[e.ExternalID]; dup {
				t.Errorf("%s emitted twice", e.ExternalID)
			}
			got[e.ExternalID] = counts(e)
			order = append(order, e.ExternalID)
		}
		return nil
	})
	return got, order, err
}

func TestAdapterAchievements_CountsPerNamespace(t *testing.T) {
	fake := &fakeEpicClient{
		libraryBatches: [][]ExternalGameEntry{{
			game("none", "ns-none", nil),
			game("a1", "ns-a", intp(10)),
			game("a2", "ns-a", intp(4)),
			{ExternalID: "a3", Namespace: "ns-a", AchievementsTotal: intp(7)}, // no definitions
			game("unplayed", "ns-u", intp(5)),
			game("zero", "ns-z", intp(3)),
		}},
		unlocked: func(ns, _ string) (*int, error) {
			switch ns {
			case "ns-a":
				return intp(2), nil
			case "ns-z":
				return intp(0), nil
			}
			return nil, nil // no player record
		},
	}
	got, order, err := syncAchievements(t, context.Background(), fake)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"none": "-", "a1": "2/10", "a2": "2/4", "a3": "2/7", "unplayed": "-", "zero": "0/3"}
	for app, w := range want {
		if got[app] != w {
			t.Errorf("%s = %s, want %s", app, got[app], w)
		}
	}
	// One run per namespace, given a game with definitions; the snapshot is
	// stored after the list, before the first run, and after the last.
	wantEvents := []string{"capture", "run ns-a a1", "run ns-u unplayed", "run ns-z zero", "capture"}
	if !slices.Equal(fake.events, wantEvents) {
		t.Errorf("events = %v, want %v", fake.events, wantEvents)
	}
	if order[0] != "none" {
		t.Errorf("emitted %v, want the game that needs no run first", order)
	}
}

func TestAdapterAchievements_NamespaceWithoutDefinitionsNeedsNoRun(t *testing.T) {
	fake := &fakeEpicClient{libraryBatches: [][]ExternalGameEntry{{
		{ExternalID: "x", Namespace: "ns-x", AchievementsTotal: intp(3)},
	}}}
	got, _, err := syncAchievements(t, context.Background(), fake)
	if err != nil || got["x"] != "-" {
		t.Fatalf("err = %v, x = %s; want no counts", err, got["x"])
	}
	if slices.ContainsFunc(fake.events, func(e string) bool { return strings.HasPrefix(e, "run ") }) {
		t.Errorf("events = %v, want no run", fake.events)
	}
}

// library of n namespaces with one game each, g0..g(n-1).
func runLibrary(n int) [][]ExternalGameEntry {
	var games []ExternalGameEntry
	for i := range n {
		games = append(games, game(fmt.Sprintf("g%d", i), fmt.Sprintf("ns%d", i), intp(5)))
	}
	return [][]ExternalGameEntry{games}
}

func runsOf(events []string) int {
	n := 0
	for _, e := range events {
		if strings.HasPrefix(e, "run ") {
			n++
		}
	}
	return n
}

func TestAdapterAchievements_EndsEarly(t *testing.T) {
	failing := errors.Join(errNotAnswered, errors.New("crash"))
	cases := []struct {
		name     string
		unlocked func(ns, app string) (*int, error)
		ctx      func() (context.Context, context.CancelFunc)
		wantRuns int
		want     map[string]string
		wantCaps int
	}{
		{
			name: "a failed run keeps counts; the others go on",
			unlocked: func(ns, _ string) (*int, error) {
				if ns == "ns1" {
					return nil, failing
				}
				return intp(1), nil
			},
			wantRuns: 5, want: map[string]string{"g0": "1/5", "g1": "-", "g2": "1/5", "g4": "1/5"}, wantCaps: 2,
		},
		{
			name:     "failed runs in a row",
			unlocked: func(string, string) (*int, error) { return nil, failing },
			wantRuns: maxFailedRunsInARow, want: map[string]string{"g0": "-", "g4": "-"}, wantCaps: 2,
		},
		{
			name: "a rate limit that outlasts its retries",
			unlocked: func(ns, _ string) (*int, error) {
				if ns == "ns1" {
					return nil, fmt.Errorf("%w: retries spent", storefrontadapter.ErrRateLimited)
				}
				return intp(1), nil
			},
			wantRuns: 2, want: map[string]string{"g0": "1/5", "g1": "-", "g2": "-", "g4": "-"}, wantCaps: 2,
		},
		{
			name: "the sync deadline is near",
			ctx: func() (context.Context, context.CancelFunc) {
				return context.WithTimeout(context.Background(), dispatchMargin-time.Minute)
			},
			wantRuns: 0, want: map[string]string{"g0": "-", "g4": "-"}, wantCaps: 2,
		},
		{
			name: "placeholders not removed: the capture is not stored",
			unlocked: func(ns, _ string) (*int, error) {
				if ns == "ns1" {
					return nil, fmt.Errorf("%w: disk", errSnapshotTainted)
				}
				return intp(1), nil
			},
			wantRuns: 2, want: map[string]string{"g0": "1/5", "g1": "-", "g4": "-"}, wantCaps: 1,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			if tc.ctx != nil {
				var cancel context.CancelFunc
				ctx, cancel = tc.ctx()
				defer cancel()
			}
			fake := &fakeEpicClient{libraryBatches: runLibrary(5), unlocked: tc.unlocked}
			got, _, err := syncAchievements(t, ctx, fake)
			if err != nil {
				t.Fatalf("err = %v, want the sync to succeed", err)
			}
			if len(got) != 5 {
				t.Errorf("emitted %d games, want all 5", len(got))
			}
			for app, w := range tc.want {
				if got[app] != w {
					t.Errorf("%s = %s, want %s", app, got[app], w)
				}
			}
			if n := runsOf(fake.events); n != tc.wantRuns {
				t.Errorf("%d runs, want %d (events %v)", n, tc.wantRuns, fake.events)
			}
			if n := slices.Index(fake.events, "capture"); n != 0 {
				t.Errorf("events = %v, want the capture before the first run", fake.events)
			}
			if n := strings.Count(strings.Join(fake.events, ","), "capture"); n != tc.wantCaps {
				t.Errorf("%d captures, want %d", n, tc.wantCaps)
			}
		})
	}
}

func TestAdapterAchievements_RefusedSignInEndsTheSync(t *testing.T) {
	refusals := map[string]error{
		"a refused sign-in": ErrAuthFailed,
		// The refusal wins over the cleanup failure (#1706).
		"a refused sign-in and placeholders not removed": errors.Join(ErrAuthFailed, fmt.Errorf("%w: disk", errSnapshotTainted)),
	}
	for name, refusal := range refusals {
		t.Run(name, func(t *testing.T) {
			fake := &fakeEpicClient{
				libraryBatches: runLibrary(4),
				unlocked: func(ns, _ string) (*int, error) {
					if ns == "ns1" {
						return nil, refusal
					}
					return intp(1), nil
				},
			}
			got, _, err := syncAchievements(t, context.Background(), fake)
			if !errors.Is(err, storefrontadapter.ErrCredentials) {
				t.Fatalf("err = %v, want ErrCredentials", err)
			}
			if want := map[string]string{"g0": "1/5"}; len(got) != 1 || got["g0"] != want["g0"] {
				t.Errorf("emitted %v, want only the game reached before the refusal", got)
			}
			if n := runsOf(fake.events); n != 2 {
				t.Errorf("%d runs, want the runs to end at the refusal", n)
			}
			if fake.events[len(fake.events)-1] == "capture" {
				t.Errorf("events = %v, want no capture after the refusal", fake.events)
			}
		})
	}
}

// A run whose placeholders could not be removed is logged once, by the
// session: the adapter adds no "run failed" line, which would call a local
// file failure an external API one (#1706). It still counts as failed.
func TestAdapterAchievements_TaintedRunLogsNoRunFailure(t *testing.T) {
	lines, raw := captureLogs(t)
	fake := &fakeEpicClient{
		libraryBatches: runLibrary(4),
		unlocked: func(ns, _ string) (*int, error) {
			if ns == "ns1" {
				return nil, fmt.Errorf("%w: disk", errSnapshotTainted)
			}
			return intp(1), nil
		},
	}
	if _, _, err := syncAchievements(t, context.Background(), fake); err != nil {
		t.Fatalf("err = %v, want the sync to succeed", err)
	}
	if got := lines("epic: achievements run failed; its games keep their counts"); len(got) != 0 {
		t.Errorf("tainted run logged as a failed run:\n%s", raw)
	}
	if got := lines("epic: placeholder metadata not removed; snapshot not stored"); len(got) != 0 {
		t.Errorf("adapter logged the cleanup failure the session logs:\n%s", raw)
	}
	ended := lines("epic: achievements runs ended early; the rest keep their counts")
	if len(ended) != 1 {
		t.Fatalf("want one summary line, got:\n%s", raw)
	}
	if ended[0]["failed"] != float64(1) || ended[0]["reason"] != "placeholder metadata not removed" {
		t.Errorf("summary = %v, want failed 1 and the placeholder reason", ended[0])
	}
	if c, ok := ended[0][logging.KeyCategory]; ok {
		t.Errorf("summary category = %v, want none for a local file failure", c)
	}
}

func TestAdapterAchievements_ShuffledOrder(t *testing.T) {
	fake := &fakeEpicClient{configured: true, libraryBatches: runLibrary(3), captureSnapshot: refreshed()}
	a := NewAdapter(fake, "user1", MetadataCache{}, signedIn(), nil).(*Adapter)
	a.shuffle = func(n int, swap func(i, j int)) {
		for i := range n / 2 {
			swap(i, n-1-i)
		}
	}
	if err := a.GetLibrary(context.Background(), 10, noBatch); err != nil {
		t.Fatal(err)
	}
	want := []string{"capture", "run ns2 g2", "run ns1 g1", "run ns0 g0", "capture"}
	if !slices.Equal(fake.events, want) {
		t.Errorf("events = %v, want %v", fake.events, want)
	}
}

// achievements fakes `legendary achievements <app> --json` on top of the
// metadata fetch goLegendary models: the run lists the library, then asks
// Epic for the game's namespace only when the game has achievement
// definitions.
func (g *goLegendary) achievements(app string) ([]byte, []byte, error) {
	g.achievementRuns = append(g.achievementRuns, app)
	if g.signInRefused {
		return nil, nil, &legendaryExitError{subcommand: "achievements", stderr: "[Core] ERROR: " + signInRefusedLine + "\n[cli] ERROR: Login failed! Unable to check for EULAs."}
	}
	if _, stderr, err := g.list(); err != nil {
		return nil, stderr, err
	}
	meta := g.readMeta(app)
	ach, _ := meta["achievements"].(map[string]any)
	defs, _ := ach["achievements"].([]any)
	if len(defs) == 0 {
		return nil, []byte(`[cli] INFO: No achievements found for "` + app + `"`), nil
	}
	ns := "ns-" + app
	g.playerQueries++
	if g.achLimited != nil && g.achLimited(g.playerQueries) {
		return nil, nil, &legendaryExitError{subcommand: "achievements", stderr: "Traceback (most recent call last):\nrequests.exceptions.HTTPError: 429 Client Error: Too Many Requests for url: https://api.epicgames.dev/graphql"}
	}
	records := map[string]any{}
	if data, err := os.ReadFile(filepath.Join(g.dir, achievementsFile)); err == nil {
		if err := json.Unmarshal(data, &records); err != nil {
			g.t.Fatal(err)
		}
	}
	records[ns] = g.records[ns]
	g.writeJSON(achievementsFile, records)
	if g.crashAfterAnswer {
		return nil, nil, &legendaryExitError{subcommand: "achievements", stderr: "Traceback (most recent call last):\nKeyError: 'playerAchievements'"}
	}
	return []byte(`{"user_unlocked":0}`), nil, nil
}

func TestFetchUnlocked(t *testing.T) {
	assets := []fakeAsset{{name: "a", build: "1", achievements: 4, sidecarRev: 2}, {name: "b", build: "1", sidecarRev: 3}}
	cases := []struct {
		name      string
		app       string
		prepare   func(g *goLegendary)
		want      *int
		wantErr   error
		wantQuery int
	}{
		{"a player record", "a", func(g *goLegendary) {
			g.records = map[string]any{"ns-a": map[string]any{"totalUnlocked": 3, "playerAchievements": []any{}}}
		}, intp(3), nil, 1},
		{"no player record", "a", nil, nil, nil, 1},
		{"no definitions: Epic is not asked", "b", nil, nil, errNotAnswered, 0},
		{"a crash after the answer is stored", "a", func(g *goLegendary) {
			g.records = map[string]any{"ns-a": map[string]any{"totalUnlocked": 1}}
			g.crashAfterAnswer = true
		}, intp(1), nil, 1},
		{"a rate limit waited out", "a", func(g *goLegendary) {
			g.records = map[string]any{"ns-a": map[string]any{"totalUnlocked": 2}}
			g.achLimited = func(n int) bool { return n == 1 }
		}, intp(2), nil, 2},
		{"a rate limit that outlasts its retries", "a", func(g *goLegendary) {
			g.achLimited = func(int) bool { return true }
		}, nil, storefrontadapter.ErrRateLimited, 4},
		{"a refused sign-in", "a", func(g *goLegendary) { g.signInRefused = true }, nil, ErrAuthFailed, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := openTestSession(t)
			g := newGoLegendary(t, s, assets)
			if _, err := listAll(t, s); err != nil {
				t.Fatal(err)
			}
			if tc.prepare != nil {
				tc.prepare(g)
			}
			g.fetched = nil
			got, err := s.FetchUnlocked(context.Background(), "ns-"+tc.app, tc.app)
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("err = %v, want %v", err, tc.wantErr)
				}
			} else if err != nil {
				t.Fatalf("err = %v", err)
			}
			if (got == nil) != (tc.want == nil) || (got != nil && *got != *tc.want) {
				t.Errorf("unlocked = %v, want %v", got, tc.want)
			}
			if g.playerQueries != tc.wantQuery {
				t.Errorf("%d player queries, want %d", g.playerQueries, tc.wantQuery)
			}
			// No run fetched a game for its sidecar alone.
			for i, n := range g.fetched {
				if n != 0 {
					t.Errorf("run %d fetched metadata for %d games, want none", i, n)
				}
			}
			assertNoPlaceholders(t, s)
			snap, err := s.CaptureSnapshot()
			if err != nil {
				t.Fatal(err)
			}
			if _, ok := snap[achievementsFile]; ok {
				t.Errorf("achievements.json reached the snapshot")
			}
		})
	}
}

// A placeholder FetchUnlocked cannot remove taints the snapshot, and is
// logged once; a refused sign-in in the same run still wins (#1706).
func TestFetchUnlocked_PlaceholderNotRemoved(t *testing.T) {
	for _, refused := range []bool{false, true} {
		t.Run(fmt.Sprintf("refused=%v", refused), func(t *testing.T) {
			s := openTestSession(t)
			assets := []fakeAsset{{name: "a", build: "1", achievements: 4, sidecarRev: 2}, {name: "b", build: "1", sidecarRev: 3}}
			g := newGoLegendary(t, s, assets)
			if _, err := listAll(t, s); err != nil {
				t.Fatal(err)
			}
			// b's sidecar goes stale, so the run masks b; after the run, its
			// metadata cannot be read back.
			g.assets[1].sidecarRev = 4
			g.writeAssets()
			g.signInRefused = refused
			s.run = func(ctx context.Context, subcommand string, args ...string) ([]byte, []byte, error) {
				stdout, stderr, err := g.run(ctx, subcommand, args...)
				path := s.metaPath("b")
				if rmErr := os.Remove(path); rmErr != nil {
					t.Fatal(rmErr)
				}
				if mkErr := os.Mkdir(path, 0o750); mkErr != nil {
					t.Fatal(mkErr)
				}
				return stdout, stderr, err
			}
			lines, raw := captureLogs(t)
			_, err := s.FetchUnlocked(context.Background(), "ns-a", "a")
			if !errors.Is(err, errSnapshotTainted) {
				t.Errorf("err = %v, want errSnapshotTainted", err)
			}
			if errors.Is(err, ErrAuthFailed) != refused {
				t.Errorf("err = %v, want ErrAuthFailed %v", err, refused)
			}
			if got := lines("epic: placeholder metadata not removed; snapshot not stored"); len(got) != 1 {
				t.Errorf("want the cleanup failure logged once, got:\n%s", raw)
			}
		})
	}
}

func TestParseLegendaryList_AchievementTotals(t *testing.T) {
	out := []byte(`[
		{"app_name":"some","app_title":"S","metadata":{"namespace":"n1"},"achievements":{"total_achievements":12,"achievements":[{"achievement":{}}]}},
		{"app_name":"null","app_title":"N","metadata":{"namespace":"n2"},"achievements":{"total_achievements":null,"achievements":[]}},
		{"app_name":"zero","app_title":"Z","metadata":{"namespace":"n3"},"achievements":{"total_achievements":0}},
		{"app_name":"old","app_title":"O","metadata":{"namespace":"n4"}}
	]`)
	entries, err := parseLegendaryList(out)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		switch e.ExternalID {
		case "some":
			if e.AchievementsTotal == nil || *e.AchievementsTotal != 12 || !e.achievementDefs {
				t.Errorf("some: total %v, defs %v; want 12 with definitions", e.AchievementsTotal, e.achievementDefs)
			}
		default:
			if e.AchievementsTotal != nil {
				t.Errorf("%s: total %d, want nil", e.ExternalID, *e.AchievementsTotal)
			}
		}
	}
}
