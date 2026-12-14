package csvmap

import (
	"errors"
	"io"
	"math"
	"reflect"
	"sort"
	"testing"

	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/services/importmodel"
)

// titleOnlyConfig is the minimal valid config: one-row grouping, just a title.
func titleOnlyConfig() Config {
	return Config{Columns: ColumnMap{Title: "Name"}}
}

func TestParse_TitleOnly_OneRowPerGame(t *testing.T) {
	csv := "Name,Other\nHalf-Life,x\nPortal,y\n"
	games, err := Parse([]byte(csv), titleOnlyConfig())
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(games) != 2 {
		t.Fatalf("want 2 games, got %d", len(games))
	}
	if games[0].Title != "Half-Life" || games[1].Title != "Portal" {
		t.Fatalf("unexpected titles: %+v", games)
	}
}

// #1762: a config's notes are plain text unless it says they are HTML, as the
// advanced CSV mapping does not: the text is escaped and keeps its line breaks.
func TestParse_NotesAreTextUnlessTheConfigSaysHTML(t *testing.T) {
	csv := "Name,Notes\nPortal,\"Tom & Jerry <3\nline two\"\n"
	cfg := titleOnlyConfig()
	cfg.Notes.Column = "Notes"
	for _, tc := range []struct {
		html bool
		want string
	}{
		{false, "<p>Tom &amp; Jerry &lt;3<br>line two</p>"},
		{true, "Tom & Jerry <3\nline two"},
	} {
		cfg.Notes.HTML = tc.html
		games, err := Parse([]byte(csv), cfg)
		if err != nil {
			t.Fatalf("Parse: %v", err)
		}
		if got := games[0].PersonalNotes; got == nil || *got != tc.want {
			t.Errorf("html=%v: notes = %v, want %q", tc.html, got, tc.want)
		}
	}
}

func TestParse_SkipsEmptyTitleRow(t *testing.T) {
	csv := "Name\nHalf-Life\n\nPortal\n"
	games, err := Parse([]byte(csv), titleOnlyConfig())
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(games) != 2 {
		t.Fatalf("want 2 games (empty-title row skipped), got %d", len(games))
	}
}

func TestParse_HeaderCaseAndWhitespaceInsensitive(t *testing.T) {
	csv := "  NAME \nHalf-Life\n"
	games, err := Parse([]byte(csv), titleOnlyConfig())
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(games) != 1 || games[0].Title != "Half-Life" {
		t.Fatalf("header normalization failed: %+v", games)
	}
}

func TestParse_RequiresTitle(t *testing.T) {
	_, err := Parse([]byte("A\nx\n"), Config{})
	if err == nil {
		t.Fatal("want error when Columns.Title is empty")
	}
	if errors.Is(err, importmodel.ErrInvalidSignature) {
		t.Fatal("title error must not be ErrInvalidSignature")
	}
}

func TestParse_RejectsConflictingStatusVariants(t *testing.T) {
	cfg := Config{
		Columns: ColumnMap{Title: "Name"},
		Status:  StatusConfig{Column: &StatusColumn{Column: "S"}, Flags: &StatusFlags{}},
	}
	_, err := Parse([]byte("Name\nx\n"), cfg)
	if err == nil {
		t.Fatal("want error when both Status.Column and Status.Flags are set")
	}
}

func TestParse_RejectsBadRatingScale(t *testing.T) {
	cfg := Config{Columns: ColumnMap{Title: "Name"}, Rating: &RatingConfig{Scale: 7}}
	_, err := Parse([]byte("Name\nx\n"), cfg)
	if err == nil {
		t.Fatal("want error for Rating.Scale not in {5,10,100}")
	}
}

func TestMatchesSignature(t *testing.T) {
	headers := []string{"Name", "Status", "Rating"}
	if !MatchesSignature(headers, Config{Signature: []string{"name", "rating"}}) {
		t.Fatal("expected match (case-insensitive, subset)")
	}
	if MatchesSignature(headers, Config{Signature: []string{"Name", "Missing"}}) {
		t.Fatal("expected no match when a signature column is absent")
	}
	if !MatchesSignature(headers, Config{}) {
		t.Fatal("nil signature must always match")
	}
}

