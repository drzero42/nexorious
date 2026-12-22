package matching

import "testing"

// The Microsoft Store's "DR2: CASE ZERO": the one candidate IGDB returns
// scored 0.748 before abbreviations were spelled out.
func TestDecide_AbbreviatedSeries(t *testing.T) {
	tests := []struct {
		query string
		cands []Candidate
		want  int32
	}{
		{"DR2: CASE ZERO", []Candidate{{ID: 1, Title: "Dead Rising 2: Case Zero"}}, 1},
		{"DR2: CASE ZERO", []Candidate{
			{ID: 1, Title: "Dead Rising 2"},
			{ID: 2, Title: "Dead Rising 2: Case Zero"},
			{ID: 3, Title: "Dead Rising 2: Off the Record"},
		}, 2},
		// Letters, then a roman numeral.
		{"FFXV Episode Ignis", []Candidate{
			{ID: 1, Title: "Final Fantasy XV"},
			{ID: 2, Title: "Final Fantasy XV: Episode Ignis"},
			{ID: 3, Title: "Final Fantasy XV: Episode Prompto"},
		}, 2},
		// Letters only, the number a word of its own.
		{"GTA V", []Candidate{
			{ID: 1, Title: "Grand Theft Auto V"},
			{ID: 2, Title: "Grand Theft Auto IV"},
		}, 1},
	}
	for _, tt := range tests {
		t.Run(tt.query, func(t *testing.T) {
			d := Decide(tt.query, tt.cands)
			if !d.Confident || d.ResolvedID != tt.want {
				t.Errorf("Decide(%q) = %+v, want confident %d", tt.query, d, tt.want)
			}
		})
	}
}

func TestSpellOutAbbreviation(t *testing.T) {
	tests := []struct {
		query, title, want string // want "" = no spelling out
	}{
		{"DR2: CASE ZERO", "Dead Rising 2: Case Zero", "dead rising 2 case zero"},
		{"FFXV Episode Ignis", "Final Fantasy XV: Episode Ignis", "final fantasy xv episode ignis"},
		{"GTA V", "Grand Theft Auto V", "grand theft auto v"},
		// Initials that do not spell the abbreviation.
		{"DR2: CASE ZERO", "Dead Space 2", ""},
		{"GTA V", "Grand Theft V", ""},
		// A word in lower or mixed case is a word, not an abbreviation.
		{"Dr2 Case Zero", "Dead Rising 2: Case Zero", ""},
		// One letter is not an abbreviation; neither is a word the title
		// starts with as written.
		{"X2: The Threat", "X 2: The Threat", ""},
		{"DOOM Eternal", "DOOM Eternal", ""},
		// The abbreviation must be the title's first word.
		{"Episode DR2", "Episode Dead Rising 2", ""},
	}
	for _, tt := range tests {
		t.Run(tt.query+" vs "+tt.title, func(t *testing.T) {
			got := spellOutAbbreviation(tt.query, NormalizeTitle(tt.query), NormalizeTitle(tt.title))
			if got != tt.want {
				t.Errorf("spellOutAbbreviation(%q, %q) = %q, want %q", tt.query, tt.title, got, tt.want)
			}
		})
	}
}
