package notify

// Typed event payloads — the single source of truth for the emit↔format
// contract. Every emit site constructs one of these; Format decodes into the
// same type. A renamed field or changed type therefore moves both sides
// together and cannot compile out of sync.

// DiffGame is one entry in a sync.diff payload.
type DiffGame struct {
	Title     string   `json:"title"`
	Platforms []string `json:"platforms"`
}

type SyncCompletedPayload struct {
	Storefront string `json:"storefront"`
	JobID      string `json:"job_id"`
}

type SyncCompletedWithErrorsPayload struct {
	Storefront string `json:"storefront"`
	Failed     int    `json:"failed"`
	JobID      string `json:"job_id"`
}

// SyncFailedPayload carries the failure the sync Job stored: its English
// Error, and for a known cause its failure code (internal/jobfailure) and the
// params the code's text is filled with. Format renders the reason from the
// code; an event without one, or with a code the catalogs lack, renders Error.
type SyncFailedPayload struct {
	Storefront string         `json:"storefront"`
	Error      string         `json:"error"`
	Code       string         `json:"code,omitempty"`
	Params     map[string]any `json:"params,omitempty"`
	JobID      string         `json:"job_id"`
}

// SyncRecoveredPayload carries the storefront whose sync works again after an
// outage that sent sync.failed.
type SyncRecoveredPayload struct {
	Storefront string `json:"storefront"`
	JobID      string `json:"job_id"`
}

// SyncAuthExpiredPayload carries the storefront whose credentials expired. No
// error string: it is always "credentials error", which is not useful to the
// user — the actionable message is "go reconnect this storefront".
type SyncAuthExpiredPayload struct {
	Storefront string `json:"storefront"`
}

type SyncNeedsReviewPayload struct {
	Storefront string `json:"storefront"`
	Count      int    `json:"count"`
	JobID      string `json:"job_id"`
}

type SyncDiffPayload struct {
	// Storefront is the storefront's human-readable display name (e.g. "Steam",
	// "PlayStation Store"), resolved from the storefronts reference table at
	// emit time — unlike the other sync payloads, which carry the raw source
	// slug. Empty when the source is unknown; Format then falls back to the
	// generic "Game library changes" title.
	Storefront string     `json:"storefront"`
	Added      []DiffGame `json:"added"`
	Removed    []DiffGame `json:"removed"`
	JobID      string     `json:"job_id"`
}

type ImportCompletedPayload struct {
	JobID string `json:"job_id"`
}

// ImportFailedPayload is a failed import (Error, and Code and Params as in
// SyncFailedPayload), or a completed one with Failed items that failed. Error
// stays English in both: the Activity page shows the raw payload.
type ImportFailedPayload struct {
	JobID  string         `json:"job_id"`
	Failed int            `json:"failed"`
	Error  string         `json:"error"`
	Code   string         `json:"code,omitempty"`
	Params map[string]any `json:"params,omitempty"`
}

type ExportCompletedPayload struct {
	JobID    string `json:"job_id"`
	FilePath string `json:"file_path"`
}

// ExportFailedPayload carries the failure as SyncFailedPayload does.
type ExportFailedPayload struct {
	JobID  string         `json:"job_id"`
	Error  string         `json:"error"`
	Code   string         `json:"code,omitempty"`
	Params map[string]any `json:"params,omitempty"`
}

// WishlistListing is one Listing of a wishlisted game in an event's payload.
type WishlistListing struct {
	Game string `json:"game"`
	// Edition is the product's title, empty when it is only the game's.
	Edition string `json:"edition,omitempty"`
	// Seller is the Seller's display name.
	Seller string `json:"seller"`
	Free   bool   `json:"free,omitempty"`
	// Price is in hundredths of Currency, whatever its decimals.
	Price    *int64 `json:"price,omitempty"`
	Currency string `json:"currency,omitempty"`
	Discount int    `json:"discount,omitempty"`
	URL      string `json:"url,omitempty"`
}

// WishlistTargetMetPayload has every Listing one Price check, or one Track
// all, found on target.
type WishlistTargetMetPayload struct {
	Listings []WishlistListing `json:"listings"`
	JobID    string            `json:"job_id"`
}

// WishlistListingGonePayload has every Listing one Price check found Gone.
type WishlistListingGonePayload struct {
	Listings []WishlistListing `json:"listings"`
	JobID    string            `json:"job_id"`
}

// WishlistSellerStatusPayload: a Seller (its display name) stopped answering
// the user's Price checks, or answers again.
type WishlistSellerStatusPayload struct {
	Seller    string `json:"seller"`
	Answering bool   `json:"answering"`
	JobID     string `json:"job_id"`
}

type BackupCompletedPayload struct {
	BackupID string `json:"backup_id"`
}

type BackupFailedPayload struct {
	Error string `json:"error"`
}

// MaintPayload is shared by admin.maintenance.completed and
// admin.maintenance.failed. The numeric fields are a union over what the
// maintenance jobs report (prune/metadata → count; orphaned-items →
// rescued+failed; stale-jobs → count); all optional. Format renders only
// Action and the failure: Error, or Code and Params as in SyncFailedPayload.
type MaintPayload struct {
	Action  string         `json:"action"`
	Error   string         `json:"error,omitempty"`
	Code    string         `json:"code,omitempty"`
	Params  map[string]any `json:"params,omitempty"`
	Count   int            `json:"count,omitempty"`
	Rescued int            `json:"rescued,omitempty"`
	Failed  int            `json:"failed,omitempty"`
}

// VersionAvailablePayload announces that a newer release than the running
// build is available on GitHub.
type VersionAvailablePayload struct {
	CurrentVersion   string `json:"current_version"`
	AvailableVersion string `json:"available_version"`
	ReleaseURL       string `json:"release_url"`
}
