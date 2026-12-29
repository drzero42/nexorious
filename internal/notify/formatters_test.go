package notify

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestFormatSyncDiff_NamesStorefrontInTitle(t *testing.T) {
	payload, _ := json.Marshal(map[string]any{
		"storefront": "PlayStation Store",
		"added":      []map[string]any{{"title": "Bloodborne", "platforms": []string{}}},
		"removed":    []map[string]any{},
	})
	title, _, _ := Format("en", TypeSyncDiff, payload)
	if title != "PlayStation Store library changes" {
		t.Errorf("title = %q, want %q", title, "PlayStation Store library changes")
	}
}

func TestFormatSyncDiff_EmptyStorefrontFallsBackToGeneric(t *testing.T) {
	// An empty/unknown source must fall back to the generic title.
	payload, _ := json.Marshal(map[string]any{
		"added":   []map[string]any{{"title": "Tetris", "platforms": []string{}}},
		"removed": []map[string]any{},
	})
	title, _, _ := Format("en", TypeSyncDiff, payload)
	if title != "Game library changes" {
		t.Errorf("title = %q, want %q", title, "Game library changes")
	}
}

func TestFormatSyncDiff_EmptyPlatformsOmitsBrackets(t *testing.T) {
	// A game with no platforms must render without any bracket notation.
	payload, _ := json.Marshal(map[string]any{
		"added":   []map[string]any{{"title": "NoPlat", "platforms": []string{}}},
		"removed": []map[string]any{},
	})
	_, body, _ := Format("en", TypeSyncDiff, payload)
	if !strings.Contains(body, "NoPlat") {
		t.Errorf("expected body to contain 'NoPlat', got: %q", body)
	}
	if strings.Contains(body, "NoPlat []") {
		t.Errorf("expected no empty brackets for no-platform game, got: %q", body)
	}
	if strings.Contains(body, "[]") {
		t.Errorf("expected no empty brackets anywhere in body, got: %q", body)
	}
}

func TestFormatUnknownTypeIsSafe(t *testing.T) {
	title, body, _ := Format("en", "totally.unknown", json.RawMessage(`{}`))
	if title == "" || body == "" {
		t.Errorf("unknown type should yield a safe fallback, got title=%q body=%q", title, body)
	}
}

// samplePayloads holds one representative, well-formed payload per registered
// event type. Adding a new event type to the registry without adding a sample
// here fails TestFormat_AllRegisteredTypesRoundTrip.
var samplePayloads = map[string]any{
	TypeSyncCompleted:           SyncCompletedPayload{Storefront: "Steam", JobID: "j1"},
	TypeSyncCompletedWithErrors: SyncCompletedWithErrorsPayload{Storefront: "Steam", Failed: 3, JobID: "j1"},
	TypeSyncFailed:              SyncFailedPayload{Storefront: "Steam", Error: "bad token", JobID: "j1"},
	TypeSyncRecovered:           SyncRecoveredPayload{Storefront: "Steam", JobID: "j1"},
	TypeSyncAuthExpired:         SyncAuthExpiredPayload{Storefront: "Steam"},
	TypeSyncNeedsReview:         SyncNeedsReviewPayload{Storefront: "Steam", Count: 2, JobID: "j1"},
	TypeSyncDiff:                SyncDiffPayload{Storefront: "Steam", Added: []DiffGame{{Title: "Hades", Platforms: []string{"Steam"}}}, Removed: []DiffGame{{Title: "Old Game", Platforms: []string{"GOG"}}}, JobID: "j1"},
	TypeImportCompleted:         ImportCompletedPayload{JobID: "j1"},
	TypeImportFailed:            ImportFailedPayload{JobID: "j1", Failed: 2, Error: "2 item(s) failed to import"},
	TypeExportCompleted:         ExportCompletedPayload{JobID: "j1", FilePath: "/tmp/export.zip"},
	TypeExportFailed:            ExportFailedPayload{JobID: "j1", Error: "disk full"},
	TypeWishlistTargetMet: WishlistTargetMetPayload{JobID: "j1", Listings: []WishlistListing{
		{Game: "Celeste", Seller: "GOG", Price: new(int64(499)), Currency: "EUR", Discount: 75, URL: "https://gog.example/c"},
		{Game: "Hades II", Edition: "Hades II - Deluxe Edition", Seller: "Steam", Price: new(int64(123450)), Currency: "EUR", URL: "https://steam.example/h"},
	}},
	TypeWishlistListingGone:   WishlistListingGonePayload{JobID: "j1", Listings: []WishlistListing{{Game: "Hades II", Seller: "Steam", URL: "https://steam.example/h"}}},
	TypeWishlistSellerStatus:  WishlistSellerStatusPayload{Seller: "Steam", JobID: "j1"},
	TypeAdminBackupCompleted:  BackupCompletedPayload{BackupID: "b1"},
	TypeAdminBackupFailed:     BackupFailedPayload{Error: "s3 unreachable"},
	TypeAdminMaintCompleted:   MaintPayload{Action: "prune_events", Count: 5},
	TypeAdminMaintFailed:      MaintPayload{Action: "prune_events", Error: "query failed"},
	TypeAdminVersionAvailable: VersionAvailablePayload{CurrentVersion: "0.9.0", AvailableVersion: "0.10.0", ReleaseURL: "https://github.com/drzero42/nexorious/releases/tag/v0.10.0"},
}

