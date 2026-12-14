package importer

import (
	"errors"

	"github.com/drzero42/nexorious/internal/apierror"
	"github.com/drzero42/nexorious/internal/db/models"
	"github.com/drzero42/nexorious/internal/services/importmodel"
	"github.com/drzero42/nexorious/internal/services/vglist"
)

// Mapper parses a source export file into canonical games. On a wrong-shape
// file it returns an error wrapping importmodel.ErrInvalidSignature.
type Mapper interface {
	Parse(raw []byte) ([]importmodel.Game, error)
}

// mapperFunc adapts a plain parse function to the Mapper interface, so a mapper
// package need not import importer to be registered.
type mapperFunc func(raw []byte) ([]importmodel.Game, error)

func (f mapperFunc) Parse(raw []byte) ([]importmodel.Game, error) { return f(raw) }

// Source is one registered mapper-based Import source. Each entry maps a
// job-source slug to its file mapper plus the display metadata the upload
// handler and the frontend source picker are driven by. Adding a source means
// adding one entry to the registry, and its description and features to the
// SPA's catalogs under importExport.sources.<slug>, which the picker shows in
// place of the English text here (TestEnglishCatalogHasEverySource).
type Source struct {
	Slug        string   `json:"slug"`         // JobSource* value, e.g. "vglist"
	DisplayName string   `json:"display_name"` // "vglist"
	Description string   `json:"description"`  // picker blurb
	Features    []string `json:"features"`     // picker bullet list
	Accept      []string `json:"accept"`       // file-input accept hints
	Mapper      Mapper   `json:"-"`
}

// registry is the ordered list of sources (stable order drives the picker).
var registry = []Source{
	{
		Slug:        models.JobSourceVglist,
		DisplayName: "vglist",
		Description: "Migrate a vglist library export (Settings → Export Library, JSON). Games are matched to IGDB by title; ambiguous matches go to review. Requires IGDB to be configured.",
		Features: []string{
			"Preserves rating, status, playtime & store provenance",
			"Matches games to IGDB",
			"Interactive review",
		},
		Accept: []string{".json", "application/json"},
		Mapper: mapperFunc(vglist.Parse),
	},
}

// Sources returns every registered Import source in stable order.
func Sources() []Source {
	out := make([]Source, len(registry))
	copy(out, registry)
	return out
}

// ParseUpload reads an uploaded export file into games with the source's
// mapper. A refusal is an *apierror.Error.
func (s Source) ParseUpload(body []byte) ([]importmodel.Game, error) {
	games, err := s.Mapper.Parse(body)
	if err != nil {
		if errors.Is(err, importmodel.ErrInvalidSignature) {
			return nil, apierror.New(apierror.NotAnExport, apierror.P("source", s.DisplayName))
		}
		return nil, apierror.New(apierror.FileParseFailed, apierror.P("error", err.Error()))
	}
	if len(games) == 0 {
		return nil, apierror.New(apierror.NoGamesInFile)
	}
	return games, nil
}
