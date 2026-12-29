package matching

import "testing"

// The storefront titles below are as the PlayStation Store (#2076), the Epic
// Games Store (#2077) and Steam (#2081) named them on real accounts; the DLC titles are
// IGDB's.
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
	// Civilization VI's DLC as IGDB lists it; Epic names them with the game's
	// name shortened and some with a trailing "DLC" (#2077).
	civ6 := []Candidate{
		{ID: 76420, Title: "Sid Meier's Civilization VI: Rise and Fall"},
		{ID: 113374, Title: "Sid Meier's Civilization VI: Gathering Storm"},
		{ID: 139967, Title: "Sid Meier's Civilization VI: Byzantium & Gaul Pack"},
		{ID: 141185, Title: "Sid Meier's Civilization VI: Babylon Pack"},
		{ID: 146007, Title: "Sid Meier's Civilization VI: Portugal Pack"},
		{ID: 164399, Title: "Sid Meier's Civilization VI: Poland Civilization & Scenario Pack"},
		{ID: 164400, Title: "Sid Meier's Civilization VI: Vikings Scenario Pack"},
		{ID: 164401, Title: "Sid Meier's Civilization VI: Australia Civilization & Scenario Pack"},
		{ID: 164402, Title: "Sid Meier's Civilization VI: Ethiopia Pack"},
		{ID: 164403, Title: "Sid Meier's Civilization VI: Nubia Civilization & Scenario Pack"},
		{ID: 164405, Title: "Sid Meier's Civilization VI: Persia and Macedon Civilization & Scenario Pack"},
		{ID: 164406, Title: "Sid Meier's Civilization VI: Maya & Gran Colombia Pack"},
		{ID: 164407, Title: "Sid Meier's Civilization VI: Khmer and Indonesia Civilization & Scenario Pack"},
		{ID: 164408, Title: "Sid Meier's Civilization VI: Vietnam & Kublai Khan Pack"},
		{ID: 341802, Title: "Sid Meier's Civilization VI: Aztec Civilization Pack"},
	}
	// Steam names every DLC with its game's name in front, as IGDB does.
	ets2 := []Candidate{
		{ID: 51, Title: "Euro Truck Simulator 2: DAF XD"},
		{ID: 52, Title: "Euro Truck Simulator 2: Scandinavia"},
		{ID: 53, Title: "Euro Truck Simulator 2: Going East"},
	}
	jurassic := []Candidate{
		{ID: 61, Title: "Jurassic World Evolution: Herbivore Dinosaur Pack"},
		{ID: 62, Title: "Jurassic World Evolution: Secrets of Dr. Wu"},
	}
	passes := []Candidate{{ID: 71, Title: "Borderlands 3: Season Pass 2"}}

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
		{"shortened game name and a trailing DLC", "Civilization VI : Aztec DLC", []string{"Sid Meier's Civilization VI"}, civ6, 341802},
		{"shortened game name", "Civilization VI : Gathering Storm", []string{"Sid Meier's Civilization VI"}, civ6, 113374},
		{"shortened game name, sibling packs", "Civilization VI : Nubia Civilization & Scenario Pack", []string{"Sid Meier's Civilization VI"}, civ6, 164403},
		{"a trailing DLC alone is no DLC's name", "Civilization VI : DLC", []string{"Sid Meier's Civilization VI"}, civ6, 0},
		{"only the shared game name is alike", "Euro Truck Simulator 2 - MAN TGX", []string{"Euro Truck Simulator 2"}, ets2, 0},
		{"a truck is no map", "Euro Truck Simulator 2 - Scania S BEV", []string{"Euro Truck Simulator 2"}, ets2, 0},
		{"both prefixed, near the same name", "Euro Truck Simulator 2 - Going East!", []string{"Euro Truck Simulator 2"}, ets2, 53},
		{"another pack of the same game", "Jurassic World Evolution - Deluxe Dinosaur Pack", []string{"Jurassic World Evolution"}, jurassic, 0},
		{"a season pass is not the second one", "Borderlands 3: Season Pass", []string{"Borderlands 3"}, passes, 0},
		{"the second season pass", "Borderlands 3: Season Pass 2", []string{"Borderlands 3"}, passes, 71},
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
