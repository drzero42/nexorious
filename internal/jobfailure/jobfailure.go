// Package jobfailure declares the job and item failures the SPA shows in the
// user's language. A failure is a Reason: its English message, stored as
// error_message for nexctl, MCP and bug reports, and, when its cause is
// known, a Code and params stored next to it (internal/joblifecycle writes
// them). The SPA shows the text its errors catalog holds for the code
// (ui/frontend/src/i18n/locales/<lang>/errors.json), and the message for a
// failure without one. A failure notification carries the code and params
// too, and internal/notify renders the reason from its own catalogs, whose
// text for a code is written for the notification sentence and need not match
// the SPA's. Every code has a text in both.
//
// A failure gets a code only when its cause is known and the user can act on
// it or understand it. A message that reports a bug, and the raw text of an
// error, get none (Raw): they stay English, as they are what goes into a bug
// report.
//
// A fixed message is declared here together with its code, so the two cannot
// drift apart; a coded failure whose text is an error's is made with the
// code's Of. A Code is declared only with define, in this package's non-test
// code. A failure code may share its id, and so its catalog text, with an API
// error code (internal/apierror) that means the same thing.
//
// This package imports nothing of the app's but internal/apierror, so
// internal/joblifecycle, internal/restoremarker, the workers and
// internal/notify can all import it.
package jobfailure

import (
	"fmt"
	"slices"

	"github.com/drzero42/nexorious/internal/apierror"
)

// Code is one kind of job or item failure: the stable id the SPA looks up.
// The zero Code means a failure without a code.
type Code struct {
	id string
}

// ID is the code as the jobs API returns it; "" for the zero Code.
func (c Code) ID() string { return c.id }

// IsZero reports whether c is the zero Code.
func (c Code) IsZero() bool { return c.id == "" }

// Of is a failure with this code whose English message is msg, typically an
// error's text.
func (c Code) Of(msg string) Reason { return Reason{Message: msg, Code: c} }

var registry []string

func define(id string) Code {
	registry = append(registry, id)
	return Code{id: id}
}

// fixed declares a fixed failure message with its code.
func fixed(id, msg string) Reason { return define(id).Of(msg) }

// Reason is a failure: its English message and, for a known cause, its code
// and the params the code's text is filled with.
type Reason struct {
	Message string
	Code    Code
	Params  map[string]any
}

// Raw is a failure without a code: msg is shown as it is.
func Raw(msg string) Reason { return Reason{Message: msg} }

// Codes whose failure text is an error's text, made with Of.
var (
	// Steam's incomplete-library hint only: another storefront's incomplete
	// library is not shown with Steam's text.
	SteamLibraryIncomplete = define("steam_library_incomplete")
	// storefrontadapter.ErrSiteChanged in a Humble Bundle sync: Humble
	// changed its site, and the sync cannot work until Nexorious is updated.
	HumbleSiteChanged = define("humble_site_changed")
	// storefrontadapter.ErrRateLimited in a Humble Bundle sync: Humble kept
	// rate-limiting the sync for as long as it waits.
	HumbleRateLimited = define("humble_rate_limited")
	// storefrontadapter.ErrSiteChanged in a Nintendo eShop sync: Nintendo no
	// longer accepts the API key Nexorious ships for its card list (error
	// 5202), and the sync cannot work until Nexorious is updated.
	NintendoAPIKeyChanged = define("nintendo_api_key_changed")
	// storefrontadapter.ErrRateLimited in an Epic Games Store sync: Epic kept
	// rate-limiting the sync for as long as it waits.
	EpicRateLimited = define("epic_rate_limited")
	// storefrontadapter.ErrNameLookup in an Epic Games Store sync: DNS did not
	// answer for one of Epic's servers, or refused to.
	EpicNameLookup = define("epic_name_lookup_failed")
	// The same two in an Amazon Games sync.
	AmazonRateLimited = define("amazon_rate_limited")
	AmazonNameLookup  = define("amazon_name_lookup_failed")
	// externalgame.ErrNotFound in the sync's library write.
	ExternalGameRemoved = define("external_game_removed")
	// The game row was removed while its metadata was refreshed.
	GameRemoved = define("game_removed")
	// igdb.ErrGameNotFound in a metadata refresh.
	IGDBGameNotFound = define("igdb_game_removed")
	// igdb.ErrTwitchCredentialsRejected in a metadata refresh.
	IGDBCredentialsRejected = define("igdb_auth_failed")
	// igdb.ErrIGDBNotConfigured, and the fixed IGDB-not-configured failures.
	IGDBNotConfigured = define(apierror.IGDBNotConfigured.ID())
)

