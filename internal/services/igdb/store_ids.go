package igdb

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
)

// IGDB's external game sources of the storefronts whose IDs it keeps store
// records of: the source LookupStoreIDs takes.
const (
	SourceSteam          = 1
	SourceGOG            = 5
	SourceMicrosoftStore = 11
	// SourcePlayStationStoreUS is IGDB's "Playstation Store US": its uids are
	// PlayStation Store concept IDs.
	SourcePlayStationStoreUS = 36
	SourceEpicGamesStore     = 26
	// SourceItchIO is IGDB's "Itchio": its uids are itch.io's numeric game IDs.
	SourceItchIO = 30
)

// StoreGame is an IGDB game a store record names.
type StoreGame struct {
	IGDBID int
	Title  string
	// GameType is IGDB's game type (0 Main Game, 6 Episode, ...); 0 also when
	// IGDB leaves it empty.
	GameType int16
	// ReleaseYear is the year of the game's first release (UTC); 0 when IGDB
	// has no date.
	ReleaseYear int16
	// ParentID, ParentTitle and ParentReleaseYear name the game's parent game
	// (an Episode's season); zero for a game without one.
	ParentID          int
	ParentTitle       string
	ParentReleaseYear int16
	// VersionParentID is the game IGDB lists this one as a version of (an
	// edition's base game); 0 for a game without one.
	VersionParentID int
}

// releaseYear is the UTC year of an IGDB first_release_date; 0 for none.
func releaseYear(unix *int64) int16 {
	if unix == nil {
		return 0
	}
	return int16(time.Unix(*unix, 0).UTC().Year()) //nolint:gosec // a calendar year fits int16
}

// storeIDChunk caps how many IDs one external_games query asks for, and
// maxStoreRecords is IGDB's largest page: a chunk whose records fill a page
// is read on, a page at a time.
const (
	storeIDChunk    = 100
	maxStoreRecords = 500
)

type igdbExternalGame struct {
	UID    string `json:"uid"`
	Source int    `json:"external_game_source"`
	Game   *struct {
		ID               int    `json:"id"`
		Name             string `json:"name"`
		GameType         int16  `json:"game_type"`
		FirstReleaseDate *int64 `json:"first_release_date"`
		VersionParent    int    `json:"version_parent"`
		ParentGame       *struct {
			ID               int    `json:"id"`
			Name             string `json:"name"`
			FirstReleaseDate *int64 `json:"first_release_date"`
		} `json:"parent_game"`
	} `json:"game"`
}

// LookupStoreIDs looks up uids in IGDB's store records (its external_games)
// of the external game source source (one of the Source constants), many IDs
// per request. It returns, per ID, the distinct IGDB games its records
// name: several records naming one game count as one. An ID absent from the
// map names no game. Any failed request fails the whole lookup.
func (c *Client) LookupStoreIDs(ctx context.Context, source int, uids []string) (map[string][]StoreGame, error) {
	if !c.Configured() {
		return nil, ErrIGDBNotConfigured
	}
	out := make(map[string][]StoreGame)
	for start := 0; start < len(uids); start += storeIDChunk {
		chunk := uids[start:min(start+storeIDChunk, len(uids))]
		quoted := make([]string, len(chunk))
		for i, u := range chunk {
			quoted[i] = `"` + escapeIGDB(u) + `"`
		}
		for offset := 0; ; offset += maxStoreRecords {
			query := fmt.Sprintf(`fields uid, game.name, game.game_type, game.first_release_date, game.version_parent, game.parent_game.name, game.parent_game.first_release_date; where external_game_source = %d & uid = (%s); sort id asc; limit %d; offset %d;`,
				source, strings.Join(quoted, ","), maxStoreRecords, offset)
			records, err := c.queryExternalGames(ctx, query)
			if err != nil {
				return nil, err
			}
			for _, r := range records {
				if r.Game == nil {
					continue
				}
				g := StoreGame{IGDBID: r.Game.ID, Title: r.Game.Name, GameType: r.Game.GameType,
					ReleaseYear: releaseYear(r.Game.FirstReleaseDate), VersionParentID: r.Game.VersionParent}
				if p := r.Game.ParentGame; p != nil {
					g.ParentID, g.ParentTitle, g.ParentReleaseYear = p.ID, p.Name, releaseYear(p.FirstReleaseDate)
				}
				if !containsGame(out[r.UID], g.IGDBID) {
					out[r.UID] = append(out[r.UID], g)
				}
			}
			if len(records) < maxStoreRecords {
				break
			}
		}
	}
	return out, nil
}

func containsGame(games []StoreGame, id int) bool {
	for _, g := range games {
		if g.IGDBID == id {
			return true
		}
	}
	return false
}

func (c *Client) queryExternalGames(ctx context.Context, body string) ([]igdbExternalGame, error) {
	resp, err := c.doPost(ctx, c.apiURL+"/external_games", body)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("IGDB API returned status %d", resp.StatusCode)
	}
	var records []igdbExternalGame
	if err := json.NewDecoder(resp.Body).Decode(&records); err != nil {
		return nil, fmt.Errorf("decode IGDB external games: %w", err)
	}
	return records, nil
}

// GameStoreIDs returns the IDs IGDB's store records keep for the game gameID
// at each of sources (Source constants), each ID once. A source without
// records is absent. IGDB also keeps the IDs of products a store no longer
// sells. It is LookupStoreIDs the other way around.
func (c *Client) GameStoreIDs(ctx context.Context, gameID int, sources []int) (map[int][]string, error) {
	if !c.Configured() {
		return nil, ErrIGDBNotConfigured
	}
	listed := make([]string, len(sources))
	for i, s := range sources {
		listed[i] = strconv.Itoa(s)
	}
	records, err := c.queryExternalGames(ctx, fmt.Sprintf(
		`fields uid, external_game_source; where game = %d & external_game_source = (%s); sort id asc; limit %d;`,
		gameID, strings.Join(listed, ","), maxStoreRecords))
	if err != nil {
		return nil, err
	}
	out := make(map[int][]string)
	for _, r := range records {
		if r.UID != "" && !slices.Contains(out[r.Source], r.UID) {
			out[r.Source] = append(out[r.Source], r.UID)
		}
	}
	return out, nil
}
