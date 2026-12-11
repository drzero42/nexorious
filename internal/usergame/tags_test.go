package usergame

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/drzero42/nexorious/internal/apierror"
	"github.com/drzero42/nexorious/internal/db/models"
)

// wantCode fails unless err is the coded API error code.
func wantCode(t *testing.T, err error, code apierror.Code) {
	t.Helper()
	var coded *apierror.Error
	if !errors.As(err, &coded) || coded.Code() != code {
		t.Fatalf("err = %v, want %s", err, apierror.New(code).Message())
	}
}

func tagNames(t *testing.T, userID string) []string {
	t.Helper()
	var names []string
	if err := testDB.NewSelect().Model((*models.Tag)(nil)).Column("name").
		Where("user_id = ?", userID).Order("name").Scan(context.Background(), &names); err != nil {
		t.Fatal(err)
	}
	return names
}

func TestNormalizeTagName(t *testing.T) {
	hundred := strings.Repeat("æ", 100) // 200 bytes, 100 characters
	cases := []struct {
		in, want string
		code     apierror.Code
	}{
		{in: "  rpg  ", want: "rpg"},
		{in: hundred, want: hundred},
		{in: "   ", code: apierror.TagNameRequired},
		{in: hundred + "æ", code: apierror.TagNameTooLong},
	}
	for _, c := range cases {
		got, err := NormalizeTagName(c.in)
		if c.want != "" {
			if err != nil || got != c.want {
				t.Errorf("NormalizeTagName(%q) = %q, %v; want %q", c.in, got, err, c.want)
			}
			continue
		}
		wantCode(t, err, c.code)
		if !errors.Is(err, ErrValidation) {
			t.Errorf("NormalizeTagName(%q) error does not wrap ErrValidation", c.in)
		}
	}
}

func TestCreateTag_CaseVariantIsTaken(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()
	u := seedUser(t)
	if _, err := CreateTag(ctx, testDB, u, " RPG ", nil); err != nil {
		t.Fatalf("create RPG: %v", err)
	}
	_, err := CreateTag(ctx, testDB, u, "rpg", nil)
	wantCode(t, err, apierror.TagNameTaken)
	if !errors.Is(err, ErrConflict) {
		t.Errorf("err does not wrap ErrConflict: %v", err)
	}
	// Another user may have the same name.
	if _, err := CreateTag(ctx, testDB, seedUser(t), "rpg", nil); err != nil {
		t.Fatalf("other user's rpg: %v", err)
	}
	if got := tagNames(t, u); len(got) != 1 || got[0] != "RPG" {
		t.Errorf("tags = %v, want [RPG]", got)
	}
}

func TestUpdateTag_Rename(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()
	u := seedUser(t)
	rpg, err := CreateTag(ctx, testDB, u, "RPG", nil)
	if err != nil {
		t.Fatal(err)
	}
	indie, err := CreateTag(ctx, testDB, u, "Indie", nil)
	if err != nil {
		t.Fatal(err)
	}

	_, err = UpdateTag(ctx, testDB, u, indie.ID, TagUpdate{Name: strptr("rpg")})
	wantCode(t, err, apierror.TagNameTaken)

	got, err := UpdateTag(ctx, testDB, u, rpg.ID, TagUpdate{Name: strptr("rpg")})
	if err != nil {
		t.Fatalf("rename to own case variant: %v", err)
	}
	if got.Name != "rpg" || got.ID != rpg.ID {
		t.Errorf("renamed tag = %+v", got)
	}

	_, err = UpdateTag(ctx, testDB, u, rpg.ID, TagUpdate{Name: strptr(strings.Repeat("x", 101))})
	wantCode(t, err, apierror.TagNameTooLong)

	_, err = UpdateTag(ctx, testDB, seedUser(t), rpg.ID, TagUpdate{Name: strptr("x")})
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("another user's tag: err = %v, want ErrNotFound", err)
	}
}

