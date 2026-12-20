package igdbgame

import (
	"context"
	"testing"

	"github.com/drzero42/nexorious/internal/services/igdb"
)

func ptr[T any](v T) *T { return &v }

func witcher() *igdb.GameMetadata {
	return &igdb.GameMetadata{
		IgdbID:        1942,
		IgdbSlug:      "the-witcher-3",
		Title:         "The Witcher 3: Wild Hunt",
		Description:   ptr("A great RPG"),
		ReleaseDate:   ptr("2015-05-19"),
		CoverArtURL:   ptr("https://images.igdb.com/igdb/image/upload/t_cover_big/co1wyy.jpg"),
		CoverImageID:  "co1wyy",
		PlatformIDs:   []int{6, 48},
		PlatformNames: []string{"PC (Microsoft Windows)", "PlayStation 4"},
	}
}

func TestInsert_MapsMetadata(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()

	inserted, err := Insert(ctx, testDB, Fetched{Metadata: witcher()})
	if err != nil || !inserted {
		t.Fatalf("Insert = %v, %v; want true, nil", inserted, err)
	}
	g := loadGame(t, 1942)
	if g.Title != "The Witcher 3: Wild Hunt" || g.Description == nil || *g.Description != "A great RPG" {
		t.Errorf("title/description = %q/%v", g.Title, g.Description)
	}
	if g.ReleaseDate == nil || g.ReleaseDate.Format("2006-01-02") != "2015-05-19" {
		t.Errorf("release date = %v", g.ReleaseDate)
	}
	if g.IgdbSlug == nil || *g.IgdbSlug != "the-witcher-3" {
		t.Errorf("slug = %v", g.IgdbSlug)
	}
	if g.IgdbPlatformIds == nil || *g.IgdbPlatformIds != `[6,48]` {
		t.Errorf("platform ids = %v, want JSON array", g.IgdbPlatformIds)
	}
	if g.IgdbPlatformNames == nil || *g.IgdbPlatformNames != `["PC (Microsoft Windows)","PlayStation 4"]` {
		t.Errorf("platform names = %v, want JSON array", g.IgdbPlatformNames)
	}
	if g.CoverArtUrl == nil || *g.CoverArtUrl != *witcher().CoverArtURL {
		t.Errorf("cover = %v, want IGDB's remote URL", g.CoverArtUrl)
	}
}

// IGDB giving no slug, platforms, cover or valid date leaves each NULL; an
// empty slug is not stored as "".
func TestInsert_MinimalMetadataLeavesColumnsNull(t *testing.T) {
	truncateAllTables(t)
	if _, err := Insert(context.Background(), testDB, Fetched{Metadata: &igdb.GameMetadata{IgdbID: 42, Title: "Minimal", ReleaseDate: ptr("not-a-date")}}); err != nil {
		t.Fatal(err)
	}
	g := loadGame(t, 42)
	if g.IgdbSlug != nil || g.IgdbPlatformIds != nil || g.IgdbPlatformNames != nil || g.CoverArtUrl != nil || g.ReleaseDate != nil {
		t.Errorf("want NULL slug/platforms/cover/date, got %v %v %v %v %v",
			g.IgdbSlug, g.IgdbPlatformIds, g.IgdbPlatformNames, g.CoverArtUrl, g.ReleaseDate)
	}
}

// Neither EnsureStub nor Insert overwrites an existing row.
func TestInsertAndEnsureStub_LeaveExistingRowAlone(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()

	if err := EnsureStub(ctx, testDB, 1942, "Stub title"); err != nil {
		t.Fatal(err)
	}
	inserted, err := Insert(ctx, testDB, Fetched{Metadata: witcher()})
	if err != nil || inserted {
		t.Fatalf("Insert over a stub = %v, %v; want false, nil", inserted, err)
	}
	if err := EnsureStub(ctx, testDB, 1942, "Other title"); err != nil {
		t.Fatal(err)
	}
	if g := loadGame(t, 1942); g.Title != "Stub title" || g.Description != nil {
		t.Errorf("row = %q/%v, want the untouched stub", g.Title, g.Description)
	}
}

