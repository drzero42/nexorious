package storefrontadapter

import (
	"context"
	"errors"

	"github.com/drzero42/nexorious/internal/enum"
)

// ExternalGameEntry is the normalised game representation yielded by any storefront adapter.
type ExternalGameEntry struct {
	ExternalID    string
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
	// (e.g. Epic's namespace). Persisted to external_games.source_metadata; never
	// used to render store_link directly. Nil/empty for stores that need nothing.
	SourceMetadata map[string]string
	// StoreLink is the game's store link when the storefront's library names
	// it and it cannot be resolved later (itch.io's page URL). Empty for the
	// stores whose links the store-link refresh resolves; an empty one leaves
	// the stored link as it was.
	StoreLink string
}

// Adapter is the interface every storefront adapter must satisfy.
type Adapter interface {
	GetLibrary(ctx context.Context, batchSize int, onBatch func([]ExternalGameEntry) error) error
}

// ErrCredentials is returned by an adapter when credentials are invalid,
// expired, or cannot be decrypted. DispatchSyncWorker marks the job failed on this error.
var ErrCredentials = errors.New("credentials error")

// ErrSiteChanged is wrapped by an adapter that reads a storefront's website
// rather than an API, when the site answers in a shape the adapter does not
// know: the storefront changed its site, and a sync cannot work until the
// adapter is updated.
var ErrSiteChanged = errors.New("the storefront's site has changed")

// ErrRateLimited is wrapped by an adapter when the storefront kept refusing
// its requests as too many after every retry the adapter makes.
var ErrRateLimited = errors.New("the storefront is rate-limiting the sync")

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
