package importer_test

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/drzero42/nexorious/internal/apierror"
	"github.com/drzero42/nexorious/internal/importer"
)

func TestReadExport_AcceptsAndRefuses(t *testing.T) {
	cases := []struct {
		name string
		body string
		want *apierror.Code // nil = accepted
	}{
		{"current version", `{"format":"nexorious-library","version":"2.1","games":[{"igdb_id":1}]}`, nil},
		{"version 2.0", `{"format":"nexorious-library","version":"2.0","games":[{"igdb_id":1}]}`, nil},
		{"no format", `{"version":"2.1","games":[{"igdb_id":1}]}`, nil},
		{"other format", `{"format":"something-else","version":"2.1","games":[{"igdb_id":1}]}`, &apierror.UnsupportedImportFile},
		{"unknown version", `{"format":"nexorious-library","version":"3.0","games":[{"igdb_id":1}]}`, &apierror.UnsupportedImportFile},
		{"no version", `{"games":[{"igdb_id":1}]}`, &apierror.UnsupportedImportFile},
		{"legacy 1.x", `{"export_version":"1.2","games":[{"igdb_id":1}]}`, &apierror.UnsupportedLegacyFile},
		{"not JSON", `not json`, &apierror.FileNotJSON},
		{"empty games", `{"version":"2.1","games":[]}`, &apierror.NoGamesArray},
		{"no games", `{"version":"2.1"}`, &apierror.NoGamesArray},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := importer.ReadExport([]byte(tc.body))
			if tc.want == nil {
				if err != nil {
					t.Fatalf("err = %v, want accepted", err)
				}
				return
			}
			var coded *apierror.Error
			if !errors.As(err, &coded) {
				t.Fatalf("err = %v, want apierror %s", err, tc.want.ID())
			}
			if coded.Code() != *tc.want {
				t.Errorf("code = %s, want %s", coded.Code().ID(), tc.want.ID())
			}
		})
	}
}

func TestReadExport_ReturnsGamesAndPools(t *testing.T) {
	up, err := importer.ReadExport([]byte(`{"version":"2.1","games":[{"igdb_id":1},{"igdb_id":2}],"pools":[{"name":"P"}]}`))
	if err != nil {
		t.Fatalf("ReadExport: %v", err)
	}
	if len(up.Games) != 2 {
		t.Errorf("games = %d, want 2", len(up.Games))
	}
	if !up.HasPools() {
		t.Error("HasPools = false, want true")
	}

	up, err = importer.ReadExport([]byte(`{"version":"2.0","games":[{"igdb_id":1}],"pools":null}`))
	if err != nil {
		t.Fatalf("ReadExport: %v", err)
	}
	if up.HasPools() {
		t.Error("HasPools = true for null pools, want false")
	}
}

// TestNewExport_KeepsTheFileShape pins the envelope's keys and their order:
// an export made now must still import into an older release.
func TestNewExport_KeepsTheFileShape(t *testing.T) {
	doc := importer.NewExport([]importer.ExportGame{}, []importer.ExportPool{})
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if string(m["format"]) != `"nexorious-library"` || string(m["version"]) != `"2.1"` {
		t.Errorf("format/version = %s/%s", m["format"], m["version"])
	}
	want := `{"format":"nexorious-library","version":"2.1","exported_at":` + string(m["exported_at"]) + `,"games":[],"pools":[]}`
	if string(raw) != want {
		t.Errorf("envelope = %s\nwant      %s", raw, want)
	}
}
