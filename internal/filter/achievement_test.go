package filter

import (
	"context"
	"slices"
	"testing"
)

type copyCounts struct {
	storefront      string
	unlocked, total *int
}

// progressCases are the rule's cases, each with its expected Achievement
// progress worked out by hand (nil for none). The Go rule and the SQL rule
// must both give it.
var progressCases = []struct {
	name   string
	copies []copyCounts
	want   *AchievementProgress
}{
	{"no copies", nil, nil},
	{"no counts", []copyCounts{{"steam", nil, nil}}, nil},
	{"total 0 is ignored", []copyCounts{{"steam", intp(0), intp(0)}}, nil},
	{"total NULL is ignored", []copyCounts{{"steam", intp(3), nil}}, nil},
	{"unlocked NULL is ignored", []copyCounts{{"steam", nil, intp(10)}}, nil},
	{"one copy", []copyCounts{{"steam", intp(3), intp(10)}}, &AchievementProgress{Unlocked: 3, Total: 10}},
	{"zero unlocked is 0%, not none", []copyCounts{{"gog", intp(0), intp(12)}}, &AchievementProgress{Unlocked: 0, Total: 12}},
	{"highest ratio wins across storefronts", []copyCounts{
		{"steam", intp(9), intp(50)}, {"epic-games-store", intp(4), intp(8)}, {"gog", intp(1), intp(10)},
	}, &AchievementProgress{Unlocked: 4, Total: 8}},
	{"tie on ratio goes to fewer missing", []copyCounts{
		{"steam", intp(25), intp(50)}, {"epic-games-store", intp(5), intp(10)},
	}, &AchievementProgress{Unlocked: 5, Total: 10}},
	{"tie on ratio goes to fewer missing, other order", []copyCounts{
		{"epic-games-store", intp(5), intp(10)}, {"steam", intp(25), intp(50)},
	}, &AchievementProgress{Unlocked: 5, Total: 10}},
	{"never summed across copies", []copyCounts{
		{"steam", intp(10), intp(10)}, {"epic-games-store", intp(0), intp(20)},
	}, &AchievementProgress{Unlocked: 10, Total: 10}},
	{"a copy without counts beside one with", []copyCounts{
		{"steam", intp(0), intp(0)}, {"epic-games-store", nil, nil}, {"gog", intp(2), intp(4)},
	}, &AchievementProgress{Unlocked: 2, Total: 4}},
}

