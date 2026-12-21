package pool

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/drzero42/nexorious/internal/apierror"
	"github.com/drzero42/nexorious/internal/enum"
)

func TestNormalizeFilter(t *testing.T) {
	cases := []struct {
		name    string
		raw     string
		want    string // "" = stored as NULL
		invalid bool
	}{
		{"absent", ``, "", false},
		{"json null", `null`, "", false},
		{"empty filters", `{"filters":[]}`, "", false},
		{"one card", `{"filters":[{"is_loved":true}]}`, `{"filters":[{"is_loved":true}]}`, false},
		{"unknown key", `{"filters":[{"nope":"x"}]}`, "", true},
		{"unknown top-level key", `{"other":1}`, "", true},
		{"empty card", `{"filters":[{}]}`, "", true},
		{"achievement facets", `{"filters":[{"achievements_missing_min":1,"achievements_missing_max":5}]}`,
			`{"filters":[{"achievements_missing_min":1,"achievements_missing_max":5}]}`, false},
		{"missing not a number", `{"filters":[{"achievements_missing_min":"few"}]}`, "", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := NormalizeFilter(json.RawMessage(tc.raw))
			var fe *FilterError
			if tc.invalid {
				if !errors.As(err, &fe) {
					t.Fatalf("err = %v, want *FilterError", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("err = %v", err)
			}
			if string(got) != tc.want {
				t.Errorf("filter = %s, want %s", got, tc.want)
			}
		})
	}
}

// TestNormalizeFilterRefusesAnInvalidAchievementRange checks a card the
// achievement validation refuses is not saved, and carries the code the API
// answers with.
func TestNormalizeFilterRefusesAnInvalidAchievementRange(t *testing.T) {
	for _, raw := range []string{
		`{"filters":[{"is_loved":true},{"achievements_missing_min":6,"achievements_missing_max":5}]}`,
		`{"filters":[{"achievements_missing_max":-1}]}`,
		`{"filters":[{"achievement_pct_max":100.5}]}`,
		`{"filters":[{"achievement_pct_min":60,"achievement_pct_max":50}]}`,
		`{"filters":[{"has_achievements":false}]}`,
		`{"filters":[{"has_achievements":"yes"}]}`,
		`{"filters":[{"achievements_missing_min":1.5}]}`,
		`{"filters":[{"achievement_pct_max":"most"}]}`,
	} {
		t.Run(raw, func(t *testing.T) {
			got, err := NormalizeFilter(json.RawMessage(raw))
			if got != nil {
				t.Errorf("filter = %s, want none", got)
			}
			var fe *FilterError
			if !errors.As(err, &fe) {
				t.Fatalf("err = %v, want *FilterError", err)
			}
			var coded *apierror.Error
			if !errors.As(err, &coded) || coded.Code() != apierror.InvalidAchievementFilter {
				t.Errorf("err = %v, want code %s", err, apierror.InvalidAchievementFilter.ID())
			}
		})
	}
}

func TestOwnershipIsRefused(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()
	owner, other := seedUser(t), seedUser(t)
	poolID := seedPool(t, owner, "Backlog")
	ownersGame := seedUserGame(t, owner, 1, "not_started")
	othersGame := seedUserGame(t, other, 2, "not_started")
	seedMember(t, poolID, ownersGame, nil)

	if err := AddMember(ctx, testDB, other, poolID, othersGame); !errors.Is(err, ErrNotFound) {
		t.Errorf("AddMember by another user: %v, want ErrNotFound", err)
	}
	if _, err := AddMembers(ctx, testDB, other, poolID, []string{othersGame}); !errors.Is(err, ErrNotFound) {
		t.Errorf("AddMembers by another user: %v, want ErrNotFound", err)
	}
	if err := RemoveMember(ctx, testDB, other, poolID, ownersGame); !errors.Is(err, ErrNotFound) {
		t.Errorf("RemoveMember by another user: %v, want ErrNotFound", err)
	}
	if err := SetQueue(ctx, testDB, other, poolID, []string{ownersGame}); !errors.Is(err, ErrNotFound) {
		t.Errorf("SetQueue by another user: %v, want ErrNotFound", err)
	}
	if _, err := Update(ctx, testDB, UpdateParams{UserID: other, PoolID: poolID, Name: new("X")}); !errors.Is(err, ErrNotFound) {
		t.Errorf("Update by another user: %v, want ErrNotFound", err)
	}
	if err := Delete(ctx, testDB, other, poolID); !errors.Is(err, ErrNotFound) {
		t.Errorf("Delete by another user: %v, want ErrNotFound", err)
	}
	// Another user's game cannot join the owner's pool.
	if err := AddMember(ctx, testDB, owner, poolID, othersGame); !errors.Is(err, ErrUserGameNotFound) {
		t.Errorf("AddMember of another user's game: %v, want ErrUserGameNotFound", err)
	}
	if n, err := AddMembers(ctx, testDB, owner, poolID, []string{othersGame}); err != nil || n != 0 {
		t.Errorf("AddMembers of another user's game: added %d, err %v; want 0, nil", n, err)
	}
	if got := members(t, poolID); len(got) != 1 {
		t.Errorf("members = %v, want only the owner's game", got)
	}
}

func TestAddAndRemoveMembers(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()
	u := seedUser(t)
	poolID := seedPool(t, u, "Backlog")
	a := seedUserGame(t, u, 1, "not_started")
	b := seedUserGame(t, u, 2, "in_progress")
	finished := seedUserGame(t, u, 3, "completed")
	mastered := seedUserGame(t, u, 4, "mastered")

	// A Finished game may be added: the user plans to play it again.
	if err := AddMember(ctx, testDB, u, poolID, finished); err != nil {
		t.Fatalf("add a Completed game: %v", err)
	}
	if err := AddMember(ctx, testDB, u, poolID, finished); err != nil {
		t.Fatalf("add again: %v", err)
	}
	// Bulk add takes a Finished game too, and skips the member already there.
	n, err := AddMembers(ctx, testDB, u, poolID, []string{a, b, finished, mastered})
	if err != nil {
		t.Fatal(err)
	}
	if n != 3 {
		t.Errorf("added = %d, want 3 (the member already there is skipped)", n)
	}
	got := members(t, poolID)
	if _, ok := got[mastered]; !ok || len(got) != 4 {
		t.Fatalf("members = %v, want 4 including the Mastered game", got)
	}
	for id, pos := range got {
		if pos != nil {
			t.Errorf("member %s has position %d, want Candidate", id, *pos)
		}
	}

	if err := RemoveMember(ctx, testDB, u, poolID, a); err != nil {
		t.Fatal(err)
	}
	if err := RemoveMember(ctx, testDB, u, poolID, a); !errors.Is(err, ErrNotFound) {
		t.Errorf("remove a non-member: %v, want ErrNotFound", err)
	}
	if got := members(t, poolID); len(got) != 3 {
		t.Errorf("members after remove = %v, want 3", got)
	}
}

func TestSetQueue(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()
	u := seedUser(t)
	poolID := seedPool(t, u, "Backlog")
	a := seedUserGame(t, u, 1, "not_started")
	b := seedUserGame(t, u, 2, "not_started")
	c := seedUserGame(t, u, 3, "not_started")
	outsider := seedUserGame(t, u, 4, "not_started")
	seedMember(t, poolID, a, intp(0))
	seedMember(t, poolID, b, nil)
	seedMember(t, poolID, c, intp(1))

	// The listed ids take their order; the unlisted member is demoted.
	if err := SetQueue(ctx, testDB, u, poolID, []string{b, a}); err != nil {
		t.Fatal(err)
	}
	got := members(t, poolID)
	if got[b] == nil || *got[b] != 0 || got[a] == nil || *got[a] != 1 {
		t.Errorf("queue = b:%v a:%v, want b:0 a:1", got[b], got[a])
	}
	if got[c] != nil {
		t.Errorf("unlisted member position = %d, want Candidate", *got[c])
	}

	// A non-member refuses the whole change.
	if err := SetQueue(ctx, testDB, u, poolID, []string{c, outsider}); !errors.Is(err, ErrNotAllMembers) {
		t.Fatalf("err = %v, want ErrNotAllMembers", err)
	}
	if after := members(t, poolID); after[c] != nil || *after[b] != 0 {
		t.Errorf("a refused SetQueue changed the Queue: %v", after)
	}

	// An empty list demotes every member.
	if err := SetQueue(ctx, testDB, u, poolID, nil); err != nil {
		t.Fatal(err)
	}
	for id, pos := range members(t, poolID) {
		if pos != nil {
			t.Errorf("member %s position = %d, want Candidate", id, *pos)
		}
	}
}

func TestLeaveAllPools(t *testing.T) {
	truncateAllTables(t)
	u := seedUser(t)
	p1, p2 := seedPool(t, u, "A"), seedPool(t, u, "B")
	g, other := seedUserGame(t, u, 1, "completed"), seedUserGame(t, u, 2, "in_progress")
	seedMember(t, p1, g, intp(0))
	seedMember(t, p2, g, nil)
	seedMember(t, p1, other, nil)

	if err := LeaveAllPools(context.Background(), testDB, g); err != nil {
		t.Fatal(err)
	}
	if m1, m2 := members(t, p1), members(t, p2); len(m1) != 1 || len(m2) != 0 {
		t.Errorf("members = %v / %v, want only the other game left", m1, m2)
	}
}

func TestBecomesFinished(t *testing.T) {
	cases := []struct {
		from, to enum.PlayStatus
		want     bool
	}{
		{enum.PlayStatusInProgress, enum.PlayStatusCompleted, true},
		{"", enum.PlayStatusDropped, true},
		{enum.PlayStatusReplay, enum.PlayStatusMastered, true},
		{enum.PlayStatusCompleted, enum.PlayStatusMastered, false},
		{enum.PlayStatusCompleted, enum.PlayStatusCompleted, false},
		{enum.PlayStatusCompleted, enum.PlayStatusReplay, false},
		{enum.PlayStatusNotStarted, enum.PlayStatusInProgress, false},
	}
	for _, tc := range cases {
		if got := BecomesFinished(tc.from, tc.to); got != tc.want {
			t.Errorf("BecomesFinished(%q, %q) = %v, want %v", tc.from, tc.to, got, tc.want)
		}
	}
}
