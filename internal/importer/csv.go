package importer

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/drzero42/nexorious/internal/apierror"
	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/services/csvmap"
	"github.com/drzero42/nexorious/internal/services/importmodel"
)

// csvMapping is the flat, frontend-shaped Mapping the mapping dialog POSTs as
// the "mapping" form field. buildCSVConfig translates it to a csvmap.Config
// (simple subset only).
type csvMapping struct {
	Columns struct {
		Title        string `json:"title"`
		IGDBID       string `json:"igdb_id"`
		Platform     string `json:"platform"`
		Storefront   string `json:"storefront"`
		Rating       string `json:"rating"`
		Notes        string `json:"notes"`
		AcquiredDate string `json:"acquired_date"`
		HoursPlayed  string `json:"hours_played"`
		Tags         string `json:"tags"`
		Loved        string `json:"loved"`
	} `json:"columns"`
	Status struct {
		Column   string            `json:"column"`
		ValueMap map[string]string `json:"value_map"`
	} `json:"status"`
	RatingScale  int  `json:"rating_scale"`
	MergeByTitle bool `json:"merge_by_title"`
}

// buildCSVConfig translates the dialog Mapping into a csvmap.Config expressing
// only the simple subset. It errors on an empty title, an invalid rating
// scale or a status value mapped to an unknown play status; advanced engine
// slots are never populated.
func buildCSVConfig(m csvMapping) (csvmap.Config, error) {
	if strings.TrimSpace(m.Columns.Title) == "" {
		return csvmap.Config{}, apierror.New(apierror.CSVTitleColumnRequired)
	}

	cfg := csvmap.Config{
		Columns: csvmap.ColumnMap{
			Title:  m.Columns.Title,
			IGDBID: m.Columns.IGDBID,
			Tags:   m.Columns.Tags,
			Loved:  m.Columns.Loved,
		},
		Grouping: csvmap.GroupingConfig{MergeByTitle: m.MergeByTitle},
	}

	if m.Columns.Notes != "" {
		cfg.Notes.Column = m.Columns.Notes
	}

	if m.Status.Column != "" {
		sc, err := buildStatusColumn(m.Status.Column, m.Status.ValueMap)
		if err != nil {
			return csvmap.Config{}, err
		}
		cfg.Status.Column = sc
	}

	if m.Columns.Platform != "" {
		cfg.Platform.Simple = &csvmap.PlatformSimple{
			PlatformColumn:     m.Columns.Platform,
			StorefrontColumn:   m.Columns.Storefront,
			AcquiredDateColumn: m.Columns.AcquiredDate,
		}
	}

	if m.Columns.Rating != "" {
		if m.RatingScale != 5 && m.RatingScale != 10 && m.RatingScale != 100 {
			return csvmap.Config{}, apierror.New(apierror.CSVRatingScale)
		}
		cfg.Columns.Rating = m.Columns.Rating
		cfg.Rating = &csvmap.RatingConfig{Scale: m.RatingScale, Truncate: false}
	}

	if m.Columns.HoursPlayed != "" {
		cfg.Columns.HoursPlayed = m.Columns.HoursPlayed
		cfg.Duration = &csvmap.DurationConfig{Format: "decimal"}
	}

	return cfg, nil
}

// csvWishlistTarget is the value_map target that marks a source value as
// wishlisted rather than giving it a play status.
const csvWishlistTarget = "wishlisted"

// buildStatusColumn translates the mapping's value_map: a value mapped to
// csvWishlistTarget goes to Wishlist, any other target must be a valid play
// status. An invalid target is an error, so a bad mapping is rejected before
// the import starts.
func buildStatusColumn(column string, valueMap map[string]string) (*csvmap.StatusColumn, error) {
	sc := &csvmap.StatusColumn{
		Column:   column,
		ValueMap: make(map[string]enum.PlayStatus, len(valueMap)),
		Default:  enum.PlayStatusNotStarted,
	}
	for k, v := range valueMap {
		key := strings.ToLower(strings.TrimSpace(k))
		if v == csvWishlistTarget {
			sc.Wishlist = append(sc.Wishlist, key)
			continue
		}
		ps := enum.PlayStatus(v)
		if !ps.Valid() {
			return nil, fmt.Errorf("status value %q maps to unknown play status %q", k, v)
		}
		sc.ValueMap[key] = ps
	}
	return sc, nil
}

const csvDistinctCap = 50

// CSVColumn is one column's name plus a capped set of its distinct non-empty
// values, used to drive the mapping dialog's status-value rows.
type CSVColumn struct {
	Name              string   `json:"name"`
	DistinctValues    []string `json:"distinct_values"`
	DistinctTruncated bool     `json:"distinct_truncated"`
}

