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
	"testing/synctest"
	"time"

	"github.com/drzero42/nexorious/internal/services/storefrontadapter"
)

// fakeAsset is one game Epic lists for the account.
type fakeAsset struct {
	name         string
	build        string
	sidecarRev   int
	achievements int // how many Epic defines; 0: Epic's null totals
}

// goLegendary is legendary's metadata-fetch logic (get_game_and_dlc_list in
// legendary 0.21.1's core.py) ported to Go, run on the session's files: it
// decides what to fetch the way legendary does, fetches on "threads" when
// more than 5 games need it, and when Epic rate-limits it, it crashes the way
// legendary does in its unguarded retry pass. When legendary's logic changes,
// change it here.
type goLegendary struct {
	t       *testing.T
	dir     string // the session's legendary config dir
	version string
	assets  []fakeAsset
	// limited reports whether Epic answers the n-th achievements request of
	// list run run with a 429.
	limited func(run, n int) bool

	listRuns int
	fetched  []int // per list run: the games legendary scheduled a fetch for

	// The achievements command (achievements): records is Epic's player
	// record per namespace (absent: none); achLimited reports whether Epic
	// answers the n-th player query with a 429; signInRefused refuses the
	// sign-in; crashAfterAnswer crashes after the answer is stored.
	records          map[string]any
	achLimited       func(n int) bool
	signInRefused    bool
	crashAfterAnswer bool
	achievementRuns  []string
	playerQueries    int
}

func newGoLegendary(t *testing.T, s *session, assets []fakeAsset) *goLegendary {
	t.Helper()
	g := &goLegendary{t: t, dir: s.legendaryDir(), version: "0.21.1", assets: assets}
	s.run = g.run
	s.rateLimitWaits = []time.Duration{time.Millisecond, time.Millisecond, time.Millisecond}
	s.batchInterval = 0
	if err := os.MkdirAll(filepath.Join(g.dir, metadataDir), 0o750); err != nil {
		t.Fatal(err)
	}
	return g
}

func (g *goLegendary) newRules() bool { return g.version == "0.21.1" }

func (g *goLegendary) run(_ context.Context, subcommand string, args ...string) ([]byte, []byte, error) {
	switch subcommand {
	case "achievements":
		return g.achievements(args[0])
	case "--version":
		return fmt.Appendf(nil, "legendary version %q, codename \"Lowlife\"\n", g.version), nil, nil
	case "list-installed":
		var installed map[string]any
		if data, err := os.ReadFile(filepath.Join(g.dir, installedFile)); err == nil {
			if err := json.Unmarshal(data, &installed); err != nil {
				g.t.Fatal(err)
			}
		}
		if len(installed) > 0 {
			g.writeAssets()
		}
		return []byte("[]"), nil, nil
	case "list":
		return g.list()
	}
	g.t.Fatalf("unexpected legendary %s", subcommand)
	return nil, nil, nil
}

func (g *goLegendary) writeAssets() {
	var list []map[string]any
	for _, a := range g.assets {
		list = append(list, map[string]any{"app_name": a.name, "build_version": a.build, "namespace": "ns-" + a.name, "sidecar_rev": a.sidecarRev})
	}
	g.writeJSON(assetsFile, map[string]any{"Windows": list})
}

func (g *goLegendary) writeJSON(name string, v any) {
	data, err := json.Marshal(v)
	if err != nil {
		g.t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(g.dir, name), data, 0o600); err != nil {
		g.t.Fatal(err)
	}
}

// pyTruthy is Python's truth value of a decoded JSON value.
func pyTruthy(v any) bool {
	switch t := v.(type) {
	case nil:
		return false
	case map[string]any:
		return len(t) > 0
	case []any:
		return len(t) > 0
	case string:
		return t != ""
	case bool:
		return t
	case float64:
		return t != 0
	}
	return true
}