func TestParse_SignatureMismatchIsInvalidSignature(t *testing.T) {
	cfg := Config{Columns: ColumnMap{Title: "Name"}, Signature: []string{"Name", "Shelves"}}
	_, err := Parse([]byte("Name,Rating\nHalf-Life,5\n"), cfg)
	if err == nil {
		t.Fatal("want error on signature mismatch")
	}
	if !errors.Is(err, importmodel.ErrInvalidSignature) {
		t.Fatalf("want ErrInvalidSignature, got %v", err)
	}
}

func TestParse_Status(t *testing.T) {
	cfg := Config{
		Columns: ColumnMap{Title: "Name"},
		Status: StatusConfig{Column: &StatusColumn{
			Column:   "Shelf",
			ValueMap: map[string]enum.PlayStatus{"playing": "in_progress", "beaten": "completed"},
			Default:  "not_started",
		}},
	}
	csv := "Name,Shelf\nA,Playing\nB,Beaten\nC,Wishlist\nD,\n"
	games, err := Parse([]byte(csv), cfg)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	want := []enum.PlayStatus{"in_progress", "completed", "not_started", "not_started"}
	for i, w := range want {
		if games[i].PlayStatus != w {
			t.Fatalf("game %d: want status %q, got %q", i, w, games[i].PlayStatus)
		}
	}
}

func TestParse_StatusAbsentDefaultsNotStarted(t *testing.T) {
	games, err := Parse([]byte("Name\nA\n"), Config{Columns: ColumnMap{Title: "Name"}})
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if games[0].PlayStatus != "not_started" {
		t.Fatalf("want not_started when no status column, got %q", games[0].PlayStatus)
	}
}

func ratingOf(t *testing.T, cfg Config, cell string) *int32 {
	t.Helper()
	games, err := Parse([]byte("Name,R\nA,"+cell+"\n"), cfg)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	return games[0].PersonalRating
}

func TestParse_Rating(t *testing.T) {
	round5 := Config{Columns: ColumnMap{Title: "Name", Rating: "R"}, Rating: &RatingConfig{Scale: 5}}
	trunc5 := Config{Columns: ColumnMap{Title: "Name", Rating: "R"}, Rating: &RatingConfig{Scale: 5, Truncate: true}}
	scale10 := Config{Columns: ColumnMap{Title: "Name", Rating: "R"}, Rating: &RatingConfig{Scale: 10}}
	scale100 := Config{Columns: ColumnMap{Title: "Name", Rating: "R"}, Rating: &RatingConfig{Scale: 100}}

	if got := ratingOf(t, trunc5, "4.5"); got == nil || *got != 4 {
		t.Fatalf("truncate 4.5/5 want 4, got %v", got)
	}
	if got := ratingOf(t, round5, "4.5"); got == nil || *got != 5 {
		t.Fatalf("round 4.5/5 want 5, got %v", got)
	}
	if got := ratingOf(t, scale10, "7"); got == nil || *got != 4 {
		t.Fatalf("round 7/10 want 4 (3.5 -> 4), got %v", got)
	}
	if got := ratingOf(t, scale100, "100"); got == nil || *got != 5 {
		t.Fatalf("100/100 want 5, got %v", got)
	}
	if got := ratingOf(t, round5, "0"); got != nil {
		t.Fatalf("0 want nil, got %v", got)
	}
	if got := ratingOf(t, round5, ""); got != nil {
		t.Fatalf("empty want nil, got %v", got)
	}
	if got := ratingOf(t, round5, "garbage"); got != nil {
		t.Fatalf("invalid want nil, got %v", got)
	}
}

func TestParse_RatingIgnoredWhenConfigNil(t *testing.T) {
	cfg := Config{Columns: ColumnMap{Title: "Name", Rating: "R"}}
	if got := ratingOf(t, cfg, "5"); got != nil {
		t.Fatalf("rating must be nil when Config.Rating is nil, got %v", got)
	}
}

