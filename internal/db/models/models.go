package models

import (
	"encoding/json"
	"time"

	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/enum"
)

type Game struct {
	bun.BaseModel `bun:"table:games"`

	ID                         int32      `bun:"id,pk"                          json:"id"`
	Title                      string     `bun:"title,notnull"                  json:"title"`
	Description                *string    `bun:"description"                    json:"description"`
	Genre                      *string    `bun:"genre"                          json:"genre"`
	Developer                  *string    `bun:"developer"                      json:"developer"`
	Publisher                  *string    `bun:"publisher"                      json:"publisher"`
	ReleaseDate                *time.Time `bun:"release_date"                   json:"release_date"`
	CoverArtUrl                *string    `bun:"cover_art_url"                  json:"cover_art_url"`
	RatingAverage              *float64   `bun:"rating_average"                 json:"rating_average"`
	RatingCount                *int32     `bun:"rating_count"                   json:"rating_count"`
	HowlongtobeatMain          *float64   `bun:"howlongtobeat_main"             json:"howlongtobeat_main"`
	HowlongtobeatExtra         *float64   `bun:"howlongtobeat_extra"            json:"howlongtobeat_extra"`
	HowlongtobeatCompletionist *float64   `bun:"howlongtobeat_completionist"    json:"howlongtobeat_completionist"`
	IgdbSlug                   *string    `bun:"igdb_slug"                      json:"igdb_slug"`
	IgdbPlatformIds            *string    `bun:"igdb_platform_ids"              json:"igdb_platform_ids"`
	IgdbPlatformNames          *string    `bun:"igdb_platform_names"            json:"igdb_platform_names"`
	GameModes                  *string    `bun:"game_modes"                     json:"game_modes"`
	Themes                     *string    `bun:"themes"                         json:"themes"`
	PlayerPerspectives         *string    `bun:"player_perspectives"            json:"player_perspectives"`
	GameMetadata               *string    `bun:"game_metadata"                  json:"game_metadata"`
	IgdbGameType               *int16     `bun:"igdb_game_type"                 json:"igdb_game_type"`
	IgdbParentGameID           *int32     `bun:"igdb_parent_game_id"            json:"igdb_parent_game_id"`
	IgdbParentGameTitle        *string    `bun:"igdb_parent_game_title"         json:"igdb_parent_game_title"`
	IgdbHasDlc                 *bool      `bun:"igdb_has_dlc"                   json:"igdb_has_dlc"`
	IgdbParentGameSlug         *string    `bun:"igdb_parent_game_slug"          json:"igdb_parent_game_slug"`
	IgdbVersionParentID        *int32     `bun:"igdb_version_parent_id"         json:"igdb_version_parent_id"`
	IgdbOriginalGameID         *int32     `bun:"igdb_original_game_id"          json:"igdb_original_game_id"`
	IgdbVersionSteps           *int16     `bun:"igdb_version_steps"             json:"igdb_version_steps"`
	IgdbRemakeOfGameID         *int32     `bun:"igdb_remake_of_game_id"         json:"igdb_remake_of_game_id"`
	LastUpdated                time.Time  `bun:"last_updated,nullzero,notnull"           json:"last_updated"`
	CreatedAt                  time.Time  `bun:"created_at,nullzero,notnull"             json:"created_at"`
}

type User struct {
	bun.BaseModel `bun:"table:users"`

	ID           string    `bun:"id,pk"                 json:"id"`
	Username     string    `bun:"username,notnull"      json:"username"`
	PasswordHash string    `bun:"password_hash,notnull" json:"password_hash"`
	IsActive     bool      `bun:"is_active,notnull"     json:"is_active"`
	IsAdmin      bool      `bun:"is_admin,notnull"      json:"is_admin"`
	CreatedAt    time.Time `bun:"created_at,nullzero,notnull"    json:"created_at"`
	UpdatedAt    time.Time `bun:"updated_at,nullzero,notnull"    json:"updated_at"`
}

