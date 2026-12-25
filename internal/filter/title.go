package filter

import (
	"strconv"
	"strings"
	"unicode"

	"github.com/uptrace/bun"
)

// foldTitle is the title-matching rule as a SQL expression: what is left of a
// title, a name or a query when case, accents, punctuation and spaces don't
// count. Two texts match when their folded forms do.
//
// It uses only functions every supported PostgreSQL server has: no extension,
// and nothing that depends on the database's locale. normalize() splits an
// accented letter into the letter and its accent, but keeps letters such as ø
// and ß, so those are mapped by hand. Capitals are mapped before lower(),
// which knows only ASCII under the C locale: the Latin ones that have no accent
// to split off, Greek and Cyrillic. What to drop is listed by code point,
// because [[:alnum:]] knows only ASCII there and would drop a Japanese title
// whole. It lists punctuation, accents and symbols, so the result holds no
// LIKE wildcard.
const foldTitle = `regexp_replace(
	translate(
		replace(replace(replace(replace(
			lower(translate(normalize(translate(?, '™℠', ''), NFKD),
				'ÆŒẞÞØŁĐÐĦŦΑΒΓΔΕΖΗΘΙΚΛΜΝΞΟΠΡΣΤΥΦΧΨΩςАБВГДЕЖЗИЙКЛМНОПРСТУФХЦЧШЩЪЫЬЭЮЯЄІЇҐЂЉЊЋЏЅЈ',
				'æœßþøłđðħŧαβγδεζηθικλμνξοπρστυφχψωσабвгдежзийклмнопрстуфхцчшщъыьэюяєіїґђљњћџѕј')),
			'æ', 'ae'), 'œ', 'oe'), 'ß', 'ss'), 'þ', 'th'),
		'øłđðħŧı', 'olddhti'),
	'[\u0001-\u002f\u003a-\u0040\u005b-\u0060\u007b-\u00bf\u00d7\u00f7\u02b0-\u036f\u2000-\u2bff\u2e00-\u2e7f\u3000-\u3004\u3008-\u3020\u3030\u30a0\u30fb\ufe00-\ufe0f\U0001f000-\U0001faff]+',
	'', 'g')`

// foldColumn folds a column, given as its SQL name.
func foldColumn(column string) string {
	return strings.Replace(foldTitle, "?", column, 1)
}

// romanNumerals are the numerals a search takes for a number and the reverse,
// from 2. "I" is left out: in a title it is a word more often than a numeral.
var romanNumerals = []string{
	"II", "III", "IV", "V", "VI", "VII", "VIII", "IX", "X",
	"XI", "XII", "XIII", "XIV", "XV", "XVI", "XVII", "XVIII", "XIX", "XX",
}

// otherNumeral returns the Roman numeral for a word that is a number, and the
// number for a Roman numeral. ok is false for any other word.
func otherNumeral(word string) (other string, ok bool) {
	word = strings.TrimFunc(word, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	for i, roman := range romanNumerals {
		number := strconv.Itoa(i + 2)
		if word == number {
			return roman, true
		}
		if strings.EqualFold(word, roman) {
			return number, true
		}
	}
	return "", false
}

// TitleMatches is the condition that the text in column (a game's title, a
// pool's name) matches query: every word of the query is in the text, in any
// order, both folded. A word that is a number or a Roman numeral may be there
// as the other instead, but only as a whole word: "5" finds "Civilization V",
// not every title with a v. A query with no letter or digit matches nothing.
func TitleMatches(column, query string) (cond string, args []any) {
	words := strings.Fields(query)
	if len(words) == 0 {
		return "FALSE", nil
	}
	conds := []string{foldTitle + " <> ''"}
	args = []any{query}
	var patterns []string
	var patternArgs []any
	for _, w := range words {
		pattern := "'%' || " + foldTitle + " || '%'"
		if other, ok := otherNumeral(w); ok {
			conds = append(conds, "("+foldColumn(column)+" LIKE "+pattern+" OR normalize("+column+", NFKD) ~* ?)")
			args = append(args, w, `\m`+other+`\M`)
			continue
		}
		patterns = append(patterns, pattern)
		patternArgs = append(patternArgs, w)
	}
	if len(patterns) > 0 {
		conds = append(conds, foldColumn(column)+" LIKE ALL (ARRAY["+strings.Join(patterns, ", ")+"])")
		args = append(args, patternArgs...)
	}
	return "(" + strings.Join(conds, " AND ") + ")", args
}

// OrderTitleMatches orders q by how well column matches query: first the texts
// that start with it, both folded, its numerals written either way.
func OrderTitleMatches(q *bun.SelectQuery, column, query string) *bun.SelectQuery {
	words := strings.Fields(query)
	for i, w := range words {
		if other, ok := otherNumeral(w); ok {
			words[i] = other
		}
	}
	return q.OrderExpr("("+foldColumn(column)+" LIKE ANY (ARRAY["+foldTitle+" || '%', "+foldTitle+" || '%'])) DESC",
		query, strings.Join(words, " "))
}
