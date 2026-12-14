package filter

import (
	"testing"
)

func TestParseSortOrdersEachFieldWithTieBreaker(t *testing.T) {
	const tie = ", ug.created_at DESC, ug.id DESC"
	cases := []struct {
		field, order string
		column       string
		orderBy      string
	}{
		{"title", "asc", "g.title", "g.title asc"},
		{"created_at", "desc", "ug.created_at", "ug.created_at desc"},
		{"updated_at", "asc", "ug.updated_at", "ug.updated_at asc"},
		{"play_status", "asc", "ug.play_status", "ug.play_status asc"},
		{"personal_rating", "desc", "ug.personal_rating", "ug.personal_rating desc"},
		{"is_loved", "asc", "ug.is_loved", "ug.is_loved asc"},
		// release_date keeps PostgreSQL's default NULL ordering.
		{"release_date", "asc", "g.release_date", "g.release_date asc"},
		{"hours_played", "desc", "COALESCE(hp.total, 0)", "COALESCE(hp.total, 0) desc"},
		{"howlongtobeat_main", "asc", "g.howlongtobeat_main", "g.howlongtobeat_main asc NULLS LAST"},
		{"howlongtobeat_main", "desc", "g.howlongtobeat_main", "g.howlongtobeat_main desc NULLS LAST"},
		{"rating_average", "desc", "g.rating_average", "g.rating_average desc NULLS LAST"},
		// Anything other than asc or desc sorts descending.
		{"title", "", "g.title", "g.title desc"},
		{"title", "ASC; DROP TABLE games", "g.title", "g.title desc"},
	}
	for _, tc := range cases {
		t.Run(tc.field+"/"+tc.order, func(t *testing.T) {
			s, ok := ParseSort(tc.field, tc.order)
			if !ok {
				t.Fatalf("ParseSort(%q) not ok", tc.field)
			}
			if got := s.SelectColumn(); got != tc.column {
				t.Errorf("SelectColumn = %q, want %q", got, tc.column)
			}
			if got, want := s.OrderBy(), tc.orderBy+tie; got != want {
				t.Errorf("OrderBy = %q, want %q", got, want)
			}
		})
	}
}

func TestParseSortWithoutFieldOrdersByTieBreakerOnly(t *testing.T) {
	s, ok := ParseSort("", "asc")
	if !ok {
		t.Fatal("ParseSort with no field not ok")
	}
	if got := s.SelectColumn(); got != "" {
		t.Errorf("SelectColumn = %q, want none", got)
	}
	if got, want := s.OrderBy(), "ug.created_at DESC, ug.id DESC"; got != want {
		t.Errorf("OrderBy = %q, want %q", got, want)
	}
}

func TestParseSortRejectsUnknownField(t *testing.T) {
	for _, field := range []string{"hacked", "g.title", "TITLE", "title asc"} {
		if _, ok := ParseSort(field, "asc"); ok {
			t.Errorf("ParseSort(%q) ok, want rejected", field)
		}
	}
}

func TestSortAddsEachJoinOnce(t *testing.T) {
	cases := []struct {
		name   string
		filter func(fb *FilterBuilder)
		field  string
		want   string
	}{
		{"no field adds nothing", nil, "", ""},
		{"own column adds nothing", nil, "personal_rating", ""},
		{"games column joins games", nil, "title", " " + joinGames},
		{"hours joins the total", nil, "hours_played", " " + joinHoursPlayed},
		{
			"games join a filter added is not added again",
			func(fb *FilterBuilder) { fb.AddGamesJoin() },
			"rating_average",
			" " + joinGames,
		},
		{
			"hours join a filter added is not added again",
			func(fb *FilterBuilder) { fb.AddJoin("hp", joinHoursPlayed) },
			"hours_played",
			" " + joinHoursPlayed,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fb := NewFilterBuilder()
			if tc.filter != nil {
				tc.filter(fb)
			}
			s, ok := ParseSort(tc.field, "asc")
			if !ok {
				t.Fatalf("ParseSort(%q) not ok", tc.field)
			}
			s.AddJoins(fb)
			if got, want := renderJoins(t, fb), "SELECT * FROM user_games AS ug"+tc.want; got != want {
				t.Fatalf("joins:\n got: %s\nwant: %s", got, want)
			}
		})
	}
}
