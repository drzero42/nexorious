package tasks_test

import (
	"context"
	"testing"
	"time"

	"github.com/drzero42/nexorious/internal/db/models"
	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/importer"
	"github.com/drzero42/nexorious/internal/joblifecycle"
	"github.com/drzero42/nexorious/internal/services/importmodel"
)

// The per-field rules every Import source shares (#1853), each run against a
// Nexorious export and against a CSV upload, through the shared import Job
// kind.

// genericMapping is a CSV Mapping with an IGDB id, platform, storefront and
// rating column.
const genericMapping = `{"columns":{"title":"title","igdb_id":"igdb_id","platform":"platform","storefront":"storefront","rating":"rating"},"rating_scale":5}`

// importUpload maps an uploaded file as its upload handler does, creates the
// import Job and works every game item through match and finalize. It
// returns the game item ids, in file order.
func importUpload(t *testing.T, lc *joblifecycle.Module, userID, source string, body string) []string {
	t.Helper()
	ctx := context.Background()
	now := time.Now().UTC()
	var items []joblifecycle.NewItem
	var total int
	switch source {
	case models.JobSourceNexorious:
		u, err := importer.ReadExport([]byte(body))
		if err != nil {
			t.Fatalf("read export: %v", err)
		}
		games, _ := importer.ExportGames(ctx, u)
		total = len(games)
		if items, err = importer.ExportItems(userID, u, games, now); err != nil {
			t.Fatal(err)
		}
	case models.JobSourceCSV:
		games, _, err := importer.ParseCSV([]byte(body), "", genericMapping)
		if err != nil {
			t.Fatalf("parse csv: %v", err)
		}
		total = len(games)
		if items, err = importer.GameItems(userID, games, now); err != nil {
			t.Fatal(err)
		}
	default:
		t.Fatalf("unknown source %s", source)
	}
	c, err := lc.CreateWithItems(ctx, joblifecycle.NewJob{
		UserID: userID, JobType: models.JobTypeImport, Source: source,
		Priority: models.JobPriorityHigh, TotalItems: total,
	}, items, nil)
	if err != nil || !c.Created {
		t.Fatalf("create import: %+v %v", c, err)
	}
	var ids []string
	if err := importer.GameItemsOnly(testDB.NewSelect().TableExpr("job_items").Column("id").
		Where("job_id = ?", c.JobID)).OrderExpr("created_at").Scan(ctx, &ids); err != nil {
		t.Fatal(err)
	}
	for _, id := range ids {
		if err := workImportItem(t, lc, id); err != nil {
			t.Fatalf("work item: %v", err)
		}
	}
	return ids
}

func exportFile(games string) string {
	return `{"format":"nexorious-library","version":"2.1","games":[` + games + `]}`
}

type importedCopy struct {
	Platform        string               `bun:"platform"`
	Storefront      *string              `bun:"storefront"`
	OwnershipStatus enum.OwnershipStatus `bun:"ownership_status"`
}

// importedCopies returns the user's Copies of a game, by platform then
// storefront; nil when the game is not in the library.
func importedCopies(t *testing.T, userID string, gameID int32) (bool, []importedCopy) {
	t.Helper()
	var ugID string
	err := testDB.NewRaw(`SELECT id FROM user_games WHERE user_id = ? AND game_id = ?`, userID, gameID).Scan(context.Background(), &ugID)
	if err != nil {
		return false, nil
	}
	var cs []importedCopy
	if err := testDB.NewRaw(`SELECT platform, storefront, ownership_status FROM user_game_platforms WHERE user_game_id = ? ORDER BY platform, storefront`, ugID).
		Scan(context.Background(), &cs); err != nil {
		t.Fatal(err)
	}
	return true, cs
}

func TestImportRule_UnknownPlatformLeavesTheCopyOut(t *testing.T) {
	files := map[string]string{
		models.JobSourceNexorious: exportFile(`{"igdb_id":42,"title":"G","platforms":[{"platform":"no-such-platform"},{"platform":"pc-windows"}]}`),
		models.JobSourceCSV:       "title,igdb_id,platform\nG,42,no-such-platform\nG,42,pc-windows\n",
	}
	for source, body := range files {
		t.Run(source, func(t *testing.T) {
			userID := importUser(t)
			insertGame(t, 42, "G")
			ids := importUpload(t, newTestLC(t), userID, source, body)
			for _, id := range ids {
				if s, msg := itemStatus(t, id); s != models.JobItemStatusCompleted {
					t.Fatalf("item = %s %v, want completed", s, msg)
				}
			}
			ok, cs := importedCopies(t, userID, 42)
			if !ok || len(cs) != 1 || cs[0].Platform != "pc-windows" {
				t.Fatalf("in library %v, Copies %+v: want the game with only its pc-windows Copy", ok, cs)
			}
		})
	}
}

