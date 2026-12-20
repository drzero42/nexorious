package csvmap

import (
	"reflect"
	"testing"

	"github.com/drzero42/nexorious/internal/enum"
)

func TestGuessColumns_ExactAndContains(t *testing.T) {
	header := []string{"Game Name", "System", "Play Status", "Score", "Date Bought", "Hours Played", "Tags", "Favorite", "Store", "Comments"}
	m := GuessColumns(header)

	if m.Columns.Title != "Game Name" {
		t.Errorf("title = %q, want Game Name", m.Columns.Title)
	}
	if m.Columns.Platform != "System" {
		t.Errorf("platform = %q, want System", m.Columns.Platform)
	}
	if m.Status.Column != "Play Status" {
		t.Errorf("status column = %q, want Play Status", m.Status.Column)
	}
	if m.Columns.Rating != "Score" {
		t.Errorf("rating = %q, want Score", m.Columns.Rating)
	}
	if m.Columns.AcquiredDate != "Date Bought" {
		t.Errorf("acquired_date = %q, want Date Bought", m.Columns.AcquiredDate)
	}
	if m.Columns.HoursPlayed != "Hours Played" {
		t.Errorf("hours_played = %q, want Hours Played", m.Columns.HoursPlayed)
	}
	if m.Columns.Tags != "Tags" {
		t.Errorf("tags = %q, want Tags", m.Columns.Tags)
	}
	if m.Columns.Loved != "Favorite" {
		t.Errorf("loved = %q, want Favorite", m.Columns.Loved)
	}
	if m.Columns.Storefront != "Store" {
		t.Errorf("storefront = %q, want Store", m.Columns.Storefront)
	}
	if m.Columns.Notes != "Comments" {
		t.Errorf("notes = %q, want Comments", m.Columns.Notes)
	}
	if !m.MergeByTitle {
		t.Errorf("merge_by_title should default true")
	}
	if m.RatingScale != 5 {
		t.Errorf("rating_scale default = %d, want 5", m.RatingScale)
	}
}

// Genre is an IGDB-derived game field, not a user tag, and no import format
// maps it. The auto-guesser must not suggest a "genres"/"categories" column as
// the tags source, or a JSON-object genres cell gets shredded into junk tags (#1073).
func TestGuessColumns_GenresAndCategoriesNotTags(t *testing.T) {
	for _, h := range []string{"Genres", "genres", "Categories", "categories"} {
		m := GuessColumns([]string{"Name", h})
		if m.Columns.Tags != "" {
			t.Errorf("header %q: tags = %q, want unmapped", h, m.Columns.Tags)
		}
	}
	// A genuine tags column is still mapped.
	if m := GuessColumns([]string{"Name", "Labels"}); m.Columns.Tags != "Labels" {
		t.Errorf("tags = %q, want Labels", m.Columns.Tags)
	}
}

func TestGuessColumns_FirstWinsAndDedup(t *testing.T) {
	header := []string{"Title", "Name"}
	m := GuessColumns(header)
	if m.Columns.Title != "Title" {
		t.Errorf("title = %q, want Title (first match wins)", m.Columns.Title)
	}
	if m.Columns.Platform == "Name" || m.Columns.Notes == "Name" {
		t.Errorf("Name should remain unclaimed, got platform=%q notes=%q", m.Columns.Platform, m.Columns.Notes)
	}
}

func TestGuessColumns_NoMatchLeavesBlank(t *testing.T) {
	m := GuessColumns([]string{"col_a", "col_b"})
	if m.Columns.Title != "" || m.Status.Column != "" || m.Columns.Rating != "" {
		t.Errorf("expected all blank, got %+v / status=%q", m.Columns, m.Status.Column)
	}
}

func TestGuessRatingScale(t *testing.T) {
	cases := []struct {
		max  float64
		want int
	}{
		{0, 5}, {3, 5}, {5, 5}, {6, 10}, {10, 10}, {42, 100}, {100, 100},
	}
	for _, c := range cases {
		if got := GuessRatingScale(c.max); got != c.want {
			t.Errorf("GuessRatingScale(%v) = %d, want %d", c.max, got, c.want)
		}
	}
}

func TestGuessStatusValueMap(t *testing.T) {
	got := GuessStatusValueMap([]string{"Beaten", "Playing", "Backlog", "Dropped", "Won't Play", "Not Interested", "Weird Value"})
	want := map[string]enum.PlayStatus{
		"Beaten":         "completed",
		"Playing":        "in_progress",
		"Backlog":        "not_started",
		"Dropped":        "dropped",
		"Won't Play":     "not_interested",
		"Not Interested": "not_interested",
		"Weird Value":    "not_started",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("GuessStatusValueMap = %v, want %v", got, want)
	}
}

func TestGuessStatusValueMap_Empty(t *testing.T) {
	if got := GuessStatusValueMap(nil); len(got) != 0 {
		t.Errorf("expected empty map, got %v", got)
	}
}

func TestGuessColumns_IGDBID(t *testing.T) {
	// The Nexorious CSV export header is literally "igdb_id".
	m := GuessColumns([]string{"title", "igdb_id", "play_status"})
	if m.Columns.IGDBID != "igdb_id" {
		t.Errorf("IGDBID guess = %q, want %q", m.Columns.IGDBID, "igdb_id")
	}
}

func TestGuessColumns_ContainsPassMultipleFields(t *testing.T) {
	// Headers chosen so their normalized forms only match via substring-contains,
	// not exact-normalized, and don't collide with any higher-priority field's aliases.
	// "User Rating"  → "userrating"   (contains "rating"; no title/status/platform/storefront alias)
	// "My Store"     → "mystore"      (contains "store"; no title/status/platform alias)
	// "Total Play Time" → "totalplaytime" (contains "playtime"; no title/status/platform/storefront alias)
	header := []string{"User Rating", "My Store", "Total Play Time"}
	m := GuessColumns(header)
	if m.Columns.Rating != "User Rating" {
		t.Errorf("rating = %q, want \"User Rating\"", m.Columns.Rating)
	}
	if m.Columns.Storefront != "My Store" {
		t.Errorf("storefront = %q, want \"My Store\"", m.Columns.Storefront)
	}
	if m.Columns.HoursPlayed != "Total Play Time" {
		t.Errorf("hours_played = %q, want \"Total Play Time\"", m.Columns.HoursPlayed)
	}
}
