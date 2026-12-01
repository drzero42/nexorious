// Package matching decides whether a title matches an IGDB candidate well
// enough to resolve it without asking the user. Decide scores candidates with
// FuzzyConfidence on normalised titles (NormalizeTitle folds case, accents,
// trademark signs, punctuation, a leading "the" and year suffixes) and is
// Confident only when the best score reaches AutoResolveThreshold and beats
// the runner-up by more than TieEpsilon. The sync and import match workers
// share this one gate. It does no I/O.
package matching