type UserSession struct {
	bun.BaseModel `bun:"table:user_sessions"`

	ID            string     `bun:"id,pk"                      json:"id"`
	UserID        string     `bun:"user_id,notnull"            json:"user_id"`
	SessionIDHash string     `bun:"session_id_hash,notnull"    json:"-"`
	UserAgent     *string    `bun:"user_agent"                 json:"user_agent"`
	IpAddress     *string    `bun:"ip_address"                 json:"ip_address"`
	CreatedAt     time.Time  `bun:"created_at,nullzero,notnull"         json:"created_at"`
	ExpiresAt     time.Time  `bun:"expires_at,notnull"         json:"expires_at"`
	LastUsedAt    *time.Time `bun:"last_used_at"               json:"last_used_at"`
}

type UserGame struct {
	bun.BaseModel `bun:"table:user_games"`

	ID             string           `bun:"id,pk"              json:"id"`
	UserID         string           `bun:"user_id,notnull"    json:"user_id"`
	GameID         int32            `bun:"game_id,notnull"    json:"game_id"`
	PlayStatus     *enum.PlayStatus `bun:"play_status"        json:"play_status"`
	PersonalRating *int32           `bun:"personal_rating"    json:"personal_rating"`
	IsLoved        bool             `bun:"is_loved,notnull"      json:"is_loved"`
	IsWishlisted   bool             `bun:"is_wishlisted,notnull" json:"is_wishlisted"`
	PersonalNotes  *string          `bun:"personal_notes"        json:"personal_notes"`
	// CustomCover is the file name of the user's Custom cover
	// (internal/customcover), nil without one.
	CustomCover *string   `bun:"custom_cover" json:"-"`
	CreatedAt   time.Time `bun:"created_at,nullzero,notnull" json:"created_at"`
	UpdatedAt   time.Time `bun:"updated_at,nullzero,notnull" json:"updated_at"`

	Game      *Game              `bun:"rel:belongs-to,join:game_id=id"    json:"game,omitempty"`
	Platforms []UserGamePlatform `bun:"rel:has-many,join:id=user_game_id" json:"platforms"`
	Tags      []UserGameTag      `bun:"rel:has-many,join:id=user_game_id" json:"tags"`
}

type UserGamePlatform struct {
	bun.BaseModel `bun:"table:user_game_platforms"`

	ID                   string                `bun:"id,pk"                        json:"id"`
	UserGameID           string                `bun:"user_game_id,notnull"         json:"user_game_id"`
	Platform             *string               `bun:"platform"                     json:"platform"`
	Storefront           *string               `bun:"storefront"                   json:"storefront"`
	IsAvailable          bool                  `bun:"is_available,notnull"         json:"is_available"`
	HoursPlayed          *float64              `bun:"hours_played"                 json:"hours_played"`
	AchievementsUnlocked *int                  `bun:"achievements_unlocked"        json:"achievements_unlocked"`
	AchievementsTotal    *int                  `bun:"achievements_total"           json:"achievements_total"`
	OwnershipStatus      *enum.OwnershipStatus `bun:"ownership_status"             json:"ownership_status"`
	AcquiredDate         *time.Time            `bun:"acquired_date"                json:"acquired_date"`
	ExternalGameID       *string               `bun:"external_game_id"             json:"external_game_id"`
	SyncFromSource       bool                  `bun:"sync_from_source,notnull"     json:"sync_from_source"`
	CreatedAt            time.Time             `bun:"created_at,nullzero,notnull"           json:"created_at"`
	UpdatedAt            time.Time             `bun:"updated_at,nullzero,notnull"           json:"updated_at"`

	PlatformRecord   *Platform     `bun:"rel:belongs-to,join:platform=name"        json:"-"`
	StorefrontRecord *Storefront   `bun:"rel:belongs-to,join:storefront=name"      json:"-"`
	ExternalGame     *ExternalGame `bun:"rel:belongs-to,join:external_game_id=id"  json:"-"`
}