// CSVPreset is one selectable known CSV format for the import dialog dropdown.
type CSVPreset struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
}

// presetList lists every registered CSV Preset in registry order.
func presetList() []CSVPreset {
	presets := make([]CSVPreset, 0)
	for _, p := range csvmap.Presets() {
		presets = append(presets, CSVPreset{Slug: p.Slug, Name: p.DisplayName})
	}
	return presets
}

// detectPreset returns the first registered Preset whose signature matches the
// uploaded header, or nil if none match. Presets with an empty signature are
// skipped: csvmap.MatchesSignature treats an empty signature as "matches
// anything", which is correct for the manual/generic path but must never
// auto-match here. First match in registry order wins.
func detectPreset(header []string) *CSVPreset {
	for _, p := range csvmap.Presets() {
		if len(p.Config.Signature) == 0 {
			continue
		}
		if csvmap.MatchesSignature(header, p.Config) {
			return &CSVPreset{Slug: p.Slug, Name: p.DisplayName}
		}
	}
	return nil
}

// CSVInspection is what the mapping dialog is driven by: the file's headers,
// data-row count, per-column distinct values, a guessed Mapping, the Presets
// to choose from and the Preset the header matched.
type CSVInspection struct {
	Headers          []string                `json:"headers"`
	RowCount         int                     `json:"row_count"`
	Columns          []CSVColumn             `json:"columns"`
	SuggestedMapping csvmap.SuggestedMapping `json:"suggested_mapping"`
	Presets          []CSVPreset             `json:"presets"`
	Detected         *CSVPreset              `json:"detected,omitempty"`
}

// readCSV reads an uploaded CSV into records, records[0] being the header. It
// refuses a file that does not parse or has no rows.
func readCSV(body []byte) ([][]string, error) {
	records, err := csvmap.ReadRecords(body)
	if err != nil {
		return nil, apierror.New(apierror.CSVParseFailed, apierror.P("error", err.Error()))
	}
	if len(records) == 0 {
		return nil, apierror.New(apierror.CSVEmpty)
	}
	return records, nil
}

// InspectCSV reads an uploaded CSV for the mapping dialog.
func InspectCSV(body []byte) (CSVInspection, error) {
	records, err := readCSV(body)
	if err != nil {
		return CSVInspection{}, err
	}
	cols, suggested := scanCSV(records)
	return CSVInspection{
		Headers:          records[0],
		RowCount:         len(records) - 1,
		Columns:          cols,
		SuggestedMapping: suggested,
		Presets:          presetList(),
		Detected:         detectPreset(records[0]),
	}, nil
}

// scanCSV computes, in one pass over the data rows, each column's capped set of
// distinct non-empty values and a data-refined suggested mapping (rating scale
// from the observed max; status value-map from the status column's distinct
// values). records[0] is the header. Shared by inspection and the auto import
// path so the inspect-time and import-time guesses cannot drift.
func scanCSV(records [][]string) (cols []CSVColumn, suggested csvmap.SuggestedMapping) {
	header := records[0]
	suggested = csvmap.GuessColumns(header)
	ratingIdx := -1
	if suggested.Columns.Rating != "" {
		for i, name := range header {
			if name == suggested.Columns.Rating {
				ratingIdx = i
				break
			}
		}
	}

	cols = make([]CSVColumn, len(header))
	seen := make([]map[string]bool, len(header))
	for i, name := range header {
		cols[i] = CSVColumn{Name: name, DistinctValues: []string{}}
		seen[i] = map[string]bool{}
	}

	var ratingMax float64
	for _, rec := range records[1:] {
		for i := range header {
			if i >= len(rec) {
				continue
			}
			v := strings.TrimSpace(rec[i])
			if i == ratingIdx && v != "" {
				if f, perr := strconv.ParseFloat(v, 64); perr == nil && f > ratingMax {
					ratingMax = f
				}
			}
			if v == "" || cols[i].DistinctTruncated || seen[i][v] {
				continue
			}
			if len(cols[i].DistinctValues) < csvDistinctCap {
				seen[i][v] = true
				cols[i].DistinctValues = append(cols[i].DistinctValues, v)
			} else {
				cols[i].DistinctTruncated = true
			}
		}
	}

	if suggested.Columns.Rating != "" {
		suggested.RatingScale = csvmap.GuessRatingScale(ratingMax)
	}
	if suggested.Status.Column != "" {
		for _, col := range cols {
			if col.Name == suggested.Status.Column {
				suggested.Status.ValueMap = csvmap.GuessStatusValueMap(col.DistinctValues)
				break
			}
		}
	}
	return cols, suggested
}

