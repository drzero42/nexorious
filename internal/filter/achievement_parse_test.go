package filter

import (
	"errors"
	"testing"

	"github.com/drzero42/nexorious/internal/apierror"
)

func TestParseAchievementFilterReadsEachParam(t *testing.T) {
	params := map[string]string{
		"has_achievements":         "true",
		"achievements_missing_min": "1",
		"achievements_missing_max": "5",
		"achievement_pct_min":      "12.5",
		"achievement_pct_max":      "100",
	}
	got, err := ParseAchievementFilter(func(k string) string { return params[k] })
	if err != nil {
		t.Fatalf("ParseAchievementFilter: %v", err)
	}
	want := AchievementFilter{
		HasAchievements: new(true), AchievementsMissingMin: new(1), AchievementsMissingMax: new(5),
		AchievementPctMin: new(12.5), AchievementPctMax: new(100.0),
	}
	if !equalAchievementFilter(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestParseAchievementFilterWithNoParamsFiltersNothing(t *testing.T) {
	got, err := ParseAchievementFilter(func(string) string { return "" })
	if err != nil {
		t.Fatalf("ParseAchievementFilter: %v", err)
	}
	if got.active() {
		t.Errorf("got %+v, want nothing set", got)
	}
}

func TestParseAchievementFilterRefusesInvalidInput(t *testing.T) {
	cases := []struct {
		name   string
		params map[string]string
		param  string
	}{
		{"has_achievements false", map[string]string{"has_achievements": "false"}, "has_achievements"},
		{"has_achievements other", map[string]string{"has_achievements": "yes"}, "has_achievements"},
		{"missing not a number", map[string]string{"achievements_missing_min": "few"}, "achievements_missing_min"},
		{"missing not whole", map[string]string{"achievements_missing_max": "1.5"}, "achievements_missing_max"},
		{"missing negative", map[string]string{"achievements_missing_min": "-1"}, "achievements_missing_min"},
		{"missing min above max", map[string]string{"achievements_missing_min": "6", "achievements_missing_max": "5"}, "achievements_missing_min"},
		{"pct not a number", map[string]string{"achievement_pct_max": "most"}, "achievement_pct_max"},
		{"pct NaN", map[string]string{"achievement_pct_min": "NaN"}, "achievement_pct_min"},
		{"pct negative", map[string]string{"achievement_pct_min": "-0.5"}, "achievement_pct_min"},
		{"pct above 100", map[string]string{"achievement_pct_max": "100.1"}, "achievement_pct_max"},
		{"pct min above max", map[string]string{"achievement_pct_min": "50", "achievement_pct_max": "10"}, "achievement_pct_min"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ParseAchievementFilter(func(k string) string { return tc.params[k] })
			assertInvalidAchievementFilter(t, err, tc.param)
		})
	}
}

// TestAchievementFilterValidate covers what a pool card's JSON can hold: the
// types already parsed, the values still to check.
func TestAchievementFilterValidateAchievements(t *testing.T) {
	if err := (AchievementFilter{AchievementsMissingMin: new(0), AchievementsMissingMax: new(0)}).ValidateAchievements(); err != nil {
		t.Errorf("equal bounds: %v", err)
	}
	if err := (AchievementFilter{AchievementPctMin: new(0.0), AchievementPctMax: new(100.0)}).ValidateAchievements(); err != nil {
		t.Errorf("0 to 100: %v", err)
	}
	assertInvalidAchievementFilter(t, AchievementFilter{HasAchievements: new(false)}.ValidateAchievements(), "has_achievements")
	assertInvalidAchievementFilter(t, AchievementFilter{AchievementsMissingMax: new(-2)}.ValidateAchievements(), "achievements_missing_max")
	assertInvalidAchievementFilter(t, AchievementFilter{AchievementPctMin: new(101.0)}.ValidateAchievements(), "achievement_pct_min")
}

func assertInvalidAchievementFilter(t *testing.T, err error, param string) {
	t.Helper()
	var coded *apierror.Error
	if !errors.As(err, &coded) {
		t.Fatalf("err = %v, want an apierror", err)
	}
	if coded.Code() != apierror.InvalidAchievementFilter {
		t.Errorf("code = %q, want %q", coded.Code().ID(), apierror.InvalidAchievementFilter.ID())
	}
	if got := coded.Body()["params"]; got == nil || got.(map[string]any)["param"] != param {
		t.Errorf("params = %v, want param %q", got, param)
	}
}

func equalAchievementFilter(a, b AchievementFilter) bool {
	return eqPtr(a.HasAchievements, b.HasAchievements) &&
		eqPtr(a.AchievementsMissingMin, b.AchievementsMissingMin) &&
		eqPtr(a.AchievementsMissingMax, b.AchievementsMissingMax) &&
		eqPtr(a.AchievementPctMin, b.AchievementPctMin) &&
		eqPtr(a.AchievementPctMax, b.AchievementPctMax)
}

func eqPtr[T comparable](a, b *T) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}
