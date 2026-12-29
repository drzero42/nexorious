package tasks_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"testing"

	"github.com/google/uuid"

	"github.com/drzero42/nexorious/internal/db/models"
	"github.com/drzero42/nexorious/internal/joblifecycle"
	"github.com/drzero42/nexorious/internal/logging"
)

// logFields returns the job_id and user_id a line logged with ctx carries
// ("" when absent).
func logFields(t *testing.T, ctx context.Context) (jobID, userID string) {
	t.Helper()
	var buf bytes.Buffer
	slog.New(logging.NewContextHandler(slog.NewJSONHandler(&buf, nil))).InfoContext(ctx, "probe")
	var line map[string]any
	if err := json.Unmarshal(buf.Bytes(), &line); err != nil {
		t.Fatalf("parse log line %q: %v", buf.String(), err)
	}
	jobID, _ = line["job_id"].(string)
	userID, _ = line["user_id"].(string)
	return jobID, userID
}

// Which lines of a registered Job kind name a user (#1548). The Job is owned by
// one user and its item belongs to another, as for an all-users store-link
// refresh owned by an admin: a line that names a user must name the right one,
// and the metadata refresh must never label shared work as its owner's.
func TestJobKindLogLinesNameTheirUser(t *testing.T) {
	cases := []struct {
		name          string
		jobType       string
		source        string
		dispatch      bool // the kind has a dispatch to start
		items         bool // the kind has items
		jobNamesOwner bool // Job lines carry the Job's user
		itemNamesUser bool // item lines carry the item's user
	}{
		{"sync", models.JobTypeSync, models.JobSourceSteam, true, true, true, true},
		{"nexorious import", models.JobTypeImport, models.JobSourceNexorious, false, true, true, true},
		{"generic import", models.JobTypeImport, models.JobSourceSteam, false, true, true, true},
		{"export", models.JobTypeExport, models.JobSourceNexorious, true, false, true, false},
		{"store-link refresh", models.JobTypeStoreLinkRefresh, models.JobSourceSystem, true, true, false, true},
		{"price check", models.JobTypePriceCheck, models.JobSourceSystem, false, true, true, true},
		{"track all", models.JobTypeTrackAllPrices, models.JobSourceManual, false, true, true, true},
		{"metadata refresh", models.JobTypeMetadataRefresh, models.JobSourceSystem, true, true, false, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			truncateAllTables(t)
			ctx := context.Background()
			lc := newTestLC(t)
			owner, itemUser := uuid.NewString(), uuid.NewString()
			insertTestUser(t, testDB, owner)
			insertTestUser(t, testDB, itemUser)
			nj := joblifecycle.NewJob{UserID: owner, JobType: tc.jobType, Source: tc.source, Priority: models.JobPriorityLow}

			if tc.dispatch {
				c, err := lc.CreateWithDispatch(ctx, nj)
				if err != nil || !c.Created {
					t.Fatalf("create with dispatch: %+v %v", c, err)
				}
				dctx, _, err := lc.StartDispatch(ctx, c.JobID, dispatchOwner(t, c.JobID))
				if err != nil {
					t.Fatalf("start dispatch: %v", err)
				}
				wantUser := ""
				if tc.jobNamesOwner {
					wantUser = owner
				}
				if j, u := logFields(t, dctx); j != c.JobID || u != wantUser {
					t.Errorf("dispatch line: job_id=%q user_id=%q, want %q %q", j, u, c.JobID, wantUser)
				}
				// The refused start (the dispatch is not this River job's)
				// still names the Job.
				rctx, _, err := lc.StartDispatch(ctx, c.JobID, -1)
				if !joblifecycle.IsRefusal(err) {
					t.Fatalf("start by another river job: %v, want a refusal", err)
				}
				if j, u := logFields(t, rctx); j != c.JobID || u != "" {
					t.Errorf("refused dispatch line: job_id=%q user_id=%q, want %q and none", j, u, c.JobID)
				}
				truncateAllTables(t)
				insertTestUser(t, testDB, owner)
				insertTestUser(t, testDB, itemUser)
			}

			if tc.items {
				c, err := lc.CreateWithItems(ctx, nj, []joblifecycle.NewItem{{UserID: itemUser, ItemKey: "k", SourceTitle: "t"}}, nil)
				if err != nil || !c.Created {
					t.Fatalf("create with items: %+v %v", c, err)
				}
				var itemID string
				if err := testDB.NewRaw(`SELECT id FROM job_items WHERE job_id = ?`, c.JobID).Scan(ctx, &itemID); err != nil {
					t.Fatal(err)
				}
				ictx, err := lc.Owns(ctx, itemID, itemOwner(t, itemID))
				if err != nil {
					t.Fatalf("owns: %v", err)
				}
				wantUser := ""
				if tc.itemNamesUser {
					wantUser = itemUser
				}
				if j, u := logFields(t, ictx); j != c.JobID || u != wantUser {
					t.Errorf("item line: job_id=%q user_id=%q, want %q %q", j, u, c.JobID, wantUser)
				}
			}
		})
	}
}