type Platform struct {
	bun.BaseModel `bun:"table:platforms"`

	Name              string           `bun:"name,pk"               json:"name"`
	DisplayName       string           `bun:"display_name,notnull"  json:"display_name"`
	Icon              *string          `bun:"icon"                  json:"icon"`
	IgdbPlatformID    *int32           `bun:"igdb_platform_id"      json:"igdb_platform_id"` // the main one; IgdbIDs has all
	DefaultStorefront *string          `bun:"default_storefront"    json:"default_storefront"`
	PlatformGroup     string           `bun:"platform_group,notnull" json:"-"` // where the Platforms card lists it
	OnByDefault       bool             `bun:"on_by_default,notnull" json:"-"`  // offered to a user who made no choice about it
	Storefronts       []Storefront     `bun:"m2m:platform_storefronts,join:Platform=Storefront" json:"storefronts,omitempty"`
	IgdbIDs           []PlatformIgdbID `bun:"rel:has-many,join:name=platform" json:"-"`
}

// PlatformIgdbID is one IGDB platform a Platform covers. The main one is also
// the Platform's IgdbPlatformID.
type PlatformIgdbID struct {
	bun.BaseModel `bun:"table:platform_igdb_ids"`

	IgdbPlatformID int32  `bun:"igdb_platform_id,pk"`
	Platform       string `bun:"platform,notnull"`
}

type Storefront struct {
	bun.BaseModel `bun:"table:storefronts"`

	Name        string  `bun:"name,pk"              json:"name"`
	DisplayName string  `bun:"display_name,notnull" json:"display_name"`
	Icon        *string `bun:"icon"                 json:"icon"`
	BaseUrl     *string `bun:"base_url"             json:"base_url"`
}

type PlatformStorefront struct {
	bun.BaseModel `bun:"table:platform_storefronts"`

	PlatformName   string      `bun:"platform,pk"`
	StorefrontName string      `bun:"storefront,pk"`
	Platform       *Platform   `bun:"rel:belongs-to,join:platform=name"`
	Storefront     *Storefront `bun:"rel:belongs-to,join:storefront=name"`
}

type Tag struct {
	bun.BaseModel `bun:"table:tags"`

	ID        string    `bun:"id,pk"              json:"id"`
	UserID    string    `bun:"user_id,notnull"    json:"user_id"`
	Name      string    `bun:"name,notnull"       json:"name"`
	Color     *string   `bun:"color"              json:"color"`
	CreatedAt time.Time `bun:"created_at,nullzero,notnull" json:"created_at"`
	UpdatedAt time.Time `bun:"updated_at,nullzero,notnull" json:"updated_at"`
}

type UserGameTag struct {
	bun.BaseModel `bun:"table:user_game_tags"`

	ID         string    `bun:"id,pk"                 json:"id"`
	UserGameID string    `bun:"user_game_id,notnull"  json:"user_game_id"`
	TagID      string    `bun:"tag_id,notnull"        json:"tag_id"`
	CreatedAt  time.Time `bun:"created_at,nullzero,notnull"    json:"created_at"`

	Tag *Tag `bun:"rel:belongs-to,join:tag_id=id" json:"tag,omitempty"`
}

// ExternalGameState is an External game's state (#2101), generated by the
// database: Skipped, then Failed, then Matched, otherwise Unmatched.
type ExternalGameState string

const (
	ExternalGameMatched   ExternalGameState = "matched"
	ExternalGameUnmatched ExternalGameState = "unmatched"
	ExternalGameSkipped   ExternalGameState = "skipped"
	ExternalGameFailed    ExternalGameState = "failed"
)

