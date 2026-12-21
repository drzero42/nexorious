package filter

// joinHoursPlayed joins each user game (alias ug) to the total hours played
// across its platforms, as hp.total.
const joinHoursPlayed = "LEFT JOIN (SELECT user_game_id, COALESCE(SUM(hours_played), 0) AS total FROM user_game_platforms GROUP BY user_game_id) hp ON hp.user_game_id = ug.id"

// tieBreaker ends every list order, so rows that tie on every other key keep
// one order between page reads (#1311).
const tieBreaker = "ug.created_at DESC, ug.id DESC"

// sortField is how the list orders by one sort_by value.
type sortField struct {
	column          string // the expression ORDER BY sorts on
	gamesJoin       bool   // column reads the games row (alias g)
	hoursJoin       bool   // column reads the hours-played total (alias hp)
	achievementJoin bool   // column reads the Achievement progress (alias ap)
	nullsLast       bool   // games without the value sink to the bottom either way
}

// sortFields are the sort_by values the user-game list accepts.
// release_date keeps PostgreSQL's default NULL ordering (#639).
var sortFields = map[string]sortField{
	"title":           {column: "g.title", gamesJoin: true},
	"created_at":      {column: "ug.created_at"},
	"updated_at":      {column: "ug.updated_at"},
	"play_status":     {column: "ug.play_status"},
	"personal_rating": {column: "ug.personal_rating"},
	"is_loved":        {column: "ug.is_loved"},
	"release_date":    {column: "g.release_date", gamesJoin: true},
	// COALESCE so a game with no platforms (LEFT JOIN → NULL) sorts as 0
	// instead of first under DESC.
	"hours_played":       {column: "COALESCE(hp.total, 0)", hoursJoin: true},
	"howlongtobeat_main": {column: "g.howlongtobeat_main", gamesJoin: true, nullsLast: true},
	"rating_average":     {column: "g.rating_average", gamesJoin: true, nullsLast: true},
	// A game without Achievement progress has no value, not 0%.
	"achievement_pct":      {column: achievementPct, achievementJoin: true, nullsLast: true},
	"achievements_missing": {column: achievementsMissing, achievementJoin: true, nullsLast: true},
}

// Sort is the order of a user-game list: an optional sort field and its
// direction, then the tie-breaker.
type Sort struct {
	field sortField // zero when there is no sort field
	desc  bool
}

// ParseSort reads a list's sort_by and sort_order. An empty field sorts by
// the tie-breaker alone; an unknown one is not ok. An order other than asc
// or desc sorts descending.
func ParseSort(field, order string) (Sort, bool) {
	if field == "" {
		return Sort{}, true
	}
	f, ok := sortFields[field]
	if !ok {
		return Sort{}, false
	}
	return Sort{field: f, desc: order != "asc"}, true
}

// AddJoins registers the JOINs the sort field reads on fb.
func (s Sort) AddJoins(fb *FilterBuilder) {
	if s.field.gamesJoin {
		fb.AddGamesJoin()
	}
	if s.field.hoursJoin {
		fb.AddJoin("hp", joinHoursPlayed)
	}
	if s.field.achievementJoin {
		fb.AddJoin(achievementAlias, joinAchievementProgress)
	}
}

// SelectColumn is the column a SELECT DISTINCT id query must also select to
// ORDER BY the sort field, or an empty string when there is no sort field.
func (s Sort) SelectColumn() string {
	return s.field.column
}

// OrderBy is the full ORDER BY expression: the sort field with its direction,
// then the tie-breaker.
func (s Sort) OrderBy() string {
	if s.field.column == "" {
		return tieBreaker
	}
	direction := "asc"
	if s.desc {
		direction = "desc"
	}
	expr := s.field.column + " " + direction
	if s.field.nullsLast {
		expr += " NULLS LAST"
	}
	return expr + ", " + tieBreaker
}
