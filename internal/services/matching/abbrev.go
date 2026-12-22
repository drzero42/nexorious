package matching

import (
	"regexp"
	"strings"
)

// reAbbreviation matches a title's first word when it is an abbreviation of a
// series: two to six capitals, the last of them possibly a roman numeral, or
// followed by digits ("DR2", "FFXV", "GTA").
var reAbbreviation = regexp.MustCompile(`^[A-Z]{2,6}\d*$`)

// spellOutAbbreviation returns the normalised query nq with its first word,
// an abbreviation, replaced by the words of the normalised candidate title nt
// it abbreviates, or "" when it abbreviates none of them. The query
// "DR2: CASE ZERO" against "Dead Rising 2: Case Zero" gives
// "dead rising 2 case zero": the initials of "Dead Rising" and the number 2
// spell "dr2". query is the title as the store wrote it: only a word in
// capitals there counts as an abbreviation, and it must span two words of nt
// or more.
func spellOutAbbreviation(query, nq, nt string) string {
	words := strings.Fields(ReTrademark.ReplaceAllString(query, " "))
	if len(words) == 0 {
		return ""
	}
	first := strings.TrimRight(words[0], ":-,.")
	if !reAbbreviation.MatchString(first) {
		return ""
	}
	queryWords := strings.Fields(nq)
	abbr := strings.ToLower(first)
	if len(queryWords) == 0 || queryWords[0] != abbr {
		return ""
	}
	titleWords := strings.Fields(nt)
	n, ok := spell(abbr, titleWords)
	if !ok || n < 2 {
		return ""
	}
	return strings.Join(append(titleWords[:n:n], queryWords[1:]...), " ")
}

// spell reports whether the leading words of words spell abbr, each by its
// initial or, for a number word, by the whole word, and how many words it
// took.
func spell(abbr string, words []string) (int, bool) {
	if abbr == "" {
		return 0, true
	}
	if len(words) == 0 {
		return 0, false
	}
	w := words[0]
	if isNumberWord(w) && strings.HasPrefix(abbr, w) {
		if n, ok := spell(abbr[len(w):], words[1:]); ok {
			return n + 1, true
		}
	}
	if w[0] == abbr[0] {
		if n, ok := spell(abbr[1:], words[1:]); ok {
			return n + 1, true
		}
	}
	return 0, false
}

// isNumberWord reports whether the lower-case word w is a number: digits, or
// a roman numeral.
func isNumberWord(w string) bool {
	return strings.Trim(w, "0123456789") == "" || strings.Trim(w, "ivxlc") == ""
}