func TestParse_Loved(t *testing.T) {
	cfg := Config{Columns: ColumnMap{Title: "Name", Loved: "Fav"}} // default truthy {"1","true","yes"}
	games, _ := Parse([]byte("Name,Fav\nA,Yes\nB,0\nC,\n"), cfg)
	if !games[0].IsLoved {
		t.Fatal("A: Yes should be loved")
	}
	if games[1].IsLoved || games[2].IsLoved {
		t.Fatal("B/C should not be loved")
	}
}

func TestParse_LovedCustomTruthy(t *testing.T) {
	cfg := Config{Columns: ColumnMap{Title: "Name", Loved: "Fav"}, TruthyValues: []string{"★"}}
	games, _ := Parse([]byte("Name,Fav\nA,★\nB,yes\n"), cfg)
	if !games[0].IsLoved || games[1].IsLoved {
		t.Fatalf("custom truthy failed: %+v", games)
	}
}

func TestParse_Tags(t *testing.T) {
	cfg := Config{Columns: ColumnMap{Title: "Name", Tags: "T"}}
	games, _ := Parse([]byte("Name,T\nA,\"rpg, indie , rpg,\"\n"), cfg)
	want := []string{"rpg", "indie"}
	if len(games[0].Tags) != 2 || tagNames(games[0])[0] != want[0] || tagNames(games[0])[1] != want[1] {
		t.Fatalf("tags split/trim/dedupe failed: %#v", games[0].Tags)
	}
}

func TestParse_CreatedAtPassthrough(t *testing.T) {
	cfg := Config{Columns: ColumnMap{Title: "Name", CreatedAt: "Added"}}
	games, _ := Parse([]byte("Name,Added\nA,2021-05-03\nB,not-a-date\n"), cfg)
	if day(games[0].CreatedAt) != "2021-05-03" {
		t.Fatalf("want passthrough date, got %q", games[0].CreatedAt)
	}
	if day(games[1].CreatedAt) != "" {
		t.Fatalf("invalid date should yield empty, got %q", games[1].CreatedAt)
	}
}

func TestParse_CreatedAtCustomLayout(t *testing.T) {
	cfg := Config{Columns: ColumnMap{Title: "Name", CreatedAt: "Added"}, DateLayout: "01/02/2006"}
	games, _ := Parse([]byte("Name,Added\nA,05/03/2021\n"), cfg)
	if day(games[0].CreatedAt) != "2021-05-03" {
		t.Fatalf("want reformatted date 2021-05-03, got %q", games[0].CreatedAt)
	}
}

func TestParse_DurationDecimal(t *testing.T) {
	cfg := Config{
		Columns:  ColumnMap{Title: "Name", HoursPlayed: "H"},
		Platform: PlatformConfig{Simple: &PlatformSimple{PlatformColumn: "Plat"}},
		Duration: &DurationConfig{Format: "decimal"},
	}
	games, _ := Parse([]byte("Name,Plat,H\nA,pc-windows,12.5\nB,pc-windows,0\nC,pc-windows,\n"), cfg)
	if hoursOf(games[0]) == nil || *hoursOf(games[0]) != 12.5 {
		t.Fatalf("A: want 12.5, got %v", hoursOf(games[0]))
	}
	if hoursOf(games[1]) != nil || hoursOf(games[2]) != nil {
		t.Fatal("B/C: want nil hours")
	}
}

func TestParse_HoursGoOnTheFirstCopyOnly(t *testing.T) {
	cfg := Config{
		Columns:  ColumnMap{Title: "Name", HoursPlayed: "H"},
		Platform: PlatformConfig{Simple: &PlatformSimple{PlatformColumn: "Plat", PlatformSeparator: "|"}},
		Duration: &DurationConfig{Format: "decimal"},
	}
	games, _ := Parse([]byte("Name,Plat,H\nA,pc-windows|switch,4\n"), cfg)
	ps := games[0].Platforms
	if len(ps) != 2 || ps[0].HoursPlayed == nil || *ps[0].HoursPlayed != 4 || ps[1].HoursPlayed != nil {
		t.Fatalf("want 4 hours on the first Copy only, got %+v", ps)
	}
}

