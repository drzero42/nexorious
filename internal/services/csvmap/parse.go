package csvmap

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/notehtml"
	"github.com/drzero42/nexorious/internal/services/importmodel"
)

// normKey lowercases and trims a string for case-insensitive matching.
func normKey(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

// buildIndex maps each normalized header name to its column position (first wins).
func buildIndex(header []string) map[string]int {
	m := make(map[string]int, len(header))
	for i, name := range header {
		k := normKey(name)
		if _, ok := m[k]; !ok {
			m[k] = i
		}
	}
	return m
}

// cell returns the trimmed value of colName in rec, or "" if the column is
// unconfigured, absent from the header, or past the end of a ragged row.
func cell(rec []string, idx map[string]int, colName string) string {
	if colName == "" {
		return ""
	}
	i, ok := idx[normKey(colName)]
	if !ok || i >= len(rec) {
		return ""
	}
	return strings.TrimSpace(rec[i])
}

// decodeKeys returns the values a column yields under format f. Scalar: the cell
// as a single value (nil if blank). JSON-keys: the keys of a JSON object (nil for
// "", "{}", a non-object, or unparseable JSON). Object key order is undefined;
// callers that must pick one value apply an explicit precedence.
func decodeKeys(cell string, f ColumnFormat) []string {
	if cell == "" {
		return nil
	}
	if f != FormatJSONKeys {
		return []string{cell}
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal([]byte(cell), &obj); err != nil {
		return nil
	}
	if len(obj) == 0 {
		return nil
	}
	keys := make([]string, 0, len(obj))
	for k := range obj {
		keys = append(keys, k)
	}
	return keys
}

// MatchesSignature reports whether every name in cfg.Signature is present in
// headers (compared normalized). A nil/empty Signature always matches — the
// generic mapping path accepts any non-empty CSV.
func MatchesSignature(headers []string, cfg Config) bool {
	if len(cfg.Signature) == 0 {
		return true
	}
	present := make(map[string]bool, len(headers))
	for _, h := range headers {
		present[normKey(h)] = true
	}
	for _, name := range cfg.Signature {
		if !present[normKey(name)] {
			return false
		}
	}
	return true
}

// Parse maps a CSV export into canonical games per cfg. On a wrong-shape file
// (failed Signature) it returns an error wrapping importmodel.ErrInvalidSignature.
func Parse(raw []byte, cfg Config) ([]importmodel.Game, error) {
	if err := validate(cfg); err != nil {
		return nil, err
	}
	records, err := ReadRecords(raw)
	if err != nil {
		return nil, err
	}
	if len(records) == 0 {
		return nil, io.EOF
	}

	header := records[0]
	if !MatchesSignature(header, cfg) {
		return nil, fmt.Errorf("csv does not match the expected format: %w", importmodel.ErrInvalidSignature)
	}
	idx := buildIndex(header)

	return buildGames(records[1:], idx, cfg), nil
}

// buildGames dispatches between copy-row grouping, merge-by-title, and one-row.
func buildGames(rows [][]string, idx map[string]int, cfg Config) []importmodel.Game {
	if cfg.Grouping.CopyRows != nil {
		return buildGrouped(rows, idx, cfg)
	}
	if cfg.Grouping.MergeByTitle {
		return buildMerged(rows, idx, cfg)
	}
	games := make([]importmodel.Game, 0, len(rows))
	for _, rec := range rows {
		if g, hours, ok := extractGame(rec, idx, cfg); ok {
			g.PutHoursOnFirstCopy(hours)
			games = append(games, g)
		}
	}
	return games
}

// platKey is the (platform, storefront) dedupe key for an ownership entry.
func platKey(p importmodel.Platform) string {
	sf := ""
	if p.Storefront != nil {
		sf = *p.Storefront
	}
	return p.Platform + "\x00" + sf
}

// buildMerged collapses rows sharing a normalized title into one game: the first
// row establishes all scalar fields; every row contributes platform entries,
// union-deduped on (platform, storefront). Output order is first-seen order.
func buildMerged(rows [][]string, idx map[string]int, cfg Config) []importmodel.Game {
	type entry struct {
		game  importmodel.Game
		hours *float64
		seen  map[string]bool
	}
	var order []string
	byTitle := map[string]*entry{}
	for _, rec := range rows {
		g, hours, ok := extractGame(rec, idx, cfg)
		if !ok {
			continue
		}
		key := normKey(g.Title)
		e, exists := byTitle[key]
		if !exists {
			e = &entry{game: g, hours: hours, seen: map[string]bool{}}
			for _, p := range g.Platforms {
				e.seen[platKey(p)] = true
			}
			byTitle[key] = e
			order = append(order, key)
			continue
		}
		for _, p := range g.Platforms {
			k := platKey(p)
			if e.seen[k] {
				continue
			}
			e.seen[k] = true
			e.game.Platforms = append(e.game.Platforms, p)
		}
	}
	out := make([]importmodel.Game, 0, len(order))
	for _, key := range order {
		e := byTitle[key]
		e.game.PutHoursOnFirstCopy(e.hours)
		out = append(out, e.game)
	}
	return out
}

// extractStatus resolves the shelf-derived play_status and the wishlist flag from
// the status column (scalar or JSON-keys). A value listed in Wishlist sets
// wishlisted; the mapped values are play_status candidates, resolved by
// Precedence (first listed present wins), else the single candidate (scalar
// case), else Default.
func extractStatus(rec []string, idx map[string]int, cfg Config) (status enum.PlayStatus, wishlisted bool) {
	if cfg.Status.Column == nil {
		return enum.PlayStatusNotStarted, false
	}
	sc := cfg.Status.Column
	def := sc.Default
	if def == "" {
		def = enum.PlayStatusNotStarted
	}
	present := map[string]enum.PlayStatus{} // normalized source value -> mapped play_status
	for _, v := range decodeKeys(cell(rec, idx, sc.Column), sc.Format) {
		nv := normKey(v)
		if slices.ContainsFunc(sc.Wishlist, func(w string) bool { return normKey(w) == nv }) {
			wishlisted = true
			continue
		}
		if mapped, ok := sc.ValueMap[nv]; ok {
			present[nv] = mapped
		}
	}
	// When Precedence is set, a mapped candidate must appear in it to be chosen;
	// a candidate absent from Precedence falls through to Default. List every
	// status-bearing source value in Precedence.
	for _, p := range sc.Precedence {
		if s, ok := present[normKey(p)]; ok {
			return s, wishlisted
		}
	}
	if len(sc.Precedence) == 0 {
		for _, s := range present { // scalar case: at most one entry
			return s, wishlisted
		}
	}
	return def, wishlisted
}

// extractRating normalizes a raw rating to whole 1-5 stars per cfg.Rating.
// Returns nil when ratings are disabled, the cell is empty/invalid, or the
// result is <= 0.
func extractRating(raw string, cfg Config) *int32 {
	if cfg.Rating == nil || raw == "" {
		return nil
	}
	f, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return nil
	}
	stars := f / float64(cfg.Rating.Scale) * 5.0
	var v int32
	if cfg.Rating.Truncate {
		v = int32(math.Trunc(stars))
	} else {
		v = int32(math.Round(stars))
	}
	if v <= 0 {
		return nil
	}
	if v > 5 {
		v = 5
	}
	return &v
}

var defaultTruthy = []string{"1", "true", "yes"}

// extractLoved reports whether the loved cell matches a truthy value.
func extractLoved(rec []string, idx map[string]int, cfg Config) bool {
	if cfg.Columns.Loved == "" {
		return false
	}
	v := normKey(cell(rec, idx, cfg.Columns.Loved))
	if v == "" {
		return false
	}
	truthy := cfg.TruthyValues
	if truthy == nil {
		truthy = defaultTruthy
	}
	for _, t := range truthy {
		if normKey(t) == v {
			return true
		}
	}
	return false
}

// splitTrim splits raw on sep, trims each piece, and drops empties. Order
// preserved; duplicates are NOT removed (callers dedupe as their semantics need).
// An empty sep yields no values (rather than exploding raw into runes).
func splitTrim(raw, sep string) []string {
	if raw == "" || sep == "" {
		return nil
	}
	var out []string
	for _, p := range strings.Split(raw, sep) {
		if s := strings.TrimSpace(p); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// extractTags splits, trims, drops empties, and order-preserving dedupes the tag cell.
func extractTags(rec []string, idx map[string]int, cfg Config) []string {
	raw := cell(rec, idx, cfg.Columns.Tags)
	if raw == "" {
		return nil
	}
	sep := cfg.TagSeparator
	if sep == "" {
		sep = ","
	}
	var out []string
	seen := map[string]bool{}
	for _, tag := range splitTrim(raw, sep) {
		if seen[tag] {
			continue
		}
		seen[tag] = true
		out = append(out, tag)
	}
	return out
}

// extractDate parses a date cell with cfg.DateLayout. With no DateLayout (or
// the ISO layout) it accepts ISO "2006-01-02" input and rejects anything else.
// Empty or invalid input yields nil.
func extractDate(raw string, cfg Config) *time.Time {
	if raw == "" {
		return nil
	}
	layout := cfg.DateLayout
	if layout == "" {
		layout = "2006-01-02"
	}
	tm, err := time.Parse(layout, raw)
	if err != nil {
		return nil
	}
	day := time.Date(tm.Year(), tm.Month(), tm.Day(), 0, 0, 0, 0, time.UTC)
	return &day
}

// extractHours parses the hours_played cell per cfg.Duration.Format: "decimal"
// (strconv float) or "h:mm" (H:MM clock).
func extractHours(rec []string, idx map[string]int, cfg Config) *float64 {
	if cfg.Duration == nil {
		return nil
	}
	raw := cell(rec, idx, cfg.Columns.HoursPlayed)
	if raw == "" {
		return nil
	}
	if normKey(cfg.Duration.Format) == "h:mm" {
		return parseHMM(raw)
	}
	f, err := strconv.ParseFloat(raw, 64)
	if err != nil || f <= 0 {
		return nil
	}
	return &f
}

// statusRank orders completion tiers so the highest across play-log entries wins.
var statusRank = map[enum.PlayStatus]int{enum.PlayStatusCompleted: 1, enum.PlayStatusMastered: 2, enum.PlayStatusDominated: 3}

// extractPlayLog sums the seconds field into hours_played and maps the highest
// recognized completion tier to a play_status. Non-array/blank/malformed input,
// zero seconds, and unrecognized tiers yield nil hours / "" tier respectively.
func extractPlayLog(rec []string, idx map[string]int, cfg Config) (hours *float64, tierStatus enum.PlayStatus) {
	pl := cfg.PlayLog
	if pl == nil {
		return nil, ""
	}
	raw := cell(rec, idx, pl.Column)
	if raw == "" {
		return nil, ""
	}
	var entries []map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &entries); err != nil {
		return nil, ""
	}
	var totalSeconds float64
	bestRank := 0
	for _, e := range entries {
		if rs, ok := e[pl.SecondsField]; ok {
			var sec float64
			if json.Unmarshal(rs, &sec) == nil && sec > 0 {
				totalSeconds += sec
			}
		}
		if rt, ok := e[pl.CompletionField]; ok {
			var tier string
			if json.Unmarshal(rt, &tier) == nil {
				if st, ok := pl.CompletionMap[normKey(tier)]; ok && statusRank[st] > bestRank {
					bestRank = statusRank[st]
					tierStatus = st
				}
			}
		}
	}
	if totalSeconds > 0 {
		h := totalSeconds / 3600.0
		hours = &h
	}
	return hours, tierStatus
}

// extractIGDBID parses the configured IGDB-id cell into a positive int32. A
// missing/unconfigured column, blank, non-numeric, zero, negative, or
// out-of-int32-range value yields nil — such a row falls back to title matching
// downstream.
func extractIGDBID(rec []string, idx map[string]int, cfg Config) *int32 {
	raw := cell(rec, idx, cfg.Columns.IGDBID)
	if raw == "" {
		return nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n <= 0 || n > math.MaxInt32 {
		return nil
	}
	v := int32(n) //nolint:gosec // guarded above: 0 < n <= MaxInt32
	return &v
}

// extractPlatforms builds ownership entries from the platform column. Scalar
// yields at most one; json-keys yields one per key (deduped by slug within the
// row). The optional storefront/acquired-date scalar columns apply to every
// entry. Map miss = passthrough. No PlatformSimple config / empty column = none.
func extractPlatforms(rec []string, idx map[string]int, cfg Config) []importmodel.Platform {
	ps := cfg.Platform.Simple
	if ps == nil {
		return nil
	}
	var values []string
	if ps.PlatformSeparator != "" {
		values = splitTrim(cell(rec, idx, ps.PlatformColumn), ps.PlatformSeparator)
	} else {
		values = decodeKeys(cell(rec, idx, ps.PlatformColumn), ps.PlatformFormat)
	}
	if len(values) == 0 {
		return nil
	}
	var sf *string
	if sv := cell(rec, idx, ps.StorefrontColumn); sv != "" {
		s := sv
		if ps.StorefrontMap != nil {
			if mapped, ok := ps.StorefrontMap[normKey(sv)]; ok {
				s = mapped
			}
		}
		sf = &s
	}
	date := extractDate(cell(rec, idx, ps.AcquiredDateColumn), cfg)
	var out []importmodel.Platform
	seen := map[string]bool{}
	for _, pv := range values {
		slug := pv
		if ps.PlatformMap != nil {
			if mapped, ok := ps.PlatformMap[normKey(pv)]; ok {
				slug = mapped
			}
		}
		if seen[slug] {
			continue
		}
		seen[slug] = true
		out = append(out, importmodel.Platform{Platform: slug, Storefront: sf, AcquiredDate: date})
	}
	return out
}

// assembleNote combines an optional bold heading with a body. Either may be empty.
func assembleNote(title, body string, bodyIsHTML bool) string {
	return notehtml.Heading(title) + noteHTML(body, bodyIsHTML)
}

// noteHTML returns a notes cell as note HTML: as is when the source declares
// HTML notes, converted from plain text otherwise.
func noteHTML(cell string, isHTML bool) string {
	if isHTML {
		return cell
	}
	return notehtml.FromText(cell)
}

// extractGame builds one Game from a row and returns the row's game-level
// hours apart, for the caller to put on the finished game's first Copy; or
// (zero, nil, false) if the title is empty.
func extractGame(rec []string, idx map[string]int, cfg Config) (importmodel.Game, *float64, bool) {
	title := cell(rec, idx, cfg.Columns.Title)
	if title == "" {
		return importmodel.Game{}, nil, false
	}
	status, wishlisted := extractStatus(rec, idx, cfg)
	hours, tierStatus := extractPlayLog(rec, idx, cfg)
	if tierStatus != "" {
		status = tierStatus
	}
	g := importmodel.Game{
		Title:        title,
		PlayStatus:   status,
		IsWishlisted: wishlisted,
	}
	g.IGDBID = extractIGDBID(rec, idx, cfg)
	if r := extractRating(cell(rec, idx, cfg.Columns.Rating), cfg); r != nil {
		g.PersonalRating = r
	}
	g.IsLoved = extractLoved(rec, idx, cfg)
	g.CreatedAt = extractDate(cell(rec, idx, cfg.Columns.CreatedAt), cfg)
	g.Tags = importmodel.Tags(extractTags(rec, idx, cfg)...)
	if hours == nil {
		hours = extractHours(rec, idx, cfg)
	}
	if note := assembleNote(cell(rec, idx, cfg.Notes.TitleColumn), cell(rec, idx, cfg.Notes.Column), cfg.Notes.HTML); note != "" {
		g.PersonalNotes = &note
	}
	g.Platforms = extractPlatforms(rec, idx, cfg)
	return g, hours, true
}
