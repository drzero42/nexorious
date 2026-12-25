package matching

import (
	"slices"
	"strings"
)

// DecideDLC decides which of a parent game's IGDB DLC an Owned extra is, by
// the same gate as Decide. A storefront names an extra with or without its
// game's name in front ("Bounty of Blood", "DREDGE - The Pale Reach") and IGDB
// does the same its own way ("Borderlands 3: Bounty of Blood"), so each title
// is also compared with any of parentTitles taken off its front, even when
// the storefront shortened it, and without a trailing "DLC". When both titles
// start with the game's name, only what follows it is compared: a long shared
// name would make any two DLC of one game look alike. Titles with different
// numbers never match ("Season Pass" and "Season Pass 2"). dlc is the
// parent's DLC only: it never holds the parent itself, so an extra can never
// match the game it belongs to.
func DecideDLC(title string, parentTitles []string, dlc []Candidate) Decision {
	parents := make([]string, 0, len(parentTitles))
	for _, p := range parentTitles {
		if np := NormalizeTitle(p); np != "" {
			parents = append(parents, np)
		}
	}
	query := splitDLCTitle(title, parents)
	var best, second float64
	var bestID int32
	for _, c := range dlc {
		score := query.confidence(splitDLCTitle(c.Title, parents))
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

// dlcTitle is a DLC's normalised title in the forms it is compared in, each
// also without a trailing "dlc".
type dlcTitle struct {
	// whole is the title as the store or IGDB gives it.
	whole []string
	// own is the title with the parent that starts it taken off; empty when
	// it does not start with one.
	own []string
}

// splitDLCTitle returns the forms of title, never an empty one. A parent
// counts when the title starts with all of it or with its last two words or
// more: a storefront may shorten the game's name ("Civilization VI : Aztec
// DLC" of "Sid Meier's Civilization VI").
func splitDLCTitle(title string, parents []string) dlcTitle {
	n := NormalizeTitle(title)
	t := dlcTitle{whole: withoutDLCSuffix(n)}
	for _, p := range parents {
		for _, prefix := range parentPrefixes(p) {
			if rest, ok := strings.CutPrefix(n, prefix+" "); ok {
				if r := NormalizeTitle(rest); r != "" {
					t.own = append(t.own, withoutDLCSuffix(r)...)
				}
				break
			}
		}
	}
	return t
}

// withoutDLCSuffix returns the normalised title n and, when it ends in "dlc",
// n without it.
func withoutDLCSuffix(n string) []string {
	if rest, ok := strings.CutSuffix(n, " dlc"); ok && rest != "" {
		return []string{n, rest}
	}
	return []string{n}
}

// confidence returns the best score of the forms of t and o that may be
// compared.
func (t dlcTitle) confidence(o dlcTitle) float64 {
	a, b := t.own, o.own
	if len(a) == 0 || len(b) == 0 {
		a, b = slices.Concat(t.whole, t.own), slices.Concat(o.whole, o.own)
	}
	var best float64
	for _, x := range a {
		for _, y := range b {
			if slices.Equal(numbers(x), numbers(y)) {
				best = max(best, FuzzyConfidence(x, y))
			}
		}
	}
	return best
}

// numbers returns the numbers in the normalised title n, in order.
func numbers(n string) []string {
	return strings.FieldsFunc(n, func(r rune) bool { return r < '0' || r > '9' })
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
