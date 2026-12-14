package importer_test

import (
	"errors"
	"testing"

	"github.com/drzero42/nexorious/internal/db/models"
	"github.com/drzero42/nexorious/internal/importer"
	"github.com/drzero42/nexorious/internal/services/importmodel"
)

// vglistSource returns the registered vglist source, failing the test when
// Sources() omits it.
func vglistSource(t *testing.T) importer.Source {
	t.Helper()
	for _, s := range importer.Sources() {
		if s.Slug == models.JobSourceVglist {
			return s
		}
	}
	t.Fatal("Sources() omits vglist")
	return importer.Source{}
}

func TestSources_Vglist(t *testing.T) {
	src := vglistSource(t)
	if src.DisplayName != "vglist" {
		t.Errorf("DisplayName = %q, want vglist", src.DisplayName)
	}
	if src.Mapper == nil {
		t.Error("Mapper is nil")
	}
}

func TestVglistMapper_RejectsWrongFile(t *testing.T) {
	_, err := vglistSource(t).Mapper.Parse([]byte("Name,Added\nGame,2020\n"))
	if !errors.Is(err, importmodel.ErrInvalidSignature) {
		t.Errorf("err = %v, want wrapping ErrInvalidSignature", err)
	}
}

func TestVglistMapper_ParsesMinimalExport(t *testing.T) {
	games, err := vglistSource(t).Mapper.Parse([]byte(`[{"game":{"name":"Celeste"},"platforms":[],"stores":[]}]`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(games) != 1 || games[0].Title != "Celeste" {
		t.Fatalf("games = %+v, want one Celeste", games)
	}
}
