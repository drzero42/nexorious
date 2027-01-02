package battlenet_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/services/battlenet"
	"github.com/drzero42/nexorious/internal/services/storefrontadapter"
)

// The response a user posted in #1687: one game, bought and never installed.
const outerWorlds = `{"gameAccounts":[{"titleId":4280907,"localizedGameName":"The Outer Worlds 2","gameAccountName":null,"gameAccountUniqueId":null,"gameAccountRegion":null,"regionalGameFranchiseIconFilename":"outer-worlds.svg","gameAccountStatus":null,"lastPlayedDateMillis":null,"titleHasSubscriptions":false,"titleHasGameTime":false,"accountSubscriptionView":null,"gameTimeView":null,"displayOrder":2005,"customDownloadLink":null}]}`

const noClassics = `{"classicGames":[]}`

func parse(t *testing.T, games, classics string) battlenet.Library {
	t.Helper()
	lib, err := battlenet.Parse(games, classics)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	return lib
}

func TestParse_TheReportedResponse(t *testing.T) {
	lib := parse(t, outerWorlds, noClassics)
	want := []battlenet.Game{{ID: "4280907", Title: "The Outer Worlds 2"}}
	if len(lib.Games) != 1 || lib.Games[0] != want[0] {
		t.Fatalf("games = %+v, want %+v", lib.Games, want)
	}
	if !lib.Complete {
		t.Error("both lists were handed over, so the library is complete")
	}
}

// The response as #1687 shows it: the mail that carried it wrapped a line
// inside the game's name.
func TestParse_ReadsATextWhoseLinesWereWrapped(t *testing.T) {
	wrapped := strings.Replace(outerWorlds, "The Outer Worlds 2", "The Outer\nWorlds 2", 1)
	lib := parse(t, wrapped, noClassics+"\r\n")
	if len(lib.Games) != 1 || lib.Games[0].Title != "The Outer Worlds 2" {
		t.Fatalf("games = %+v, want The Outer Worlds 2", lib.Games)
	}
}

func TestParse_OneGamePerTitle(t *testing.T) {
	// World of Warcraft has a game account per region.
	lib := parse(t, `{"gameAccounts":[
		{"titleId":5730135,"localizedGameName":"World of Warcraft®","gameAccountRegion":"EU","gameAccountStatus":"Good"},
		{"titleId":5730135,"localizedGameName":"World of Warcraft®","gameAccountRegion":"US","gameAccountStatus":"Inactive"},
		{"titleId":17459,"localizedGameName":"Diablo® III","gameAccountStatus":"Good"}
	]}`, noClassics)
	want := []battlenet.Game{{ID: "5730135", Title: "World of Warcraft"}, {ID: "17459", Title: "Diablo III"}}
	if len(lib.Games) != len(want) {
		t.Fatalf("games = %+v, want %+v", lib.Games, want)
	}
	for i := range want {
		if lib.Games[i] != want[i] {
			t.Errorf("game %d = %+v, want %+v", i, lib.Games[i], want[i])
		}
	}
}

func TestParse_LeavesOutTrialsAndUnreleased(t *testing.T) {
	lib := parse(t, `{"gameAccounts":[
		{"titleId":1,"localizedGameName":"Overwatch","gameAccountStatus":"Trial"},
		{"titleId":2,"localizedGameName":"Diablo IV Beta","gameAccountStatus":"Good"},
		{"titleId":3,"localizedGameName":"World of Warcraft Public Test Realm","gameAccountStatus":"Good"},
		{"titleId":4,"localizedGameName":"World of Warcraft Classic PTR","gameAccountStatus":"Good"},
		{"titleId":5,"localizedGameName":"Hearthstone (Demo)","gameAccountStatus":"Good"},
		{"titleId":6,"localizedGameName":"Beta Protocol","gameAccountStatus":"Good"},
		{"titleId":7,"localizedGameName":"","gameAccountStatus":"Good"}
	]}`, noClassics)
	if len(lib.Games) != 1 || lib.Games[0].Title != "Beta Protocol" {
		t.Fatalf("games = %+v, want only Beta Protocol", lib.Games)
	}
}

