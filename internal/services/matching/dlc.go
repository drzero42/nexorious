package matching

import "strings"

// DecideDLC decides which of a parent game's IGDB DLC an Owned extra is, by
// the same gate as Decide. A storefront names an extra with or without its
// game's name in front ("Bounty of Blood", "DREDGE - The Pale Reach") and IGDB
// does the same its own way ("Borderlands 3: Bounty of Blood"), so each title
// is also compared with any of parentTitles taken off its front. dlc is the
// parent's DLC only: it never holds the parent itself, so an extra can never
// match the game it belongs to.
func DecideDLC(title string, parentTitles []string, dlc []Candidate) Decision {
	parents := make([]string, 0, len(parentTitles))
	for _, p := range parentTitles {
		if np := NormalizeTitle(p); np != "" {
			parents = append(parents, np)
		}
	}
	queries := withoutParent(title, parents)
	var best, second float64
	var bestID int32
	for _, c := range dlc {
		var score float64
		for _, q := range queries {
			for _, t := range withoutParent(c.Title, parents) {
				score = max(score, FuzzyConfidence(q, t))
			}
		}
		if score > best {
			second = best
			best = score
			bestID = c.ID
		} else if score > second {
			second = score
		}
	}
	return Decision{
		BestScore:  best,
		SecondBest: second,
		ResolvedID: bestID,
		Confident:  best >= AutoResolveThreshold && (best-second) > TieEpsilon,
	}
}

// withoutParent returns the normalised title, and the title with each parent
// that starts it taken off; never an empty title.
func withoutParent(title string, parents []string) []string {
	n := NormalizeTitle(title)
	out := []string{n}
	for _, p := range parents {
		if rest, ok := strings.CutPrefix(n, p+" "); ok {
			if r := NormalizeTitle(rest); r != "" {
				out = append(out, r)
			}
		}
	}
	return out
}
