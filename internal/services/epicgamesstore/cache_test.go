package epicgamesstore

import (
	"context"
	"errors"
	"maps"
	"slices"
	"testing"

	"github.com/drzero42/nexorious/internal/services/storefrontadapter"
)

// A sign-in stored before #1722 holds legendary's whole directory; it splits
// into user.json and the metadata cache, and everything else is dropped.
func TestSplitSnapshot(t *testing.T) {
	user := signedIn()["user.json"]
	signIn, cache, legacy := SplitSnapshot(map[string]string{
		"user.json":              user,
		"metadata/Fortnite.json": "fn",
		"metadata/Sugar.json":    "sugar",
		"metadata/sub/x.json":    "nested",
		"assets.json":            "owned games",
		"entitlements.json":      "owned games",
		"aliases.json":           "{}",
		"version.json":           "{}",
	})
	if !legacy {
		t.Error("legacy = false for a whole snapshot")
	}
	if !maps.Equal(signIn, map[string]string{"user.json": user}) {
		t.Errorf("signIn = %v, want user.json alone", signIn)
	}
	if want := map[string]string{"Fortnite.json": "fn", "Sugar.json": "sugar"}; !maps.Equal(cache, want) {
		t.Errorf("cache = %v, want %v", cache, want)
	}

	_, _, legacy = SplitSnapshot(map[string]string{"user.json": user})
	if legacy {
		t.Error("legacy = true for a sign-in of user.json alone")
	}
}

func TestCacheHashesDiff(t *testing.T) {
	h := hashCache(map[string]string{"a.json": "a", "b.json": "b", "gone.json": "x"})
	got := h.diff(map[string]string{"a.json": "a", "b.json": "B", "new.json": "n"})
	if want := map[string]string{"b.json": "B", "new.json": "n"}; !maps.Equal(got.Written, want) {
		t.Errorf("Written = %v, want %v", got.Written, want)
	}
	if !slices.Equal(got.Removed, []string{"gone.json"}) {
		t.Errorf("Removed = %v, want [gone.json]", got.Removed)
	}
	if !h.diff(map[string]string{"a.json": "a", "b.json": "b", "gone.json": "x"}).Empty() {
		t.Error("an unchanged cache has changes")
	}
}

// A sync restores the sign-in and the cache, and each capture saves only the
// cache files changed since the cache was restored or last saved; the stored
// sign-in is user.json alone, whatever else legendary wrote (#1722).
func TestEpicAdapter_SavesOnlyChangedCacheFiles(t *testing.T) {
	stored := map[string]string{"Old.json": "old", "Same.json": "same", "Gone.json": "gone"}
	listed := map[string]string{
		"user.json":           refreshed()["user.json"],
		"assets.json":         "owned games",
		"metadata/Old.json":   "rewritten",
		"metadata/Same.json":  "same",
		"metadata/Fresh.json": "fresh",
		"metadata/Achv.json":  "defs",
	}
	fake := &fakeEpicClient{
		configured:      true,
		captureSnapshot: listed,
		libraryBatches: [][]ExternalGameEntry{{{
			ExternalID: "achv", Namespace: "ns", AchievementsTotal: new(3), achievementDefs: true,
		}}},
	}
	fake.unlocked = func(string, string) (*int, error) {
		// The achievements run rewrites one file.
		next := maps.Clone(listed)
		next["metadata/Achv.json"] = "defs v2"
		fake.captureSnapshot = next
		return new(1), nil
	}
	var saves []CacheChanges
	var signIns []map[string]string
	a := NewAdapter(fake, "user1",
		MetadataCache{Files: stored, Save: func(c CacheChanges) error { saves = append(saves, c); return nil }},
		signedIn(), func(s map[string]string) error { signIns = append(signIns, s); return nil },
	).(*Adapter)
	a.shuffle = func(int, func(i, j int)) {}

	if err := a.GetLibrary(context.Background(), 10, noBatch); err != nil {
		t.Fatalf("GetLibrary: %v", err)
	}
	for name, content := range stored {
		if fake.restoredSnapshot["metadata/"+name] != content {
			t.Errorf("restored metadata/%s = %q, want %q", name, fake.restoredSnapshot["metadata/"+name], content)
		}
	}
	if len(saves) != 2 {
		t.Fatalf("got %d cache saves, want 2: %v", len(saves), saves)
	}
	if want := map[string]string{"Old.json": "rewritten", "Fresh.json": "fresh", "Achv.json": "defs"}; !maps.Equal(saves[0].Written, want) {
		t.Errorf("first save wrote %v, want %v", saves[0].Written, want)
	}
	if !slices.Equal(saves[0].Removed, []string{"Gone.json"}) {
		t.Errorf("first save removed %v, want [Gone.json]", saves[0].Removed)
	}
	if want := map[string]string{"Achv.json": "defs v2"}; !maps.Equal(saves[1].Written, want) || len(saves[1].Removed) != 0 {
		t.Errorf("second save = %+v, want only Achv.json written", saves[1])
	}
	if len(signIns) != 2 {
		t.Fatalf("got %d sign-in saves, want 2", len(signIns))
	}
	for _, s := range signIns {
		if len(s) != 1 || s["user.json"] == "" {
			t.Errorf("stored sign-in = %v, want user.json alone", s)
		}
	}
}

// A cache save that fails is retried in full by the next capture.
func TestEpicAdapter_RetriesFailedCacheSave(t *testing.T) {
	fake := &fakeEpicClient{
		configured:      true,
		captureSnapshot: map[string]string{"user.json": refreshed()["user.json"], "metadata/A.json": "a"},
		libraryBatches: [][]ExternalGameEntry{{{
			ExternalID: "achv", Namespace: "ns", AchievementsTotal: new(3), achievementDefs: true,
		}}},
	}
	var saves []CacheChanges
	fail := true
	a := NewAdapter(fake, "user1", MetadataCache{Save: func(c CacheChanges) error {
		saves = append(saves, c)
		if fail {
			fail = false
			return errors.New("db down")
		}
		return nil
	}}, signedIn(), nil).(*Adapter)
	a.shuffle = func(int, func(i, j int)) {}

	if err := a.GetLibrary(context.Background(), 10, noBatch); err != nil {
		t.Fatalf("GetLibrary: %v", err)
	}
	if len(saves) != 2 || saves[1].Written["A.json"] != "a" {
		t.Errorf("saves = %v, want A.json saved again after the failure", saves)
	}
}

// Placeholders must never reach the cache store either.
func TestEpicAdapter_TaintedCaptureSavesNoCache(t *testing.T) {
	fake := &fakeEpicClient{
		configured:      true,
		getLibraryErr:   errors.Join(storefrontadapter.ErrRateLimited, errSnapshotTainted),
		captureSnapshot: map[string]string{"user.json": refreshed()["user.json"], "metadata/A.json": "placeholder"},
	}
	saved := false
	a := NewAdapter(fake, "user1", MetadataCache{Save: func(CacheChanges) error { saved = true; return nil }}, signedIn(), nil)
	if err := a.GetLibrary(context.Background(), 10, noBatch); !errors.Is(err, storefrontadapter.ErrRateLimited) {
		t.Errorf("err = %v, want the fetch error", err)
	}
	if saved {
		t.Error("a tainted capture's cache was saved")
	}
}