func TestParse_DurationIgnoredWhenConfigNil(t *testing.T) {
	cfg := Config{
		Columns:  ColumnMap{Title: "Name", HoursPlayed: "H"},
		Platform: PlatformConfig{Simple: &PlatformSimple{PlatformColumn: "Plat"}},
	}
	games, _ := Parse([]byte("Name,Plat,H\nA,pc-windows,12.5\n"), cfg)
	if hoursOf(games[0]) != nil {
		t.Fatalf("hours must be nil when Config.Duration is nil, got %v", hoursOf(games[0]))
	}
}

func TestParse_PlatformPassthrough(t *testing.T) {
	cfg := Config{
		Columns:  ColumnMap{Title: "Name"},
		Platform: PlatformConfig{Simple: &PlatformSimple{PlatformColumn: "Plat"}},
	}
	games, _ := Parse([]byte("Name,Plat\nA,SomePlatform\nB,\n"), cfg)
	if len(games[0].Platforms) != 1 || games[0].Platforms[0].Platform != "SomePlatform" {
		t.Fatalf("A: want passthrough platform, got %+v", games[0].Platforms)
	}
	if games[0].Platforms[0].Storefront != nil {
		t.Fatal("A: storefront should be nil")
	}
	if len(games[1].Platforms) != 0 {
		t.Fatalf("B: empty platform cell -> no entry, got %+v", games[1].Platforms)
	}
}

func TestParse_PlatformWithMapsStorefrontAndDate(t *testing.T) {
	cfg := Config{
		Columns: ColumnMap{Title: "Name"},
		Platform: PlatformConfig{Simple: &PlatformSimple{
			PlatformColumn:     "Plat",
			StorefrontColumn:   "Store",
			AcquiredDateColumn: "Bought",
			PlatformMap:        map[string]string{"pc": "pc-windows"},
			StorefrontMap:      map[string]string{"steam": "steam"},
		}},
	}
	games, _ := Parse([]byte("Name,Plat,Store,Bought\nA,PC,Steam,2020-01-02\n"), cfg)
	p := games[0].Platforms[0]
	if p.Platform != "pc-windows" {
		t.Fatalf("want mapped slug pc-windows, got %q", p.Platform)
	}
	if p.Storefront == nil || *p.Storefront != "steam" {
		t.Fatalf("want mapped storefront steam, got %v", p.Storefront)
	}
	if day(p.AcquiredDate) != "2020-01-02" {
		t.Fatalf("want acquired date 2020-01-02, got %q", p.AcquiredDate)
	}
}

func TestParse_PlatformUnmappedPassesThrough(t *testing.T) {
	cfg := Config{
		Columns: ColumnMap{Title: "Name"},
		Platform: PlatformConfig{Simple: &PlatformSimple{
			PlatformColumn: "Plat",
			PlatformMap:    map[string]string{"pc": "pc-windows"},
		}},
	}
	games, _ := Parse([]byte("Name,Plat\nA,Dreamcast\n"), cfg)
	if games[0].Platforms[0].Platform != "Dreamcast" {
		t.Fatalf("unmapped value should pass through, got %q", games[0].Platforms[0].Platform)
	}
}

func TestParse_NoPlatformConfigYieldsNoEntries(t *testing.T) {
	games, _ := Parse([]byte("Name\nA\n"), Config{Columns: ColumnMap{Title: "Name"}})
	if len(games[0].Platforms) != 0 {
		t.Fatalf("want no platform entries, got %+v", games[0].Platforms)
	}
}

func mergeCfg() Config {
	return Config{
		Columns:  ColumnMap{Title: "Name", Rating: "R"},
		Rating:   &RatingConfig{Scale: 5},
		Status:   StatusConfig{Column: &StatusColumn{Column: "S", ValueMap: map[string]enum.PlayStatus{"playing": "in_progress", "done": "completed"}, Default: "not_started"}},
		Platform: PlatformConfig{Simple: &PlatformSimple{PlatformColumn: "Plat", StorefrontColumn: "Store"}},
		Grouping: GroupingConfig{MergeByTitle: true},
	}
}

