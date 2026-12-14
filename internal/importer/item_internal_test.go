package importer

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"github.com/drzero42/nexorious/internal/services/importmodel"
)

func TestParseDate(t *testing.T) {
	tests := []struct {
		name, input string
		// want is the parsed date as "2006-01-02", or "" for nil.
		want string
	}{
		{"empty", "", ""},
		{"rfc3339", "2024-01-15T23:30:00-02:00", "2024-01-16"},
		{"date only", "2022-06-30", "2022-06-30"},
		{"unparseable", "not-a-date", ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := parseDate(tc.input)
			if tc.want == "" {
				if got != nil {
					t.Fatalf("parseDate(%q) = %v, want nil", tc.input, got)
				}
				return
			}
			if got == nil || got.Format("2006-01-02") != tc.want {
				t.Fatalf("parseDate(%q) = %v, want %s (UTC)", tc.input, got, tc.want)
			}
		})
	}
}

// An item created before the upgrade still reads as the game it imports.
func TestReadItem_ReadsEveryShape(t *testing.T) {
	day := func(tm *time.Time) string {
		if tm == nil {
			return ""
		}
		return tm.Format(time.DateOnly)
	}
	t.Run("current", func(t *testing.T) {
		in := importmodel.Game{Title: "G", CreatedAt: parseDate("2020-01-02"),
			Platforms: []importmodel.Platform{{Platform: "pc-windows", HoursPlayed: ptr(2.5)}},
			Tags:      []importmodel.Tag{{Name: "co-op", Color: ptr("#abc")}}}
		items, err := GameItems("u", []importmodel.Game{in}, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		g, err := ReadItem(items[0].SourceMetadata)
		if err != nil || !reflect.DeepEqual(g, in) {
			t.Fatalf("ReadItem = %+v, %v; want %+v", g, err, in)
		}
	})
	t.Run("earlier importmodel shape", func(t *testing.T) {
		g, err := ReadItem(json.RawMessage(`{"title":"G","play_status":"completed","created_at":"2020-01-02",
			"platforms":[{"platform":"pc-windows","storefront":"steam","acquired_date":"2019-05-06"},{"platform":"nintendo-switch"}],
			"tags":["co-op","vr"],"hours_played":3.5}`))
		if err != nil {
			t.Fatal(err)
		}
		if g.PlayStatus != "completed" || day(g.CreatedAt) != "2020-01-02" || len(g.Platforms) != 2 {
			t.Fatalf("game = %+v", g)
		}
		first, second := g.Platforms[0], g.Platforms[1]
		if day(first.AcquiredDate) != "2019-05-06" || first.HoursPlayed == nil || *first.HoursPlayed != 3.5 || second.HoursPlayed != nil {
			t.Errorf("Copies = %+v, want the date kept and the game's hours on the first Copy only", g.Platforms)
		}
		if len(g.Tags) != 2 || g.Tags[0].Name != "co-op" || g.Tags[1].Name != "vr" {
			t.Errorf("tags = %+v", g.Tags)
		}
	})
	t.Run("export record", func(t *testing.T) {
		g, err := ReadItem(json.RawMessage(`{"item_type":"game","data":{"igdb_id":7,"title":"G","personal_rating":4,
			"updated_at":"2021-03-04T05:06:07Z","platforms":[{"platform":"pc-windows","ownership_status":"borrowed","is_available":false,"hours_played":1}],
			"tags":[{"name":"co-op","color":"#abc"}]}}`))
		if err != nil {
			t.Fatal(err)
		}
		if g.IGDBID == nil || *g.IGDBID != 7 || g.PersonalRating == nil || *g.PersonalRating != 4 || day(g.UpdatedAt) != "2021-03-04" {
			t.Fatalf("game = %+v", g)
		}
		p := g.Platforms[0]
		if p.OwnershipStatus != "borrowed" || p.IsAvailable == nil || *p.IsAvailable || p.HoursPlayed == nil || *p.HoursPlayed != 1 {
			t.Errorf("Copy = %+v", p)
		}
		if g.Tags[0].Color == nil || *g.Tags[0].Color != "#abc" {
			t.Errorf("tags = %+v", g.Tags)
		}
	})
	t.Run("unreadable", func(t *testing.T) {
		if _, err := ReadItem(json.RawMessage(`{"title":1}`)); err == nil {
			t.Fatal("want an error")
		}
	})
}

func ptr[T any](v T) *T { return &v }
