package usergame

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/drzero42/nexorious/internal/enum"
)

func boolptrUG(b bool) *bool { return &b }

// A game leaves every pool only when its play status changes from a
// non-Finished status to a Finished one; a Finished → Finished change keeps it
// where the user put it. Each status write applies the same rule.
func TestStatusWrites_LeavePoolsOnBecomingFinished(t *testing.T) {
	writes := map[string]func(t *testing.T, userID, ugID string, s enum.PlayStatus) error{
		"single": func(t *testing.T, userID, ugID string, s enum.PlayStatus) error {
			return UpdateFields(context.Background(), testDB, UpdateFieldsParams{UserID: userID, UserGameID: ugID, PlayStatus: &s})
		},
		"bulk": func(t *testing.T, userID, ugID string, s enum.PlayStatus) error {
			_, err := SetPlayStatusBulk(context.Background(), testDB, BulkStatusParams{UserID: userID, UserGameIDs: []string{ugID}, PlayStatus: s})
			return err
		},
		"progress": func(t *testing.T, userID, ugID string, s enum.PlayStatus) error {
			return RecordProgress(context.Background(), testDB, ProgressParams{UserID: userID, UserGameID: ugID, PlayStatus: s})
		},
	}
	cases := []struct {
		from, to enum.PlayStatus
		stays    bool
	}{
		{enum.PlayStatusInProgress, enum.PlayStatusCompleted, false},
		{enum.PlayStatusNotStarted, enum.PlayStatusDropped, false},
		{enum.PlayStatusCompleted, enum.PlayStatusMastered, true},
		{enum.PlayStatusCompleted, enum.PlayStatusCompleted, true},
		{enum.PlayStatusInProgress, enum.PlayStatusShelved, true},
	}
	for name, write := range writes {
		for _, tc := range cases {
			t.Run(name+"/"+string(tc.from)+"→"+string(tc.to), func(t *testing.T) {
				truncateAllTables(t)
				u := seedUser(t)
				ugID := seedUserGame(t, u, 700)
				execT(t, `UPDATE user_games SET play_status = ? WHERE id = ?`, tc.from, ugID)
				poolID := uuid.NewString()
				execT(t, `INSERT INTO pools (id, user_id, name, position, created_at, updated_at) VALUES (?, ?, 'P', 0, now(), now())`, poolID, u)
				execT(t, `INSERT INTO pool_games (id, pool_id, user_game_id, created_at) VALUES (gen_random_uuid(), ?, ?, now())`, poolID, ugID)

				if err := write(t, u, ugID, tc.to); err != nil {
					t.Fatal(err)
				}
				var n int
				if err := testDB.NewRaw(`SELECT count(*) FROM pool_games WHERE user_game_id = ?`, ugID).Scan(context.Background(), &n); err != nil {
					t.Fatal(err)
				}
				if stays := n == 1; stays != tc.stays {
					t.Errorf("member stays = %v, want %v", stays, tc.stays)
				}
			})
		}
	}
}

func execT(t *testing.T, query string, args ...any) {
	t.Helper()
	if _, err := testDB.ExecContext(context.Background(), query, args...); err != nil {
		t.Fatalf("exec %q: %v", query, err)
	}
}

func TestUpdateFields_NotFound(t *testing.T) {
	truncateAllTables(t)
	u := seedUser(t)
	if err := UpdateFields(context.Background(), testDB, UpdateFieldsParams{UserID: u, UserGameID: uuid.NewString(), IsLoved: boolptrUG(true)}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestRecordProgress_PromotesNotStartedToInProgress(t *testing.T) {
	truncateAllTables(t)
	u := seedUser(t)
	ugID := seedUserGame(t, u, 800) // play_status defaults to not_started
	// add a platform with hours so PromoteToInProgressIfPlayed has something to find
	_, _ = AddPlatform(context.Background(), testDB, AddPlatformParams{UserID: u, UserGameID: ugID, Platform: PlatformInput{Platform: strptr("pc-windows"), Storefront: strptr("steam"), HoursPlayed: fptr(2)}})

	if err := RecordProgress(context.Background(), testDB, ProgressParams{UserID: u, UserGameID: ugID, PlayStatus: "in_progress"}); err != nil {
		t.Fatal(err)
	}
	if ug := fetchUG(t, ugID); ug.PlayStatus == nil || *ug.PlayStatus != "in_progress" {
		t.Errorf("expected in_progress after RecordProgress, got %v", ug.PlayStatus)
	}
}

func TestRecordProgress_NotFound(t *testing.T) {
	truncateAllTables(t)
	u := seedUser(t)
	if err := RecordProgress(context.Background(), testDB, ProgressParams{UserID: u, UserGameID: uuid.NewString(), PlayStatus: "in_progress"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}
