package filter

import (
	"strconv"

	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/apierror"
)

// AchievementProgress is a Game's Achievement progress: the unlocked and
// total achievement counts of its best Copy.
type AchievementProgress struct {
	Unlocked int `json:"unlocked"`
	Total    int `json:"total"`
}

// AchievementCounts are one Copy's achievement counts, nil where the Copy has
// none.
type AchievementCounts struct {
	Unlocked, Total *int
}

// achievementAlias is the alias JoinAchievementProgress joins as.
const achievementAlias = "ap"

// JoinAchievementProgress joins each user game (alias ug) to its Achievement
// progress, as ap.unlocked and ap.total; both are NULL for a game without
// one. Only a Copy with both counts and a total above 0 takes part; the best
// has the highest unlocked/total, then the fewest missing. Counts are never
// summed across Copies, and the Storefront plays no part. BestAchievementProgress
// is the same rule for a game already loaded.
const JoinAchievementProgress = `LEFT JOIN (
	SELECT DISTINCT ON (user_game_id) user_game_id, achievements_unlocked AS unlocked, achievements_total AS total
	FROM user_game_platforms
	WHERE achievements_total > 0 AND achievements_unlocked IS NOT NULL
	ORDER BY user_game_id, achievements_unlocked::numeric / achievements_total DESC, achievements_total - achievements_unlocked, id
) ap ON ap.user_game_id = ug.id`

// BestAchievementProgress is the Achievement progress of a game with the
// given Copies, or nil when none of them has a total above 0. It is
// JoinAchievementProgress's rule, for a game the caller has loaded.
func BestAchievementProgress(copies []AchievementCounts) *AchievementProgress {
	var best *AchievementProgress
	for _, c := range copies {
		if c.Unlocked == nil || c.Total == nil || *c.Total <= 0 {
			continue
		}
		p := AchievementProgress{Unlocked: *c.Unlocked, Total: *c.Total}
		if best == nil || betterProgress(p, *best) {
			best = &p
		}
	}
	return best
}

// betterProgress reports whether a beats b: a higher unlocked/total, or the
// same with fewer missing.
func betterProgress(a, b AchievementProgress) bool {
	// Cross-multiplied, so equal ratios compare equal.
	l, r := int64(a.Unlocked)*int64(b.Total), int64(b.Unlocked)*int64(a.Total)
	if l != r {
		return l > r
	}
	return a.Total-a.Unlocked < b.Total-b.Unlocked
}

// achievementPct and AchievementsMissing are the Achievement progress as a
// percentage and as achievements missing, read from JoinAchievementProgress.
// Both are NULL for a game without Achievement progress.
const (
	achievementPct      = "ap.unlocked * 100.0 / ap.total"
	AchievementsMissing = "ap.total - ap.unlocked"
)

// AchievementFilter is the achievement facets of a list or a pool card. All
// bounds are inclusive, and any bound keeps only games with Achievement
// progress, as HasAchievements does. There is no HasAchievements false:
// a game without counts may have achievements nobody has read.
type AchievementFilter struct {
	HasAchievements        *bool    `json:"has_achievements,omitempty"`
	AchievementsMissingMin *int     `json:"achievements_missing_min,omitempty"`
	AchievementsMissingMax *int     `json:"achievements_missing_max,omitempty"`
	AchievementPctMin      *float64 `json:"achievement_pct_min,omitempty"`
	AchievementPctMax      *float64 `json:"achievement_pct_max,omitempty"`
}

// active reports whether the filter constrains anything.
func (a AchievementFilter) active() bool {
	return a.HasAchievements != nil || a.AchievementsMissingMin != nil || a.AchievementsMissingMax != nil ||
		a.AchievementPctMin != nil || a.AchievementPctMax != nil
}

// ApplyAchievements keeps the games a matches. It applies nothing when a sets
// nothing.
func ApplyAchievements(fb *FilterBuilder, a AchievementFilter) {
	if !a.active() {
		return
	}
	fb.AddJoin(achievementAlias, JoinAchievementProgress)
	fb.AddWhere(func(q *bun.SelectQuery) *bun.SelectQuery {
		return achievementPredicates(q, a)
	})
}