func (g *goLegendary) readMeta(name string) map[string]any {
	data, err := os.ReadFile(filepath.Join(g.dir, metadataDir, name+".json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		g.t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		g.t.Fatal(err)
	}
	return m
}

func (g *goLegendary) list() ([]byte, []byte, error) {
	g.listRuns++
	run := g.listRuns
	g.writeAssets() // update_assets=True
	type item struct {
		name    string
		sidecar bool
	}
	var fetchList []item
	for _, a := range g.assets {
		game := g.readMeta(a.name)
		if game == nil {
			fetchList = append(fetchList, item{a.name, false})
			continue
		}
		infos, _ := game["asset_infos"].(map[string]any)
		win, _ := infos["Windows"].(map[string]any)
		assetUpdated := win == nil || win["build_version"] != a.build
		var sidecarUpdated, achievementsUpdated bool
		if g.newRules() {
			sidecar, _ := game["sidecar"].(map[string]any)
			sidecarUpdated = a.sidecarRev > 0 && (!pyTruthy(game["sidecar"]) || sidecar["rev"] != float64(a.sidecarRev))
			achievementsUpdated = !pyTruthy(game["achievements"]) || assetUpdated
		}
		if assetUpdated || sidecarUpdated || achievementsUpdated {
			fetchList = append(fetchList, item{a.name, sidecarUpdated})
		}
	}
	g.fetched = append(g.fetched, len(fetchList))
	stderr := "[cli] INFO: Getting game list... (this may take a while)\n"
	if len(fetchList) > 0 {
		stderr += fmt.Sprintf("[Core] INFO: Fetching metadata for %d app(s).\n", len(fetchList))
	}

	requests := 0
	fetch := func(name string, sidecar bool) bool {
		requests++
		if g.limited != nil && g.limited(run, requests) {
			return false
		}
		var a fakeAsset
		for _, x := range g.assets {
			if x.name == name {
				a = x
			}
		}
		meta := map[string]any{
			"app_name": name, "app_title": "Title " + name, "metadata": map[string]any{"namespace": "ns-" + name},
			"asset_infos": map[string]any{"Windows": map[string]any{"app_name": name, "build_version": a.build, "sidecar_rev": a.sidecarRev}},
			"base_urls":   []any{}, "sidecar": nil,
		}
		if sidecar && a.sidecarRev > 0 {
			meta["sidecar"] = map[string]any{"config": map[string]any{}, "rev": a.sidecarRev}
		}
		if g.newRules() {
			// A game with no achievements: Epic's null totals are real data.
			meta["achievements"] = map[string]any{"namespace": "ns-" + name, "total_achievements": nil}
			if a.achievements > 0 {
				defs := make([]any, a.achievements)
				for i := range defs {
					defs[i] = map[string]any{"achievement": map[string]any{"name": fmt.Sprint(i)}}
				}
				meta["achievements"] = map[string]any{"namespace": "ns-" + name, "total_achievements": a.achievements, "achievements": defs}
			}
		}
		g.writeJSON(filepath.Join(metadataDir, name+".json"), meta)
		return true
	}
	still := map[string]bool{}
	for _, it := range fetchList {
		still[it.name] = true
	}
	if len(fetchList) > 5 {
		for _, it := range fetchList {
			if fetch(it.name, it.sidecar) {
				delete(still, it.name)
			}
		}
	}
	for _, a := range g.assets {
		if g.readMeta(a.name) == nil || still[a.name] {
			if !fetch(a.name, true) {
				return nil, []byte(stderr + "Traceback (most recent call last):\n  File \"legendary/core.py\", line 590, in fetch_game_meta\n" +
						"requests.exceptions.HTTPError: 429 Client Error: Too Many Requests for url: https://launcher.store.epicgames.com/graphql"),
					&legendaryExitError{subcommand: "list", stderr: "Traceback (most recent call last):\nrequests.exceptions.HTTPError: 429 Client Error: Too Many Requests for url: https://launcher.store.epicgames.com/graphql"}
			}
			delete(still, a.name)
		}
	}

	var out []map[string]any
	aliases := map[string]any{}
	for _, a := range g.assets {
		m := g.readMeta(a.name)
		out = append(out, map[string]any{"app_name": a.name, "app_title": m["app_title"], "metadata": m["metadata"], "achievements": m["achievements"]})
		aliases[strings.ToLower(m["app_title"].(string))] = a.name
	}
	if len(fetchList) > 0 {
		g.writeJSON(aliasesFile, aliases)
	}
	data, err := json.Marshal(out)
	if err != nil {
		g.t.Fatal(err)
	}
	return data, []byte(stderr), nil
}

// library is n games; every third has a sidecar.
func library(n int) []fakeAsset {
	var out []fakeAsset
	for i := range n {
		a := fakeAsset{name: fmt.Sprintf("game%03d", i), build: "1"}
		if i%3 == 0 {
			a.sidecarRev = 2
		}
		out = append(out, a)
	}
	return out
}

func listAll(t *testing.T, s *session) ([]ExternalGameEntry, error) {
	t.Helper()
	games, _, err := s.GetLibrary(context.Background())
	return games, err
}

// assertNoPlaceholders fails when the session's files hold anything the
// adapter wrote for a run, or metadata for a game legendary never fetched.
func assertNoPlaceholders(t *testing.T, s *session) {
	t.Helper()
	snap, err := s.CaptureSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	for path, content := range snap {
		if strings.Contains(content, placeholderKey) || strings.Contains(content, "nexorious-placeholder") {
			t.Errorf("%s holds a placeholder: %s", path, content)
		}
		if strings.HasPrefix(path, metadataDir+"/") && !strings.Contains(content, `"Title `) {
			t.Errorf("%s is not metadata legendary fetched: %s", path, content)
		}
		if path == aliasesFile && strings.Contains(content, `"game`) && !strings.Contains(content, `"title game`) {
			t.Errorf("aliases.json built from placeholder titles: %s", content)
		}
	}
	if _, ok := snap[installedFile]; ok {
		t.Errorf("installed.json left in the snapshot: %s", snap[installedFile])
	}
}

func TestListLibrary_FetchesInBoundedRuns(t *testing.T) {
	s := openTestSession(t)
	g := newGoLegendary(t, s, library(60))

	got, err := listAll(t, s)
	if err != nil {
		t.Fatalf("GetLibrary: %v", err)
	}
	if len(got) != 60 {
		t.Fatalf("got %d games, want 60", len(got))
	}
	for _, e := range got {
		if e.Title != "Title "+e.ExternalID {
			t.Errorf("%s listed with title %q, want legendary's", e.ExternalID, e.Title)
		}
	}
	if want := []int{25, 25, 10}; !slices.Equal(g.fetched, want) {
		t.Errorf("fetched per run = %v, want %v (no game fetched for its sidecar alone)", g.fetched, want)
	}
	assertNoPlaceholders(t, s)
	// Runs that had placeholders built aliases.json from their titles, so a
	// batched sync leaves it for legendary to rebuild.
	if _, err := os.Stat(filepath.Join(s.legendaryDir(), aliasesFile)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("aliases.json kept after a batched sync (stat err = %v)", err)
	}

	// The next sync finds the whole library current: one run, no fetch.
	g.fetched = nil
	if _, err := listAll(t, s); err != nil {
		t.Fatalf("second GetLibrary: %v", err)
	}
	if want := []int{0}; !slices.Equal(g.fetched, want) {
		t.Errorf("second sync fetched per run = %v, want %v", g.fetched, want)
	}
	assertNoPlaceholders(t, s)
}

func TestListLibrary_BackfillAndBuildChanges(t *testing.T) {
	cases := []struct {
		name    string
		version string
		prepare func(g *goLegendary, a fakeAsset) map[string]any
		want    []int
	}{
		{"0.21 backfills achievements", "0.21.1", func(_ *goLegendary, a fakeAsset) map[string]any {
			return map[string]any{"app_name": a.name, "app_title": "Title " + a.name,
				"asset_infos": map[string]any{"Windows": map[string]any{"build_version": a.build}}}
		}, []int{25, 25, 10}},
		{"0.20 has no achievements to backfill", "0.20.34", func(_ *goLegendary, a fakeAsset) map[string]any {
			return map[string]any{"app_name": a.name, "app_title": "Title " + a.name,
				"asset_infos": map[string]any{"Windows": map[string]any{"build_version": a.build}}}
		}, []int{0}},
		{"changed builds", "0.21.1", func(_ *goLegendary, a fakeAsset) map[string]any {
			return map[string]any{"app_name": a.name, "app_title": "Title " + a.name,
				"asset_infos":  map[string]any{"Windows": map[string]any{"build_version": "0"}},
				"sidecar":      map[string]any{"config": map[string]any{}, "rev": a.sidecarRev},
				"achievements": map[string]any{"total_achievements": 3}}
		}, []int{25, 25, 10}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := openTestSession(t)
			g := newGoLegendary(t, s, library(60))
			g.version = tc.version
			for _, a := range g.assets {
				g.writeJSON(filepath.Join(metadataDir, a.name+".json"), tc.prepare(g, a))
			}
			got, err := listAll(t, s)
			if err != nil || len(got) != 60 {
				t.Fatalf("err = %v, %d games; want 60", err, len(got))
			}
			if !slices.Equal(g.fetched, tc.want) {
				t.Errorf("fetched per run = %v, want %v", g.fetched, tc.want)
			}
			snap, err := s.CaptureSnapshot()
			if err != nil {
				t.Fatal(err)
			}
			for path, content := range snap {
				if strings.Contains(content, placeholderKey) {
					t.Errorf("%s holds a placeholder: %s", path, content)
				}
			}
		})
	}
}

