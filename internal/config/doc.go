// Package config is the server's environment configuration: Load parses the
// settings from environment variables into Config (DATABASE_URL, or the DB_*
// variables it is built from, DB_ENCRYPTION_KEY, IGDB, storefront, worker,
// observability and scheduler settings), with the defaults on the struct tags.
// The serve and migrate commands load it once and pass the *Config down.
package config
