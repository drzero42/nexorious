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
// (TestOnlyThisModuleNamesTheExportFormat). Each game record's fields are
// still read by the import worker.
//
// The shape of an imported game lives in internal/services/importmodel, and
// each Import source's mapper in its own package (csvmap, vglist).
//
// The HTTP layer and the Job workers sit above Import, so this module imports
// neither internal/api nor internal/worker/tasks
// (TestDoesNotLinkTheHTTPLayerOrWorkers).
package importer