func TestImportRule_UnknownStorefrontKeepsTheCopyWithoutOne(t *testing.T) {
	files := map[string]string{
		models.JobSourceNexorious: exportFile(`{"igdb_id":42,"title":"G","platforms":[{"platform":"pc-windows","storefront":"no-such-store"}]}`),
		models.JobSourceCSV:       "title,igdb_id,platform,storefront\nG,42,pc-windows,no-such-store\n",
	}
	for source, body := range files {
		t.Run(source, func(t *testing.T) {
			userID := importUser(t)
			insertGame(t, 42, "G")
			importUpload(t, newTestLC(t), userID, source, body)
			ok, cs := importedCopies(t, userID, 42)
			if !ok || len(cs) != 1 || cs[0].Platform != "pc-windows" || cs[0].Storefront != nil {
				t.Fatalf("in library %v, Copies %+v: want one pc-windows Copy with no storefront", ok, cs)
			}
		})
	}
}

// A CSV or vglist mapper converts its own scale to 1–5 and never hands over
// a rating outside it, so the CSV case gives the rule a mapped game whose
// rating is out of range.
func TestImportRule_RatingOutOfRangeImportsUnrated(t *testing.T) {
	t.Run(models.JobSourceNexorious, func(t *testing.T) {
		userID := importUser(t)
		insertGame(t, 42, "G")
		importUpload(t, newTestLC(t), userID, models.JobSourceNexorious, exportFile(`{"igdb_id":42,"title":"G","personal_rating":7}`))
		var ug models.UserGame
		if err := testDB.NewSelect().Model(&ug).Where("user_id = ? AND game_id = 42", userID).Scan(context.Background()); err != nil {
			t.Fatal(err)
		}
		if ug.PersonalRating != nil {
			t.Fatalf("rating = %d, want unrated", *ug.PersonalRating)
		}
	})
	t.Run(models.JobSourceCSV, func(t *testing.T) {
		games, _, err := importer.ParseCSV([]byte("title,rating\nG,9\n"), "", genericMapping)
		if err != nil {
			t.Fatal(err)
		}
		if r := games[0].PersonalRating; r == nil || *r != 5 {
			t.Fatalf("mapped rating = %v, want 5 (the mapper caps its scale)", r)
		}
		for _, r := range []int32{0, 6} {
			g := games[0]
			g.PersonalRating = &r
			p, err := importer.AcquireParams(context.Background(), testDB, "u", 42, g)
			if err != nil {
				t.Fatal(err)
			}
			if p.PersonalRating != nil {
				t.Errorf("rating %d: got %d, want unrated", r, *p.PersonalRating)
			}
		}
	})
}

// Only an export carries an Ownership status; a CSV source imports owned.
func TestImportRule_InvalidOwnershipStatusImportsOwned(t *testing.T) {
	files := map[string]string{
		models.JobSourceNexorious: exportFile(`{"igdb_id":42,"title":"G","platforms":[{"platform":"pc-windows","ownership_status":"bogus"}]}`),
		models.JobSourceCSV:       "title,igdb_id,platform\nG,42,pc-windows\n",
	}
	for source, body := range files {
		t.Run(source, func(t *testing.T) {
			userID := importUser(t)
			insertGame(t, 42, "G")
			importUpload(t, newTestLC(t), userID, source, body)
			ok, cs := importedCopies(t, userID, 42)
			if !ok || len(cs) != 1 || cs[0].OwnershipStatus != enum.OwnershipOwned {
				t.Fatalf("in library %v, Copies %+v: want one owned Copy", ok, cs)
			}
		})
	}
}

