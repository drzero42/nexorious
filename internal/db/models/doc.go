// Package models holds the Bun structs for the database tables, edited by hand
// to match the migrations in internal/db/migrations (there is no generator),
// with the constants for their enum-like columns (Job types, sources,
// priorities and the Job and Job item statuses). A column whose values have a
// type in internal/enum (play status, ownership status, sync frequency) is
// declared with that type.
//
// A struct is only a shape: the module that owns a table decides who may
// write it (Job and item status: internal/joblifecycle; External games:
// internal/externalgame; user games: internal/usergame; the stored storefront
// sign-in: internal/storefront). Check the migration before naming a column.
package models
