package matching

import "testing"

func TestDecide_ConfidentUnambiguous(t *testing.T) {
	cands := []Candidate{
		{ID: 1, Title: "Celeste"},
		{ID: 2, Title: "Some Other Game Entirely"},
	}
	d := Decide("Celeste", cands)
	if !d.Confident {
		t.Fatalf("expected confident, got %+v", d)
	}
	if d.ResolvedID != 1 {
		t.Errorf("resolved id = %d, want 1", d.ResolvedID)
	}
}

func TestDecide_TieIsNotConfident(t *testing.T) {
	cands := []Candidate{
		{ID: 1, Title: "Halo"},
		{ID: 2, Title: "Halo"},
	}
	d := Decide("Halo", cands)
	if d.Confident {
		t.Errorf("tie should not be confident: %+v", d)
	}
}

func TestDecide_LowConfidenceNotConfident(t *testing.T) {
	cands := []Candidate{{ID: 1, Title: "Completely Different Title"}}
	d := Decide("xyzzy", cands)
	if d.Confident {
		t.Errorf("low score should not be confident: %+v", d)
	}
}

func TestDecide_NoCandidates(t *testing.T) {
	d := Decide("anything", nil)
	if d.Confident {
		t.Errorf("no candidates should not be confident: %+v", d)
	}
}

// The candidates IGDB returns for "Monkey Island: Special Edition" (2026-12):
// a bundle ties with the game the store title names. A title that does not
// name a collection prefers the game, so the Microsoft Store's
// "Monkey Island: SE" resolves to The Secret of Monkey Island: Special Edition.
func TestDecide_GameBeatsTiedBundle(t *testing.T) {
	cands := []Candidate{
		{ID: 43036, Title: "Monkey Island Special Edition Collection", Bundle: true},
		{ID: 65, Title: "The Secret of Monkey Island: Special Edition"},
		{ID: 66, Title: "Monkey Island 2 Special Edition: LeChuck's Revenge"},
	}
	for _, query := range []string{"Monkey Island: SE", "Monkey Island: Special Edition"} {
		d := Decide(query, cands)
		if !d.Confident || d.ResolvedID != 65 {
			t.Errorf("Decide(%q) = %+v, want confident 65", query, d)
		}
	}
}

// A store title that names a collection keeps the tie: the bundle may be what
// was bought.
func TestDecide_CollectionTitleKeepsBundleTie(t *testing.T) {
	cands := []Candidate{
		{ID: 1, Title: "Halo Collection", Bundle: true},
		{ID: 2, Title: "Halo Collection"},
	}
	if d := Decide("Halo Collection", cands); d.Confident {
		t.Errorf("tie with a collection title should not be confident: %+v", d)
	}
}

// A bundle that clearly beats every game still wins: a store item can be a
// bundle.
func TestDecide_BundleThatScoresHigherStillWins(t *testing.T) {
	cands := []Candidate{
		{ID: 1, Title: "Mass Effect Legendary Edition", Bundle: true},
		{ID: 2, Title: "Mass Effect"},
	}
	d := Decide("Mass Effect Legendary Edition", cands)
	if !d.Confident || d.ResolvedID != 1 {
		t.Errorf("Decide = %+v, want confident 1", d)
	}
}

// The PlayStation Store's "DIRT5" against the candidates IGDB returns for
// "DIRT 5" (2026-12).
func TestDecide_LettersRunIntoDigits(t *testing.T) {
	cands := []Candidate{
		{ID: 133301, Title: "Dirt 5"},
		{ID: 139955, Title: "Dirt 5: Limited Edition"},
		{ID: 164796, Title: "Dirt 5: Year One Edition"},
		{ID: 136248, Title: "Dirt 5: Amplified Edition"},
	}
	d := Decide("DIRT5", cands)
	if !d.Confident || d.ResolvedID != 133301 {
		t.Errorf("Decide = %+v, want confident 133301", d)
	}
}
