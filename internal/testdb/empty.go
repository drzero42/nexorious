package testdb

import (
	"context"
	"fmt"
	"strings"

	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect/pgdialect"
)

// referencingTablesSQL lists tables and every table that references one of
// them, directly or through another, each once, a referencing table before the
// table it references.
const referencingTablesSQL = `
WITH RECURSIVE refs(rel, depth, path) AS (
	SELECT t::regclass::oid, 0, ARRAY[t::regclass::oid] FROM unnest(?::text[]) AS t
	UNION ALL
	SELECT k.conrelid, r.depth + 1, r.path || k.conrelid
	FROM refs r
	JOIN pg_constraint k ON k.contype = 'f' AND k.confrelid = r.rel
	WHERE NOT k.conrelid = ANY(r.path)
)
SELECT rel::regclass::text FROM refs GROUP BY rel ORDER BY max(depth) DESC, 1`

// Empty deletes every row of tables and of every table that references one of
// them, directly or through another: the tables TRUNCATE ... CASCADE empties.
// A package's tests call it before each test. It deletes rather than
// truncates because a TRUNCATE costs tens of milliseconds even on empty
// tables, and a DELETE on a test's few rows well under one. It leaves
// sequences where they are.
func Empty(ctx context.Context, db bun.IDB, tables ...string) error {
	var names []string
	if err := db.NewRaw(referencingTablesSQL, pgdialect.Array(tables)).Scan(ctx, &names); err != nil {
		return fmt.Errorf("list the tables to empty: %w", err)
	}
	var stmts strings.Builder
	for _, name := range names {
		// name is a regclass's text, quoted where it needs to be.
		fmt.Fprintf(&stmts, "DELETE FROM %s;\n", name)
	}
	if _, err := db.ExecContext(ctx, stmts.String()); err != nil {
		return fmt.Errorf("empty %s: %w", strings.Join(tables, ", "), err)
	}
	return nil
}
