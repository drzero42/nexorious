package api_test

// The Unmatched list and the badge read each External game's stored state
// (#2101): a set of editions is Unmatched when its entry's game is, and the
// badge counts the sets the list shows as Unmatched.

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/drzero42/nexorious/internal/externalgame"
)

// fail fails the External game id, as a failed sync item does.
func (f *rmFixture) fail(id string) {
	f.t.Helper()
	if err := externalgame.MarkFailed(context.Background(), testDB, id); err != nil {
		f.t.Fatalf("fail %s: %v", id, err)
	}
}

func TestUnmatched_ListAndBadgeAgree(t *testing.T) {
	f := newRM(t, "unmatched-agree")
	f.job("done", "completed")
	// Left Unmatched by a sync that completed.
	f.titled("u", "Astro Bot", 0, false, "playstation-5")
	f.item("i-u", "done", "u", "completed", time.Hour)
	// Two editions of one game, both Unmatched: one entry.
	f.titled("e1", "Returnal", 0, false, "playstation-5")
	f.titled("e2", "Returnal", 0, false, "playstation-4")
	// Not Unmatched.
	f.titled("s", "Knack", 0, true, "playstation-4")
	f.titled("m", "Bloodborne", 100, false, "playstation-4")
	f.titled("x", "Dreams", 0, false, "playstation-4")
	f.fail("x")
	// Unmatched, but a sync is working on it.
	f.job("run", "processing")
	f.titled("w", "Concord", 0, false, "playstation-5")
	f.item("i-w", "run", "w", "pending", time.Minute)

	want := map[string]string{"u": "unmatched", "e1": "unmatched", "s": "skipped", "m": "matched", "x": "failed", "w": "(hidden)"}
	for id, s := range want {
		if got := f.status(id); got != s {
			t.Errorf("%s: sync_status = %s, want %s", id, got, s)
		}
	}
	if _, listed := f.list()["e2"]; listed {
		t.Error("e2 listed on its own; want it in e1's entry")
	}
	if n := f.badge(); n != 2 {
		t.Errorf("badge = %d, want 2 (u and the Returnal set)", n)
	}
}

// A sync cancelled before it reached a game leaves it Unmatched: it is listed
// and counted.
func TestUnmatched_GameOfACancelledSync_ListedAndCounted(t *testing.T) {
	f := newRM(t, "unmatched-cancelled")
	f.job("c", "cancelled")
	f.titled("g", "Astro Bot", 0, false, "playstation-5")
	f.item("i-g", "c", "g", "cancelled", time.Hour)

	if s := f.status("g"); s != "unmatched" {
		t.Errorf("sync_status = %s, want unmatched", s)
	}
	if n := f.badge(); n != 1 {
		t.Errorf("badge = %d, want 1", n)
	}
}

// Skip, then Unskip, of a game that was never matched leaves it in the
// Unmatched list, and on the badge.
func TestUnmatched_SkipThenUnskipNeverMatched_BackInTheList(t *testing.T) {
	f := newRM(t, "unmatched-unskip")
	f.titled("g", "Astro Bot", 0, false, "playstation-5")
	wantCode(t, f.skip("g"), http.StatusNoContent)
	if n := f.badge(); n != 0 {
		t.Errorf("badge after skip = %d, want 0", n)
	}
	wantCode(t, f.unskip("g"), http.StatusNoContent)

	if s := f.status("g"); s != "unmatched" {
		t.Errorf("sync_status = %s, want unmatched", s)
	}
	if n := f.badge(); n != 1 {
		t.Errorf("badge = %d, want 1", n)
	}
}