// wantRender is the exact (title, body) each sample must produce. Locks the
// user-facing copy; intentional wording changes update this map alongside
// formatters.go. Note: this asserts render output, not which struct a Format
// case decodes into — struct identity at emit sites is enforced by the
// compiler, and a mispairing with differing JSON keys surfaces here as a
// render mismatch.
var wantRender = map[string]struct{ title, body string }{
	TypeSyncCompleted:           {"Sync completed", "Your Steam sync completed successfully."},
	TypeSyncCompletedWithErrors: {"Sync completed with errors", "Your Steam sync finished with 3 failed items."},
	TypeSyncFailed:              {"Sync failed", "Your Steam sync failed: bad token"},
	TypeSyncRecovered:           {"Sync working again", "Your Steam sync is working again."},
	TypeSyncAuthExpired:         {"Storefront needs reconnect", "Your Steam connection has expired. Open Sync settings to reconnect."},
	TypeSyncNeedsReview:         {"Games left unmatched", "Your Steam sync could not match 2 games. Match or skip them on the Sync page."},
	TypeSyncDiff:                {"Steam library changes", "Added (1):\n  + Hades [Steam]\nRemoved (1):\n  - Old Game [GOG]"},
	TypeImportCompleted:         {"Import completed", "Your import finished successfully."},
	TypeImportFailed:            {"Import failed", "Your import failed: 2 items failed to import"},
	TypeExportCompleted:         {"Export completed", "Your export is ready."},
	TypeExportFailed:            {"Export failed", "Your export failed: disk full"},
	TypeWishlistTargetMet: {"Price target met", "Celeste on GOG: 4.99 EUR (75% off)\nhttps://gog.example/c\n" +
		"Hades II (Hades II - Deluxe Edition) on Steam: 1,234.50 EUR\nhttps://steam.example/h"},
	TypeWishlistListingGone:   {"No longer sold", "Replace or remove on the game's page:\nHades II on Steam\nhttps://steam.example/h"},
	TypeWishlistSellerStatus:  {"Steam isn't answering", "Nexorious could not check your prices on Steam. You will be told when it answers again."},
	TypeAdminBackupCompleted:  {"Backup completed", "A scheduled backup completed successfully."},
	TypeAdminBackupFailed:     {"Backup failed", "A scheduled backup failed: s3 unreachable"},
	TypeAdminMaintCompleted:   {"Maintenance completed", "Maintenance task completed (prune_events)."},
	TypeAdminMaintFailed:      {"Maintenance failed", "Maintenance task failed (prune_events) - query failed."},
	TypeAdminVersionAvailable: {"New version available", "Nexorious 0.10.0 is available (you are running 0.9.0): https://github.com/drzero42/nexorious/releases/tag/v0.10.0"},
}

func TestFormat_AllRegisteredTypesRoundTrip(t *testing.T) {
	for _, et := range Registry() {
		t.Run(et.Type, func(t *testing.T) {
			sample, ok := samplePayloads[et.Type]
			if !ok {
				t.Fatalf("no sample payload for registered type %q — add one to samplePayloads", et.Type)
			}
			want, ok := wantRender[et.Type]
			if !ok {
				t.Fatalf("no expected render for registered type %q — add one to wantRender", et.Type)
			}
			raw, err := json.Marshal(sample)
			if err != nil {
				t.Fatalf("marshal sample: %v", err)
			}
			title, body, derr := Format("en", et.Type, raw)
			if derr != nil {
				t.Fatalf("decode error on well-formed payload: %v", derr)
			}
			if body == "An event occurred: "+et.Type {
				t.Fatalf("type %q fell through to the generic body", et.Type)
			}
			if title != want.title || body != want.body {
				t.Fatalf("render mismatch:\n got  title=%q body=%q\n want title=%q body=%q", title, body, want.title, want.body)
			}
		})
	}
}

func TestFormat_DecodeFailureSafeFallback(t *testing.T) {
	cases := []struct {
		name      string
		eventType string
		payload   string
		wantBody  string
	}{
		{"completed", TypeSyncCompleted, `{"storefront":123}`, "Your sync completed successfully."},
		{"with_errors", TypeSyncCompletedWithErrors, `{"failed":"oops"}`, "Your library sync finished with some failed items."},
		{"needs_review", TypeSyncNeedsReview, `{"count":"oops"}`, "Your library sync could not match some games. Match or skip them on the Sync page."},
		{"maint_completed", TypeAdminMaintCompleted, `"notobject"`, "Maintenance task completed."},
		{"sync_failed", TypeSyncFailed, `["not","an","object"]`, "Sync failed."},
		{"sync_recovered", TypeSyncRecovered, `["not","an","object"]`, "A storefront sync is working again."},
		{"sync_auth_expired", TypeSyncAuthExpired, `["not","an","object"]`, "A storefront connection has expired. Open Sync settings to reconnect."},
		{"sync_diff", TypeSyncDiff, `{"added":"nope"}`, "Your game library changed."},
		{"import_failed", TypeImportFailed, `"notobject"`, "Your import failed."},
		{"export_failed", TypeExportFailed, `"notobject"`, "Your export failed."},
		{"backup_failed", TypeAdminBackupFailed, `"notobject"`, "A scheduled backup failed."},
		{"maint_failed", TypeAdminMaintFailed, `"notobject"`, "Maintenance task failed."},
		{"version_available", TypeAdminVersionAvailable, `"notobject"`, "A newer version of Nexorious is available."},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			title, body, err := Format("en", tc.eventType, json.RawMessage(tc.payload))
			if err == nil {
				t.Fatalf("expected a decode error, got nil")
			}
			if title == "" {
				t.Fatalf("title must not be empty")
			}
			if body != tc.wantBody {
				t.Fatalf("body = %q, want %q", body, tc.wantBody)
			}
		})
	}
}