// ExternalGame mirrors the external_games table — one row per (user_id, storefront, external_id).
type ExternalGame struct {
	bun.BaseModel `bun:"table:external_games"`

	ID              string                `bun:"id,pk"                   json:"id"`
	UserID          string                `bun:"user_id,notnull"          json:"user_id"`
	Storefront      string                `bun:"storefront,notnull"       json:"storefront"`
	ExternalID      string                `bun:"external_id,notnull"      json:"external_id"`
	Title           string                `bun:"title,notnull"            json:"title"`
	ResolvedIGDBID  *int32                `bun:"resolved_igdb_id"         json:"resolved_igdb_id"`
	IsSkipped       bool                  `bun:"is_skipped,notnull"       json:"is_skipped"`
	IsAvailable     bool                  `bun:"is_available,notnull"     json:"is_available"`
	OwnershipStatus *enum.OwnershipStatus `bun:"ownership_status"         json:"ownership_status"`
	StoreLink       *string               `bun:"store_link"               json:"store_link,omitempty"`
	SourceMetadata  json.RawMessage       `bun:"source_metadata"          json:"source_metadata,omitempty"`
	CreatedAt       time.Time             `bun:"created_at,nullzero,notnull"       json:"created_at"`
	UpdatedAt       time.Time             `bun:"updated_at,nullzero,notnull"       json:"updated_at"`
	// SkipCleared is set by the user's Unskip: the sync no longer skips the
	// game by its name (externalgame.AutoSkip, #2100).
	SkipCleared bool `bun:"skip_cleared,notnull" json:"-"`
	// FailedAt is set when the game's sync item failed, and cleared by any
	// decision, search result or library write (#2101).
	FailedAt *time.Time `bun:"failed_at" json:"-"`
	// State is generated by the database from IsSkipped, FailedAt and
	// ResolvedIGDBID (#2101): one of the ExternalGameState values.
	State ExternalGameState `bun:"state,scanonly" json:"-"`
	// IGDBStoreID is the ID IGDB keeps for the product in its store records
	// (#2121): for Steam, GOG, Microsoft Store and itch.io the store ID, for
	// the PlayStation Store the game's concept (#2122), for Epic Games Store
	// the game's offer ID. Nil for a storefront IGDB has no store records of,
	// and for a game the sync found none for.
	IGDBStoreID *string `bun:"igdb_store_id" json:"-"`
	// StoreIDResult is what IGDB's store records said of IGDBStoreID at the
	// last lookup that succeeded; nil when none has. With StoreIDOne,
	// StoreIDIGDBID and StoreIDIGDBTitle name the game.
	StoreIDResult    *StoreIDResult `bun:"store_id_result" json:"-"`
	StoreIDIGDBID    *int32         `bun:"store_id_igdb_id" json:"-"`
	StoreIDIGDBTitle *string        `bun:"store_id_igdb_title" json:"-"`
	// StoreIDIGDBYear is the release year of the game StoreIDIGDBID names;
	// nil when IGDB has no date for it.
	StoreIDIGDBYear *int16 `bun:"store_id_igdb_year" json:"-"`

	Platforms []ExternalGamePlatform `bun:"rel:has-many,join:id=external_game_id" json:"-"`
}

// StoreIDResult is the result of looking up an External game's IGDB store ID
// in IGDB's store records (#2121).
type StoreIDResult string

const (
	// StoreIDOne: the ID names one IGDB game.
	StoreIDOne StoreIDResult = "one"
	// StoreIDNone: IGDB has no game under the ID.
	StoreIDNone StoreIDResult = "none"
	// StoreIDSeveral: the ID names several distinct IGDB games.
	StoreIDSeveral StoreIDResult = "several"
)

// ExternalGamePlatform mirrors the external_game_platforms table.
// platform holds a canonical slug matching platforms.name.
type ExternalGamePlatform struct {
	bun.BaseModel `bun:"table:external_game_platforms"`

	ID                   string    `bun:"id,pk"                    json:"id"`
	ExternalGameID       string    `bun:"external_game_id,notnull" json:"external_game_id"`
	Platform             string    `bun:"platform,notnull"         json:"platform"`
	HoursPlayed          float64   `bun:"hours_played,notnull"     json:"hours_played"`
	AchievementsUnlocked *int      `bun:"achievements_unlocked"     json:"achievements_unlocked"`
	AchievementsTotal    *int      `bun:"achievements_total"        json:"achievements_total"`
	CreatedAt            time.Time `bun:"created_at,nullzero,notnull"        json:"created_at"`
}

