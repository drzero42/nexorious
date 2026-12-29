package filter

import "testing"

// Under the C locale lower() knows only ASCII. A server may use it, so the
// folding must not depend on it.
func TestTitleMatchesUnderTheCLocale(t *testing.T) {
	for title, query := range map[string]string{
		"Ведьмак":         "ведьмак",
		"ЁЛКИ ЇЖАК":       "елки іжак",
		"ΟΔΥΣΣΕΎΣ":        "οδυσσεύς",
		"ØRE ÆTHER ŁÓDŹ":  "ore aether lodz",
		"Straße ẞ":        "strasse ss",
		"POKÉMON Ǽ":       "pokemon ae",
		"ゼルダの伝説":          "ゼルダ",
		"ＦＩＮＡＬ Fantasy Ⅶ": "final fantasy vii",
		"Fantasy Ⅷ":       "fantasy 8",
	} {
		cond, args := TitleMatches(`(v.t COLLATE "C")`, query)
		var got bool
		if err := testDB.NewSelect().
			TableExpr("(VALUES (?)) AS v(t)", title).
			ColumnExpr(cond, args...).
			Scan(t.Context(), &got); err != nil {
			t.Fatalf("%q in %q: %v", query, title, err)
		}
		if !got {
			t.Errorf("%q does not find %q", query, title)
		}
	}
}
