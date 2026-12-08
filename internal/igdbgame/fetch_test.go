package igdbgame

import (
	"context"
	"errors"
	"testing"

	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/drzero42/nexorious/internal/services/igdb"
	"github.com/drzero42/nexorious/internal/testdb"
)

// fakeIGDB is an in-memory IGDB: it knows the games in games, and fails every
// fetch with err when err is set.
type fakeIGDB struct {
	unconfigured bool
	games        map[int]*igdb.GameMetadata
	err          error
	downloadErr  error

	fetches   int
	downloads []string
}

func (f *fakeIGDB) Configured() bool { return f != nil && !f.unconfigured }

func (f *fakeIGDB) FetchFullMetadata(_ context.Context, igdbID int) (*igdb.GameMetadata, error) {
	f.fetches++
	if f.err != nil {
		return nil, f.err
	}
	md, ok := f.games[igdbID]
	if !ok {
		return nil, igdb.ErrGameNotFound
	}
	cp := *md
	return &cp, nil
}

func (f *fakeIGDB) DownloadCoverArt(_ context.Context, imageID, _ string) (string, error) {
	f.downloads = append(f.downloads, imageID)
	if f.downloadErr != nil {
		return "", f.downloadErr
	}
	return igdb.CoverArtPath(imageID), nil
}

func knowing(mds ...*igdb.GameMetadata) *fakeIGDB {
	f := &fakeIGDB{games: map[int]*igdb.GameMetadata{}}
	for _, md := range mds {
		f.games[md.IgdbID] = md
	}
	return f
}

func TestFetch_Cover(t *testing.T) {
	remote := *witcher().CoverArtURL
	noCover := witcher()
	noCover.CoverArtURL, noCover.CoverImageID = nil, ""
	cases := []struct {
		name         string
		stored       *string // the row's cover; nil with row false means no row
		row          bool
		md           *igdb.GameMetadata
		downloadErr  error
		wantDownload bool
		wantSaved    bool
	}{
		{"no row downloads", nil, false, witcher(), nil, true, true},
		{"remote URL stored downloads", &remote, true, witcher(), nil, true, true},
		{"current cover stored skips the download", ptr(igdb.CoverArtPath("co1wyy")), true, witcher(), nil, false, false},
		{"an older cover stored downloads", ptr(igdb.CoverArtPath("old")), true, witcher(), nil, true, true},
		{"no cover in IGDB downloads nothing", &remote, true, noCover, nil, false, false},
		{"failed download keeps the remote URL", nil, false, witcher(), errors.New("cdn down"), true, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			truncateAllTables(t)
			if tc.row {
				if err := EnsureStub(context.Background(), testDB, 1942, "Witcher"); err != nil {
					t.Fatal(err)
				}
				setCover(t, 1942, tc.stored)
			}
			client := knowing(tc.md)
			client.downloadErr = tc.downloadErr

			f, err := Fetch(context.Background(), testDB, client, t.TempDir(), 1942)
			if err != nil {
				t.Fatalf("Fetch: %v", err)
			}
			if got := len(client.downloads) > 0; got != tc.wantDownload {
				t.Errorf("downloaded = %v, want %v", got, tc.wantDownload)
			}
			if f.CoverSaved != tc.wantSaved {
				t.Errorf("CoverSaved = %v, want %v", f.CoverSaved, tc.wantSaved)
			}
		})
	}
}

// Callers match Fetch's error against the igdb sentinels and show its text,
// so it comes back as IGDB returned it.
func TestFetch_ReturnsIGDBErrorUnwrapped(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()
	unavailable := errors.New("igdb unavailable")
	if _, err := Fetch(ctx, testDB, &fakeIGDB{err: unavailable}, t.TempDir(), 1942); err != unavailable { //nolint:errorlint // the point is that it is not wrapped
		t.Errorf("err = %v, want %v unwrapped", err, unavailable)
	}
	if _, err := Fetch(ctx, testDB, knowing(), t.TempDir(), 1942); err != igdb.ErrGameNotFound { //nolint:errorlint // the point is that it is not wrapped
		t.Errorf("err = %v, want igdb.ErrGameNotFound unwrapped", err)
	}
}