func TestWrite_UpdatesRowAndRewritesCommaJoinedPlatforms(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()
	if err := EnsureStub(ctx, testDB, 1942, "Stub title"); err != nil {
		t.Fatal(err)
	}
	if _, err := testDB.NewRaw(`UPDATE games SET igdb_platform_ids = '6,48', igdb_slug = '' WHERE id = 1942`).Exec(ctx); err != nil {
		t.Fatal(err)
	}

	md := witcher()
	md.IgdbSlug = ""
	exists, err := Write(ctx, testDB, 1942, Fetched{Metadata: md})
	if err != nil || !exists {
		t.Fatalf("Write = %v, %v; want true, nil", exists, err)
	}
	g := loadGame(t, 1942)
	if g.Title != md.Title {
		t.Errorf("title = %q", g.Title)
	}
	if g.IgdbPlatformIds == nil || *g.IgdbPlatformIds != `[6,48]` {
		t.Errorf("platform ids = %v, want JSON array", g.IgdbPlatformIds)
	}
	if g.IgdbSlug != nil {
		t.Errorf("slug = %q, want NULL", *g.IgdbSlug)
	}
}

func TestWrite_GoneRow(t *testing.T) {
	truncateAllTables(t)
	exists, err := Write(context.Background(), testDB, 1942, Fetched{Metadata: witcher()})
	if err != nil || exists {
		t.Fatalf("Write on a missing row = %v, %v; want false, nil", exists, err)
	}
}

// The cover rule: cover_art_url holds IGDB's remote URL until a download of
// the current cover succeeds, then its local path; NULL when IGDB has none.
func TestWrite_Cover(t *testing.T) {
	remote := *witcher().CoverArtURL
	local := igdb.CoverArtPath("co1wyy")
	oldLocal := igdb.CoverArtPath("co0old")

	cases := []struct {
		name    string
		stored  *string
		noCover bool
		saved   bool
		want    *string
	}{
		{"stub takes the remote URL", nil, false, false, &remote},
		{"remote stays remote", &remote, false, false, &remote},
		{"local path of the current cover is kept", &local, false, false, &local},
		{"local path of an old cover becomes the remote URL", &oldLocal, false, false, &remote},
		{"no cover from IGDB clears a local path", &local, true, false, nil},
		{"no cover from IGDB clears a remote URL", &remote, true, false, nil},
		{"a saved cover takes the local path", &remote, false, true, &local},
		{"a saved cover replaces an old local path", &oldLocal, false, true, &local},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			truncateAllTables(t)
			ctx := context.Background()
			if err := EnsureStub(ctx, testDB, 1942, "Stub"); err != nil {
				t.Fatal(err)
			}
			setCover(t, 1942, tc.stored)
			md := witcher()
			if tc.noCover {
				md.CoverArtURL, md.CoverImageID = nil, ""
			}
			if _, err := Write(ctx, testDB, 1942, Fetched{Metadata: md, CoverSaved: tc.saved}); err != nil {
				t.Fatal(err)
			}
			got := loadGame(t, 1942).CoverArtUrl
			if (got == nil) != (tc.want == nil) || (got != nil && *got != *tc.want) {
				t.Errorf("cover = %v, want %v", deref(got), deref(tc.want))
			}
		})
	}
}

func TestInsert_SavedCoverTakesLocalPath(t *testing.T) {
	truncateAllTables(t)
	if _, err := Insert(context.Background(), testDB, Fetched{Metadata: witcher(), CoverSaved: true}); err != nil {
		t.Fatal(err)
	}
	if got := loadGame(t, 1942).CoverArtUrl; got == nil || *got != igdb.CoverArtPath("co1wyy") {
		t.Errorf("cover = %v, want the local path", deref(got))
	}
}

func deref(s *string) string {
	if s == nil {
		return "<nil>"
	}
	return *s
}

// A refresh (Write) links a DLC already in a library to its parent game (#2017).
func TestWrite_StoresGameTypeAndParent(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()
	if err := EnsureStub(ctx, testDB, 235574, "Live & Spooky"); err != nil {
		t.Fatal(err)
	}
	md := &igdb.GameMetadata{IgdbID: 235574, Title: "Not For Broadcast: Live & Spooky", GameType: ptr(int16(1)), ParentGameID: ptr(122133), ParentGameTitle: ptr("Not for Broadcast")}
	if _, err := Write(ctx, testDB, 235574, Fetched{Metadata: md}); err != nil {
		t.Fatal(err)
	}
	g := loadGame(t, 235574)
	if g.IgdbGameType == nil || *g.IgdbGameType != 1 {
		t.Errorf("game type = %v, want 1", g.IgdbGameType)
	}
	if g.IgdbParentGameID == nil || *g.IgdbParentGameID != 122133 {
		t.Errorf("parent = %v, want 122133", g.IgdbParentGameID)
	}
	if g.IgdbParentGameTitle == nil || *g.IgdbParentGameTitle != "Not for Broadcast" {
		t.Errorf("parent title = %v, want Not for Broadcast", g.IgdbParentGameTitle)
	}
}

