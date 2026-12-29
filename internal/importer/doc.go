// Package importer owns Import: the rules that turn an uploaded file into the
// games an Import creates Job items for.
//
// It holds the Import source registry (Sources) and the CSV rules: detecting
// a Preset from a file's header, guessing a Mapping from its columns, and
// building the csvmap configuration from a Preset, a guessed Mapping or the
// Mapping a user submitted (ParseCSV). The import handlers read the upload,
// call this module and write the response; they hold no import rules.
//
// It is also the one definition of the Nexorious export format: the file's
// shape (ExportFile), the version written (ExportVersion) and the versions an
// upload is accepted in, and the checks an uploaded export passes before its
// games become Job items (ReadExport). The JSON export worker writes through
// NewExport. No other non-test code names the format or its current version
// (TestOnlyThisModuleNamesTheExportFormat). ExportGames maps an uploaded
// export's records to games, merging a repeated IGDB id into its first record
// and leaving a record without one to be matched by title.
//
// Every Import source runs through one pipeline: the upload handler creates
// one Job item per game (GameItems, ExportItems), the import workers match
// and finalize each, and this module alone reads and writes an item's
// metadata (ReadItem). AcquireParams holds the per-field rules every source
// shares: an unknown platform leaves its Copy out, an unknown storefront is
// dropped from its Copy, and an invalid Play status, rating or Ownership
// status is unset, unrated or owned, each with a warning.
//
// A completed game item's result, which names the library entry it created or
// matched, is ItemResult: the finalize worker writes it, and a reader asks
// ResultLibraryEntry or RestoredListingsOnly.
//
// The price tracking of an export's wishlisted games is written by
// NewExportPriceTracking and checked by PriceTracking, which leaves out a value
// that is not valid; internal/pricetracking restores it. Its shape in the file
// is importmodel.PriceTracking, which an item's metadata holds unchecked.
//
// An export's pools section travels as one completed item that is not a
// game; ApplyPools applies it when the Job first ends. Only this module knows
// its key: a reader of job_items narrows to games with GameItemsOnly
// (TestOnlyThisModuleNamesThePoolsItem).
//
// The shape of an imported game, with its values parsed, lives in
// internal/services/importmodel, and each Import source's mapper in its own
// package (csvmap, vglist).
//
// The HTTP layer and the Job workers sit above Import, so this module imports
// neither internal/api nor internal/worker/tasks
// (TestDoesNotLinkTheHTTPLayerOrWorkers).
package importer
