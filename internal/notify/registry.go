// Package notify implements user/admin notification emission and delivery.
//
// A channel is a Shoutrrr URL a user typed, or a push channel: the push
// service endpoint a browser handed out. Either way, delivering to it makes the
// server connect to wherever it points. Every delivery therefore goes through a
// ShoutrrrSender or a WebPushSender, whose DestinationPolicy
// (NOTIFY_BLOCKED_DESTINATIONS) refuses blocked addresses and whose limits
// bound a send's time and how much it reads. Code that sends to a channel uses
// the Sender or PushSender it is given and never opens a connection of its own.
//
// Each event type declares in the registry the page a push of it opens (Link).
// The server's VAPID key pair is created once and shared by every instance
// (VAPIDStore).
package notify

// Scope constants for events.
const (
	ScopeUser  = "user"
	ScopeAdmin = "admin"
)

// Event type string constants. These are the single source of truth.
const (
	TypeSyncCompleted           = "sync.completed"
	TypeSyncCompletedWithErrors = "sync.completed_with_errors"
	TypeSyncFailed              = "sync.failed"
	TypeSyncRecovered           = "sync.recovered"
	TypeSyncAuthExpired         = "sync.auth_expired"
	TypeSyncNeedsReview         = "sync.needs_review"
	TypeSyncDiff                = "sync.diff"
	TypeImportCompleted         = "import.completed"
	TypeImportFailed            = "import.failed"
	TypeExportCompleted         = "export.completed"
	TypeExportFailed            = "export.failed"
	TypeWishlistTargetMet       = "wishlist.target_met"
	TypeWishlistListingGone     = "wishlist.listing_gone"
	TypeWishlistSellerStatus    = "wishlist.seller_status"
	TypeAdminBackupCompleted    = "admin.backup.completed"
	TypeAdminBackupFailed       = "admin.backup.failed"
	TypeAdminMaintCompleted     = "admin.maintenance.completed"
	TypeAdminMaintFailed        = "admin.maintenance.failed"
	TypeAdminVersionAvailable   = "admin.version.available"
)

// Event category IDs. A category's ID is stable: clients translate and filter
// by it, so it does not change when the category's display name does.
const (
	CategorySync         = "sync"
	CategoryImportExport = "import_export"
	CategoryWishlist     = "wishlist"
	CategoryBackups      = "backups"
	CategoryMaintenance  = "maintenance"
	CategoryUpdates      = "updates"
)

// categoryNames holds each category's English display name, by category ID.
var categoryNames = map[string]string{
	CategorySync:         "Sync",
	CategoryImportExport: "Import / Export",
	CategoryWishlist:     "Wishlist",
	CategoryBackups:      "Backups",
	CategoryMaintenance:  "Maintenance",
	CategoryUpdates:      "Updates",
}

// EventTypeMeta describes one event type for the registry and the settings UI.
// Category is the English display name of the category CategoryID names.
type EventTypeMeta struct {
	Type       string `json:"type"`
	Scope      string `json:"scope"`
	CategoryID string `json:"category_id"`
	Category   string `json:"category"`
	Label      string `json:"label"`
	DefaultOn  bool   `json:"default_on"`

	// link resolves the page a push notification of this type opens, from the
	// event's payload. Every entry declares one, or noLink.
	link linkFunc
}

// event declares a registry entry; its category name comes from categoryNames,
// so an ID always carries the same name. An unknown ID panics at startup.
func event(eventType, scope, categoryID, label string, defaultOn bool, link linkFunc) EventTypeMeta {
	name, ok := categoryNames[categoryID]
	if !ok {
		panic("notify: unknown event category " + categoryID)
	}
	return EventTypeMeta{Type: eventType, Scope: scope, CategoryID: categoryID, Category: name, Label: label, DefaultOn: defaultOn, link: link}
}

// registry preserves declaration order (used for stable UI ordering).
var registry = []EventTypeMeta{
	event(TypeSyncCompleted, ScopeUser, CategorySync, "Sync completed", false, jobLink),
	event(TypeSyncCompletedWithErrors, ScopeUser, CategorySync, "Sync completed with errors", true, jobLink),
	event(TypeSyncFailed, ScopeUser, CategorySync, "Sync failed", true, jobLink),
	event(TypeSyncRecovered, ScopeUser, CategorySync, "Sync working again", true, jobLink),
	event(TypeSyncAuthExpired, ScopeUser, CategorySync, "Storefront needs reconnect", true, storefrontSyncLink),
	event(TypeSyncNeedsReview, ScopeUser, CategorySync, "Sync left games unmatched", false, fixedLink(reviewPath)),
	event(TypeSyncDiff, ScopeUser, CategorySync, "Game changes digest per sync", false, jobLink),
	event(TypeImportCompleted, ScopeUser, CategoryImportExport, "Import completed", false, jobLink),
	event(TypeImportFailed, ScopeUser, CategoryImportExport, "Import failed", true, jobLink),
	event(TypeExportCompleted, ScopeUser, CategoryImportExport, "Export completed", false, jobLink),
	event(TypeExportFailed, ScopeUser, CategoryImportExport, "Export failed", true, jobLink),
	event(TypeWishlistTargetMet, ScopeUser, CategoryWishlist, "Price target met", true, fixedLink(wishlistPath)),
	event(TypeWishlistListingGone, ScopeUser, CategoryWishlist, "Listing needs attention", true, fixedLink(wishlistPath)),
	event(TypeWishlistSellerStatus, ScopeUser, CategoryWishlist, "Seller not answering", true, fixedLink(wishlistPath)),
	event(TypeAdminBackupCompleted, ScopeAdmin, CategoryBackups, "Scheduled backup completed", false, fixedLink(adminBackupsPath)),
	event(TypeAdminBackupFailed, ScopeAdmin, CategoryBackups, "Scheduled backup failed", true, fixedLink(adminBackupsPath)),
	event(TypeAdminMaintCompleted, ScopeAdmin, CategoryMaintenance, "Maintenance tasks completed", false, fixedLink(adminMaintenancePath)),
	event(TypeAdminMaintFailed, ScopeAdmin, CategoryMaintenance, "Maintenance tasks failed", true, fixedLink(adminMaintenancePath)),
	event(TypeAdminVersionAvailable, ScopeAdmin, CategoryUpdates, "New version available", true, fixedLink(changelogPath)),
}

var metaByType = func() map[string]EventTypeMeta {
	m := make(map[string]EventTypeMeta, len(registry))
	for _, e := range registry {
		m[e.Type] = e
	}
	return m
}()

// Registry returns all event types in declaration order.
func Registry() []EventTypeMeta {
	out := make([]EventTypeMeta, len(registry))
	copy(out, registry)
	return out
}

// Meta returns the metadata for a type and whether it is known.
func Meta(eventType string) (EventTypeMeta, bool) {
	m, ok := metaByType[eventType]
	return m, ok
}

// IsKnownType reports whether eventType is registered.
func IsKnownType(eventType string) bool {
	_, ok := metaByType[eventType]
	return ok
}

// IsAdminType reports whether eventType is admin-scoped. Unknown types -> false.
func IsAdminType(eventType string) bool {
	m, ok := metaByType[eventType]
	return ok && m.Scope == ScopeAdmin
}

// DefaultSubscriptions returns the event types that are on by default
// ("failures on, successes off"). Seeded on user creation and on Reset.
func DefaultSubscriptions() []string {
	var out []string
	for _, e := range registry {
		if e.DefaultOn {
			out = append(out, e.Type)
		}
	}
	return out
}
