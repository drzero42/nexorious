// Package battlenet reads a Battle.net library that the user's own browser
// hands over: the bodies of account.battle.net/api/games-and-subs and
// /api/classic-games, as the site answers them to a signed-in browser. It
// never connects to Battle.net (ADR 0027), so it is no client: it holds the
// import rules.
//
// Parse turns the two bodies into a Library, the reduced form that is stored
// until the sync reads it: an id and a title per game, and whether both lists
// were there. Nothing else of the bodies is decoded, so the CD keys of the
// classic games, and the account names and ids, never leave Parse. Its errors
// never quote the text.
//
// The rules: one game per titleId, so the game accounts of one game (World of
// Warcraft has one per region) are one game; a classic game is identified by
// its name; a Trial game account, and a game named as a beta, demo or test
// realm, is left out; trademark signs are removed from titles. Line breaks
// in a text are taken as spaces, so a text that a mail or a chat wrapped
// still reads. Every game is
// owned, on PC (Windows), with no playtime.
package battlenet

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/services/storefrontadapter"
)

// Page names one of the two handed-over pages.
type Page string

const (
	GamesAndSubs Page = "games-and-subs"
	ClassicGames Page = "classic-games"
)

// PageError is a handed-over text that is not the page's list: a sign-in
// page, a cut-off text or another page.
type PageError struct{ Page Page }

func (e *PageError) Error() string {
	return fmt.Sprintf("battle.net: the text is not the %s list", e.Page)
}

// ErrNothingHandedOver: both texts are empty.
var ErrNothingHandedOver = errors.New("battle.net: no list was handed over")

// Game is one game of a handed-over library.
type Game struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// Library is a handed-over library, reduced to what a sync needs.
type Library struct {
	Games []Game `json:"games"`
	// Complete: both lists were handed over, so a game that is missing has
	// left the account.
	Complete bool `json:"complete"`
}

type gamesAndSubsPage struct {
	GameAccounts *[]struct {
		TitleID json.Number `json:"titleId"`
		Name    string      `json:"localizedGameName"`
		Status  string      `json:"gameAccountStatus"`
	} `json:"gameAccounts"`
}

// classicGamesPage leaves cdKeys undecoded.
type classicGamesPage struct {
	ClassicGames *[]struct {
		Name string `json:"localizedGameName"`
	} `json:"classicGames"`
}

// unreleased matches a name that ends as a beta, a demo or a test realm.
var unreleased = regexp.MustCompile(`(?i)\b(beta|ptr|demo|(public|technical) test( (realm|region))?)\W*$`)

var trademarks = strings.NewReplacer("®", "", "™", "", "©", "", "℠", "")

// clean removes trademark signs from a name and collapses its whitespace.
func clean(name string) string {
	return strings.Join(strings.Fields(trademarks.Replace(name)), " ")
}

// Parse reads the two handed-over texts. An empty text is a list that was not
// handed over: the Library is then not Complete. It returns a *PageError for
// a text that is not its page's list, and ErrNothingHandedOver when both are
// empty.
func Parse(gamesAndSubs, classicGames string) (Library, error) {
	gamesAndSubs, classicGames = unwrap(gamesAndSubs), unwrap(classicGames)
	if gamesAndSubs == "" && classicGames == "" {
		return Library{}, ErrNothingHandedOver
	}
	lib := Library{Games: []Game{}, Complete: gamesAndSubs != "" && classicGames != ""}
	seen := map[string]bool{}
	add := func(id, title string) {
		if title == "" || unreleased.MatchString(title) || seen[id] {
			return
		}
		seen[id] = true
		lib.Games = append(lib.Games, Game{ID: id, Title: title})
	}
	if gamesAndSubs != "" {
		var page gamesAndSubsPage
		// The decode error is dropped: it can quote the text.
		if err := json.Unmarshal([]byte(gamesAndSubs), &page); err != nil || page.GameAccounts == nil {
			return Library{}, &PageError{Page: GamesAndSubs}
		}
		for _, a := range *page.GameAccounts {
			if strings.EqualFold(a.Status, "Trial") {
				continue
			}
			title := clean(a.Name)
			id, err := strconv.ParseInt(a.TitleID.String(), 10, 64)
			if err != nil || id <= 0 {
				// No response seen so far has an entry without a titleId. One
				// that has none is identified by its name, as a classic game is.
				add(nameID(title), title)
				continue
			}
			add(strconv.FormatInt(id, 10), title)
		}
	}
	if classicGames != "" {
		var page classicGamesPage
		if err := json.Unmarshal([]byte(classicGames), &page); err != nil || page.ClassicGames == nil {
			return Library{}, &PageError{Page: ClassicGames}
		}
		for _, c := range *page.ClassicGames {
			title := clean(c.Name)
			add(nameID(title), title)
		}
	}
	return lib, nil
}

// unwrap trims a handed-over text and joins its lines. JSON has no line break
// inside a string, so one there was put in by whatever carried the text (a
// mail, a chat), and between values a space means the same.
func unwrap(text string) string {
	return strings.TrimSpace(lineBreaks.Replace(text))
}

var lineBreaks = strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ")

// nameID is the id of a game that is identified by its name.
func nameID(title string) string {
	return "classic:" + strings.ToLower(title)
}

// NewAdapter returns the library adapter of a handed-over library.
func NewAdapter(lib Library) storefrontadapter.Adapter {
	return adapter{lib: lib}
}

type adapter struct{ lib Library }

func (a adapter) GetLibrary(ctx context.Context, batchSize int, onBatch func([]storefrontadapter.ExternalGameEntry) error) error {
	if batchSize < 1 {
		batchSize = 1
	}
	for start := 0; start < len(a.lib.Games); start += batchSize {
		if err := ctx.Err(); err != nil {
			return err
		}
		end := min(start+batchSize, len(a.lib.Games))
		batch := make([]storefrontadapter.ExternalGameEntry, 0, end-start)
		for _, g := range a.lib.Games[start:end] {
			batch = append(batch, storefrontadapter.ExternalGameEntry{
				ExternalID:      g.ID,
				Title:           g.Title,
				Platforms:       []string{"pc-windows"},
				OwnershipStatus: enum.OwnershipOwned,
			})
		}
		if err := onBatch(batch); err != nil {
			return err
		}
	}
	return nil
}

// PartialLibrary reports that a list was missing, so nothing may be marked
// removed.
func (a adapter) PartialLibrary() bool { return !a.lib.Complete }
