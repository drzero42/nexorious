// Package csvmap is a config-driven engine that maps any CSV export into the
// canonical importmodel.Game shape. A CSV "source" is a Config value (plus an
// optional header Signature), not a hand-written mapper. The engine implements
// the full Config feature range — the simple per-row mappings and the advanced
// (Darkadia-era) status-flag / platform-table / note-assembly / copy-row-grouping
// behaviour (#1014).
package csvmap

import "github.com/drzero42/nexorious/internal/enum"

// ColumnFormat selects how a configured column's cell is read.
type ColumnFormat string

const (
	FormatScalar   ColumnFormat = ""          // default: the trimmed cell is the single value
	FormatJSONKeys ColumnFormat = "json-keys" // cell is a JSON object; its keys are the values
)

// Config declaratively describes how to turn one source's CSV into canonical
// importmodel.Game values.
type Config struct {
	Signature    []string        // headers that must all be present; nil = accept any non-empty CSV
	Columns      ColumnMap       // plain scalar field -> source header
	Status       StatusConfig    //
	Platform     PlatformConfig  //
	Notes        NotesConfig     //
	Grouping     GroupingConfig  //
	Rating       *RatingConfig   // nil = ignore ratings
	Duration     *DurationConfig // nil = ignore hours_played
	PlayLog      *PlayLogConfig  // nil = ignore; JSON-array play-log (seconds + completion tier)
	TruthyValues []string        // Loved truthy set (matched normalized); nil = {"1","true","yes"}
	TagSeparator string          // tag list separator; "" = ","
	DateLayout   string          // Go time layout for date columns; "" = "2006-01-02"
}

// ColumnMap maps each plain scalar canonical field to its source header name.
type ColumnMap struct {
	Title       string // required
	IGDBID      string // optional; when a row's value parses to a positive int, import hydrates directly and skips title matching
	Rating      string
	CreatedAt   string // game "added"/created date
	HoursPlayed string
	Tags        string
	Loved       string
}

// StatusConfig selects how play_status is derived. At most one of Column / Flags.
type StatusConfig struct {
	Column *StatusColumn // derive from a single value column
	Flags  *StatusFlags  // derive from ordered boolean-flag columns (Darkadia)
}

// StatusColumn derives play_status from a single column (scalar or JSON-keys).
type StatusColumn struct {
	Column     string
	Format     ColumnFormat               // "" scalar (default) | "json-keys"
	ValueMap   map[string]enum.PlayStatus // normalized source value -> play_status
	Wishlist   []string                   // source values (matched case-insensitively) that set is_wishlisted instead of a play_status
	Precedence []string                   // source values (matched case-insensitively), highest priority first
	Default    enum.PlayStatus            // empty/unmapped -> this; "" falls back to "not_started"
}

// StatusFlags derives play_status from ordered boolean-flag columns (Darkadia).
type StatusFlags struct {
	Rules   []FlagRule // first matching rule (in order) wins
	Default enum.PlayStatus
}

// FlagRule is one ordered (column is truthy -> status) rule.
type FlagRule struct {
	Column string
	Truthy []string // values meaning "set", e.g. {"1"}
	Status enum.PlayStatus
}

// PlatformConfig selects how ownership entries are derived. At most one of Simple / Tables.
type PlatformConfig struct {
	Simple *PlatformSimple // single (platform, storefront, date) from columns
	Tables *PlatformTables // table-driven consolidation (Darkadia)
}

// PlatformSimple derives ownership (platform, storefront, acquired-date) entries
// from columns: one entry for a scalar platform column, or several when the
// column is json-keys or split on PlatformSeparator.
type PlatformSimple struct {
	PlatformColumn     string
	PlatformFormat     ColumnFormat      // "" scalar (default, one entry) | "json-keys" (one entry per key)
	PlatformSeparator  string            // when non-empty, split PlatformColumn on this (one entry per piece); mutually exclusive with json-keys
	StorefrontColumn   string            // optional
	AcquiredDateColumn string            // optional; attaches to the platform entry
	PlatformMap        map[string]string // optional value (normalized) -> slug; nil/miss = passthrough as-is
	StorefrontMap      map[string]string // optional value (normalized) -> slug
}

// PlatformTables is the Darkadia table+precedence consolidation model: an
// aggregate owned-platform list plus per-copy rows, resolved against a platform
// table and a storefront table with physical/inferred fallbacks.
type PlatformTables struct {
	AggregateColumn    string                     // comma-separated owned list ("Platforms")
	PlatformColumn     string                     // per-copy ("Copy platform")
	SourceColumn       string                     // digital source ("Copy source")
	SourceOtherColumn  string                     // free-text when SourceColumn == OtherSentinel
	OtherSentinel      string                     // e.g. "Other"
	MediaColumn        string                     // "Copy media"
	MediaPhysicalValue string                     // value meaning physical, e.g. "Physical"
	PurchaseDateColumn string                     // per-copy acquired date
	Platforms          map[string]PlatformMapping // source string -> {slug, inferred storefront}
	Storefronts        map[string]string          // recognized source (lowercased) -> storefront slug
}

// PlatformMapping is a platform slug plus an optional inferred storefront fallback.
type PlatformMapping struct {
	Slug               string
	InferredStorefront *string
}

// NotesConfig is a notes column plus optional assembled note lines. The note a
// game gets is HTML: the column is taken as is when HTML says it holds HTML (a
// Nexorious export), and as plain text otherwise, which is escaped and keeps its
// line breaks. The format is declared, never guessed from the content.
type NotesConfig struct {
	Column      string        // notes / body column
	HTML        bool          // Column holds note HTML; false = plain text
	TitleColumn string        // optional plain-text heading; non-empty -> a bold paragraph before the body
	Assembly    *NoteAssembly // extra column-sourced note lines (Darkadia), always plain text
}

// NoteAssembly describes extra column-sourced note inputs (Darkadia): a review
// (with optional subject) and per-copy notes, appended after the verbatim body.
type NoteAssembly struct {
	ReviewSubjectColumn string
	ReviewColumn        string
	CopyNoteColumn      string
}

// GroupingConfig selects how multiple CSV rows collapse into one game.
type GroupingConfig struct {
	MergeByTitle bool             // false = one-row; true = merge rows sharing a title
	CopyRows     *CopyRowGrouping // blank-name continuation grouping (Darkadia)
}

// CopyRowGrouping is Darkadia's blank-name continuation grouping: a row with a
// blank ContinuationColumn continues the previous game as an additional copy.
type CopyRowGrouping struct {
	ContinuationColumn string // blank here => row continues the previous game as a copy
}

// RatingConfig normalizes a source rating scale to whole 1-5 stars.
type RatingConfig struct {
	Scale    int  // 5, 10, or 100
	Truncate bool // false = round to nearest whole star; true = truncate toward zero
}

// DurationConfig describes the hours_played format.
type DurationConfig struct {
	Format string // "decimal" (strconv float) | "h:mm" (H:MM clock, Darkadia)
}

// PlayLogConfig reads playtime and a completion tier from a JSON-array column of
// play-session objects (Grouvee's "dates"). A recognized CompletionField value
// overrides the shelf-derived play_status. Mutually exclusive with Duration.
type PlayLogConfig struct {
	Column          string                     // JSON-array column of session objects
	SecondsField    string                     // numeric field; summed across entries, ÷3600 -> hours_played
	CompletionField string                     // completion-tier field
	CompletionMap   map[string]enum.PlayStatus // normalized tier -> play_status; unrecognized ignored
}