func TestEnsureWithMetadata(t *testing.T) {
	stored := witcher()
	stored.Title = "Stored Witcher"
	cases := []struct {
		name        string
		row         string // "", "stub" or "full"
		client      *fakeIGDB
		wantTitle   string
		wantFilled  bool
		wantFetches int
		wantQueued  int
	}{
		{"a missing row is fetched", "", knowing(witcher()), "The Witcher 3: Wild Hunt", true, 1, 0},
		{"a stub is filled in", "stub", knowing(witcher()), "The Witcher 3: Wild Hunt", true, 1, 0},
		{"a row with metadata is left alone", "full", knowing(witcher()), "Stored Witcher", true, 0, 0},
		{"IGDB failing leaves a stub and queues its fetch", "", &fakeIGDB{err: errors.New("503")}, "Storefront Witcher", false, 1, 1},
		{"IGDB failing on a stub queues its fetch", "stub", &fakeIGDB{err: errors.New("503")}, "Old Stub", false, 1, 1},
		{"IGDB not knowing the game queues nothing", "", knowing(), "Storefront Witcher", false, 1, 0},
		{"no IGDB leaves a stub and queues nothing", "", &fakeIGDB{unconfigured: true}, "Storefront Witcher", false, 0, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			truncateAllTables(t)
			ctx := context.Background()
			switch tc.row {
			case "stub":
				if err := EnsureStub(ctx, testDB, 1942, "Old Stub"); err != nil {
					t.Fatal(err)
				}
			case "full":
				if _, err := Insert(ctx, testDB, Fetched{Metadata: stored}); err != nil {
					t.Fatal(err)
				}
			}

			if err := EnsureWithMetadata(ctx, testDB, tc.client, t.TempDir(), testdb.RiverClient(t, testConnStr), 1942, "Storefront Witcher"); err != nil {
				t.Fatalf("EnsureWithMetadata: %v", err)
			}

			g := loadGame(t, 1942)
			if g.Title != tc.wantTitle || IsStub(&g) == tc.wantFilled {
				t.Errorf("row = %q, filled in %v; want %q, %v", g.Title, !IsStub(&g), tc.wantTitle, tc.wantFilled)
			}
			if tc.client.fetches != tc.wantFetches {
				t.Errorf("IGDB fetches = %d, want %d", tc.client.fetches, tc.wantFetches)
			}
			if got := queuedFetches(t, 1942); got != tc.wantQueued {
				t.Errorf("queued fetches = %d, want %d", got, tc.wantQueued)
			}
		})
	}
}

// A nil *igdb.Client, as a caller without IGDB holds it, is IGDB not
// configured: the row becomes a stub and no fetch is queued.
func TestEnsureWithMetadata_NilClient(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()
	var client *igdb.Client
	if err := EnsureWithMetadata(ctx, testDB, client, t.TempDir(), testdb.RiverClient(t, testConnStr), 1942, "Storefront Witcher"); err != nil {
		t.Fatalf("EnsureWithMetadata: %v", err)
	}
	if g := loadGame(t, 1942); g.Title != "Storefront Witcher" || !IsStub(&g) {
		t.Errorf("row = %q, stub %v; want the stub %q", g.Title, IsStub(&g), "Storefront Witcher")
	}
	if got := queuedFetches(t, 1942); got != 0 {
		t.Errorf("queued fetches = %d, want 0", got)
	}
}

func fetchJob(attempt int) *river.Job[FetchArgs] {
	return &river.Job[FetchArgs]{
		JobRow: &rivertype.JobRow{Attempt: attempt, MaxAttempts: 3},
		Args:   FetchArgs{GameID: 1942},
	}
}

func TestFetchWorker_FillsInStub(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()
	if err := EnsureStub(ctx, testDB, 1942, "Old Stub"); err != nil {
		t.Fatal(err)
	}
	w := &FetchWorker{DB: testDB, IGDBClient: knowing(witcher()), StoragePath: t.TempDir()}
	if err := w.Work(ctx, fetchJob(1)); err != nil {
		t.Fatalf("Work: %v", err)
	}
	g := loadGame(t, 1942)
	if g.Title != "The Witcher 3: Wild Hunt" || IsStub(&g) {
		t.Errorf("row = %q, stub %v; want filled in from IGDB", g.Title, IsStub(&g))
	}
	if want := igdb.CoverArtPath("co1wyy"); deref(g.CoverArtUrl) != want {
		t.Errorf("cover = %q, want %q", deref(g.CoverArtUrl), want)
	}
}

// With no IGDB the worker does nothing, and returns nil so River does not
// retry.
func TestFetchWorker_IGDBNotConfigured(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()
	if err := EnsureStub(ctx, testDB, 1942, "Old Stub"); err != nil {
		t.Fatal(err)
	}
	client := &fakeIGDB{unconfigured: true}
	w := &FetchWorker{DB: testDB, IGDBClient: client, StoragePath: t.TempDir()}
	if err := w.Work(ctx, fetchJob(1)); err != nil {
		t.Fatalf("Work: %v", err)
	}
	if g := loadGame(t, 1942); !IsStub(&g) || client.fetches != 0 {
		t.Errorf("stub %v, fetches %d; want the stub untouched and IGDB not asked", IsStub(&g), client.fetches)
	}
}

// A failure is returned so River retries, until the last attempt, which logs
// it and returns nil.
func TestFetchWorker_RetriesThenGivesUp(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()
	if err := EnsureStub(ctx, testDB, 1942, "Old Stub"); err != nil {
		t.Fatal(err)
	}
	w := &FetchWorker{DB: testDB, IGDBClient: &fakeIGDB{err: errors.New("503")}, StoragePath: t.TempDir()}
	if err := w.Work(ctx, fetchJob(1)); err == nil {
		t.Error("attempt 1 of 3: want an error so River retries, got nil")
	}
	if err := w.Work(ctx, fetchJob(3)); err != nil {
		t.Errorf("attempt 3 of 3: want nil, got %v", err)
	}
}
