package usergame

import (
	"time"

	"github.com/drzero42/nexorious/internal/enum"
)

type AcquireMode int

const (
	// ModeCreate requires the user_games row not to exist; a pre-existing row
	// (or duplicate platform) yields ErrConflict. Used by the REST create path.
	ModeCreate AcquireMode = iota
	// ModeUpsert finds-or-creates idempotently and merges platforms, bumping
	// updated_at on conflict. Used by sync.
	ModeUpsert
	// ModeImport finds-or-creates idempotently and merges platforms, but persists
	// the meta fields (and caller-supplied created_at/updated_at) on a fresh
	// insert while leaving an existing row — including its updated_at — fully
	// intact on conflict. Used by the import workers.
	ModeImport
)

type PlatformInput struct {
	Platform        *string
	Storefront      *string
	HoursPlayed     *float64
	OwnershipStatus *enum.OwnershipStatus
	IsAvailable     *bool
	AcquiredDate    *time.Time
	// ClearAcquiredDate instructs UpdatePlatform to set acquired_date to NULL.
	// It is distinct from AcquiredDate==nil (which means "leave unchanged") and
	// is used when the caller explicitly supplies an empty string for the field.
	ClearAcquiredDate bool
	// ClearStorefront instructs UpdatePlatform to set storefront to NULL. A nil
	// or empty Storefront means "leave unchanged".
	ClearStorefront bool
	ExternalGameID  *string
	// SyncFromSource marks the platform row as storefront-synced. Set to true
	// only in the sync worker; REST-create and import callers leave it false.
	SyncFromSource bool
	// AchievementsUnlocked / AchievementsTotal carry a storefront's achievement
	// counts on the sync path. Nil leaves the columns NULL on insert and unchanged on update.
	AchievementsUnlocked *int
	AchievementsTotal    *int
}

type TagInput struct {
	Name  string
	Color *string
}

type AcquireParams struct {
	UserID    string
	GameID    int32
	Mode      AcquireMode
	Platforms []PlatformInput
	// Tags are added to the game's tags; tags it already has are kept.
	Tags []TagInput

	// Meta fields — used by ModeCreate and ModeImport to initialise the
	// user_games row on a fresh insert. Ignored on ModeUpsert (sync creates the
	// row with column defaults) and on the conflict path (the existing row wins).
	PlayStatus     *enum.PlayStatus
	PersonalRating *int32
	IsLoved        bool
	PersonalNotes  *string // HTML; stored cleaned by internal/notehtml
	IsWishlisted   bool

	// CreatedAt / UpdatedAt seed the timestamps on a ModeImport insert so
	// imported rows round-trip their original timestamps. Nil falls through to
	// now(). Ignored by ModeCreate (always now()) and ModeUpsert.
	CreatedAt *time.Time
	UpdatedAt *time.Time
}

type Result struct {
	UserGameID      string
	Created         bool
	PlatformChanges []PlatformChange
	// TagsAdded is how many tag links Acquire inserted; links the game
	// already had are not counted.
	TagsAdded int
	// PlatformID is populated by AddPlatform with the newly inserted platform row ID.
	PlatformID string
}

type PlatformChange struct {
	Platform   string
	Storefront string
	Created    bool
	// OwnershipChanged is true when the merge replaced the stored ownership,
	// OldOwnership with NewOwnership: a raise by rank, or a sync lowering owned
	// to subscription (ADR 0018) or owned or subscription to no_longer_owned
	// (ADR 0020).
	OwnershipChanged bool
	// HoursIncreased is true when the merge raised the Copy's playtime: a new
	// Copy with hours above 0, or stored hours that went up. Only a raise
	// promotes a Not Started game (#2051).
	HoursIncreased bool
	OldOwnership   *enum.OwnershipStatus
	NewOwnership   *enum.OwnershipStatus
}
