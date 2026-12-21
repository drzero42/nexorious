package matching

import "testing"

// The storefront titles below are as the PlayStation Store named them on a
// real account (#2076); the DLC titles are IGDB's.
func TestDecideDLC(t *testing.T) {
	borderlands := []Candidate{
		{ID: 11, Title: "Borderlands 3: Moxxi's Heist of the Handsome Jackpot"},
		{ID: 12, Title: "Borderlands 3: Guns, Love, and Tentacles"},
		{ID: 13, Title: "Borderlands 3: Bounty of Blood"},
		{ID: 14, Title: "Borderlands 3: Psycho Krieg and the Fantastic Fustercluck"},
	}
	dredge := []Candidate{
		{ID: 21, Title: "Dredge: The Pale Reach"},
		{ID: 22, Title: "Dredge: The Iron Rig"},
	}
	ffxv := []Candidate{
		{ID: 31, Title: "Final Fantasy XV: Episode Gladiolus"},
		{ID: 32, Title: "Final Fantasy XV: Episode Prompto"},
		{ID: 33, Title: "Final Fantasy XV: Episode Ignis"},
		{ID: 34, Title: "Final Fantasy XV: Comrades"},
	}
	wonderlands := []Candidate{
		{ID: 41, Title: "Tiny Tina's Wonderlands: Coiled Captors"},
		{ID: 42, Title: "Tiny Tina's Wonderlands: Glutton's Gamble"},
		{ID: 43, Title: "Tiny Tina's Wonderlands: Molten Mirrors"},
		{ID: 44, Title: "Tiny Tina's Wonderlands: Shattering Spectreglass"},
	}

	tests := []struct {
		name    string
		title   string
		parents []string
		dlc     []Candidate
		want    int32 // 0: not confident
	}{
		{"bare name against the parent-prefixed IGDB name", "Bounty of Blood", []string{"BORDERLANDS 3", "Borderlands 3"}, borderlands, 13},
		{"both prefixed, differently punctuated", "DREDGE - The Pale Reach", []string{"DREDGE", "Dredge"}, dredge, 21},
		{"bare name without its article", "Iron Rig", []string{"DREDGE", "Dredge"}, dredge, 22},
		{"abbreviated parent, sibling episodes", "FFXV Episode Ignis", []string{"FINAL FANTASY XV", "Final Fantasy XV"}, ffxv, 33},
		{"a cosmetic matches no DLC", "Recolor: Gold Chocobo", []string{"FINAL FANTASY XV", "Final Fantasy XV"}, ffxv, 0},
		{"a costume matches no DLC", "Golden Hero Armor", []string{"Tiny Tina's Wonderlands"}, wonderlands, 0},
		{"a DLC of a disc game", "Coiled Captors", []string{"Tiny Tina's Wonderlands"}, wonderlands, 41},
		{"a season pass never matches its base game", "Borderlands 3 Season Pass", []string{"Borderlands 3"}, borderlands, 0},
		{"no DLC in IGDB", "Bounty of Blood", []string{"Borderlands 3"}, nil, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := DecideDLC(tt.title, tt.parents, tt.dlc)
			var got int32
			if d.Confident {
				got = d.ResolvedID
			}
			if got != tt.want {
				t.Errorf("DecideDLC(%q) = %d (%+v), want %d", tt.title, got, d, tt.want)
			}
		})
	}
}
