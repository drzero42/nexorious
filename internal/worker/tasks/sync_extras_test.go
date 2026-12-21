package tasks_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/drzero42/nexorious/internal/dlcimport"
	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/externalgame/egtest"
	"github.com/drzero42/nexorious/internal/jobdiff/jdtest"
	"github.com/drzero42/nexorious/internal/services/storefrontadapter"
	"github.com/drzero42/nexorious/internal/worker/tasks"
)

// fakeExtraAdapter is a storefront that also lists Owned extras.
type fakeExtraAdapter struct {
	fakeStorefrontAdapter
	extras    []storefrontadapter.OwnedExtra
	extrasErr error
}

func (f *fakeExtraAdapter) GetOwnedExtras(context.Context) ([]storefrontadapter.OwnedExtra, error) {
	return f.extras, f.extrasErr
}

// psnSyncFixture is a PlayStation Store sync Job of a new user, with an
// imported DLC still listed (EP-KEPT) and one no longer listed (EP-GONE).
func psnSyncFixture(t *testing.T) (userID, jobID string) {
	t.Helper()
	ctx := context.Background()
	userID, jobID = uuid.NewString(), uuid.NewString()
	insertTestUser(t, testDB, userID)
	if _, err := testDB.ExecContext(ctx,
		`INSERT INTO jobs (id, user_id, job_type, source, status, priority, total_items) VALUES (?, ?, 'sync', 'playstation-store', 'pending', 'low', 0)`,
		jobID, userID); err != nil {
		t.Fatal(err)
	}
	if _, err := testDB.ExecContext(ctx,
		`INSERT INTO user_sync_configs (id, user_id, storefront, frequency) VALUES (?, ?, 'playstation-store', 'daily')`,
		uuid.NewString(), userID); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"EP-KEPT", "EP-GONE"} {
		egtest.Insert(t, testDB, egtest.Game{UserID: userID, Storefront: "playstation-store", ExternalID: id,
			Title: "DLC " + id, Platforms: []string{"playstation-5"}})
	}
	return userID, jobID
}

var psnGames = [][]tasks.ExternalGameEntry{{
	{ExternalID: "PPSA01463_00", Title: "Borderlands 3", Platforms: []string{"playstation-5"}, OwnershipStatus: "owned"},
}}

func dlcCheckParents(t *testing.T, userID string) []string {
	t.Helper()
	var parents []string
	if err := testDB.NewRaw(
		`SELECT args->>'parent_external_id' FROM river_job WHERE kind = 'dlc_import_check' AND args->>'user_id' = ? ORDER BY 1`, userID,
	).Scan(context.Background(), &parents); err != nil {
		t.Fatal(err)
	}
	return parents
}

func removedTitles(t *testing.T, jobID string) []string {
	t.Helper()
	var titles []string
	for _, l := range jdtest.Lines(t, testDB, jobID, enum.ChangeRemoved) {
		titles = append(titles, l.Title)
	}
	slices.Sort(titles)
	return titles
}

func TestDispatchSync_StoresOwnedExtrasAndQueuesTheirChecks(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()
	userID, jobID := psnSyncFixture(t)
	adapter := &fakeExtraAdapter{
		fakeStorefrontAdapter: fakeStorefrontAdapter{batches: psnGames},
		extras: []storefrontadapter.OwnedExtra{
			{ExternalID: "EP-KEPT", Title: "DLC EP-KEPT", Platforms: []string{"playstation-5"},
				ParentExternalID: "PPSA01463_00", ParentTitle: "Borderlands 3"},
			{ExternalID: "EP-NEW", Title: "Coiled Captors", Platforms: []string{"playstation-4"},
				ParentExternalID: "CUSA23767_00", ParentTitle: "Tiny Tina's Wonderlands"},
		},
	}
	w := &tasks.DispatchSyncWorker{DB: testDB, Adapter: adapterFactory(adapter), LC: newTestLC(t)}
	if err := w.Work(ctx, syncDispatchJob(t, tasks.DispatchSyncArgs{JobID: jobID, UserID: userID, Storefront: "playstation-store"})); err != nil {
		t.Fatalf("dispatch: %v", err)
	}

	stored, err := dlcimport.StoredIDs(ctx, testDB, userID, "playstation-store")
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(stored)
	if want := []string{"EP-KEPT", "EP-NEW"}; !reflect.DeepEqual(stored, want) {
		t.Errorf("stored owned extras = %v, want %v", stored, want)
	}
	// An imported DLC no longer owned is removed as a game is; one still owned
	// is not, though it is no game of the library fetch.
	if got, want := removedTitles(t, jobID), []string{"DLC EP-GONE"}; !reflect.DeepEqual(got, want) {
		t.Errorf("removed = %v, want %v", got, want)
	}
	// Every parent is checked, the one owned on disc too.
	if got, want := dlcCheckParents(t, userID), []string{"CUSA23767_00", "PPSA01463_00"}; !reflect.DeepEqual(got, want) {
		t.Errorf("DLC checks queued for %v, want %v", got, want)
	}
}

// A failed read of the Owned extras changes nothing of them: the stored list
// stays, and no imported DLC is removed for being missing from it.
func TestDispatchSync_OwnedExtrasFailureRemovesNothing(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()
	userID, jobID := psnSyncFixture(t)
	if err := dlcimport.Store(ctx, testDB, userID, "playstation-store", []storefrontadapter.OwnedExtra{
		{ExternalID: "EP-KEPT", Title: "DLC EP-KEPT", Platforms: []string{"playstation-5"},
			ParentExternalID: "PPSA01463_00", ParentTitle: "Borderlands 3"},
	}); err != nil {
		t.Fatal(err)
	}
	adapter := &fakeExtraAdapter{
		fakeStorefrontAdapter: fakeStorefrontAdapter{batches: psnGames},
		extrasErr:             errors.New("psn: entitlements HTTP 503"),
	}
	w := &tasks.DispatchSyncWorker{DB: testDB, Adapter: adapterFactory(adapter), LC: newTestLC(t)}
	if err := w.Work(ctx, syncDispatchJob(t, tasks.DispatchSyncArgs{JobID: jobID, UserID: userID, Storefront: "playstation-store"})); err != nil {
		t.Fatalf("dispatch: %v", err)
	}

	stored, err := dlcimport.StoredIDs(ctx, testDB, userID, "playstation-store")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"EP-KEPT"}; !reflect.DeepEqual(stored, want) {
		t.Errorf("stored owned extras = %v, want %v", stored, want)
	}
	// EP-GONE was never in the stored list: the sweep removes it as before.
	if got, want := removedTitles(t, jobID), []string{"DLC EP-GONE"}; !reflect.DeepEqual(got, want) {
		t.Errorf("removed = %v, want %v", got, want)
	}
}
