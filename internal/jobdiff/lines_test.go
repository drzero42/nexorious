package jobdiff_test

import (
	"context"
	"slices"
	"testing"

	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/externalgame"
	"github.com/drzero42/nexorious/internal/externalgame/egtest"
	"github.com/drzero42/nexorious/internal/jobdiff"
	"github.com/drzero42/nexorious/internal/jobdiff/jdtest"
	"github.com/drzero42/nexorious/internal/usergame"
)

// write is a library write of an External game to the user game ugID.
func write(egID, title, ugID string, created bool, changes ...usergame.PlatformChange) externalgame.LibraryWrite {
	return externalgame.LibraryWrite{
		ExternalGameID: egID, Title: title,
		Result: usergame.Result{UserGameID: ugID, Created: created, PlatformChanges: changes},
	}
}

// ownershipChange is a platform change of the ownership from from to to.
func ownershipChange(from, to enum.OwnershipStatus) usergame.PlatformChange {
	return usergame.PlatformChange{OwnershipChanged: true, OldOwnership: &from, NewOwnership: &to}
}

func record(t *testing.T, jobID, userID string, w externalgame.LibraryWrite, added bool) {
	t.Helper()
	if err := jobdiff.RecordLibraryWrite(context.Background(), testDB, jobID, userID, w, added); err != nil {
		t.Fatalf("RecordLibraryWrite(%s): %v", w.Title, err)
	}
}

// A sync lists each library entry once (ADR 0007, #1443): in the first list
// that applies of added, status changed and already in library, under the
// library entry's title, with the platforms of every edition the Job wrote to
// it. A status change shows the highest old and the highest new ownership.
func TestLines_SyncListsEachLibraryEntryOnce(t *testing.T) {
	truncateAllTables(t)
	userID := seedUser(t)
	jobID := seedJob(t, userID, "sync")
	seedGame(t, 100, "Hades")
	seedGame(t, 200, "Celeste")
	seedGame(t, 300, "Inside")
	hades := seedUserGame(t, userID, 100)
	celeste := seedUserGame(t, userID, 200)
	inside := seedUserGame(t, userID, 300)
	eg := func(title string, platforms ...string) string {
		return egtest.Insert(t, testDB, egtest.Game{UserID: userID, Title: title, Platforms: platforms})
	}

	// Hades: one edition already in library, the other added it.
	record(t, jobID, userID, write(eg("HADES PS5", "playstation-5"), "HADES PS5", hades, false), false)
	record(t, jobID, userID, write(eg("HADES PS4", "playstation-4"), "HADES PS4", hades, true), true)
	// Celeste: two upgrades and an edition already in library.
	record(t, jobID, userID, write(eg("Celeste PS4"), "Celeste PS4", celeste, false,
		ownershipChange(enum.OwnershipNoLongerOwned, enum.OwnershipOwned)), false)
	record(t, jobID, userID, write(eg("Celeste PS5"), "Celeste PS5", celeste, false), false)
	record(t, jobID, userID, write(eg("Celeste PS5b"), "Celeste PS5b", celeste, false,
		ownershipChange(enum.OwnershipSubscription, enum.OwnershipBorrowed)), false)
	// Inside: two editions already in library.
	record(t, jobID, userID, write(eg("INSIDE PS4"), "INSIDE PS4", inside, false), false)
	record(t, jobID, userID, write(eg("INSIDE PS5"), "INSIDE PS5", inside, false), false)

	got := jdtest.Lines(t, testDB, jobID)
	if a := jdtest.Titles(jdtest.Lines(t, testDB, jobID, enum.ChangeAdded)); !slices.Equal(a, []string{"Hades"}) {
		t.Errorf("added = %v, want [Hades]", a)
	}
	if s := jdtest.Titles(jdtest.Lines(t, testDB, jobID, enum.ChangeStatusChanged)); !slices.Equal(s, []string{"Celeste"}) {
		t.Errorf("status changed = %v, want [Celeste]", s)
	}
	if a := jdtest.Titles(jdtest.Lines(t, testDB, jobID, enum.ChangeAlreadyInLibrary)); !slices.Equal(a, []string{"Inside"}) {
		t.Errorf("already in library = %v, want [Inside]", a)
	}
	for _, l := range got {
		switch l.Title {
		case "Hades":
			if l.UserGameID == nil || *l.UserGameID != hades {
				t.Errorf("Hades links to %v, want %s", l.UserGameID, hades)
			}
			if !slices.Equal(l.Platforms, []string{"playstation-4", "playstation-5"}) {
				t.Errorf("Hades platforms = %v, want both editions'", l.Platforms)
			}
		case "Celeste":
			if l.OldStatus == nil || *l.OldStatus != enum.OwnershipSubscription ||
				l.NewStatus == nil || *l.NewStatus != enum.OwnershipOwned {
				t.Errorf("Celeste = %v → %v, want subscription → owned", l.OldStatus, l.NewStatus)
			}
		}
	}
}

// A sync that lowers owned to subscription (ADR 0018) lists the game as a
// status change from owned to subscription, as it lists an upgrade.
func TestLines_SyncListsLoweredOwnership(t *testing.T) {
	truncateAllTables(t)
	userID := seedUser(t)
	jobID := seedJob(t, userID, "sync")
	seedGame(t, 100, "Returnal")
	returnal := seedUserGame(t, userID, 100)
	egID := egtest.Insert(t, testDB, egtest.Game{UserID: userID, Title: "Returnal", Platforms: []string{"playstation-5"}})

	record(t, jobID, userID, write(egID, "Returnal", returnal, false,
		ownershipChange(enum.OwnershipOwned, enum.OwnershipSubscription)), false)

	got := jdtest.Lines(t, testDB, jobID)
	if len(got) != 1 || got[0].List != enum.ChangeStatusChanged {
		t.Fatalf("lines = %+v, want one status changed line", got)
	}
	if l := got[0]; l.OldStatus == nil || *l.OldStatus != enum.OwnershipOwned ||
		l.NewStatus == nil || *l.NewStatus != enum.OwnershipSubscription {
		t.Errorf("Returnal = %v → %v, want owned → subscription", l.OldStatus, l.NewStatus)
	}
}

