// Package importer owns Import: the rules that turn an uploaded file into the
// games an Import creates Job items for.
//
// It holds the Import source registry (Sources) and the CSV rules: detecting
// a Preset from a file's header, guessing a Mapping from its columns, and
// building the csvmap configuration from a Preset, a guessed Mapping or the
// Mapping a user submitted (ParseCSV). The import handlers read the upload,
// call this module and write the response; they hold no import rules.
//
// The shape of an imported game lives in internal/services/importmodel, and
// each Import source's mapper in its own package (csvmap, vglist).
//
// The HTTP layer and the Job workers sit above Import, so this module imports
// neither internal/api nor internal/worker/tasks
// (TestDoesNotLinkTheHTTPLayerOrWorkers).
package importer
