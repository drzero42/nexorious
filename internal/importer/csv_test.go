package importer

import "testing"

func TestBuildCSVConfig_FullMapping(t *testing.T) {
	var m csvMapping
	m.Columns.Title = "Game Name"
	m.Columns.Platform = "System"
	m.Columns.Storefront = "Store"
	m.Columns.AcquiredDate = "Bought"
	m.Columns.Rating = "Score"
	m.Columns.Notes = "Comment"
	m.Columns.HoursPlayed = "Hours"
	m.Columns.Tags = "Labels"
	m.Columns.Loved = "Fav"
	m.Status.Column = "State"
	m.Status.ValueMap = map[string]string{"Beaten": "completed"}
	m.RatingScale = 10
	m.MergeByTitle = true

	cfg, err := buildCSVConfig(m)
	if err != nil {
		t.Fatalf("buildCSVConfig: %v", err)
	}
	if cfg.Columns.Title != "Game Name" || cfg.Columns.Rating != "Score" || cfg.Columns.HoursPlayed != "Hours" || cfg.Columns.Tags != "Labels" || cfg.Columns.Loved != "Fav" {
		t.Errorf("scalar columns not mapped: %+v", cfg.Columns)
	}
	if cfg.Notes.Column != "Comment" {
		t.Errorf("notes column = %q, want Comment", cfg.Notes.Column)
	}
	if cfg.Platform.Simple == nil || cfg.Platform.Simple.PlatformColumn != "System" ||
		cfg.Platform.Simple.StorefrontColumn != "Store" || cfg.Platform.Simple.AcquiredDateColumn != "Bought" {
		t.Errorf("platform-simple not mapped: %+v", cfg.Platform.Simple)
	}
	if cfg.Platform.Simple.PlatformMap != nil || cfg.Platform.Simple.StorefrontMap != nil {
		t.Errorf("platform/storefront maps should be nil (passthrough)")
	}
	if cfg.Status.Column == nil || cfg.Status.Column.Column != "State" || cfg.Status.Column.Default != "not_started" {
		t.Fatalf("status column not mapped: %+v", cfg.Status.Column)
	}
	if got, ok := cfg.Status.Column.ValueMap["beaten"]; !ok || got != "completed" {
		t.Errorf("value-map key not lowercased / wrong: %+v", cfg.Status.Column.ValueMap)
	}
	if cfg.Rating == nil || cfg.Rating.Scale != 10 || cfg.Rating.Truncate {
		t.Errorf("rating not mapped: %+v", cfg.Rating)
	}
	if cfg.Duration == nil || cfg.Duration.Format != "decimal" {
		t.Errorf("duration not mapped: %+v", cfg.Duration)
	}
	if !cfg.Grouping.MergeByTitle {
		t.Errorf("merge-by-title not set")
	}
}

func TestBuildCSVConfig_OptionalsOmitted(t *testing.T) {
	var m csvMapping
	m.Columns.Title = "Title"

	cfg, err := buildCSVConfig(m)
	if err != nil {
		t.Fatalf("buildCSVConfig: %v", err)
	}
	if cfg.Platform.Simple != nil {
		t.Errorf("platform should be nil when no platform column")
	}
	if cfg.Status.Column != nil {
		t.Errorf("status should be nil when no status column")
	}
	if cfg.Rating != nil {
		t.Errorf("rating should be nil when no rating column")
	}
	if cfg.Duration != nil {
		t.Errorf("duration should be nil when no hours column")
	}
	if cfg.Notes.Column != "" {
		t.Errorf("notes should be empty when no notes column")
	}
}

func TestBuildCSVConfig_EmptyTitle(t *testing.T) {
	if _, err := buildCSVConfig(csvMapping{}); err == nil {
		t.Fatal("expected an error for empty title")
	}
}

func TestBuildCSVConfig_BadRatingScale(t *testing.T) {
	var m csvMapping
	m.Columns.Title = "Title"
	m.Columns.Rating = "Score"
	m.RatingScale = 7
	if _, err := buildCSVConfig(m); err == nil {
		t.Fatal("expected an error for an invalid rating scale")
	}
}

func TestBuildCSVConfig_IGDBIDColumn(t *testing.T) {
	var m csvMapping
	m.Columns.Title = "title"
	m.Columns.IGDBID = "igdb_id"

	cfg, err := buildCSVConfig(m)
	if err != nil {
		t.Fatalf("buildCSVConfig: %v", err)
	}
	if cfg.Columns.IGDBID != "igdb_id" {
		t.Errorf("cfg.Columns.IGDBID = %q, want %q", cfg.Columns.IGDBID, "igdb_id")
	}
}