// An export merges a repeated IGDB id into its first record; a CSV file
// imports each row, and the second merges into the game the first added.
func TestImportRule_RepeatedIGDBIDMerges(t *testing.T) {
	files := map[string]string{
		models.JobSourceNexorious: exportFile(`{"igdb_id":42,"title":"G","personal_rating":4,"platforms":[{"platform":"pc-windows"}]},
			{"igdb_id":42,"title":"G again","personal_rating":2,"platforms":[{"platform":"nintendo-switch"},{"platform":"pc-windows"}]}`),
		models.JobSourceCSV: "title,igdb_id,platform,rating\nG,42,pc-windows,4\nG again,42,nintendo-switch,2\n",
	}
	wantItems := map[string]int{models.JobSourceNexorious: 1, models.JobSourceCSV: 2}
	for source, body := range files {
		t.Run(source, func(t *testing.T) {
			userID := importUser(t)
			insertGame(t, 42, "G")
			ids := importUpload(t, newTestLC(t), userID, source, body)
			if len(ids) != wantItems[source] {
				t.Fatalf("items = %d, want %d", len(ids), wantItems[source])
			}
			for _, id := range ids {
				if s, msg := itemStatus(t, id); s != models.JobItemStatusCompleted {
					t.Fatalf("item = %s %v, want completed", s, msg)
				}
			}
			ok, cs := importedCopies(t, userID, 42)
			if !ok || len(cs) != 2 || cs[0].Platform != "nintendo-switch" || cs[1].Platform != "pc-windows" {
				t.Fatalf("in library %v, Copies %+v: want both platforms on one game", ok, cs)
			}
			var ug models.UserGame
			if err := testDB.NewSelect().Model(&ug).Where("user_id = ? AND game_id = 42", userID).Scan(context.Background()); err != nil {
				t.Fatal(err)
			}
			if ug.PersonalRating == nil || *ug.PersonalRating != 4 {
				t.Errorf("rating = %v, want the first record's 4", ug.PersonalRating)
			}
		})
	}
}

// With IGDB not configured a title match cannot run, so the item waits in
// Pending review, as a CSV row without an id does.
func TestImportRule_NoIGDBIDIsTitleMatched(t *testing.T) {
	files := map[string]string{
		models.JobSourceNexorious: exportFile(`{"title":"Untracked Game","platforms":[{"platform":"pc-windows"}]}`),
		models.JobSourceCSV:       "title,platform\nUntracked Game,pc-windows\n",
	}
	for source, body := range files {
		t.Run(source, func(t *testing.T) {
			userID := importUser(t)
			ids := importUpload(t, newTestLC(t), userID, source, body)
			if len(ids) != 1 {
				t.Fatalf("items = %d, want 1", len(ids))
			}
			if s, msg := itemStatus(t, ids[0]); s != models.JobItemStatusPendingReview {
				t.Fatalf("item = %s %v, want pending_review", s, msg)
			}
		})
	}
}

// The mapped shape is what the rules read: an export's dates, hours and
// availability come through per Copy.
func TestExportGames_ParsesPerCopyFields(t *testing.T) {
	u, err := importer.ReadExport([]byte(exportFile(`{"igdb_id":42,"title":"G","created_at":"2020-01-02T03:04:05Z",
		"platforms":[{"platform":"pc-windows","acquired_date":"2019-05-06","hours_played":3.5,"is_available":false},{"platform":"nintendo-switch"}]}`)))
	if err != nil {
		t.Fatal(err)
	}
	games, skipped := importer.ExportGames(context.Background(), u)
	if skipped != 0 || len(games) != 1 {
		t.Fatalf("games %d, skipped %d", len(games), skipped)
	}
	g := games[0]
	if g.CreatedAt == nil || !g.CreatedAt.Equal(time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)) {
		t.Errorf("created_at = %v", g.CreatedAt)
	}
	want := []importmodel.Platform{g.Platforms[0], g.Platforms[1]}
	if p := want[0]; p.AcquiredDate == nil || p.AcquiredDate.Format(time.DateOnly) != "2019-05-06" ||
		p.HoursPlayed == nil || *p.HoursPlayed != 3.5 || p.IsAvailable == nil || *p.IsAvailable {
		t.Errorf("first Copy = %+v", p)
	}
	if p := want[1]; p.HoursPlayed != nil || p.IsAvailable != nil {
		t.Errorf("second Copy = %+v, want no hours and availability unset", p)
	}
}
