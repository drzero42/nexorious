package storefrontadapter

import (
	"regexp"
	"strings"
)

// notAGameWords are the words that mark a title, anywhere in it, as an
// extra rather than a game: an add-on, a soundtrack, an art book, a pass, a
// demo, a content viewer or a goodies collection.
var notAGameWords = regexp.MustCompile(`(?i)\b(add-?on|dlc|soundtrack|art ?book|season pass|expansion pass|friend'?s pass|demo|content viewer|goodies)\b`)

// notAGamePrefix marks a title as an art book only at its start, so a game
// such as "art of rally" is not caught.
const notAGamePrefix = "the art of "

// mediaApps are the titles of media apps, matched only as the whole title.
var mediaApps = map[string]bool{
	"youtube":            true,
	"netflix":            true,
	"spotify":            true,
	"disney+":            true,
	"prime video":        true,
	"amazon prime video": true,
	"twitch":             true,
	"crunchyroll":        true,
	"plex":               true,
	"apple tv":           true,
	"media player":       true,
}

// trademarks are left out of a title before it is compared.
var trademarks = strings.NewReplacer("™", "", "®", "")

// NotAGameByName reports whether a storefront title's name says it is not a
// game: an extra (art book, soundtrack, add-on, pass, demo, content viewer,
// goodies) or a media app. Case and ™/® are ignored. It is a guess, so a sync acts on
// it only when it finds no IGDB match for the title (ExternalGameEntry.NotAGame).
func NotAGameByName(title string) bool {
	t := strings.ToLower(strings.TrimSpace(trademarks.Replace(title)))
	return notAGameWords.MatchString(t) || strings.HasPrefix(t, notAGamePrefix) || mediaApps[t]
}