func TestParse_MergeByTitle_UnionsPlatformsFirstWinsScalars(t *testing.T) {
	csv := "Name,S,R,Plat,Store\n" +
		"Hades,playing,5,pc-windows,steam\n" +
		"Hades,done,3,nintendo-switch,nintendo-eshop\n"
	games, err := Parse([]byte(csv), mergeCfg())
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(games) != 1 {
		t.Fatalf("want 1 merged game, got %d", len(games))
	}
	g := games[0]
	if g.PlayStatus != "in_progress" {
		t.Fatalf("first-wins status want in_progress, got %q", g.PlayStatus)
	}
	if g.PersonalRating == nil || *g.PersonalRating != 5 {
		t.Fatalf("first-wins rating want 5, got %v", g.PersonalRating)
	}
	if len(g.Platforms) != 2 {
		t.Fatalf("want 2 union platforms, got %+v", g.Platforms)
	}
}

func TestParse_MergeByTitle_DedupesIdenticalPlatform(t *testing.T) {
	csv := "Name,S,R,Plat,Store\n" +
		"Hades,playing,5,pc-windows,steam\n" +
		"Hades,playing,5,pc-windows,steam\n"
	games, _ := Parse([]byte(csv), mergeCfg())
	if len(games) != 1 || len(games[0].Platforms) != 1 {
		t.Fatalf("want 1 game with 1 deduped platform, got %d games / %+v", len(games), games[0].Platforms)
	}
}

func TestParse_OneRow_DoesNotMerge(t *testing.T) {
	cfg := mergeCfg()
	cfg.Grouping.MergeByTitle = false
	csv := "Name,S,R,Plat,Store\n" +
		"Hades,playing,5,pc-windows,steam\n" +
		"Hades,done,3,nintendo-switch,nintendo-eshop\n"
	games, _ := Parse([]byte(csv), cfg)
	if len(games) != 2 {
		t.Fatalf("one-row grouping want 2 games, got %d", len(games))
	}
}

func TestParse_RatingClampsAboveFive(t *testing.T) {
	round5 := Config{Columns: ColumnMap{Title: "Name", Rating: "R"}, Rating: &RatingConfig{Scale: 5}}
	if got := ratingOf(t, round5, "6"); got == nil || *got != 5 {
		t.Fatalf("over-scale 6/5 want clamped 5, got %v", got)
	}
}

func TestParse_IGDBIDExtracted(t *testing.T) {
	raw := []byte("title,igdb_id\nAnodyne,42\n")
	cfg := Config{
		Columns: ColumnMap{Title: "title", IGDBID: "igdb_id"},
	}
	games, err := Parse(raw, cfg)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(games) != 1 {
		t.Fatalf("got %d games, want 1", len(games))
	}
	if games[0].IGDBID == nil || *games[0].IGDBID != 42 {
		t.Fatalf("IGDBID = %v, want 42", games[0].IGDBID)
	}
}

func TestParse_IGDBIDInvalidLeftNil(t *testing.T) {
	// blank, non-numeric, zero, negative, and out-of-int32-range all yield a nil
	// IGDBID -> the row falls back to title matching downstream.
	cases := []string{"", "abc", "0", "-3", "5000000000"}
	for _, v := range cases {
		raw := []byte("title,igdb_id\nAnodyne," + v + "\n")
		cfg := Config{Columns: ColumnMap{Title: "title", IGDBID: "igdb_id"}}
		games, err := Parse(raw, cfg)
		if err != nil {
			t.Fatalf("Parse(%q): %v", v, err)
		}
		if len(games) != 1 {
			t.Fatalf("Parse(%q): got %d games, want 1", v, len(games))
		}
		if games[0].IGDBID != nil {
			t.Errorf("Parse(%q): IGDBID = %v, want nil", v, *games[0].IGDBID)
		}
	}
}

func TestParse_IGDBIDUnconfiguredLeftNil(t *testing.T) {
	raw := []byte("title,igdb_id\nAnodyne,42\n")
	cfg := Config{Columns: ColumnMap{Title: "title"}} // IGDBID column not mapped
	games, err := Parse(raw, cfg)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if games[0].IGDBID != nil {
		t.Errorf("IGDBID = %v, want nil", *games[0].IGDBID)
	}
}

