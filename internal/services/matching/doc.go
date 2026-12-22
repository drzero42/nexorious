// Package matching decides whether a title matches an IGDB candidate well
// enough to resolve it without asking the user. Decide scores candidates with
// FuzzyConfidence on titles normalised for comparison only (NormalizeTitle:
// lower case, accents folded, a leading "the" dropped, GOTY and a trailing SE
// spelled out, trademark signs, apostrophes, colons, standalone dashes and a
// "(YYYY)" or "(Classic)" suffix removed). A Decision is Confident only when
// the best score reaches AutoResolveThreshold and beats the runner-up by more
// than TieEpsilon. A title that starts with an abbreviation ("DR2") is also
// scored with it spelled out in a candidate's own words ("Dead Rising 2").
// When a bundle ties with a game and the title does not name a collection,
// Decide leaves the bundles out, so the game wins. The sync and import match
// workers share this one gate. DecideDLC applies it to an Owned extra against
// its parent game's IGDB DLC only, comparing titles also with the parent's
// name taken off their front. It does no I/O.
package matching