func TestBestAchievementProgress(t *testing.T) {
	for _, tc := range progressCases {
		t.Run(tc.name, func(t *testing.T) {
			counts := make([]AchievementCounts, len(tc.copies))
			for i, c := range tc.copies {
				counts[i] = AchievementCounts{Unlocked: c.unlocked, Total: c.total}
			}
			got := BestAchievementProgress(counts)
			if !equalProgress(got, tc.want) {
				t.Errorf("BestAchievementProgress = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestAchievementProgressSQLMatchesTheRule checks the subquery the filters
// and sort read gives the same Achievement progress as the cases.
func TestAchievementProgressSQLMatchesTheRule(t *testing.T) {
	truncateAllTables(t)
	userID := seedUser(t)
	ids := make([]string, len(progressCases))
	for i, tc := range progressCases {
		ids[i] = seedUserGame(t, userID, int32(1000+i))
		for _, c := range tc.copies {
			seedCopy(t, ids[i], c.storefront, c.unlocked, c.total)
		}
	}
	fb := NewFilterBuilder()
	fb.AddJoin(achievementAlias, JoinAchievementProgress)
	var rows []struct {
		ID       string `bun:"id"`
		Unlocked *int   `bun:"unlocked"`
		Total    *int   `bun:"total"`
	}
	q := testDB.NewSelect().TableExpr("user_games AS ug").
		ColumnExpr("ug.id, ap.unlocked, ap.total").Where("ug.user_id = ?", userID)
	if err := fb.Apply(q).Scan(context.Background(), &rows); err != nil {
		t.Fatalf("query: %v", err)
	}
	if len(rows) != len(ids) {
		t.Fatalf("got %d rows, want %d (one per game)", len(rows), len(ids))
	}
	for _, r := range rows {
		i := slices.Index(ids, r.ID)
		tc := progressCases[i]
		var got *AchievementProgress
		if r.Unlocked != nil && r.Total != nil {
			got = &AchievementProgress{Unlocked: *r.Unlocked, Total: *r.Total}
		}
		if !equalProgress(got, tc.want) {
			t.Errorf("%s: SQL progress = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func equalProgress(a, b *AchievementProgress) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// achievementLibrary seeds one user's games with known Achievement progress
// and returns the user and the games' ids by name. Each game's counts sit on
// a different Storefront's Copy; "none" has a Copy without counts.
func achievementLibrary(t *testing.T) (string, map[string]string) {
	t.Helper()
	truncateAllTables(t)
	userID := seedUser(t)
	games := []struct {
		name            string
		storefront      string
		unlocked, total *int
	}{
		{"100%", "steam", intp(10), intp(10)},           // 0 missing
		{"95%", "epic-games-store", intp(19), intp(20)}, // 1 missing
		{"50%", "gog", intp(5), intp(10)},               // 5 missing
		{"10%", "playstation-store", intp(1), intp(10)}, // 9 missing
		{"0%", "microsoft-store", intp(0), intp(30)},    // 30 missing
		{"none", "steam", nil, nil},
	}
	ids := make(map[string]string, len(games))
	for i, g := range games {
		ids[g.name] = seedUserGame(t, userID, int32(2000+i))
		seedCopy(t, ids[g.name], g.storefront, g.unlocked, g.total)
	}
	return userID, ids
}

func names(ids map[string]string, got []string) []string {
	byID := make(map[string]string, len(ids))
	for name, id := range ids {
		byID[id] = name
	}
	out := make([]string, len(got))
	for i, id := range got {
		out[i] = byID[id]
	}
	return out
}

func TestApplyAchievementsBoundsAreInclusiveAndExcludeGamesWithoutProgress(t *testing.T) {
	userID, ids := achievementLibrary(t)
	cases := []struct {
		name string
		f    AchievementFilter
		want []string
	}{
		{"has achievements", AchievementFilter{HasAchievements: new(true)}, []string{"0%", "10%", "50%", "95%", "100%"}},
		{"100%", AchievementFilter{AchievementsMissingMax: new(0)}, []string{"100%"}},
		{"a few missing", AchievementFilter{AchievementsMissingMin: new(1), AchievementsMissingMax: new(5)}, []string{"50%", "95%"}},
		{"missing min 0 implies has", AchievementFilter{AchievementsMissingMin: new(0)}, []string{"0%", "10%", "50%", "95%", "100%"}},
		{"barely started", AchievementFilter{AchievementPctMax: new(10.0)}, []string{"0%", "10%"}},
		{"pct between", AchievementFilter{AchievementPctMin: new(50.0), AchievementPctMax: new(95.0)}, []string{"50%", "95%"}},
		{"pct min 0 implies has", AchievementFilter{AchievementPctMin: new(0.0)}, []string{"0%", "10%", "50%", "95%", "100%"}},
		{"pct decimals", AchievementFilter{AchievementPctMin: new(94.5), AchievementPctMax: new(99.9)}, []string{"95%"}},
		{"nothing set filters nothing", AchievementFilter{}, []string{"0%", "10%", "50%", "95%", "100%", "none"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fb := NewFilterBuilder()
			ApplyAchievements(fb, tc.f)
			order, _ := ParseSort("", "")
			got := names(ids, listIDs(t, userID, fb, order))
			slices.Sort(got)
			want := slices.Clone(tc.want)
			slices.Sort(want)
			if !slices.Equal(got, want) {
				t.Errorf("got %v, want %v", got, want)
			}
		})
	}
}

func TestAchievementSortPutsGamesWithoutProgressLastBothWays(t *testing.T) {
	userID, ids := achievementLibrary(t)
	cases := []struct {
		field, order string
		want         []string
	}{
		{"achievement_pct", "asc", []string{"0%", "10%", "50%", "95%", "100%", "none"}},
		{"achievement_pct", "desc", []string{"100%", "95%", "50%", "10%", "0%", "none"}},
		{"achievements_missing", "asc", []string{"100%", "95%", "50%", "10%", "0%", "none"}},
		{"achievements_missing", "desc", []string{"0%", "10%", "50%", "95%", "100%", "none"}},
	}
	for _, tc := range cases {
		t.Run(tc.field+"/"+tc.order, func(t *testing.T) {
			order, ok := ParseSort(tc.field, tc.order)
			if !ok {
				t.Fatalf("ParseSort(%q) not ok", tc.field)
			}
			got := names(ids, listIDs(t, userID, NewFilterBuilder(), order))
			if !slices.Equal(got, tc.want) {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}

// TestAchievementSortWithFilterJoinsOnce checks a sort and a filter on
// Achievement progress share the one join.
func TestAchievementSortWithFilterJoinsOnce(t *testing.T) {
	userID, ids := achievementLibrary(t)
	fb := NewFilterBuilder()
	ApplyAchievements(fb, AchievementFilter{AchievementsMissingMin: new(1)})
	order, _ := ParseSort("achievements_missing", "asc")
	got := names(ids, listIDs(t, userID, fb, order))
	if want := []string{"95%", "50%", "10%", "0%"}; !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}