func TestParse_IGDBIDMergeFirstWins(t *testing.T) {
	// Two rows, same title, different ids; merge keeps the first row's id.
	raw := []byte("title,igdb_id\nAnodyne,42\nAnodyne,99\n")
	cfg := Config{
		Columns:  ColumnMap{Title: "title", IGDBID: "igdb_id"},
		Grouping: GroupingConfig{MergeByTitle: true},
	}
	games, err := Parse(raw, cfg)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(games) != 1 {
		t.Fatalf("got %d games, want 1 (merged)", len(games))
	}
	if games[0].IGDBID == nil || *games[0].IGDBID != 42 {
		t.Fatalf("IGDBID = %v, want 42 (first wins)", games[0].IGDBID)
	}
}

func TestParse_RaggedRowFillsMissingColumnsAsEmpty(t *testing.T) {
	// Header has 3 columns; the data row supplies only 1. Missing trailing
	// columns must resolve to empty (their default), not panic.
	cfg := Config{
		Columns: ColumnMap{Title: "Name", Tags: "T"},
		Status:  StatusConfig{Column: &StatusColumn{Column: "S", Default: "not_started"}},
	}
	games, err := Parse([]byte("Name,S,T\nHalf-Life\n"), cfg)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(games) != 1 || games[0].PlayStatus != "not_started" || games[0].Tags != nil {
		t.Fatalf("ragged row failed: %+v", games)
	}
}

func TestParse_MalformedQuotes_Recovered(t *testing.T) {
	// A bare-quoted title that strict encoding/csv rejects; Parse must recover
	// it via ReadRecords' fallback.
	csv := "\"Name\",\"Other\"\n" +
		"\"Episode 1: \"Done Running\"\",\"x\"\n" +
		"\"Portal\",\"y\"\n"
	games, err := Parse([]byte(csv), titleOnlyConfig())
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(games) != 2 {
		t.Fatalf("want 2 games, got %d", len(games))
	}
	if games[0].Title != `Episode 1: "Done Running"` {
		t.Fatalf("title = %q, want `Episode 1: \"Done Running\"`", games[0].Title)
	}
	if games[1].Title != "Portal" {
		t.Fatalf("games[1].Title = %q, want \"Portal\"", games[1].Title)
	}
}

func TestParse_EmptyFile_ReturnsEOF(t *testing.T) {
	_, err := Parse([]byte{}, titleOnlyConfig())
	if !errors.Is(err, io.EOF) {
		t.Fatalf("want io.EOF on empty input, got %v", err)
	}
}

func TestDecodeKeys(t *testing.T) {
	tests := []struct {
		name string
		cell string
		f    ColumnFormat
		want []string
	}{
		{"scalar value", "PC", FormatScalar, []string{"PC"}},
		{"scalar blank", "", FormatScalar, nil},
		{"json object keys", `{"Played": {"x": 1}, "Backlog": {}}`, FormatJSONKeys, []string{"Backlog", "Played"}},
		{"json empty object", "{}", FormatJSONKeys, nil},
		{"json blank", "", FormatJSONKeys, nil},
		{"json malformed", `{"Played": `, FormatJSONKeys, nil},
		{"json not-an-object", `["a","b"]`, FormatJSONKeys, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := decodeKeys(tt.cell, tt.f)
			sort.Strings(got)
			want := append([]string(nil), tt.want...)
			sort.Strings(want)
			if !reflect.DeepEqual(got, want) {
				t.Errorf("decodeKeys(%q,%q) = %v, want %v", tt.cell, tt.f, got, want)
			}
		})
	}
}

func TestExtractStatus_JSONShelvesAndWishlist(t *testing.T) {
	cfg := Config{
		Columns: ColumnMap{Title: "name"},
		Status: StatusConfig{Column: &StatusColumn{
			Column: "shelves", Format: FormatJSONKeys,
			ValueMap: map[string]enum.PlayStatus{
				"playing": "in_progress", "played": "completed",
				"backlog": "not_started",
			},
			Wishlist:   []string{"wish list"},
			Precedence: []string{"playing", "played", "backlog"},
			Default:    "not_started",
		}},
	}
	idx := map[string]int{"shelves": 0}
	cases := []struct {
		shelves  string
		wantStat enum.PlayStatus
		wantWish bool
	}{
		{`{"Playing": {}}`, "in_progress", false},
		{`{"Played": {}}`, "completed", false},
		{`{"Backlog": {}}`, "not_started", false},
		{`{"Played": {}, "Backlog": {}}`, "completed", false}, // precedence: played > backlog
		{`{"Wish List": {}}`, "not_started", true},            // wishlist flag, status defaults
		{`{"Playing": {}, "Wish List": {}}`, "in_progress", true},
		{`{"Some Custom Shelf": {}}`, "not_started", false}, // unrecognized -> default
		{`{}`, "not_started", false},
	}
	for _, c := range cases {
		st, wish := extractStatus([]string{c.shelves}, idx, cfg)
		if st != c.wantStat || wish != c.wantWish {
			t.Errorf("shelves %s -> (%q,%v), want (%q,%v)", c.shelves, st, wish, c.wantStat, c.wantWish)
		}
	}
}

