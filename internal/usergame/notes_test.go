package usergame

import (
	"context"
	"testing"
)

// #1762: every note is stored as cleaned HTML, whichever operation writes it.
const (
	dirtyNote = `<p style="color:red" onclick="alert(1)">hi</p><script>alert(1)</script>` +
		`<a href="javascript:alert(1)">x</a><a href="https://example.com" target="_top" rel="opener">l</a>`
	cleanedNote = `<p>hi</p>x<a href="https://example.com" target="_blank" rel="noopener noreferrer nofollow">l</a>`
)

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
				t.Errorf("stored note = %v, want %q", got, cleanedNote)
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
		t.Fatalf("after writing: stored note = %v, want %q", got, cleanedNote)
	}

	update(UpdateFieldsParams{IsLoved: boolptrUG(true)})
	if got := storedNote(t, ugID); got == nil || *got != cleanedNote {
		t.Fatalf("leaving it out changed the note: %v", got)
	}

	update(UpdateFieldsParams{ClearPersonalNotes: true})
	if got := storedNote(t, ugID); got != nil {
		t.Fatalf("clearing stored %q, want NULL", *got)
	}
}
