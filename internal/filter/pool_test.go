package filter

import (
	"encoding/json"
	"slices"
	"testing"
)

func TestParsePoolFilterPlayStatus(t *testing.T) {
	t.Run("multi-value array parses to slice", func(t *testing.T) {
		pf, err := ParsePoolFilter([]byte(`{"filters":[{"play_status":["backlog","shelved"]}]}`))
		if err != nil {
			t.Fatalf("parse: %v", err)
		}
		got := pf.Filters[0].PlayStatus
		if len(got) != 2 || got[0] != "backlog" || got[1] != "shelved" {
			t.Fatalf("expected [backlog shelved], got %v", got)
		}
	})

	t.Run("legacy single string parses to one-element slice (back-compat)", func(t *testing.T) {
		pf, err := ParsePoolFilter([]byte(`{"filters":[{"play_status":"completed"}]}`))
		if err != nil {
			t.Fatalf("parse legacy string: %v", err)
		}
		got := pf.Filters[0].PlayStatus
		if len(got) != 1 || got[0] != "completed" {
			t.Fatalf("expected [completed], got %v", got)
		}
	})

	t.Run("absent play_status leaves an empty card facet", func(t *testing.T) {
		pf, err := ParsePoolFilter([]byte(`{"filters":[{"play_status":["x"]},{"genre":["RPG"]}]}`))
		if err != nil {
			t.Fatalf("parse: %v", err)
		}
		if len(pf.Filters[1].PlayStatus) != 0 {
			t.Fatalf("expected no play_status on second card, got %v", pf.Filters[1].PlayStatus)
		}
	})

	t.Run("unknown keys still rejected", func(t *testing.T) {
		if _, err := ParsePoolFilter([]byte(`{"filters":[{"nope":"x"}]}`)); err == nil {
			t.Fatal("expected error for unknown key")
		}
	})
}

func TestFilterCardHasFacetsPlayStatus(t *testing.T) {
	empty := FilterCard{}
	if empty.HasFacets() {
		t.Fatal("empty card should have no facets")
	}
	withStatus := FilterCard{PlayStatus: []string{"shelved"}}
	if !withStatus.HasFacets() {
		t.Fatal("card with play_status should report a facet")
	}
}

func TestPoolFilterAchievementFacets(t *testing.T) {
	t.Run("a filter saved before the achievement facets parses", func(t *testing.T) {
		pf, err := ParsePoolFilter([]byte(`{"filters":[{"play_status":["not_started"],"rating_min":3,"time_to_beat_max":20}]}`))
		if err != nil {
			t.Fatalf("parse: %v", err)
		}
		if pf.Filters[0].active() {
			t.Errorf("old card has achievement facets: %+v", pf.Filters[0].AchievementFilter)
		}
	})

	t.Run("the achievement facets round-trip", func(t *testing.T) {
		const raw = `{"filters":[{"has_achievements":true,"achievements_missing_min":1,"achievements_missing_max":5,"achievement_pct_min":0.5,"achievement_pct_max":99.5}]}`
		pf, err := ParsePoolFilter([]byte(raw))
		if err != nil {
			t.Fatalf("parse: %v", err)
		}
		want := AchievementFilter{
			HasAchievements: new(true), AchievementsMissingMin: new(1), AchievementsMissingMax: new(5),
			AchievementPctMin: new(0.5), AchievementPctMax: new(99.5),
		}
		if !equalAchievementFilter(pf.Filters[0].AchievementFilter, want) {
			t.Errorf("parsed %+v, want %+v", pf.Filters[0].AchievementFilter, want)
		}
		out, err := json.Marshal(pf)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		if string(out) != raw {
			t.Errorf("marshalled %s, want %s", out, raw)
		}
	})

	t.Run("each achievement facet counts as a facet", func(t *testing.T) {
		for _, c := range []FilterCard{
			{AchievementFilter: AchievementFilter{HasAchievements: new(true)}},
			{AchievementFilter: AchievementFilter{AchievementsMissingMin: new(0)}},
			{AchievementFilter: AchievementFilter{AchievementsMissingMax: new(0)}},
			{AchievementFilter: AchievementFilter{AchievementPctMin: new(0.0)}},
			{AchievementFilter: AchievementFilter{AchievementPctMax: new(10.0)}},
		} {
			if !c.HasFacets() {
				t.Errorf("card %+v has no facets", c.AchievementFilter)
			}
		}
	})
}

func TestApplyPoolFilterAchievementBoundsAreInclusive(t *testing.T) {
	userID, ids := achievementLibrary(t)
	cases := []struct {
		name string
		pf   PoolFilter
		want []string
	}{
		{"missing 1 to 5", PoolFilter{Filters: []FilterCard{{AchievementFilter: AchievementFilter{
			AchievementsMissingMin: new(1), AchievementsMissingMax: new(5)}}}}, []string{"50%", "95%"}},
		{"pct 10 to 50", PoolFilter{Filters: []FilterCard{{AchievementFilter: AchievementFilter{
			AchievementPctMin: new(10.0), AchievementPctMax: new(50.0)}}}}, []string{"10%", "50%"}},
		{"has achievements", PoolFilter{Filters: []FilterCard{{AchievementFilter: AchievementFilter{
			HasAchievements: new(true)}}}}, []string{"0%", "10%", "50%", "95%", "100%"}},
		{"OR with a card without achievement facets", PoolFilter{Filters: []FilterCard{
			{AchievementFilter: AchievementFilter{AchievementsMissingMax: new(0)}},
			{Storefront: []string{"gog"}},
		}}, []string{"100%", "50%"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fb := NewFilterBuilder()
			ApplyPoolFilter(fb, tc.pf)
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