// The scalar status path (Completionator) is unchanged: one value, no precedence.
func TestExtractStatus_ScalarUnchanged(t *testing.T) {
	cfg := Config{
		Columns: ColumnMap{Title: "name"},
		Status: StatusConfig{Column: &StatusColumn{
			Column:   "Progress Status",
			ValueMap: map[string]enum.PlayStatus{"finished": "completed", "incomplete": "not_started"},
			Default:  "not_started",
		}},
	}
	idx := map[string]int{"progress status": 0}
	if st, wish := extractStatus([]string{"Finished"}, idx, cfg); st != "completed" || wish {
		t.Errorf("Finished -> (%q,%v), want (completed,false)", st, wish)
	}
	if st, _ := extractStatus([]string{""}, idx, cfg); st != "not_started" {
		t.Errorf("empty -> %q, want not_started", st)
	}
}

func TestExtractPlatforms_JSONKeys(t *testing.T) {
	cfg := Config{
		Columns: ColumnMap{Title: "name"},
		Platform: PlatformConfig{Simple: &PlatformSimple{
			PlatformColumn: "platforms", PlatformFormat: FormatJSONKeys,
			PlatformMap: map[string]string{
				"pc (microsoft windows)": "pc-windows", "playstation 4": "playstation-4",
			},
		}},
	}
	idx := map[string]int{"platforms": 0}

	one := extractPlatforms([]string{`{"PC (Microsoft Windows)": {"url": "x"}}`}, idx, cfg)
	if len(one) != 1 || one[0].Platform != "pc-windows" || one[0].Storefront != nil {
		t.Fatalf("single platform = %+v", one)
	}
	empty := extractPlatforms([]string{`{}`}, idx, cfg)
	if empty != nil {
		t.Errorf("empty platforms = %+v, want nil", empty)
	}
	two := extractPlatforms([]string{`{"PC (Microsoft Windows)": {}, "PlayStation 4": {}}`}, idx, cfg)
	got := map[string]bool{}
	for _, p := range two {
		got[p.Platform] = true
	}
	if len(two) != 2 || !got["pc-windows"] || !got["playstation-4"] {
		t.Errorf("two platforms = %+v", two)
	}
	miss := extractPlatforms([]string{`{"Sega Saturn": {}}`}, idx, cfg)
	if len(miss) != 1 || miss[0].Platform != "Sega Saturn" {
		t.Errorf("unmapped platform should passthrough, got %+v", miss)
	}
}

func TestAssembleNote(t *testing.T) {
	cases := []struct {
		title, body string
		html        bool
		want        string
	}{
		{"", "", false, ""},
		{"", "just body", false, "<p>just body</p>"},
		{"", "Tom & Jerry <3\nline two", false, "<p>Tom &amp; Jerry &lt;3<br>line two</p>"},
		{"Heading", "", false, "<p><strong>Heading</strong></p>"},
		{"Heading", "body text", false, "<p><strong>Heading</strong></p><p>body text</p>"},
		{"A & B", "<p><em>kept</em></p>", true, "<p><strong>A &amp; B</strong></p><p><em>kept</em></p>"},
	}
	for _, c := range cases {
		if got := assembleNote(c.title, c.body, c.html); got != c.want {
			t.Errorf("assembleNote(%q,%q,%v) = %q, want %q", c.title, c.body, c.html, got, c.want)
		}
	}
}