// An import lists each library entry once too: two items that reach the same
// entry give one line, in the first list that applies of added, updated and
// already in library.
func TestLines_ImportListsEachLibraryEntryOnce(t *testing.T) {
	truncateAllTables(t)
	userID := seedUser(t)
	jobID := seedJob(t, userID, "import")
	seedGame(t, 100, "Hades")
	seedGame(t, 200, "Celeste")
	seedGame(t, 300, "Inside")
	hades := seedUserGame(t, userID, 100)
	celeste := seedUserGame(t, userID, 200)
	inside := seedUserGame(t, userID, 300)
	imp := func(title string, res usergame.Result) {
		t.Helper()
		if err := jobdiff.RecordImport(context.Background(), testDB, jobID, userID, title, res); err != nil {
			t.Fatalf("RecordImport(%s): %v", title, err)
		}
	}
	newPlatform := []usergame.PlatformChange{{Created: true}}

	// Hades: one item created it, a second added a platform to it.
	imp("Hades (2018)", usergame.Result{UserGameID: hades, Created: true})
	imp("hades", usergame.Result{UserGameID: hades, PlatformChanges: newPlatform})
	// Celeste: already in library, then updated by its tags.
	imp("celeste", usergame.Result{UserGameID: celeste})
	imp("Celeste!", usergame.Result{UserGameID: celeste, TagsAdded: 1})
	// Inside: one item, already in library.
	imp("inside", usergame.Result{UserGameID: inside})

	got := jdtest.Lines(t, testDB, jobID)
	if len(got) != 3 {
		t.Fatalf("lines = %+v, want 3", got)
	}
	if a := jdtest.Titles(jdtest.Lines(t, testDB, jobID, enum.ChangeAdded)); !slices.Equal(a, []string{"Hades"}) {
		t.Errorf("added = %v, want [Hades]", a)
	}
	if u := jdtest.Titles(jdtest.Lines(t, testDB, jobID, enum.ChangeUpdated)); !slices.Equal(u, []string{"Celeste"}) {
		t.Errorf("updated = %v, want [Celeste]", u)
	}
	if a := jdtest.Titles(jdtest.Lines(t, testDB, jobID, enum.ChangeAlreadyInLibrary)); !slices.Equal(a, []string{"Inside"}) {
		t.Errorf("already in library = %v, want [Inside]", a)
	}
}

// A row whose library entry was deleted since is its own line, under its own
// title; removed and skipped rows are listed as written, with no library link.
func TestLines_DeletedEntryRemovedAndSkipped(t *testing.T) {
	truncateAllTables(t)
	userID := seedUser(t)
	jobID := seedJob(t, userID, "sync")
	seedGame(t, 100, "Gone")
	gone := seedUserGame(t, userID, 100)
	first := egtest.Insert(t, testDB, egtest.Game{UserID: userID, Title: "Gone PS4"})
	second := egtest.Insert(t, testDB, egtest.Game{UserID: userID, Title: "Gone PS5"})
	record(t, jobID, userID, write(first, "Gone PS4", gone, false), false)
	record(t, jobID, userID, write(second, "Gone PS5", gone, false), false)
	exec(t, `DELETE FROM user_games WHERE id = ?`, gone)

	removed := egtest.Insert(t, testDB, egtest.Game{UserID: userID, Title: "Old Game", Unavailable: true, Platforms: []string{"pc-windows"}})
	if err := jobdiff.RecordRemoved(context.Background(), testDB, jobID, userID, removed); err != nil {
		t.Fatalf("RecordRemoved: %v", err)
	}
	skipped := egtest.Insert(t, testDB, egtest.Game{UserID: userID, Title: "Skip Me", Skipped: true})
	if err := jobdiff.RecordSkipped(context.Background(), testDB, jobID, userID, skipped, "Skip Me"); err != nil {
		t.Fatalf("RecordSkipped: %v", err)
	}

	got := jdtest.Lines(t, testDB, jobID)
	if a := jdtest.Titles(jdtest.Lines(t, testDB, jobID, enum.ChangeAlreadyInLibrary)); !slices.Equal(a, []string{"Gone PS4", "Gone PS5"}) {
		t.Errorf("already in library = %v, want [Gone PS4 Gone PS5]", a)
	}
	if r := jdtest.Titles(jdtest.Lines(t, testDB, jobID, enum.ChangeRemoved)); !slices.Equal(r, []string{"Old Game"}) {
		t.Errorf("removed = %v, want [Old Game]", r)
	}
	if s := jdtest.Titles(jdtest.Lines(t, testDB, jobID, enum.ChangeSkipped)); !slices.Equal(s, []string{"Skip Me"}) {
		t.Errorf("skipped = %v, want [Skip Me]", s)
	}
	for _, l := range got {
		if l.UserGameID != nil {
			t.Errorf("%s links to %s, want no link", l.Title, *l.UserGameID)
		}
		if l.List == enum.ChangeRemoved && !slices.Equal(l.Platforms, []string{"pc-windows"}) {
			t.Errorf("removed platforms = %v, want [pc-windows]", l.Platforms)
		}
	}
}