// CSVAutoDetection is the outcome of the import-time detect-or-guess policy:
// either a Preset matched by header signature, or a data-refined guessed
// Mapping. Config is what csvmap.Parse runs with.
type CSVAutoDetection struct {
	Config   csvmap.Config
	Detected *CSVPreset               // non-nil when a preset signature matched
	Mapping  *csvmap.SuggestedMapping // non-nil when guessed (no preset matched)
}

// detectCSVAuto applies the detect-or-guess policy to a parsed CSV:
// a matching Preset wins; otherwise the data-refined GuessColumns mapping is
// used, or a CSVNoTitleDetected error if that yields no title column.
func detectCSVAuto(records [][]string) (CSVAutoDetection, error) {
	header := records[0]
	if d := detectPreset(header); d != nil {
		cfg, ok := csvmap.PresetBySlug(d.Slug)
		if !ok {
			return CSVAutoDetection{}, fmt.Errorf("detected preset %q is not registered", d.Slug)
		}
		return CSVAutoDetection{Config: cfg, Detected: d}, nil
	}
	_, suggested := scanCSV(records)
	if strings.TrimSpace(suggested.Columns.Title) == "" {
		return CSVAutoDetection{}, apierror.New(apierror.CSVNoTitleDetected)
	}
	cfg, err := buildCSVConfig(suggestedToCSVMapping(suggested))
	if err != nil {
		return CSVAutoDetection{}, err
	}
	return CSVAutoDetection{Config: cfg, Mapping: &suggested}, nil
}

// suggestedToCSVMapping copies a csvmap.SuggestedMapping into the flat
// csvMapping shape buildCSVConfig consumes (the two share an identical JSON
// layout), so the guessed mapping flows through the same translation as a
// user-submitted one.
func suggestedToCSVMapping(s csvmap.SuggestedMapping) csvMapping {
	var m csvMapping
	m.Columns.Title = s.Columns.Title
	m.Columns.IGDBID = s.Columns.IGDBID
	m.Columns.Platform = s.Columns.Platform
	m.Columns.Storefront = s.Columns.Storefront
	m.Columns.Rating = s.Columns.Rating
	m.Columns.Notes = s.Columns.Notes
	m.Columns.AcquiredDate = s.Columns.AcquiredDate
	m.Columns.HoursPlayed = s.Columns.HoursPlayed
	m.Columns.Tags = s.Columns.Tags
	m.Columns.Loved = s.Columns.Loved
	m.Status.Column = s.Status.Column
	m.Status.ValueMap = make(map[string]string, len(s.Status.ValueMap))
	for k, v := range s.Status.ValueMap {
		m.Status.ValueMap[k] = string(v)
	}
	m.RatingScale = s.RatingScale
	m.MergeByTitle = s.MergeByTitle
	return m
}

// ParseCSV reads an uploaded CSV into games with the config its upload asks
// for:
//   - a format naming a Preset (other than "generic") runs that Preset, and
//     any mapping is ignored;
//   - no format and no mapping detects a Preset from the header, or else
//     guesses a Mapping from the columns, and the returned CSVAutoDetection says
//     which;
//   - otherwise mappingJSON is the Mapping the user submitted.
//
// A refusal is an *apierror.Error, or an error whose text is the reason.
func ParseCSV(body []byte, format, mappingJSON string) ([]importmodel.Game, *CSVAutoDetection, error) {
	format = strings.TrimSpace(format)
	var cfg csvmap.Config
	var autoRes *CSVAutoDetection
	switch {
	case format != "" && format != "generic":
		preset, ok := csvmap.PresetBySlug(format)
		if !ok {
			return nil, nil, errors.New("unknown CSV format: " + format)
		}
		cfg = preset
	case format == "" && strings.TrimSpace(mappingJSON) == "":
		records, err := readCSV(body)
		if err != nil {
			return nil, nil, err
		}
		res, err := detectCSVAuto(records)
		if err != nil {
			return nil, nil, err
		}
		cfg = res.Config
		autoRes = &res
	default:
		// A mapping is required (covers format=generic with no mapping).
		if mappingJSON == "" {
			return nil, nil, errors.New("missing mapping field")
		}
		var mapping csvMapping
		if err := json.Unmarshal([]byte(mappingJSON), &mapping); err != nil {
			return nil, nil, errors.New("invalid mapping JSON")
		}
		built, err := buildCSVConfig(mapping)
		if err != nil {
			return nil, nil, err
		}
		cfg = built
	}

	games, err := csvmap.Parse(body, cfg)
	if err != nil {
		if errors.Is(err, importmodel.ErrInvalidSignature) {
			return nil, nil, apierror.New(apierror.CSVFormatMismatch)
		}
		return nil, nil, apierror.New(apierror.CSVParseFailed, apierror.P("error", err.Error()))
	}
	if len(games) == 0 {
		return nil, nil, apierror.New(apierror.NoGamesInFile)
	}
	return games, autoRes, nil
}