func TestExtractPlatforms_SeparatorSplit(t *testing.T) {
	cfg := Config{
		Columns: ColumnMap{Title: "title"},
		Platform: PlatformConfig{Simple: &PlatformSimple{
			PlatformColumn:    "platforms",
			PlatformSeparator: ";",
		}},
	}
	header := []string{"title", "platforms"}
	idx := buildIndex(header)

	tests := []struct {
		name string
		cell string
		want []string // expected platform slugs, in order
	}{
		{"two slugs", "pc-windows;playstation-5", []string{"pc-windows", "playstation-5"}},
		{"single slug", "pc-windows", []string{"pc-windows"}},
		{"empty", "", nil},
		{"trailing separator", "pc-windows;", []string{"pc-windows"}},
		{"empty middle piece", "pc-windows;;mac", []string{"pc-windows", "mac"}},
		{"duplicate deduped", "mac;mac", []string{"mac"}},
		{"whitespace trimmed", "pc-windows; mac ", []string{"pc-windows", "mac"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := extractPlatforms([]string{"X", tc.cell}, idx, cfg)
			if len(got) != len(tc.want) {
				t.Fatalf("got %d entries %+v, want %v", len(got), got, tc.want)
			}
			for i := range tc.want {
				if got[i].Platform != tc.want[i] {
					t.Errorf("entry %d = %q, want %q", i, got[i].Platform, tc.want[i])
				}
				if got[i].Storefront != nil {
					t.Errorf("entry %d storefront = %v, want nil", i, got[i].Storefront)
				}
			}
		})
	}
}

func TestExtractPlayLog(t *testing.T) {
	cfg := Config{
		Columns: ColumnMap{Title: "name"},
		PlayLog: &PlayLogConfig{
			Column: "dates", SecondsField: "seconds_played", CompletionField: "level_of_completion",
			CompletionMap: map[string]enum.PlayStatus{
				"main story": "completed", "main story + extras": "mastered", "100% completion": "dominated",
			},
		},
	}
	idx := map[string]int{"dates": 0}

	// Real finish: seconds -> hours, tier -> dominated.
	hrs, tier := extractPlayLog([]string{`[{"seconds_played": 36300, "level_of_completion": "100% Completion"}]`}, idx, cfg)
	if hrs == nil || math.Abs(*hrs-36300.0/3600.0) > 1e-9 {
		t.Errorf("hours = %v, want %v", hrs, 36300.0/3600.0)
	}
	if tier != "dominated" {
		t.Errorf("tier = %q, want dominated", tier)
	}

	// Zero seconds -> no hours; tier still recognized.
	hrs, tier = extractPlayLog([]string{`[{"seconds_played": 0, "level_of_completion": "Main Story"}]`}, idx, cfg)
	if hrs != nil {
		t.Errorf("hours = %v, want nil", hrs)
	}
	if tier != "completed" {
		t.Errorf("tier = %q, want completed", tier)
	}

	// Multiple entries: seconds summed, highest tier wins.
	hrs, tier = extractPlayLog([]string{`[{"seconds_played": 1800, "level_of_completion": "Main Story"},{"seconds_played": 1800, "level_of_completion": "Main Story + Extras"}]`}, idx, cfg)
	if hrs == nil || math.Abs(*hrs-1.0) > 1e-9 {
		t.Errorf("hours = %v, want 1.0", hrs)
	}
	if tier != "mastered" {
		t.Errorf("tier = %q, want mastered (highest of the two)", tier)
	}

	// Empty / unrecognized / no config.
	if h, ts := extractPlayLog([]string{`[]`}, idx, cfg); h != nil || ts != "" {
		t.Errorf("empty array = (%v,%q), want (nil,\"\")", h, ts)
	}
	if h, ts := extractPlayLog([]string{`[{"seconds_played": 60, "level_of_completion": "Unknown"}]`}, idx, cfg); ts != "" {
		t.Errorf("unrecognized tier ts = %q, want \"\" (h=%v)", ts, h)
	}
	if h, ts := extractPlayLog([]string{`garbage`}, idx, cfg); h != nil || ts != "" {
		t.Errorf("malformed = (%v,%q), want (nil,\"\")", h, ts)
	}
}
