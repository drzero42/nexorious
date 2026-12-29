package notify

import (
	"encoding/json"
	"testing"
)

func TestRegistryHasExpectedTypes(t *testing.T) {
	want := []string{
		"sync.completed", "sync.completed_with_errors", "sync.failed", "sync.recovered",
		"sync.auth_expired", "sync.needs_review", "sync.diff",
		"import.completed", "import.failed", "export.completed", "export.failed",
		"admin.backup.completed", "admin.backup.failed",
		"admin.maintenance.completed", "admin.maintenance.failed",
		"admin.version.available",
	}
	for _, typ := range want {
		if _, ok := Meta(typ); !ok {
			t.Errorf("registry missing event type %q", typ)
		}
	}
}

func TestDefaultSubscriptionsAreFailuresOnly(t *testing.T) {
	defaults := DefaultSubscriptions()
	got := map[string]bool{}
	for _, d := range defaults {
		got[d] = true
	}
	// admin.version.available (#899) and sync.recovered (#1385, the end of a
	// failure already notified) are the deliberate non-failure exceptions.
	for _, typ := range []string{"sync.failed", "sync.recovered", "sync.auth_expired", "import.failed", "export.failed", "sync.completed_with_errors", "admin.backup.failed", "admin.maintenance.failed", "admin.version.available"} {
		if !got[typ] {
			t.Errorf("expected default-on for %q", typ)
		}
	}
	for _, typ := range []string{"sync.completed", "import.completed", "export.completed", "admin.backup.completed", "admin.maintenance.completed", "sync.needs_review", "sync.diff"} {
		if got[typ] {
			t.Errorf("expected default-off for %q", typ)
		}
	}
}

func TestIsAdminType(t *testing.T) {
	if !IsAdminType("admin.backup.failed") {
		t.Error("admin.backup.failed should be admin-scoped")
	}
	if IsAdminType("sync.failed") {
		t.Error("sync.failed should not be admin-scoped")
	}
	if IsAdminType("does.not.exist") {
		t.Error("unknown type should not be admin-scoped")
	}
}

// TestEveryEventTypeDeclaresItsLink fails on an event type that declares
// neither a link nor noLink.
func TestEveryEventTypeDeclaresItsLink(t *testing.T) {
	for _, m := range Registry() {
		if m.link == nil {
			t.Errorf("event type %q declares no link; give it one or noLink", m.Type)
		}
	}
}

func TestLink(t *testing.T) {
	job := `{"job_id":"j-1","storefront":"steam"}`
	cases := []struct {
		eventType, payload, want string
	}{
		{TypeSyncCompleted, job, "/jobs/j-1"},
		{TypeSyncCompletedWithErrors, job, "/jobs/j-1"},
		{TypeSyncFailed, job, "/jobs/j-1"},
		{TypeSyncRecovered, job, "/jobs/j-1"},
		{TypeSyncDiff, job, "/jobs/j-1"},
		{TypeImportCompleted, `{"job_id":"j-2"}`, "/jobs/j-2"},
		{TypeImportFailed, `{"job_id":"j-2"}`, "/jobs/j-2"},
		{TypeExportCompleted, `{"job_id":"j-3"}`, "/jobs/j-3"},
		{TypeExportFailed, `{"job_id":"j-3"}`, "/jobs/j-3"},
		{TypeSyncNeedsReview, job, "/review"},
		{TypeSyncAuthExpired, `{"storefront":"epic-games-store"}`, "/sync/epic-games-store"},
		{TypeWishlistTargetMet, `{"listings":[]}`, "/wishlist"},
		{TypeWishlistListingGone, `{"listings":[]}`, "/wishlist"},
		{TypeWishlistSellerStatus, `{"seller":"GOG"}`, "/wishlist"},
		{TypeAdminBackupCompleted, `{"backup_id":"b"}`, "/admin/backups"},
		{TypeAdminBackupFailed, `{"error":"x"}`, "/admin/backups"},
		{TypeAdminMaintCompleted, `{"action":"x"}`, "/admin/maintenance"},
		{TypeAdminMaintFailed, `{"action":"x"}`, "/admin/maintenance"},
		{TypeAdminVersionAvailable, `{}`, "/dashboard?changelog=1"},
		// A payload that lacks what the link needs, or does not decode, links
		// to the dashboard; so does an unknown type.
		{TypeSyncFailed, `{}`, "/dashboard"},
		{TypeSyncAuthExpired, `not json`, "/dashboard"},
		{"does.not.exist", job, "/dashboard"},
		// A path segment from the payload is escaped.
		{TypeSyncCompleted, `{"job_id":"a/../b"}`, "/jobs/a%2F..%2Fb"},
	}
	for _, c := range cases {
		if got := Link(c.eventType, json.RawMessage(c.payload)); got != c.want {
			t.Errorf("Link(%s, %s) = %q, want %q", c.eventType, c.payload, got, c.want)
		}
	}
}
