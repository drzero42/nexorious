// Package jobfailure declares the codes of the job and item failures the SPA
// shows in the user's language. A failure with a known cause is recorded with
// its Code and params next to its English error_message
// (internal/joblifecycle stores them); the SPA shows the text its errors
// catalog holds for the code (ui/frontend/src/i18n/locales/<lang>/errors.json),
// and the English message for a failure without one. nexctl and MCP read the
// message.
//
// A failure gets a code only when its cause is known and the user can act on
// it or understand it. A message that reports a bug, and the raw text of an
// error, get none: they stay English, as they are what goes into a bug
// report.
//
// A Code is declared only with define, in this package's non-test code. A
// failure code may share its id, and so its catalog text, with an API error
// code (internal/apierror) that means the same thing.
//
// This package imports nothing of the app's but internal/apierror, so
// internal/joblifecycle, internal/restoremarker, the workers and
// internal/notify can all import it.
package jobfailure

import (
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

var registry []string

func define(id string) Code {
	registry = append(registry, id)
	return Code{id: id}
}

// The failure codes. The comment of each names the English message it is
// recorded with.
var (
	// "no sync config found".
	SyncConfigMissing = define("sync_config_missing")
	// "credentials error": the storefront rejected the stored sign-in.
	StorefrontCredentialsRejected = define("storefront_credentials_rejected")
	// "incomplete library from Steam; …": Steam's own hint only.
	SteamLibraryIncomplete = define("steam_library_incomplete")
	// The empty-library guard's message; param count, the known games.
	EmptyLibraryFetch = define("empty_library_fetch")
	// "external game not found": the external game was removed while the
	// sync ran.
	ExternalGameRemoved = define("external_game_removed")
	// "game no longer exists": the game was removed while its metadata was
	// refreshed.
	GameRemoved = define("game_removed")
	// "game not found in IGDB".
	IGDBGameNotFound = define("igdb_game_not_found")
	// "IGDB credentials rejected".
	IGDBCredentialsRejected = define("igdb_auth_failed")
	// "igdb_not_configured", "IGDB is not configured" and the text of
	// igdb.ErrIGDBNotConfigured.
	IGDBNotConfigured = define(apierror.IGDBNotConfigured.ID())

	// The recovery messages (internal/joblifecycle/recovery.go).
	ItemGaveUp           = define("job_item_gave_up")
	ItemNoResult         = define("job_item_no_result")
	DispatchGaveUp       = define("job_dispatch_gave_up")
	DispatchNotDone      = define("job_dispatch_not_done")
	DispatchLost         = define("job_interrupted")
	ImportUploadLost     = define("import_upload_lost")
	InterruptedByRestore = define("interrupted_by_restore")
)

// Codes returns the distinct failure code ids, sorted.
func Codes() []string {
	ids := slices.Clone(registry)
	slices.Sort(ids)
	return slices.Compact(ids)
}

// Reason is a failure's code and the params its text is filled with. The
// zero Reason is a failure without a code.
type Reason struct {
	Code   Code
	Params map[string]any
}

// Of is the Reason for a code without params.
func Of(c Code) Reason { return Reason{Code: c} }
