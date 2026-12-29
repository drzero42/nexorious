package notify

import (
	"encoding/json"
	"net/url"
)

// The SPA pages a push notification opens. They are paths on the server the
// notification came from; the service worker resolves them against its origin.
const (
	dashboardPath        = "/dashboard"
	reviewPath           = "/review"
	wishlistPath         = "/wishlist"
	adminBackupsPath     = "/admin/backups"
	adminMaintenancePath = "/admin/maintenance"
	// changelogPath opens the in-app changelog over the dashboard: the SPA reads
	// the parameter with isChangelogLink (ui/frontend/src/components/navigation/whats-new-link.ts).
	changelogPath = "/dashboard?changelog=1"
	// TestNotificationLink is the page a test notification opens: the
	// notification settings on the Profile page.
	TestNotificationLink = "/profile#notifications"
)

// linkFunc resolves an event's link from its payload.
type linkFunc func(payload json.RawMessage) string

// linkFields are the payload fields a link is built from.
type linkFields struct {
	JobID      string `json:"job_id"`
	Storefront string `json:"storefront"`
}

func decodeLinkFields(payload json.RawMessage) linkFields {
	var f linkFields
	if err := json.Unmarshal(payload, &f); err != nil {
		return linkFields{}
	}
	return f
}

// noLink is the link an event type declares when it has no page of its own;
// its pushes open the dashboard.
func noLink(json.RawMessage) string { return dashboardPath }

// fixedLink links every event of a type to path.
func fixedLink(path string) linkFunc {
	return func(json.RawMessage) string { return path }
}

// jobLink links to the page of the Job the payload's job_id names.
func jobLink(payload json.RawMessage) string {
	if id := decodeLinkFields(payload).JobID; id != "" {
		return "/jobs/" + url.PathEscape(id)
	}
	return noLink(payload)
}

// storefrontSyncLink links to the Sync page of the payload's storefront.
func storefrontSyncLink(payload json.RawMessage) string {
	if s := decodeLinkFields(payload).Storefront; s != "" {
		return "/sync/" + url.PathEscape(s)
	}
	return noLink(payload)
}

// Link returns the page a push notification of eventType opens, resolved from
// the event's payload: a path on this server. An unknown type, or a payload
// without what the type's link needs, links to the dashboard.
func Link(eventType string, payload json.RawMessage) string {
	m, ok := metaByType[eventType]
	if !ok || m.link == nil {
		return noLink(payload)
	}
	return m.link(payload)
}
