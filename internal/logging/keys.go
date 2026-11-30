// Package logging provides the structured-logging seam: a ctx-reading slog
// handler, canonical attribute keys, an error-category enum, a logging HTTP
// round-tripper, and redaction helpers.
package logging

// Canonical slog attribute keys. Use these constants instead of string
// literals so keys never drift across call sites.
const (
	KeyRequestID      = "request_id"
	KeyJobID          = "job_id" // only ContextHandler uses it; seed the Job with WithJobID (guard_test.go)
	KeyJobItemID      = "item_id"
	KeyRiverJobID     = "river_job_id" // only this package uses it; WorkerMiddleware seeds it (guard_test.go)
	KeyJobType        = "job_type"
	KeyUserID         = "user_id" // only ContextHandler uses it; seed the user with WithUserID (guard_test.go)
	KeySource         = "source"
	KeyOperation      = "operation"
	KeyExternalGameID = "external_game_id" // the External game's own id (external_games.id); not KeyExternalID
	KeyExternalID     = "external_id"      // the External id: the storefront's id for the game (external_games.external_id); not KeyExternalGameID
	KeyDurationMS     = "duration_ms"
	KeyHost           = "host"
	KeyEndpoint       = "endpoint"
	KeyStatus         = "status"
	KeyRoute          = "route"
	KeyOutcome        = "outcome"
	KeyCategory       = "category"
	KeyErr            = "err"
	KeyStack          = "stack"
	KeyTraceID        = "trace_id"
	KeySpanID         = "span_id"
	KeyTool           = "tool"
)
