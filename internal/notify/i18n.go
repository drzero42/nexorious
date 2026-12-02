package notify

import (
	"embed"
	"encoding/json"
	"fmt"
	"path"
	"sort"
	"strings"

	"github.com/nicksnyder/go-i18n/v2/i18n"
	"golang.org/x/text/language"
)

// DefaultLanguage is the language notifications are rendered in when the
// requested one has no translations.
const DefaultLanguage = "en"

// localeFS holds one go-i18n message file per language, named <code>.json.
//
//go:embed locales/*.json
var localeFS embed.FS

var (
	bundle     *i18n.Bundle
	localizers map[string]*i18n.Localizer
)

func init() {
	bundle = i18n.NewBundle(language.English)
	bundle.RegisterUnmarshalFunc("json", json.Unmarshal)
	entries, err := localeFS.ReadDir("locales")
	if err != nil {
		panic(fmt.Sprintf("notify: read embedded locales: %v", err))
	}
	localizers = make(map[string]*i18n.Localizer, len(entries))
	for _, e := range entries {
		name := path.Join("locales", e.Name())
		buf, err := localeFS.ReadFile(name)
		if err != nil {
			panic(fmt.Sprintf("notify: read %s: %v", name, err))
		}
		if _, err := bundle.ParseMessageFileBytes(buf, name); err != nil {
			panic(fmt.Sprintf("notify: parse %s: %v", name, err))
		}
		code := strings.TrimSuffix(e.Name(), ".json")
		localizers[code] = i18n.NewLocalizer(bundle, code)
	}
	if _, ok := localizers[DefaultLanguage]; !ok {
		panic("notify: no " + DefaultLanguage + " locale embedded")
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

// ResolveLanguage maps a language tag (a lang query parameter, or the language
// saved in a user's settings) to a language notifications are translated into.
// It looks at the language part of the tag only, as the SPA does: "es-MX"
// gives "es". "auto", a language without translations, a related language
// (golang.org/x/text matching would map "gl" to Spanish; this does not) and a
// malformed value all give DefaultLanguage.
func ResolveLanguage(tag string) string {
	base, _, _ := strings.Cut(strings.TrimSpace(tag), "-")
	base = strings.ToLower(base)
	if _, ok := localizers[base]; ok {
		return base
	}
	return DefaultLanguage
}

// tr renders one message in lang. go-i18n can return text together with an
// error (the "other" form when a plural form is missing, the English text when
// the key is missing in lang); that text is used. Only when it returns no text
// is the English message used.
func tr(lang, id string, data map[string]any, count any) string {
	cfg := &i18n.LocalizeConfig{MessageID: id, TemplateData: data, PluralCount: count}
	if s, _ := localizers[ResolveLanguage(lang)].Localize(cfg); s != "" { //nolint:errcheck // text returned with an error is still used; see doc comment
		return s
	}
	s, _ := localizers[DefaultLanguage].Localize(cfg) //nolint:errcheck // an empty result is handled by the caller's never-empty fallback
	return s
}

// TestNotification returns the title and body of a test notification in the
// language named by lang (resolved with ResolveLanguage).
func TestNotification(lang string) (title, body string) {
	return tr(lang, "test_title", nil, nil), tr(lang, "test_body", nil, nil)
}