func TestUpdateTag_Color(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()
	u := seedUser(t)
	tag, err := CreateTag(ctx, testDB, u, "RPG", strptr("#ff0000"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := UpdateTag(ctx, testDB, u, tag.ID, TagUpdate{ClearColor: true})
	if err != nil {
		t.Fatal(err)
	}
	if got.Color != nil || got.Name != "RPG" {
		t.Errorf("after clearing colour: %+v", got)
	}
	if _, err := UpdateTag(ctx, testDB, u, tag.ID, TagUpdate{}); !errors.Is(err, ErrValidation) {
		t.Errorf("empty update: err = %v, want ErrValidation", err)
	}
}

func TestDeleteTag(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()
	u := seedUser(t)
	tag, err := CreateTag(ctx, testDB, u, "RPG", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := DeleteTag(ctx, testDB, seedUser(t), tag.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("another user's tag: err = %v, want ErrNotFound", err)
	}
	if err := DeleteTag(ctx, testDB, u, tag.ID); err != nil {
		t.Fatal(err)
	}
	if got := tagNames(t, u); len(got) != 0 {
		t.Errorf("tags after delete = %v", got)
	}
}

// An import (TagMerge) trims a name onto an existing case variant, and skips
// an invalid name rather than failing the game.
func TestAcquire_TagMergeAppliesNameRule(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()
	u := seedUser(t)
	seedGame(t, 300, "Hades")
	rpg, err := CreateTag(ctx, testDB, u, "RPG", nil)
	if err != nil {
		t.Fatal(err)
	}
	hundred := strings.Repeat("ø", 100)
	res, err := Acquire(ctx, testDB, AcquireParams{
		UserID: u, GameID: 300, Mode: ModeImport,
		Platforms: []PlatformInput{{Platform: strptr("pc-windows")}},
		Tags: []TagInput{
			{Name: "  rpg  "}, {Name: "RPG"}, {Name: "   "},
			{Name: hundred}, {Name: hundred + "ø"},
		},
		TagMode: TagMerge,
	})
	if err != nil {
		t.Fatalf("acquire: %v", err)
	}
	if res.TagsAdded != 2 {
		t.Errorf("TagsAdded = %d, want 2", res.TagsAdded)
	}
	if got := tagNames(t, u); len(got) != 2 || got[0] != "RPG" || got[1] != hundred {
		t.Errorf("tags = %v, want [RPG %s]", got, hundred)
	}
	n, err := testDB.NewSelect().Model((*models.UserGameTag)(nil)).
		Where("user_game_id = ? AND tag_id = ?", res.UserGameID, rpg.ID).Count(ctx)
	if err != nil || n != 1 {
		t.Errorf("links to RPG = %d, %v; want 1", n, err)
	}
}

// ReplaceTags skips an invalid name too, the same as the merge path.
func TestReplaceTags_SkipsInvalidNames(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()
	u := seedUser(t)
	ug := seedUserGame(t, u, 301)
	if err := ReplaceTags(ctx, testDB, ug, u, []string{"ok", strings.Repeat("x", 101), ""}); err != nil {
		t.Fatal(err)
	}
	if got := tagNames(t, u); len(got) != 1 || got[0] != "ok" {
		t.Errorf("tags = %v, want [ok]", got)
	}
}

func TestResolveOrCreateTag_Concurrent(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()
	u := seedUser(t)
	for i := range 20 {
		name := "new-" + strings.Repeat("x", i)
		var wg sync.WaitGroup
		ids := make([]string, 2)
		errs := make([]error, 2)
		start := make(chan struct{})
		for j := range 2 {
			wg.Go(func() {
				<-start
				ids[j], errs[j] = ResolveOrCreateTag(ctx, testDB, u, name, nil)
			})
		}
		close(start)
		wg.Wait()
		if errs[0] != nil || errs[1] != nil {
			t.Fatalf("resolve %q: %v / %v", name, errs[0], errs[1])
		}
		if ids[0] != ids[1] {
			t.Fatalf("resolve %q: ids %s and %s differ", name, ids[0], ids[1])
		}
	}
}

// Two imports adding the same new tags in opposite orders, each in its own
// transaction, both commit onto one set of tags rather than deadlocking.
func TestAcquire_ConcurrentTagMergeOppositeOrders(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()
	u := seedUser(t)
	for i := range 10 {
		a, b := fmt.Sprintf("alpha-%d", i), fmt.Sprintf("beta-%d", i)
		orders := [][]TagInput{{{Name: a}, {Name: b}}, {{Name: b}, {Name: a}}}
		errs := make([]error, 2)
		start := make(chan struct{})
		var wg sync.WaitGroup
		for j := range 2 {
			gameID := int32(400 + 2*i + j)
			seedGame(t, gameID, fmt.Sprintf("Game %d", gameID))
			wg.Go(func() {
				<-start
				_, errs[j] = Acquire(ctx, testDB, AcquireParams{
					UserID: u, GameID: gameID, Mode: ModeImport,
					Platforms: []PlatformInput{{Platform: strptr("pc-windows")}},
					Tags:      orders[j], TagMode: TagMerge,
				})
			})
		}
		close(start)
		wg.Wait()
		if errs[0] != nil || errs[1] != nil {
			t.Fatalf("round %d: %v / %v", i, errs[0], errs[1])
		}
	}
	if got := tagNames(t, u); len(got) != 20 {
		t.Errorf("tags = %v, want 20", got)
	}
}