// achievementPredicates ANDs a's predicates onto q, which must join
// JoinAchievementProgress. a must be active.
func achievementPredicates(q *bun.SelectQuery, a AchievementFilter) *bun.SelectQuery {
	q = q.Where("ap.total IS NOT NULL")
	if a.AchievementsMissingMin != nil {
		q = q.Where(AchievementsMissing+" >= ?", *a.AchievementsMissingMin)
	}
	if a.AchievementsMissingMax != nil {
		q = q.Where(AchievementsMissing+" <= ?", *a.AchievementsMissingMax)
	}
	if a.AchievementPctMin != nil {
		q = q.Where(achievementPct+" >= ?", *a.AchievementPctMin)
	}
	if a.AchievementPctMax != nil {
		q = q.Where(achievementPct+" <= ?", *a.AchievementPctMax)
	}
	return q
}

// The params and pool card keys of AchievementFilter's facets.
const (
	paramHasAchievements        = "has_achievements"
	paramAchievementsMissingMin = "achievements_missing_min"
	paramAchievementsMissingMax = "achievements_missing_max"
	paramAchievementPctMin      = "achievement_pct_min"
	paramAchievementPctMax      = "achievement_pct_max"
)

var achievementParams = []string{
	paramHasAchievements, paramAchievementsMissingMin, paramAchievementsMissingMax,
	paramAchievementPctMin, paramAchievementPctMax,
}

// ParseAchievementFilter reads the achievement facets from a list's query
// params, get returning "" for an absent one, and validates them. An invalid
// one is an apierror.InvalidAchievementFilter naming it.
func ParseAchievementFilter(get func(string) string) (AchievementFilter, error) {
	var a AchievementFilter
	switch v := get(paramHasAchievements); v {
	case "":
	case "true":
		a.HasAchievements = new(true)
	default:
		return AchievementFilter{}, invalidAchievementFilter(paramHasAchievements)
	}
	for _, p := range []struct {
		name string
		dst  **int
	}{
		{paramAchievementsMissingMin, &a.AchievementsMissingMin},
		{paramAchievementsMissingMax, &a.AchievementsMissingMax},
	} {
		if v := get(p.name); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil {
				return AchievementFilter{}, invalidAchievementFilter(p.name)
			}
			*p.dst = &n
		}
	}
	for _, p := range []struct {
		name string
		dst  **float64
	}{
		{paramAchievementPctMin, &a.AchievementPctMin},
		{paramAchievementPctMax, &a.AchievementPctMax},
	} {
		if v := get(p.name); v != "" {
			f, err := strconv.ParseFloat(v, 64)
			if err != nil {
				return AchievementFilter{}, invalidAchievementFilter(p.name)
			}
			*p.dst = &f
		}
	}
	if err := a.ValidateAchievements(); err != nil {
		return AchievementFilter{}, err
	}
	return a, nil
}

// ValidateAchievements checks the values a pool card or ParseAchievementFilter holds:
// HasAchievements only true, missing counts from 0, percentages from 0 to
// 100, and each min no higher than its max. An invalid one is an
// apierror.InvalidAchievementFilter naming it.
func (a AchievementFilter) ValidateAchievements() error {
	if a.HasAchievements != nil && !*a.HasAchievements {
		return invalidAchievementFilter(paramHasAchievements)
	}
	if a.AchievementsMissingMin != nil && *a.AchievementsMissingMin < 0 {
		return invalidAchievementFilter(paramAchievementsMissingMin)
	}
	if a.AchievementsMissingMax != nil && *a.AchievementsMissingMax < 0 {
		return invalidAchievementFilter(paramAchievementsMissingMax)
	}
	if a.AchievementsMissingMin != nil && a.AchievementsMissingMax != nil && *a.AchievementsMissingMin > *a.AchievementsMissingMax {
		return invalidAchievementFilter(paramAchievementsMissingMin)
	}
	if a.AchievementPctMin != nil && !validPct(*a.AchievementPctMin) {
		return invalidAchievementFilter(paramAchievementPctMin)
	}
	if a.AchievementPctMax != nil && !validPct(*a.AchievementPctMax) {
		return invalidAchievementFilter(paramAchievementPctMax)
	}
	if a.AchievementPctMin != nil && a.AchievementPctMax != nil && *a.AchievementPctMin > *a.AchievementPctMax {
		return invalidAchievementFilter(paramAchievementPctMin)
	}
	return nil
}

// validPct reports whether f is a percentage from 0 to 100; NaN is not.
func validPct(f float64) bool {
	return f >= 0 && f <= 100
}

func invalidAchievementFilter(param string) error {
	return apierror.New(apierror.InvalidAchievementFilter, apierror.P("param", param))
}
