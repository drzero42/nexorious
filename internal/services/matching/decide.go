package matching

import (
	"slices"
	"strings"
)

// AutoResolveThreshold and TieEpsilon are the auto-resolve gate, shared by the
// sync IGDB-match worker and the import match worker.
const (
	AutoResolveThreshold = 0.85
	TieEpsilon           = 0.01
)

// Candidate is a scored match candidate: a stable integer ID and a display title.
// Callers convert from their own types (e.g. igdb.GameMetadata) before calling Decide.
type Candidate struct {
	ID    int32
	Title string
	// Bundle marks an IGDB bundle (enum.IsBundleGameType). A bundle that ties
	// with a game loses to it unless the query names a collection.
	Bundle bool
}

// collectionWords are the words by which a store title names a collection of
// games, in NormalizeTitle's lower case. A title with one of them may be a
// bundle, so Decide keeps a bundle's tie with a game for it.
var collectionWords = []string{"anthology", "bundle", "collection", "compilation", "trilogy"}

// Decision is the result of scoring candidates against a query title.
type Decision struct {
	BestScore  float64
	SecondBest float64
	ResolvedID int32 // best candidate's ID (0 if no candidates)
	// Confident is true when the best score clears AutoResolveThreshold AND beats
	// the runner-up by more than TieEpsilon — i.e. confident and unambiguous.
	Confident bool
}

// Decide scores candidates against query (titles normalized internally) and
// returns the auto-resolve decision. It does no I/O. A query that starts with
// an abbreviation ("DR2: Case Zero") scores each candidate also with the
// abbreviation spelled out in that candidate's words (spellOutAbbreviation).
//
// IGDB lists a game and a bundle holding it under nearly the same name
// ("The Secret of Monkey Island: Special Edition" and "Monkey Island Special
// Edition Collection"), so their scores can tie. When the best bundle and the
// best game are within TieEpsilon of each other and the query names no
// collection, the bundles are left out and the games decide.
func Decide(query string, candidates []Candidate) Decision {
	nq := NormalizeTitle(query)
	scores := make([]float64, len(candidates))
	var bestGame, bestBundle float64
	for i, c := range candidates {
		nt := NormalizeTitle(c.Title)
		scores[i] = FuzzyConfidence(nq, nt)
		if spelled := spellOutAbbreviation(query, nq, nt); spelled != "" {
			scores[i] = max(scores[i], FuzzyConfidence(spelled, nt))
		}
		if c.Bundle {
			bestBundle = max(bestBundle, scores[i])
		} else {
			bestGame = max(bestGame, scores[i])
		}
	}
	dropBundles := bestBundle > 0 && bestGame > 0 &&
		bestBundle-bestGame <= TieEpsilon && !namesCollection(nq)

	var best, second float64
	var bestID int32
	for i, c := range candidates {
		if dropBundles && c.Bundle {
			continue
		}
		score := scores[i]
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

// namesCollection reports whether the normalised title nq has one of
// collectionWords as a word.
func namesCollection(nq string) bool {
	for _, w := range strings.Fields(nq) {
		if slices.Contains(collectionWords, w) {
			return true
		}
	}
	return false
}
