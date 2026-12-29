package migrations

import (
	"embed"
	"fmt"
	"io/fs"
	"regexp"
	"sync"

	bunmigrate "github.com/uptrace/bun/migrate"
)

//go:embed *.sql
var FS embed.FS

var Migrations = bunmigrate.NewMigrations()

func init() {
	if err := Migrations.Discover(FS); err != nil {
		panic(err)
	}
}

var createTable = regexp.MustCompile(`(?im)^\s*CREATE\s+TABLE\s+(?:IF\s+NOT\s+EXISTS\s+)?(?:public\.)?"?([a-z0-9_]+)"?`)

// Tables is the set of tables the migrations create, at any version, without
// Bun's and River's own. A backup holds these; any other table in public is not
// Nexorious's. A migration that made a table in some other way than a plain
// CREATE TABLE would be missing here: internal/backup's round-trip test compares
// the set with a migrated database.
var Tables = sync.OnceValue(func() map[string]bool {
	files, err := fs.Glob(FS, "*.up.sql")
	if err != nil {
		panic(err)
	}
	tables := make(map[string]bool)
	for _, file := range files {
		sql, err := fs.ReadFile(FS, file)
		if err != nil {
			panic(fmt.Errorf("read an embedded migration: %w", err))
		}
		for _, m := range createTable.FindAllSubmatch(sql, -1) {
			tables[string(m[1])] = true
		}
	}
	return tables
})
