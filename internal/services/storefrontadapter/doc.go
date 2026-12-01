// Package storefrontadapter is the contract between a storefront's library
// client and the sync worker: the Adapter interface (GetLibrary, in batches),
// the normalised ExternalGameEntry it yields, and the errors that tell the
// worker how a fetch failed (ErrCredentials, CredentialsErrorFor for a stored
// sign-in that no longer works, IncompleteLibraryError for a library that must
// not be treated as complete). internal/storefront builds the adapter for a
// Connection; each storefront's service package implements it.
package storefrontadapter