// UserSyncConfig mirrors the user_sync_configs table. LastFetchedAt is when
// the library was last fetched successfully: Reset sync data clears
// LastSyncedAt but not LastFetchedAt, which bounds the sync outage rule (#1405).
type UserSyncConfig struct {
	bun.BaseModel `bun:"table:user_sync_configs"`

	ID                    string             `bun:"id,pk"                  json:"id"`
	UserID                string             `bun:"user_id,notnull"         json:"user_id"`
	Storefront            string             `bun:"storefront,notnull"      json:"storefront"`
	Frequency             enum.SyncFrequency `bun:"frequency,notnull"       json:"frequency"`
	StorefrontCredentials *string            `bun:"storefront_credentials"  json:"-"`
	LastSyncedAt          *time.Time         `bun:"last_synced_at"          json:"last_synced_at"`
	LastFetchedAt         *time.Time         `bun:"last_fetched_at"         json:"-"`
	CredentialsError      bool               `bun:"credentials_error"       json:"-"`
	// HandedOverLibrary is the library the user's browser handed over, for a
	// storefront whose sync has no Connection; NULL otherwise, and once the
	// sync it started has read it. Only internal/storefront writes it.
	HandedOverLibrary json.RawMessage `bun:"handed_over_library,type:jsonb,nullzero" json:"-"`
	CreatedAt         time.Time       `bun:"created_at,nullzero,notnull"      json:"created_at"`
	UpdatedAt         time.Time       `bun:"updated_at,nullzero,notnull"      json:"updated_at"`
}

// OwnedExtra mirrors the owned_extras table: one Owned extra a storefront
// last listed for a user (#2076). Only internal/dlcimport writes it.
type OwnedExtra struct {
	bun.BaseModel `bun:"table:owned_extras"`

	UserID           string               `bun:"user_id,pk"`
	Storefront       string               `bun:"storefront,pk"`
	ExternalID       string               `bun:"external_id,pk"`
	IGDBStoreID      string               `bun:"igdb_store_id,notnull"`
	Title            string               `bun:"title,notnull"`
	Platforms        []string             `bun:"platforms,array,notnull"`
	OwnershipStatus  enum.OwnershipStatus `bun:"ownership_status,notnull"`
	ParentExternalID string               `bun:"parent_external_id,notnull"`
	ParentTitle      string               `bun:"parent_title,notnull"`
	UpdatedAt        time.Time            `bun:"updated_at,nullzero,notnull,default:current_timestamp"`
}

// DashboardSection is one entry of user_settings.dashboard_sections: a
// dashboard section and whether the user hides it.
type DashboardSection struct {
	Section string `json:"section"`
	Hidden  bool   `json:"hidden"`
}

// UserSettings mirrors the user_settings table — one row per user, lazily
// upserted. Holds typed per-user app preferences (e.g. deal_region, date_format).
type UserSettings struct {
	bun.BaseModel `bun:"table:user_settings"`

	UserID                   string             `bun:"user_id,pk"                     json:"user_id"`
	DealRegion               string             `bun:"deal_region,notnull"            json:"deal_region"`
	DateFormat               string             `bun:"date_format,notnull"            json:"date_format"`
	Theme                    string             `bun:"theme,notnull"                  json:"theme"`
	Language                 string             `bun:"language,notnull"               json:"language"`
	BrowserLanguage          string             `bun:"browser_language,notnull"       json:"browser_language"` // last reported by the SPA; empty until one is
	DashboardSections        []DashboardSection `bun:"dashboard_sections,type:jsonb,notnull" json:"dashboard_sections"`
	KeyboardShortcuts        bool               `bun:"keyboard_shortcuts,notnull"     json:"keyboard_shortcuts"`
	LastSeenChangelogVersion *string            `bun:"last_seen_changelog_version"    json:"last_seen_changelog_version,omitempty"`
	CreatedAt                time.Time          `bun:"created_at,nullzero,notnull"             json:"created_at"`
	UpdatedAt                time.Time          `bun:"updated_at,nullzero,notnull"             json:"updated_at"`
}
