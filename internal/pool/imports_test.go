package pool

import (
	"context"
	"encoding/json"
	"testing"
)

type poolRow struct {
	ID     string          `bun:"id"`
	Color  *string         `bun:"color"`
	Filter json.RawMessage `bun:"filter"`
}

func loadPool(t *testing.T, userID, name string) poolRow {
	t.Helper()
	var p poolRow
	if err := testDB.NewRaw(`SELECT id, color, filter FROM pools WHERE user_id = ? AND name = ?`, userID, name).
		Scan(context.Background(), &p); err != nil {
		t.Fatalf("load pool %q: %v", name, err)
	}
	return p
}

// A pool the Import creates keeps the file's Queue positions, and a member
// whose game is not in the library is skipped. A Finished game joins too.
func TestApplyImport_NewPoolKeepsPositions(t *testing.T) {
	truncateAllTables(t)
	u := seedUser(t)
	a := seedUserGame(t, u, 101, "not_started")
	done := seedUserGame(t, u, 102, "completed")
	color := "#abc"

	err := ApplyImport(context.Background(), testDB, u, []ImportedPool{{
		Name: "Backlog", Color: &color, Filter: json.RawMessage(`{"filters":[{"is_loved":true}]}`),
		Members: []ImportedMember{{IGDBID: 101, Position: intp(0)}, {IGDBID: 102}, {IGDBID: 999, Position: intp(1)}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	p := loadPool(t, u, "Backlog")
	if p.Color == nil || *p.Color != color || p.Filter == nil {
		t.Errorf("pool = color %v filter %s, want the file's", p.Color, p.Filter)
	}
	got := members(t, p.ID)
	if len(got) != 2 {
		t.Fatalf("members = %v, want 2 (the game not imported is skipped)", got)
	}
	if got[a] == nil || *got[a] != 0 {
		t.Errorf("queued member position = %v, want 0", got[a])
	}
	if pos, ok := got[done]; !ok || pos != nil {
		t.Errorf("Completed member = %v (present %v), want a Candidate", pos, ok)
	}
}

// A pool whose filter fails validation is created with none and still gets
// its members.
func TestApplyImport_InvalidFilterIsDropped(t *testing.T) {
	truncateAllTables(t)
	u := seedUser(t)
	g := seedUserGame(t, u, 101, "not_started")

	for _, raw := range []string{`{"filters":[{"nope":"x"}]}`, `{"filters":[{}]}`} {
		deleteUserPools(t, u)
		err := ApplyImport(context.Background(), testDB, u, []ImportedPool{{
			Name: "Bad", Filter: json.RawMessage(raw), Members: []ImportedMember{{IGDBID: 101}},
		}})
		if err != nil {
			t.Fatalf("%s: %v", raw, err)
		}
		p := loadPool(t, u, "Bad")
		if p.Filter != nil {
			t.Errorf("%s: filter = %s, want NULL", raw, p.Filter)
		}
		if _, ok := members(t, p.ID)[g]; !ok {
			t.Errorf("%s: member not attached", raw)
		}
	}
}

func deleteUserPools(t *testing.T, userID string) {
	t.Helper()
	execT(t, `DELETE FROM pools WHERE user_id = ?`, userID)
}

// Members an Import adds to a pool the user already had join as Candidates,
// so the user's Queue keeps its positions; the pool's curation is untouched.
func TestApplyImport_ExistingPoolKeepsItsQueue(t *testing.T) {
	truncateAllTables(t)
	u := seedUser(t)
	poolID := seedPool(t, u, "Backlog")
	execT(t, `UPDATE pools SET color = '#existing' WHERE id = ?`, poolID)
	q0 := seedUserGame(t, u, 101, "not_started")
	q1 := seedUserGame(t, u, 102, "not_started")
	added := seedUserGame(t, u, 103, "not_started")
	seedMember(t, poolID, q0, intp(0))
	seedMember(t, poolID, q1, intp(1))
	color := "#imported"

	err := ApplyImport(context.Background(), testDB, u, []ImportedPool{{
		Name: "Backlog", Color: &color, Filter: json.RawMessage(`{"filters":[{"is_loved":true}]}`),
		Members: []ImportedMember{{IGDBID: 103, Position: intp(0)}, {IGDBID: 101, Position: intp(5)}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	p := loadPool(t, u, "Backlog")
	if p.ID != poolID || p.Color == nil || *p.Color != "#existing" || p.Filter != nil {
		t.Errorf("existing pool changed: %+v", p)
	}
	var n int
	if err := testDB.NewRaw(`SELECT count(*) FROM pools WHERE user_id = ?`, u).Scan(context.Background(), &n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Errorf("pools = %d, want 1", n)
	}
	got := members(t, poolID)
	if got[q0] == nil || *got[q0] != 0 || got[q1] == nil || *got[q1] != 1 {
		t.Errorf("Queue = %v, %v, want 0, 1", got[q0], got[q1])
	}
	if pos, ok := got[added]; !ok || pos != nil {
		t.Errorf("imported member = %v (present %v), want a Candidate", pos, ok)
	}
}
