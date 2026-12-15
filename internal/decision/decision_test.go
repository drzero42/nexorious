package decision_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/drzero42/nexorious/internal/decision"
	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/externalgame"
	"github.com/drzero42/nexorious/internal/jobdiff/jdtest"
)

func TestMatch_ActsOnEveryActiveJob(t *testing.T) {
	truncateAllTables(t)
	f := newFixture(t)
	f.game("eg", "playstation-4")
	f.job("older", "processing", 2*time.Hour)
	f.item("ji-older", "older", "eg", "pending_review")
	f.job("newer", "processing", time.Hour)
	f.item("ji-newer", "newer", "eg", "pending_review")

	if err := f.d.Match(context.Background(), f.userID, "eg", externalgame.MatchRequest{IGDBID: 200}); err != nil {
		t.Fatalf("match: %v", err)
	}

	for _, it := range []string{"ji-older", "ji-newer"} {
		if s := f.itemStatus(it); s != "completed" {
			t.Errorf("%s: want completed, got %s", it, s)
		}
	}
}

// TestMatch_AddedOncePerJob pins Match's Diff rule: when the Decision creates
// the user game, the Job gets exactly one 'added' row, carried by the first
// written item, even when the edition whose write created the user game has
// no open item in the Job.
func TestMatch_AddedOncePerJob(t *testing.T) {
	for _, tc := range []struct {
		name  string
		items []string // the editions with an open item in the Job
	}{
		{"both editions in the Job", []string{"eg-a", "eg-b"}},
		{"creating edition not in the Job", []string{"eg-b"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			truncateAllTables(t)
			f := newFixture(t)
			// eg-a is written first (id order), so its write creates the
			// user game.
			f.game("eg-a", "playstation-4")
			f.game("eg-b", "playstation-5")
			f.job("job", "processing", time.Hour)
			for _, eg := range tc.items {
				f.item("ji-"+eg, "job", eg, "pending_review")
			}

			if err := f.d.Match(context.Background(), f.userID, "eg-b", externalgame.MatchRequest{IGDBID: 200}); err != nil {
				t.Fatalf("match: %v", err)
			}

			if d := jdtest.Titles(jdtest.Lines(t, testDB, "job", enum.ChangeAdded)); !slices.Equal(d, []string{"Spider-Man"}) {
				t.Errorf("added rows: want [Spider-Man], got %v", d)
			}
		})
	}
}

// TestSkip_SkippedRowOnTheTargetsOwnItemOnly pins Skip's Diff rule: every
// open item of the set ends skipped, but the 'skipped' row is written only
// for the target's own item, never for its editions'.
func TestSkip_SkippedRowOnTheTargetsOwnItemOnly(t *testing.T) {
	for _, tc := range []struct {
		name  string
		items []string // the editions with an open item in the Job
		want  [][]string
	}{
		{"target and edition in the Job", []string{"eg-a", "eg-b"}, [][]string{{"playstation-5"}}},
		{"only the edition in the Job", []string{"eg-a"}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			truncateAllTables(t)
			f := newFixture(t)
			f.game("eg-a", "playstation-4")
			f.game("eg-b", "playstation-5")
			f.job("job", "processing", time.Hour)
			for _, eg := range tc.items {
				f.item("ji-"+eg, "job", eg, "pending_review")
			}

			if err := f.d.Skip(context.Background(), f.userID, "eg-b", false); err != nil {
				t.Fatalf("skip: %v", err)
			}

			for _, eg := range tc.items {
				if s := f.itemStatus("ji-" + eg); s != "skipped" {
					t.Errorf("item of %s: want skipped, got %s", eg, s)
				}
			}
			var got [][]string
			for _, l := range jdtest.Lines(t, testDB, "job", enum.ChangeSkipped) {
				got = append(got, l.Platforms)
			}
			if !slices.EqualFunc(got, tc.want, slices.Equal) {
				t.Errorf("skipped rows' platforms: want %v, got %v", tc.want, got)
			}
		})
	}
}

// TestMatch_StillWorkingInAnyJob_ChangesNothing: the game's own item is
// pending in one Job and waits in Pending review in a newer one. The Match is
// refused before either Job takes it, so the newer Job's item and the
// library are left as they were.
func TestMatch_StillWorkingInAnyJob_ChangesNothing(t *testing.T) {
	truncateAllTables(t)
	f := newFixture(t)
	f.game("eg", "playstation-4")
	f.job("older", "processing", 2*time.Hour)
	f.item("ji-older", "older", "eg", "pending")
	f.job("newer", "processing", time.Hour)
	f.item("ji-newer", "newer", "eg", "pending_review")

	err := f.d.Match(context.Background(), f.userID, "eg", externalgame.MatchRequest{IGDBID: 200})
	if !errors.Is(err, decision.ErrStillWorking) {
		t.Fatalf("match: want ErrStillWorking, got %v", err)
	}

	if s := f.itemStatus("ji-newer"); s != "pending_review" {
		t.Errorf("newer Job's item: want pending_review, got %s", s)
	}
	if s := f.str(`SELECT COALESCE(resolved_igdb_id::text, 'none') FROM external_games WHERE id = 'eg'`); s != "none" {
		t.Errorf("match: want none, got %s", s)
	}
}
