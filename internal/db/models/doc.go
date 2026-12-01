// Package models holds the Bun structs for the database tables, edited by hand
// to match the migrations in internal/db/migrations (there is no generator),
// with the constants for their enum-like columns (Job types, sources,
// priorities and the Job and Job item statuses).
//
// A struct is only a shape: the module that owns a table decides who may
// write it (Project Structure in AGENTS.md names the owners). Check the
// migration before naming a column.
package models