func TestParse_ClassicGamesByNameWithoutTheirKeys(t *testing.T) {
	lib := parse(t, `{"gameAccounts":[]}`, `{"classicGames":[
		{"localizedGameName":"Diablo® II","cdKeys":["SECRET-KEY-1"]},
		{"localizedGameName":"Diablo® II","cdKeys":["SECRET-KEY-2"]},
		{"localizedGameName":"Warcraft III: Reign of Chaos","cdKeys":["SECRET-KEY-3"]}
	]}`)
	want := []battlenet.Game{
		{ID: "classic:diablo ii", Title: "Diablo II"},
		{ID: "classic:warcraft iii: reign of chaos", Title: "Warcraft III: Reign of Chaos"},
	}
	if len(lib.Games) != len(want) {
		t.Fatalf("games = %+v, want %+v", lib.Games, want)
	}
	for i := range want {
		if lib.Games[i] != want[i] {
			t.Errorf("game %d = %+v, want %+v", i, lib.Games[i], want[i])
		}
	}
}

func TestParse_OneListIsAPartialLibrary(t *testing.T) {
	for name, in := range map[string][2]string{
		"only games":    {outerWorlds, "  "},
		"only classics": {"", `{"classicGames":[{"localizedGameName":"Diablo II"}]}`},
	} {
		lib := parse(t, in[0], in[1])
		if lib.Complete {
			t.Errorf("%s: a library with one list missing must not be complete", name)
		}
		if len(lib.Games) != 1 {
			t.Errorf("%s: games = %+v, want one", name, lib.Games)
		}
	}
}

func TestParse_RefusesWhatIsNotTheList(t *testing.T) {
	signIn := `<!DOCTYPE html><html><body>Log in to Battle.net</body></html>`
	cases := []struct {
		name            string
		games, classics string
		want            battlenet.Page
	}{
		{"sign-in page", signIn, noClassics, battlenet.GamesAndSubs},
		{"cut off", outerWorlds[:len(outerWorlds)-40], noClassics, battlenet.GamesAndSubs},
		{"the other page", noClassics, noClassics, battlenet.GamesAndSubs},
		{"list is null", `{"gameAccounts":null}`, noClassics, battlenet.GamesAndSubs},
		{"not an object", `[]`, noClassics, battlenet.GamesAndSubs},
		{"classics sign-in page", outerWorlds, signIn, battlenet.ClassicGames},
		{"classics cut off", outerWorlds, `{"classicGames":[{"localizedGameName":"Dia`, battlenet.ClassicGames},
		{"classics the other page", outerWorlds, outerWorlds, battlenet.ClassicGames},
	}
	for _, tc := range cases {
		_, err := battlenet.Parse(tc.games, tc.classics)
		var pe *battlenet.PageError
		if !errors.As(err, &pe) || pe.Page != tc.want {
			t.Errorf("%s: err = %v, want a PageError for %s", tc.name, err, tc.want)
		}
		// The error never quotes what was handed over.
		if err != nil && (strings.Contains(err.Error(), "Outer") || strings.Contains(err.Error(), "Log in")) {
			t.Errorf("%s: the error quotes the handed-over text: %v", tc.name, err)
		}
	}
}

func TestParse_NothingHandedOver(t *testing.T) {
	if _, err := battlenet.Parse(" ", "\n"); !errors.Is(err, battlenet.ErrNothingHandedOver) {
		t.Fatalf("err = %v, want ErrNothingHandedOver", err)
	}
}

func TestAdapter_YieldsOwnedGamesOnWindows(t *testing.T) {
	lib := parse(t, outerWorlds, "")
	a := battlenet.NewAdapter(lib)
	var got []storefrontadapter.ExternalGameEntry
	if err := a.GetLibrary(context.Background(), 10, func(b []storefrontadapter.ExternalGameEntry) error {
		got = append(got, b...)
		return nil
	}); err != nil {
		t.Fatalf("GetLibrary: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("entries = %+v, want one", got)
	}
	e := got[0]
	if e.ExternalID != "4280907" || e.Title != "The Outer Worlds 2" || e.OwnershipStatus != enum.OwnershipOwned ||
		len(e.Platforms) != 1 || e.Platforms[0] != "pc-windows" {
		t.Errorf("entry = %+v", e)
	}
	partial, ok := a.(storefrontadapter.PartialLibrary)
	if !ok || !partial.PartialLibrary() {
		t.Error("a library with one list missing must report itself partial")
	}
}