// Fetching a game records whether IGDB lists DLC for it, and a refresh
// updates it once its first DLC is out (#2017).
func TestWrite_StoresWhetherTheGameHasDLC(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()
	if err := EnsureStub(ctx, testDB, 122133, "Not for Broadcast"); err != nil {
		t.Fatal(err)
	}
	if g := loadGame(t, 122133); g.IgdbHasDlc != nil {
		t.Fatalf("stub has DLC = %v, want unknown", *g.IgdbHasDlc)
	}
	for _, has := range []bool{false, true} {
		md := &igdb.GameMetadata{IgdbID: 122133, Title: "Not for Broadcast", HasDLC: has}
		if _, err := Write(ctx, testDB, 122133, Fetched{Metadata: md}); err != nil {
			t.Fatal(err)
		}
		if g := loadGame(t, 122133); g.IgdbHasDlc == nil || *g.IgdbHasDlc != has {
			t.Errorf("has DLC = %v, want %v", g.IgdbHasDlc, has)
		}
	}
}

func TestInsert_StoresGameTypeWithoutParent(t *testing.T) {
	truncateAllTables(t)
	md := witcher()
	md.GameType = ptr(int16(0))
	if _, err := Insert(context.Background(), testDB, Fetched{Metadata: md}); err != nil {
		t.Fatal(err)
	}
	g := loadGame(t, int32(md.IgdbID))
	if g.IgdbGameType == nil || *g.IgdbGameType != 0 {
		t.Errorf("game type = %v, want 0", g.IgdbGameType)
	}
	if g.IgdbParentGameID != nil {
		t.Errorf("parent = %v, want NULL", *g.IgdbParentGameID)
	}
}

// A refresh (Write) records where a game sits among IGDB's versions of one
// game, so the library can group them from the database alone (#2018).
func TestWrite_StoresVersions(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()
	if err := EnsureStub(ctx, testDB, 900, "Return to Arkham"); err != nil {
		t.Fatal(err)
	}
	md := &igdb.GameMetadata{
		IgdbID: 900, Title: "Return to Arkham - Arkham Asylum", GameType: ptr(int16(9)),
		ParentGameID: ptr(500), ParentGameTitle: ptr("Batman: Arkham Asylum"), ParentGameSlug: ptr("batman-arkham-asylum"),
		VersionParentID: ptr(27862), OriginalGameID: ptr(900), VersionSteps: ptr(0), RemakeOfGameID: ptr(500),
	}
	if _, err := Write(ctx, testDB, 900, Fetched{Metadata: md}); err != nil {
		t.Fatal(err)
	}
	g := loadGame(t, 900)
	if g.IgdbVersionParentID == nil || *g.IgdbVersionParentID != 27862 {
		t.Errorf("version parent = %v, want 27862", g.IgdbVersionParentID)
	}
	if g.IgdbOriginalGameID == nil || *g.IgdbOriginalGameID != 900 || g.IgdbVersionSteps == nil || *g.IgdbVersionSteps != 0 {
		t.Errorf("original = %v in %v steps, want 900 in 0", g.IgdbOriginalGameID, g.IgdbVersionSteps)
	}
	if g.IgdbRemakeOfGameID == nil || *g.IgdbRemakeOfGameID != 500 {
		t.Errorf("remake of = %v, want 500", g.IgdbRemakeOfGameID)
	}
	if g.IgdbParentGameSlug == nil || *g.IgdbParentGameSlug != "batman-arkham-asylum" {
		t.Errorf("parent slug = %v, want batman-arkham-asylum", g.IgdbParentGameSlug)
	}

	// A refresh that could not follow the steps leaves them unknown.
	md.OriginalGameID, md.VersionSteps, md.RemakeOfGameID = nil, nil, nil
	if _, err := Write(ctx, testDB, 900, Fetched{Metadata: md}); err != nil {
		t.Fatal(err)
	}
	if g := loadGame(t, 900); g.IgdbOriginalGameID != nil || g.IgdbRemakeOfGameID != nil {
		t.Errorf("original = %v, remake of = %v, want unknown", g.IgdbOriginalGameID, g.IgdbRemakeOfGameID)
	}
}
