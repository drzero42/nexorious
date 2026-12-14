package notify

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// pluralForms names the CLDR plural forms each language's plural messages must
// have. go-i18n does not export a language's forms and accepts any form name
// when it loads a file, so they are listed here. Spanish has "many" (exact
// multiples of a million: "1000000 de elementos"), which English lacks.
var pluralForms = map[string][]string{
	"en": {"one", "other"},
	"es": {"many", "one", "other"},
}

// loadRawCatalog reads a locale file as written: a message is either a string
// or an object of plural forms.
func loadRawCatalog(t *testing.T, code string) map[string]map[string]string {
	t.Helper()
	buf, err := localeFS.ReadFile("locales/" + code + ".json")
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(buf, &raw); err != nil {
		t.Fatalf("%s.json: %v", code, err)
	}
	out := make(map[string]map[string]string, len(raw))
	for id, v := range raw {
		var s string
		if json.Unmarshal(v, &s) == nil {
			out[id] = map[string]string{"other": s}
			continue
		}
		var forms map[string]string
		if err := json.Unmarshal(v, &forms); err != nil {
			t.Fatalf("%s.json %q: neither a string nor an object of plural forms: %v", code, id, err)
		}
		out[id] = forms
	}
	return out
}

func isPlural(forms map[string]string) bool {
	return len(forms) > 1 || forms["other"] == ""
}

var placeholderRe = regexp.MustCompile(`\{\{\s*\.(\w+)\s*\}\}`)