func TestBuildCSVConfig_IGDBIDOmittedWhenUnmapped(t *testing.T) {
	var m csvMapping
	m.Columns.Title = "title"

	cfg, err := buildCSVConfig(m)
	if err != nil {
		t.Fatalf("buildCSVConfig: %v", err)
	}
	if cfg.Columns.IGDBID != "" {
		t.Errorf("cfg.Columns.IGDBID = %q, want empty", cfg.Columns.IGDBID)
	}
}

func TestDetectPreset_MatchesCompletionatorSignature(t *testing.T) {
	header := []string{
		"Name", "Now Playing", "Backlogged", "Ownership Status",
		"Progress Status", "Added On",
	}
	got := detectPreset(header)
	if got == nil || got.Slug != "completionator" {
		t.Fatalf("detectPreset = %+v, want completionator", got)
	}
	if got.Name != "Completionator" {
		t.Errorf("name = %q, want Completionator", got.Name)
	}
}

func TestDetectPreset_MatchesGrouveeSignature(t *testing.T) {
	header := []string{
		"name", "shelves", "date_added_to_collection",
		"review_platform", "giantbomb_id", "igdb_id",
	}
	if got := detectPreset(header); got == nil || got.Slug != "grouvee" {
		t.Fatalf("detectPreset = %+v, want grouvee", got)
	}
}

func TestDetectPreset_NoMatchReturnsNil(t *testing.T) {
	header := []string{"Title", "Console", "Hours"}
	if got := detectPreset(header); got != nil {
		t.Fatalf("detectPreset = %+v, want nil for an unrecognised header", got)
	}
}

// A value_map target of "wishlisted" is not a play status: it marks the source
// value as wishlisted, as it always has for API and nexctl callers.
func TestBuildCSVConfig_WishlistedTarget(t *testing.T) {
	var m csvMapping
	m.Columns.Title = "Name"
	m.Status.Column = "Shelf"
	m.Status.ValueMap = map[string]string{" Wish List ": "wishlisted", "Beaten": "completed"}

	cfg, err := buildCSVConfig(m)
	if err != nil {
		t.Fatalf("buildCSVConfig: %v", err)
	}
	sc := cfg.Status.Column
	if len(sc.Wishlist) != 1 || sc.Wishlist[0] != "wish list" {
		t.Errorf("Wishlist = %q, want [\"wish list\"]", sc.Wishlist)
	}
	if _, ok := sc.ValueMap["wish list"]; ok {
		t.Errorf("wishlisted value leaked into ValueMap: %+v", sc.ValueMap)
	}
	if sc.ValueMap["beaten"] != "completed" {
		t.Errorf("ValueMap = %+v, want beaten -> completed", sc.ValueMap)
	}
}

// A target that is neither a play status nor "wishlisted" rejects the mapping
// before the import starts, instead of importing those games as not_started.
func TestBuildCSVConfig_InvalidPlayStatus(t *testing.T) {
	for _, target := range []string{"compelted", "", "Completed"} {
		var m csvMapping
		m.Columns.Title = "Name"
		m.Status.Column = "Status"
		m.Status.ValueMap = map[string]string{"Beaten": target}
		if _, err := buildCSVConfig(m); err == nil {
			t.Errorf("target %q: expected an error, got nil", target)
		}
	}
}

func TestDetectPreset_MatchesDarkadiaSignature(t *testing.T) {
	header := []string{
		"Name", "Added", "Loved", "Owned", "Played", "Playing", "Finished",
		"Mastered", "Dominated", "Shelved", "Rating", "Copy label", "Copy Release",
		"Copy platform", "Copy media", "Copy media other", "Copy source",
		"Copy source other", "Copy purchase date", "Copy box", "Copy box condition",
		"Copy box notes", "Copy manual", "Copy manual condition", "Copy manual notes",
		"Copy complete", "Copy complete notes", "Platforms", "Notes",
	}
	if got := detectPreset(header); got == nil || got.Slug != "darkadia" {
		t.Fatalf("detectPreset = %+v, want darkadia", got)
	}
}

func TestDetectPreset_MatchesNexoriousCSVSignature(t *testing.T) {
	header := []string{
		"title", "igdb_id", "play_status", "personal_rating", "is_loved",
		"hours_played", "personal_notes", "tags",
	}
	got := detectPreset(header)
	if got == nil || got.Slug != "nexorious" {
		t.Fatalf("detectPreset = %+v, want nexorious", got)
	}
	if got.Name != "Nexorious CSV" {
		t.Errorf("name = %q, want Nexorious CSV", got.Name)
	}
}
