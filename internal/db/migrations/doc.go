// Package migrations embeds the SQL schema migrations (*.up.sql / *.down.sql,
// named YYYYMMDD<nnnnnn>_name) and registers them with Bun's migrator in
// Migrations. A schema change is a new file pair; an applied migration is
// never edited.
package migrations