func TestListLibrary_WaitsOutRateLimit(t *testing.T) {
	s := openTestSession(t)
	g := newGoLegendary(t, s, library(60))
	// Epic blocks the second run from its 10th request on, through
	// legendary's first one-at-a-time retry, which crashes it.
	g.limited = func(run, n int) bool { return run == 2 && n >= 10 }

	got, err := listAll(t, s)
	if err != nil || len(got) != 60 {
		t.Fatalf("err = %v, %d games; want 60", err, len(got))
	}
	// The retried run fetches only the 16 games the blocked one did not.
	if want := []int{25, 25, 16, 10}; !slices.Equal(g.fetched, want) {
		t.Errorf("fetched per run = %v, want %v", g.fetched, want)
	}
	assertNoPlaceholders(t, s)
}

func TestListLibrary_KeepsRateLimitingFails(t *testing.T) {
	s := openTestSession(t)
	if err := os.MkdirAll(s.legendaryDir(), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(s.legendaryDir(), aliasesFile), []byte(`{"stored":"alias"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	g := newGoLegendary(t, s, library(60))
	g.limited = func(run, n int) bool { return run >= 2 && n >= 3 }

	_, err := listAll(t, s)
	if !errors.Is(err, storefrontadapter.ErrRateLimited) {
		t.Fatalf("err = %v, want ErrRateLimited", err)
	}
	if g.listRuns != 1+1+len(s.rateLimitWaits) {
		t.Errorf("%d list runs, want the first, the blocked one and %d retries", g.listRuns, len(s.rateLimitWaits))
	}
	snap, err := s.CaptureSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	// The first batch and what the blocked run fetched are kept; no game it
	// never fetched has metadata, and aliases.json is as it was.
	var kept []string
	for path := range snap {
		if name, ok := strings.CutPrefix(path, metadataDir+"/"); ok {
			kept = append(kept, strings.TrimSuffix(name, ".json"))
		}
	}
	if len(kept) < 25 || len(kept) >= 60 {
		t.Errorf("kept metadata for %d games, want the first batch and some of the second", len(kept))
	}
	if got := snap[aliasesFile]; got != `{"stored":"alias"}` {
		t.Errorf("aliases.json = %s, want it restored", got)
	}
	assertNoPlaceholders(t, s)
}

func TestListLibrary_RetryBudgetSpansTheSync(t *testing.T) {
	s := openTestSession(t)
	g := newGoLegendary(t, s, library(60))
	s.rateLimitRetries = 2
	// Every other run is blocked, each retried once and then let through:
	// the third block is over the sync's budget of two retries.
	g.limited = func(run, _ int) bool { return run%2 == 1 }
	_, err := listAll(t, s)
	if !errors.Is(err, storefrontadapter.ErrRateLimited) {
		t.Fatalf("err = %v, want ErrRateLimited once the sync's budget is spent", err)
	}
	assertNoPlaceholders(t, s)
}

// An installed.json that cannot be put back after list-installed taints the
// snapshot, and a sign-in Epic refuses in that run still wins (#1706).
func TestListLibrary_InstalledNotRestored(t *testing.T) {
	refusedStderr := "[Core] ERROR: " + signInRefusedLine + "\n"
	cases := []struct {
		name    string
		answer  func() ([]byte, []byte, error) // nil: goLegendary's
		refused bool
	}{
		{"the run succeeds", nil, false},
		{"Epic refuses the sign-in, exit 0", func() ([]byte, []byte, error) {
			return []byte("[]"), []byte(refusedStderr), nil
		}, true},
		{"Epic refuses the sign-in, exit 1", func() ([]byte, []byte, error) {
			return nil, []byte(refusedStderr), &legendaryExitError{subcommand: "list-installed", stderr: refusedStderr}
		}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := openTestSession(t)
			g := newGoLegendary(t, s, library(3))
			s.run = func(ctx context.Context, subcommand string, args ...string) ([]byte, []byte, error) {
				if subcommand != "list-installed" {
					return g.run(ctx, subcommand, args...)
				}
				stdout, stderr, err := g.run(ctx, subcommand, args...)
				if tc.answer != nil {
					stdout, stderr, err = tc.answer()
				}
				// installed.json can be neither removed nor written.
				path := filepath.Join(g.dir, installedFile)
				if rmErr := os.Remove(path); rmErr != nil {
					t.Fatal(rmErr)
				}
				if mkErr := os.MkdirAll(filepath.Join(path, "x"), 0o750); mkErr != nil {
					t.Fatal(mkErr)
				}
				return stdout, stderr, err
			}
			lines, raw := captureLogs(t)
			_, err := listAll(t, s)
			if !errors.Is(err, errSnapshotTainted) {
				t.Errorf("err = %v, want errSnapshotTainted", err)
			}
			if errors.Is(err, ErrAuthFailed) != tc.refused {
				t.Errorf("err = %v, want ErrAuthFailed %v", err, tc.refused)
			}
			if got := lines("epic: placeholder metadata not removed; snapshot not stored"); len(got) != 1 {
				t.Errorf("want the cleanup failure logged once, got:\n%s", raw)
			}
		})
	}
}

func TestRealAchievements(t *testing.T) {
	for raw, want := range map[string]bool{
		``:                                    false,
		`null`:                                false,
		`{}`:                                  false,
		string(placeholderAchievements):       false,
		`{"total_achievements":null}`:         true,
		`{"namespace":"x","achievements":[]}`: true,
	} {
		if got := realAchievements(json.RawMessage(raw)); got != want {
			t.Errorf("realAchievements(%s) = %v, want %v", raw, got, want)
		}
	}
}

func TestIsRateLimited(t *testing.T) {
	limited := "Traceback (most recent call last):\n  File \"core.py\", line 590\nrequests.exceptions.HTTPError: 429 Client Error: Too Many Requests for url: https://launcher.store.epicgames.com/graphql\n"
	for _, tc := range []struct {
		err  error
		want bool
	}{
		{&legendaryExitError{subcommand: "list", stderr: limited}, true},
		{fmt.Errorf("wrapped: %w", &legendaryExitError{subcommand: "list", stderr: limited}), true},
		{&legendaryExitError{subcommand: "list", stderr: "requests.exceptions.HTTPError: 503 Server Error"}, false},
		{&legendaryExitError{subcommand: "list", stderr: "429 earlier\n[cli] ERROR: Login failed, cannot continue!"}, false},
		{errors.New(limited), false},
	} {
		if got := isRateLimited(tc.err); got != tc.want {
			t.Errorf("isRateLimited(%v) = %v, want %v", tc.err, got, tc.want)
		}
	}
}

// Each run opens new connections to Epic, each with its DNS lookups, so runs
// back to back used up a home DNS server's query limit (#2180).
func TestListLibrary_SpacesOutBatches(t *testing.T) {
	for _, tc := range []struct {
		name  string
		games int
		// limited, when set, has Epic block the second run once.
		limited bool
		want    []time.Duration // when each list run starts
	}{
		{"one batch does not wait", metadataBatchSize, false, []time.Duration{0}},
		{"a run starts an interval after the one before", 60, false,
			[]time.Duration{0, defaultBatchInterval, 2 * defaultBatchInterval}},
		{"counted from a retry of the one before", 60, true,
			[]time.Duration{0, defaultBatchInterval, defaultBatchInterval + time.Minute, 2*defaultBatchInterval + time.Minute}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				s := openTestSession(t)
				g := newGoLegendary(t, s, library(tc.games))
				s.batchInterval = defaultBatchInterval
				s.rateLimitWaits = []time.Duration{time.Minute}
				if tc.limited {
					g.limited = func(run, _ int) bool { return run == 2 }
				}
				start := time.Now()
				var got []time.Duration
				s.run = func(ctx context.Context, subcommand string, args ...string) ([]byte, []byte, error) {
					if subcommand == "list" {
						got = append(got, time.Since(start))
					}
					return g.run(ctx, subcommand, args...)
				}
				if _, err := listAll(t, s); err != nil {
					t.Fatalf("GetLibrary: %v", err)
				}
				if !slices.Equal(got, tc.want) {
					t.Errorf("list runs started at %v, want %v", got, tc.want)
				}
			})
		})
	}
}

// How legendary's output ends when a host name of Epic's cannot be looked up:
// a crash while it fetches metadata, and a failed login.
const (
	lookupCrash = "[Core] WARNING: Fetching metadata for Duck failed, retrying\nTraceback (most recent call last):\n  File \"core.py\", line 574\n" +
		"requests.exceptions.ConnectionError: HTTPSConnectionPool(host='launcher.store.epicgames.com', port=443): Max retries exceeded with url: /graphql (Caused by NameResolutionError(\"HTTPSConnection(host='launcher.store.epicgames.com', port=443): Failed to resolve 'launcher.store.epicgames.com' ([Errno -3] Try again)\"))"
	lookupLogin = `[Core] ERROR: HTTP request for login failed: ConnectionError(MaxRetryError('HTTPSConnectionPool(host=\'account-public-service-prod03.ol.epicgames.com\', port=443): Max retries exceeded with url: /account/api/oauth/token (Caused by NameResolutionError("HTTPSConnection(host=\'account-public-service-prod03.ol.epicgames.com\', port=443): Failed to resolve \'account-public-service-prod03.ol.epicgames.com\' ([Errno -3] Try again)"))')), please try again later.` +
		"\n[cli] ERROR: Login failed, cannot continue!"
)

func TestListLibrary_NameLookupFails(t *testing.T) {
	for _, tc := range []struct {
		name, subcommand, stderr string
		exitZero                 bool
		wantHost                 string
	}{
		{"fetching metadata", "list", lookupCrash, false, "launcher.store.epicgames.com"},
		{"signing in", "list", lookupLogin, false, "account-public-service-prod03.ol.epicgames.com"},
		{"signing in for the asset list", "list-installed", lookupLogin, true, "account-public-service-prod03.ol.epicgames.com"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := openTestSession(t)
			g := newGoLegendary(t, s, library(60))
			s.run = func(ctx context.Context, subcommand string, args ...string) ([]byte, []byte, error) {
				if subcommand != tc.subcommand || (subcommand == "list" && g.listRuns == 0) {
					return g.run(ctx, subcommand, args...)
				}
				if tc.exitZero {
					return []byte("[]"), []byte(tc.stderr), nil
				}
				return nil, nil, &legendaryExitError{subcommand: subcommand, stderr: tc.stderr}
			}
			_, err := listAll(t, s)
			if !errors.Is(err, storefrontadapter.ErrNameLookup) {
				t.Fatalf("err = %v, want ErrNameLookup", err)
			}
			// The message is shown to the user: the host, not legendary's output.
			if msg := err.Error(); !strings.Contains(msg, tc.wantHost) || strings.Contains(msg, "HTTPSConnectionPool") {
				t.Errorf("message = %q, want it to name %s without legendary's output", msg, tc.wantHost)
			}
			assertNoPlaceholders(t, s)
		})
	}
}

func TestNameLookupHost(t *testing.T) {
	for _, tc := range []struct {
		stderr, want string
	}{
		{lookupCrash, "launcher.store.epicgames.com"},
		{lookupLogin, "account-public-service-prod03.ol.epicgames.com"},
		// legendary got past the failed lookup; it ended for another reason.
		{lookupCrash + "\nKeyError: 'elements'", ""},
		{"requests.exceptions.ConnectionError: HTTPSConnectionPool(host='x', port=443): Connection refused", ""},
	} {
		if got := nameLookupHost(tc.stderr); got != tc.want {
			t.Errorf("nameLookupHost(%q) = %q, want %q", tc.stderr, got, tc.want)
		}
	}
}
