package matching

import "strings"

// DecideDLC decides which of a parent game's IGDB DLC an Owned extra is, by
// the same gate as Decide. A storefront names an extra with or without its
// game's name in front ("Bounty of Blood", "DREDGE - The Pale Reach") and IGDB
// does the same its own way ("Borderlands 3: Bounty of Blood"), so each title
// is also compared with any of parentTitles taken off its front, even when
// the storefront shortened it, and without a trailing "DLC". dlc is the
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

// withoutParent returns the normalised title, the title with the parent
// that starts it taken off, and each of those without a trailing "dlc"; never
// an empty title. A parent counts when the title starts with all of it or
// with its last two words or more: a storefront may shorten the game's name
// ("Civilization VI : Aztec DLC" of "Sid Meier's Civilization VI").
func withoutParent(title string, parents []string) []string {
	n := NormalizeTitle(title)
	out := []string{n}
	for _, p := range parents {
		for _, prefix := range parentPrefixes(p) {
			if rest, ok := strings.CutPrefix(n, prefix+" "); ok {
				if r := NormalizeTitle(rest); r != "" {
					out = append(out, r)
				}
				break
			}
		}
	}
	for _, t := range out {
		if rest, ok := strings.CutSuffix(t, " dlc"); ok && rest != "" {
			out = append(out, rest)
		}
	}
	return out
}

// parentPrefixes returns the normalised parent title p, then each shorter
// run of its last words down to two, longest first.
func parentPrefixes(p string) []string {
	words := strings.Fields(p)
	out := []string{p}
	for i := 1; len(words)-i >= 2; i++ {
		out = append(out, strings.Join(words[i:], " "))
	}
	return out
}
