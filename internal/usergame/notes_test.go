package usergame

import (
	"context"
	"testing"
)

// #1762: every note is stored as cleaned HTML, whichever operation writes it.
const (
	dirtyNote = `<p style="color:red" onclick="alert(1)">hi</p><script>alert(1)</script>` +
		`<a href="javascript:alert(1)">x</a><a href="https://example.com" target="_top" rel="opener">l</a>`
	cleanedNote = `<p>hi</p><a>x</a><a href="https://example.com" target="_blank" rel="noopener noreferrer nofollow">l</a>`
)

// noteText is a stored note for a failure message: its text, or NULL.
type noteText struct{ s *string }

func (n noteText) String() string {
	if n.s == nil {
		return "NULL"
	}
	return *n.s
}

func storedNote(t *testing.T, ugID string) *string {
	t.Helper()
	return fetchUG(t, ugID).PersonalNotes
}

func TestAcquire_StoresTheNoteCleaned(t *testing.T) {
	for name, mode := range map[string]AcquireMode{"create": ModeCreate, "import": ModeImport} {
		t.Run(name, func(t *testing.T) {
			truncateAllTables(t)
			u := seedUser(t)
			seedGame(t, 100, "Celeste")
			res, err := Acquire(context.Background(), testDB, AcquireParams{
				UserID: u, GameID: 100, Mode: mode, PersonalNotes: strptr(dirtyNote),
			})
			if err != nil {
				t.Fatalf("acquire: %v", err)
			}
			if got := storedNote(t, res.UserGameID); got == nil || *got != cleanedNote {
				t.Errorf("stored note = %s, want %s", noteText{got}, cleanedNote)
			}
		})
	}
}

func TestAcquire_WithoutANoteStoresNull(t *testing.T) {
	truncateAllTables(t)
	u := seedUser(t)
	seedGame(t, 100, "Celeste")
	res, err := Acquire(context.Background(), testDB, AcquireParams{UserID: u, GameID: 100, Mode: ModeCreate})
	if err != nil {
		t.Fatalf("acquire: %v", err)
	}
	if got := storedNote(t, res.UserGameID); got != nil {
		t.Errorf("stored note = %q, want NULL", *got)
	}
}

func TestUpdateFields_Notes(t *testing.T) {
	truncateAllTables(t)
	u := seedUser(t)
	ugID := seedUserGame(t, u, 700)
	update := func(p UpdateFieldsParams) {
		t.Helper()
		p.UserID, p.UserGameID = u, ugID
		if err := UpdateFields(context.Background(), testDB, p); err != nil {
			t.Fatalf("update: %v", err)
		}
	}

	update(UpdateFieldsParams{PersonalNotes: strptr(dirtyNote)})
	if got := storedNote(t, ugID); got == nil || *got != cleanedNote {
		t.Fatalf("after writing: stored note = %s, want %s", noteText{got}, cleanedNote)
	}

	update(UpdateFieldsParams{IsLoved: boolptrUG(true)})
	if got := storedNote(t, ugID); got == nil || *got != cleanedNote {
		t.Fatalf("leaving it out changed the note: %s", noteText{got})
	}

	update(UpdateFieldsParams{ClearPersonalNotes: true})
	if got := storedNote(t, ugID); got != nil {
		t.Fatalf("clearing stored %q, want NULL", *got)
	}
}