func placeholders(s string) []string {
	set := map[string]bool{}
	for _, m := range placeholderRe.FindAllStringSubmatch(s, -1) {
		set[m[1]] = true
	}
	out := make([]string, 0, len(set))
	for p := range set {
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

func sortedKeys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func TestCatalogs_EveryLanguageNamesItsPluralForms(t *testing.T) {
	for _, code := range Languages() {
		if _, ok := pluralForms[code]; !ok {
			t.Errorf("language %q has no entry in pluralForms: name the CLDR plural forms it needs", code)
		}
	}
}

func TestCatalogs_CompleteAndConsistentWithEnglish(t *testing.T) {
	en := loadRawCatalog(t, DefaultLanguage)
	for _, code := range Languages() {
		t.Run(code, func(t *testing.T) {
			cat := loadRawCatalog(t, code)
			for id := range cat {
				if _, ok := en[id]; !ok {
					t.Errorf("%q is not an English key", id)
				}
			}
			for id, enForms := range en {
				forms, ok := cat[id]
				if !ok {
					t.Errorf("missing key %q", id)
					continue
				}
				want := placeholders(enForms["other"])
				if isPlural(enForms) {
					if got, need := sortedKeys(forms), pluralForms[code]; !reflect.DeepEqual(got, need) {
						t.Errorf("%q has plural forms %v, want %v", id, got, need)
					}
				} else if isPlural(forms) {
					t.Errorf("%q is a plain message in English but has plural forms here", id)
				}
				for form, text := range forms {
					if text == "" {
						t.Errorf("%q form %q is empty", id, form)
					}
					if got := placeholders(text); !reflect.DeepEqual(got, want) {
						t.Errorf("%q form %q has placeholders %v, English has %v", id, form, got, want)
					}
				}
			}
		})
	}
}

// The Go languages must be the SPA's: a language the SPA offers but the server
// lacks would get English notifications, and the reverse is unreachable.
func TestCatalogs_LanguagesMatchSPA(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("..", "..", "ui", "frontend", "src", "i18n", "languages.ts"))
	if err != nil {
		t.Fatal(err)
	}
	start := strings.Index(string(src), "LANGUAGES")
	if start < 0 {
		t.Fatal("LANGUAGES not found in languages.ts")
	}
	block := string(src)[start:]
	if end := strings.Index(block, "] as const"); end >= 0 {
		block = block[:end]
	}
	var spa []string
	for _, m := range regexp.MustCompile(`code:\s*'([^']+)'`).FindAllStringSubmatch(block, -1) {
		spa = append(spa, m[1])
	}
	sort.Strings(spa)
	if len(spa) == 0 {
		t.Fatal("no language codes parsed from LANGUAGES")
	}
	if got := Languages(); !reflect.DeepEqual(got, spa) {
		t.Fatalf("Go notification languages %v differ from the SPA's LANGUAGES %v", got, spa)
	}
}

func TestResolveLanguage(t *testing.T) {
	cases := map[string]string{
		"":        "en",
		"auto":    "en",
		"en":      "en",
		"es":      "es",
		"es-MX":   "es",
		"ES-mx":   "es",
		"es-419":  "es",
		" es ":    "es",
		"gl":      "en", // related to Spanish, but no translations: x/text matching would pick es
		"eu":      "en",
		"ca":      "en",
		"de":      "en",
		"not a ☃": "en",
		"-es":     "en",
	}
	for in, want := range cases {
		if got := ResolveLanguage(in); got != want {
			t.Errorf("ResolveLanguage(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestFormat_Spanish(t *testing.T) {
	raw, _ := json.Marshal(SyncFailedPayload{Storefront: "Steam", Error: "bad token"})
	title, body, err := Format("es-MX", TypeSyncFailed, raw)
	if err != nil {
		t.Fatal(err)
	}
	if title != "Sincronización fallida" || body != "La sincronización de Steam falló: bad token" {
		t.Fatalf("got title=%q body=%q", title, body)
	}
}

// Spanish selects "many" only for exact multiples of a million; a probe with
// 1000000 proves the form is present and chosen, not "other" in its place.
func TestFormat_SpanishPluralForms(t *testing.T) {
	cases := []struct {
		n    int
		want string
	}{
		{1, "La sincronización de Steam terminó con 1 elemento fallido."},
		{2, "La sincronización de Steam terminó con 2 elementos fallidos."},
		{1000000, "La sincronización de Steam terminó con 1000000 de elementos fallidos."},
	}
	for _, tc := range cases {
		raw, _ := json.Marshal(SyncCompletedWithErrorsPayload{Storefront: "Steam", Failed: tc.n})
		_, body, err := Format("es", TypeSyncCompletedWithErrors, raw)
		if err != nil {
			t.Fatal(err)
		}
		if body != tc.want {
			t.Errorf("n=%d: body = %q, want %q", tc.n, body, tc.want)
		}
	}
	raw, _ := json.Marshal(SyncCompletedWithErrorsPayload{Storefront: "Steam", Failed: 1})
	if _, body, _ := Format("en", TypeSyncCompletedWithErrors, raw); body != "Your Steam sync finished with 1 failed item." {
		t.Errorf("English one form: %q", body)
	}
}

func TestFormat_RelatedLanguageWithoutTranslationsIsEnglish(t *testing.T) {
	raw, _ := json.Marshal(SyncCompletedPayload{Storefront: "Steam"})
	title, body, _ := Format("gl", TypeSyncCompleted, raw)
	if title != "Sync completed" || body != "Your Steam sync completed successfully." {
		t.Fatalf("gl should render English, got title=%q body=%q", title, body)
	}
}

func TestFormat_UndecodablePayloadInRequestedLanguage(t *testing.T) {
	title, body, err := Format("es", TypeSyncFailed, json.RawMessage(`["x"]`))
	if err == nil {
		t.Fatal("expected a decode error")
	}
	if title != "Sincronización fallida" || body != "La sincronización falló." {
		t.Fatalf("got title=%q body=%q", title, body)
	}
	title, body, _ = Format("es", "totally.unknown", json.RawMessage(`{}`))
	if title == "" || body != "Se produjo un evento: totally.unknown" {
		t.Fatalf("unknown type: title=%q body=%q", title, body)
	}
}

func TestTestNotification(t *testing.T) {
	if title, body := TestNotification(""); title != "Nexorious test notification" || body != "This is a test notification from Nexorious." {
		t.Errorf("default: %q / %q", title, body)
	}
	if title, _ := TestNotification("es-AR"); title != "Notificación de prueba de Nexorious" {
		t.Errorf("es-AR: %q", title)
	}
}

// Languages returns the codes of the languages notifications are translated
// into, sorted.
func Languages() []string {
	out := make([]string, 0, len(localizers))
	for code := range localizers {
		out = append(out, code)
	}
	sort.Strings(out)
	return out
}
