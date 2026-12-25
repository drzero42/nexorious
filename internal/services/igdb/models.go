package igdb

// GameMetadata is the internal representation of an IGDB game result.
type GameMetadata struct {
	IgdbID                     int
	IgdbSlug                   string
	Title                      string
	Description                *string
	Genre                      *string
	Developer                  *string
	Publisher                  *string
	ReleaseDate                *string // ISO date string "YYYY-MM-DD"
	CoverArtURL                *string
	CoverImageID               string // IGDB image_id, e.g. "co1wyy". Empty when no cover.
	RatingAverage              *float64
	RatingCount                *int32
	HowlongtobeatMain          *float64
	HowlongtobeatExtra         *float64
	HowlongtobeatCompletionist *float64
	PlatformIDs                []int
	PlatformNames              []string
	GameModes                  *string
	Themes                     *string
	PlayerPerspectives         *string
	// GameType is IGDB's game type (0 Main Game, 1 DLC, 2 Expansion, ...),
	// nil when IGDB gives none.
	GameType *int16
	// ParentGameID is the IGDB id of the game a DLC, expansion, port or mod
	// belongs to, nil when it has none.
	ParentGameID *int
	// ParentGameTitle is that game's title, nil when it has none.
	ParentGameTitle *string
	// HasDLC is whether IGDB lists any DLC or expansion of the game.
	HasDLC bool
	// ParentGameSlug is the parent game's IGDB slug, nil when it has none.
	ParentGameSlug *string
	// VersionParentID is the IGDB id of the game this one is a version of
	// (IGDB's version_parent), nil when it has none.
	VersionParentID *int
	// OriginalGameID is the game this one is a version of, found by following
	// enum.NextVersionStep until a game has no step; the game itself when it
	// has none. VersionSteps is how many steps that took. Both are nil when
	// the steps could not be followed. Only FetchFullMetadata fills them in.
	OriginalGameID *int
	VersionSteps   *int
	// RemakeOfGameID is, for a remake or remaster, the original of the game
	// it remakes (its parent_game); nil otherwise or when it could not be
	// followed. Only FetchFullMetadata fills it in.
	RemakeOfGameID *int
}

// twitchTokenResponse matches the JSON response from Twitch OAuth.
type twitchTokenResponse struct {
	AccessToken string `json:"access_token"`
	ExpiresIn   int    `json:"expires_in"`
	TokenType   string `json:"token_type"`
}

// igdbGameResponse represents a single game from the IGDB API.
type igdbGameResponse struct {
	ID                 int             `json:"id"`
	Name               string          `json:"name"`
	Slug               string          `json:"slug"`
	Summary            *string         `json:"summary"`
	FirstReleaseDate   *int64          `json:"first_release_date"`
	Cover              *igdbCover      `json:"cover"`
	Genres             []igdbNamedItem `json:"genres"`
	InvolvedCompanies  []igdbCompany   `json:"involved_companies"`
	Platforms          []igdbPlatform  `json:"platforms"`
	TotalRating        *float64        `json:"total_rating"`
	TotalRatingCount   *int32          `json:"total_rating_count"`
	GameModes          []igdbNamedItem `json:"game_modes"`
	Themes             []igdbNamedItem `json:"themes"`
	PlayerPerspectives []igdbNamedItem `json:"player_perspectives"`
	GameType           *int16          `json:"game_type"`
	VersionParent      *int            `json:"version_parent"`
	ParentGame         *igdbParentGame `json:"parent_game"`
	DLCs               []int           `json:"dlcs"`
	Expansions         []int           `json:"expansions"`
	// AlternativeNames is asked for only by a WithAlternativeNames search.
	AlternativeNames []igdbNamedItem `json:"alternative_names"`
}

// igdbParentGame is a game's parent_game, expanded to its id and name.
type igdbParentGame struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
	Slug string `json:"slug"`
}

type igdbCover struct {
	ImageID string `json:"image_id"`
}

type igdbNamedItem struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

type igdbCompany struct {
	Company   igdbNamedItem `json:"company"`
	Developer bool          `json:"developer"`
	Publisher bool          `json:"publisher"`
}

type igdbPlatform struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}