// The fixed failure messages.
var (
	SyncConfigMissing = fixed("sync_config_missing", "no sync config found")
	// storefront.ErrNoHandedOverLibrary: a sync of a storefront with no
	// Connection (Battle.net) found no handed-over library waiting for it.
	HandedOverLibraryMissing = fixed("handed_over_library_missing", "the library handed over for this sync is gone; hand it over again")
	// Its code is compared in SQL (internal/storefront's outage rule), and
	// migration 20261204000001 gave it to older Jobs: the id must not change.
	StorefrontCredentialsRejected = fixed("storefront_credentials_rejected", "credentials error")
	// The sync item's game is gone; the same text as externalgame.ErrNotFound.
	ExternalGameNotFound = ExternalGameRemoved.Of("external game not found")

	IGDBNotConfiguredItem     = IGDBNotConfigured.Of("igdb_not_configured")
	IGDBNotConfiguredDispatch = IGDBNotConfigured.Of("IGDB is not configured")

	// Recovery's generic failures (internal/joblifecycle/recovery.go): the
	// real error, when there was one, is in the River job's errors.
	ItemGaveUp      = fixed("job_item_gave_up", "the worker gave up after its last attempt")
	ItemNoResult    = fixed("job_item_no_result", "the worker stopped without a result")
	DispatchGaveUp  = fixed("job_dispatch_gave_up", "interrupted: the dispatch gave up after its last attempt")
	DispatchNotDone = fixed("job_dispatch_not_done", "interrupted: the dispatch stopped before it was done")
	DispatchLost    = fixed("job_interrupted", "interrupted; start it again")
	// The import kinds' lost dispatch: its upload cannot be read again.
	ImportUploadLost = fixed("import_upload_lost", "interrupted while the upload was being read; start the import again")
	// Every Job that was active when a backup was restored.
	InterruptedByRestore = fixed("interrupted_by_restore", "interrupted by a restore")
)

// SellerNoAnswer is the code of SellerDidNotAnswer.
var SellerNoAnswer = define("seller_no_answer")

// SellerDidNotAnswer is a Price check's item whose Seller (its display name)
// did not answer, as cause says.
func SellerDidNotAnswer(seller string, cause error) Reason {
	return Reason{
		Message: fmt.Sprintf("%s: %v", seller, cause),
		Code:    SellerNoAnswer,
		Params:  map[string]any{"seller": seller},
	}
}

var emptyLibraryFetch = define("empty_library_fetch")

// EmptyLibrary is the sync's refusal of an empty fetch while known games of
// the storefront are available; the param count lets the catalogs pluralise.
func EmptyLibrary(known int64) Reason {
	return Reason{
		Message: fmt.Sprintf("the storefront returned an empty library while %d games are known; nothing was marked removed. "+
			"If the library really is empty, reset this storefront's sync data or disconnect it.", known),
		Code:   emptyLibraryFetch,
		Params: map[string]any{"count": known},
	}
}

// Codes returns the distinct failure code ids, sorted.
func Codes() []string {
	ids := slices.Clone(registry)
	slices.Sort(ids)
	return slices.Compact(ids)
}
