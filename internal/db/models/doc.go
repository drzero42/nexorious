// Package models holds the Bun structs for the database tables, edited by hand
// to match the migrations in internal/db/migrations (there is no generator),
// with the constants for their enum-like columns (Job types, sources,
// priorities and the Job and Job item statuses).
//
// A struct is only a shape. Which code may write a table is decided elsewhere:
// Job and Job item status belongs to internal/joblifecycle, external_games and
// external_game_platforms to internal/externalgame, user games to
// internal/usergame, and the stored storefront sign-in to internal/storefront.
// Check the migration before naming a column: jobs has no updated_at, and
// job_items has error_message, not error.
package models
