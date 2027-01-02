package storefrontadapter

import (
	"context"
	"errors"

	"github.com/drzero42/nexorious/internal/enum"
)

// The SourceMetadata keys of the other names the PlayStation Store gives a
// copy besides its library name (ExternalGameEntry.Title): the name of the
// title, the build for one platform, and the name of the product that granted
// it, an edition, a bundle or a PS Plus version (#2131).
const (
	MetaTitleName   = "title_name"
	MetaProductName = "product_name"
)

// ExternalGameEntry is the normalised game representation yielded by any storefront adapter.
type ExternalGameEntry struct {
	ExternalID string
	// IGDBStoreID is the ID IGDB keeps for the product in its store records
	// (external_games), for a storefront whose IDs IGDB records
	// (storefront.IGDBSource); empty for any other. It is not derived from
	// ExternalID, which stays the game's identity: the two can differ. A
	// PlayStation Store game's is its concept, set by internal/storefront
	// around the adapter, not by the adapter itself (#2122).
	IGDBStoreID   string
	Title         string
	PlaytimeHours float64  // 0 when the storefront does not provide playtime; fractional when available (Steam, PSN)
	Platforms     []string // canonical platforms.name slugs; the worker writes them as given
	// PlatformPlaytimeHours, when not nil, gives each of Platforms its own
	// hours in place of PlaytimeHours (which then goes nowhere): a storefront
	// that knows the hours per Copy (Nintendo eShop) sets it, keyed by the
	// slugs in Platforms.
	PlatformPlaytimeHours map[string]float64
	OwnershipStatus       enum.OwnershipStatus
	// AchievementsUnlocked / AchievementsTotal hold per-game achievement counts
	// when the source provides them (Steam, Epic Games Store, PlayStation
	// Store and Microsoft Store). Nil = not fetched / not available; a nil
	// count leaves the stored one as it was.
	// Carried onto the first platform row, like PlaytimeHours.
	AchievementsUnlocked *int
	AchievementsTotal    *int
	// SourceMetadata carries per-source resolution inputs captured at sync time
	// (Epic's namespace, the PlayStation Store's MetaTitleName and
	// MetaProductName). Persisted to external_games.source_metadata; never
	// used to render store_link directly. Nil/empty for stores that need
	// nothing; an empty one keeps the stored metadata.
	SourceMetadata map[string]string
	// StoreLink is the game's store link when the storefront's library names
	// it and it cannot be resolved later (itch.io's page URL). Empty for the
	// stores whose links the store-link refresh resolves; an empty one leaves
	// the stored link as it was.
	StoreLink string
	// NotAGame is set by an adapter whose storefront lists extras and apps as
	// games when the title's name says it is not one (NotAGameByName). It is
	// a guess: the sync skips such a game only when it finds no IGDB match
	// for it and the game has no Decision.
	NotAGame bool
}

// Adapter is the interface every storefront adapter must satisfy.
type Adapter interface {
	GetLibrary(ctx context.Context, batchSize int, onBatch func([]ExternalGameEntry) error) error
}

// OwnedExtra is an item the storefront lists as bought for a game, its parent
// game: an expansion, a costume, an unlock key (GLOSSARY: Owned extra). The
// sync imports it only when IGDB has it as DLC.
type OwnedExtra struct {
	// ExternalID is the extra's own id at the storefront, never its parent's.
	ExternalID string
	// IGDBStoreID is the ID IGDB keeps for the extra in its store records, as
	// ExternalGameEntry.IGDBStoreID is for a game; empty for a storefront
	// whose extras IGDB keeps no records of.
	IGDBStoreID string
	Title       string
	// Platforms are canonical platforms.name slugs, as for a game.
	Platforms []string
	// OwnershipStatus is owned when empty, as for a game.
	OwnershipStatus enum.OwnershipStatus
	// ParentExternalID is the parent game's ExternalID at this storefront,
	// whether or not the user owns that game there (a disc copy has none).
	ParentExternalID string
	// ParentTitle is the parent game's title as the storefront names it: what
	// finds the parent in IGDB when its game is not in the library.
	ParentTitle string
}

// ExtraLister is the optional interface of an Adapter whose storefront lists
// the user's Owned extras. GetOwnedExtras returns all of them or an error,
// never part of the list: the sync removes an imported extra that is missing.
type ExtraLister interface {
	GetOwnedExtras(ctx context.Context) ([]OwnedExtra, error)
}

// PartialLibrary is the optional interface of an Adapter that can read a
// library it knows to be only part of the account's (a handed-over Battle.net
// library with one of its two lists missing). When PartialLibrary reports
// true after GetLibrary, the sync adds and updates the games it read and
// marks none removed. It differs from IncompleteLibraryError, which fails the
// sync.
type PartialLibrary interface {
	PartialLibrary() bool
}

// ErrCredentials is returned by an adapter when credentials are invalid,
// expired, or cannot be decrypted. DispatchSyncWorker marks the job failed on this error.
var ErrCredentials = errors.New("credentials error")

// ErrExtrasCredentials is wrapped by GetOwnedExtras when the storefront reads
// the Owned extras with a sign-in of their own (Steam's store sign-in) and
// refused it. The games are read with another sign-in, so the sync of them
// goes on; the user is asked for the refused one again.
var ErrExtrasCredentials = errors.New("the sign-in for the owned extras was refused")

// ErrOtherSignIn is wrapped, beside ErrCredentials or ErrExtrasCredentials, by
// the adapter of a storefront with two sign-ins when the refused one is not the
// one its last credentials error was about: the user is told of it, though the
// store is flagged already.
var ErrOtherSignIn = errors.New("not the sign-in refused before")

// ErrSiteChanged is wrapped by an adapter that reads a storefront's website
// rather than an API, when the site answers in a shape the adapter does not
// know: the storefront changed its site, and a sync cannot work until the
// adapter is updated.
var ErrSiteChanged = errors.New("the storefront's site has changed")

// ErrRateLimited is wrapped by an adapter when the storefront kept refusing
// its requests as too many after every retry the adapter makes.
var ErrRateLimited = errors.New("the storefront is rate-limiting the sync")

// ErrNameLookup is wrapped by an adapter when the host name of one of the
// storefront's servers could not be looked up: DNS on Nexorious' side did not
// answer, not the storefront.
var ErrNameLookup = errors.New("could not look up the storefront's server name")

// IncompleteLibraryError indicates that a storefront returned a library that
// cannot safely be treated as complete. Message explains how to retry.
type IncompleteLibraryError struct {
	Message string
}

func (e *IncompleteLibraryError) Error() string { return e.Message }

// CredentialsErrorFor is a credentials failure that belongs to one stored
// sign-in: Credentials is the user_sync_configs ciphertext the sync loaded.
// The worker flags credentials_error, and notifies, only while that sign-in is
// still the stored one, in the same UPDATE that sets the flag, so a reconnect
// committed while the sync ran is never marked expired by it.
type CredentialsErrorFor struct {
	Credentials *string // nil: the sync loaded no stored sign-in
	Err         error
}

func (e *CredentialsErrorFor) Error() string { return e.Err.Error() }
func (e *CredentialsErrorFor) Unwrap() error { return e.Err }
