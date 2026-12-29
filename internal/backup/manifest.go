package backup

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

const (
	// ManifestVersion is what new backups are written as. Version 1 held a
	// pg_dump of the database, database.sql (sqldump.go).
	ManifestVersion    = 2
	MaxManifestVersion = 2
)

// dataDir is the directory in an archive that holds the tables' files.
const dataDir = "data"

// Manifest represents the manifest.json inside a backup archive.
type Manifest struct {
	Version          int       `json:"version"`
	CreatedAt        time.Time `json:"created_at"`
	AppVersion       string    `json:"app_version"`
	MigrationVersion string    `json:"migration_version"`
	BackupType       string    `json:"backup_type"`
	// PostgreSQLVersion is the version of the server the backup was taken on.
	// It is information only: a backup restores into any supported version.
	PostgreSQLVersion string             `json:"postgresql_version,omitempty"`
	Tables            []ManifestTable    `json:"tables,omitempty"`
	Sequences         []ManifestSequence `json:"sequences,omitempty"`
	// DatabaseChecksum is database.sql's, in a version 1 manifest.
	DatabaseChecksum  string `json:"database_checksum,omitempty"`
	CoverArtCount     int    `json:"cover_art_count"`
	CoverArtSizeBytes int64  `json:"cover_art_size_bytes"`
	CoverArtChecksum  string `json:"cover_art_checksum"`
	// The Custom covers. A backup from before they existed has none of these
	// fields and no files.
	CustomCoverCount     int    `json:"custom_cover_count,omitempty"`
	CustomCoverSizeBytes int64  `json:"custom_cover_size_bytes,omitempty"`
	CustomCoverChecksum  string `json:"custom_cover_checksum,omitempty"`
	StatsUsers           int    `json:"stats_users"`
	StatsGames           int    `json:"stats_games"`
	StatsTags            int    `json:"stats_tags"`
}

// ManifestTable is one table in a backup. File holds its rows as PostgreSQL's
// COPY text, with the values in the order of Columns.
type ManifestTable struct {
	Name     string   `json:"name"`
	File     string   `json:"file"`
	Columns  []string `json:"columns"`
	Rows     int64    `json:"rows"`
	Checksum string   `json:"checksum"`
}

// ManifestSequence is the state of one sequence.
type ManifestSequence struct {
	Name     string `json:"name"`
	Value    int64  `json:"value"`
	IsCalled bool   `json:"is_called"`
}

// tableFile is where a table's rows are in an archive.
func tableFile(table string) string { return dataDir + "/" + table + ".copy" }

// checkTables refuses a version 2 manifest whose tables do not make sense by
// themselves. File names are derived, never trusted: one that differs from its
// table's could name a file outside the backup.
//
// A version 1 manifest names none, and passes.
func (m *Manifest) checkTables() error {
	if m.Version < 2 {
		return nil
	}
	if len(m.Tables) == 0 {
		return errors.New("the manifest names no tables")
	}
	seen := make(map[string]bool, len(m.Tables))
	for _, t := range m.Tables {
		switch {
		case t.Name == "" || strings.ContainsAny(t.Name, "/\\\x00") || t.File != tableFile(t.Name):
			return fmt.Errorf("the manifest names table %q with file %q", t.Name, t.File)
		case seen[t.Name]:
			return fmt.Errorf("the manifest names table %q twice", t.Name)
		case len(t.Columns) == 0:
			return fmt.Errorf("the manifest names no columns for table %q", t.Name)
		}
		seen[t.Name] = true
	}
	return nil
}

// files are the files an archive with this manifest must hold.
func (m *Manifest) files() []string {
	if m.Version < 2 {
		return []string{sqlDumpFile}
	}
	files := make([]string, len(m.Tables))
	for i, t := range m.Tables {
		files[i] = t.File
	}
	return files
}

// BackupInfo is the summary returned by ListBackups.
type BackupInfo struct {
	ID         string    `json:"id"`
	CreatedAt  time.Time `json:"created_at"`
	BackupType string    `json:"backup_type"`
	SizeBytes  int64     `json:"size_bytes"`
	Stats      struct {
		Users int `json:"users"`
		Games int `json:"games"`
		Tags  int `json:"tags"`
	} `json:"stats"`
}
