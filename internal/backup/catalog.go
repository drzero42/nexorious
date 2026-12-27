package backup

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/db/migrations"
)

// schemaTable is a table in public as the catalog describes it.
type schemaTable struct {
	name string
	// columns are the ones a backup holds: generated columns are left out.
	columns []string
	// references are the other tables its foreign keys point to.
	references []string
}

// leftOut reports whether a table or sequence in public is no part of a
// backup. River's rows describe work of the moment: restored, they would run
// again against a database that has moved on. Bun's bookkeeping is rebuilt by
// the restore.
func leftOut(name string) bool {
	return strings.HasPrefix(name, "river_") || leftOutSequence(name)
}

// leftOutSequence is leftOut for a sequence. River's are kept, so its job ids
// keep rising after a restore.
func leftOutSequence(name string) bool {
	return strings.HasPrefix(name, "bun_migration")
}

// readTables lists the tables a backup holds, by name, and apart from them the
// names of foreign ones: tables in public that no migration makes. Those are the
// admin's or another program's, and the schema a restore builds has no place for
// them.
func readTables(ctx context.Context, db bun.IConn) (tables []schemaTable, foreign []string, err error) {
	names, err := queryStrings(ctx, db, `SELECT c.relname FROM pg_catalog.pg_class c
		WHERE c.relnamespace = 'public'::regnamespace AND c.relkind = 'r'`)
	if err != nil {
		return nil, nil, fmt.Errorf("list the tables: %w", err)
	}
	names = slices.DeleteFunc(names, leftOut)
	slices.Sort(names)
	for _, name := range names {
		if !migrations.Tables()[name] {
			foreign = append(foreign, name)
			continue
		}
		t := schemaTable{name: name}
		t.columns, err = queryStrings(ctx, db, `SELECT attname FROM pg_catalog.pg_attribute
			WHERE attrelid = `+quoteLiteral(qualified(name))+`::regclass
			AND attnum > 0 AND NOT attisdropped AND attgenerated = '' ORDER BY attnum`)
		if err != nil {
			return nil, nil, fmt.Errorf("list the columns of %s: %w", name, err)
		}
		t.references, err = queryStrings(ctx, db, `SELECT DISTINCT c.relname FROM pg_catalog.pg_constraint f
			JOIN pg_catalog.pg_class c ON c.oid = f.confrelid
			WHERE f.contype = 'f' AND f.confrelid <> f.conrelid
			AND f.conrelid = `+quoteLiteral(qualified(name))+`::regclass`)
		if err != nil {
			return nil, nil, fmt.Errorf("list the foreign keys of %s: %w", name, err)
		}
		tables = append(tables, t)
	}
	return tables, foreign, nil
}

// readSequenceNames lists the sequences a backup holds, by name: those that
// belong to a table of Nexorious's or River's.
func readSequenceNames(ctx context.Context, db bun.IConn) ([]string, error) {
	owned, err := queryStrings(ctx, db, `SELECT t.relname || '/' || c.relname FROM pg_catalog.pg_class c
		JOIN pg_catalog.pg_depend d ON d.classid = 'pg_class'::regclass AND d.objid = c.oid AND d.deptype IN ('a', 'i')
		JOIN pg_catalog.pg_class t ON d.refclassid = 'pg_class'::regclass AND t.oid = d.refobjid
		WHERE c.relnamespace = 'public'::regnamespace AND c.relkind = 'S'`)
	if err != nil {
		return nil, fmt.Errorf("list the sequences: %w", err)
	}
	var names []string
	for _, o := range owned {
		table, name, _ := strings.Cut(o, "/")
		if (migrations.Tables()[table] || strings.HasPrefix(table, "river_")) && !leftOutSequence(name) {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names, nil
}

// loadOrder orders tables so each comes after the tables it references. No
// migration has made a cycle of foreign keys; one that does fails here.
func loadOrder(tables []schemaTable) ([]string, error) {
	known := make(map[string]bool, len(tables))
	for _, t := range tables {
		known[t.name] = true
	}
	placed := make(map[string]bool, len(tables))
	order := make([]string, 0, len(tables))
	for len(order) < len(tables) {
		before := len(order)
		for _, t := range tables {
			waits := slices.ContainsFunc(t.references, func(r string) bool { return known[r] && !placed[r] })
			if !placed[t.name] && !waits {
				placed[t.name] = true
				order = append(order, t.name)
			}
		}
		if len(order) == before {
			return nil, fmt.Errorf("the foreign keys of the schema form a cycle; loaded so far: %s", strings.Join(order, ", "))
		}
	}
	return order, nil
}

func queryStrings(ctx context.Context, db bun.IConn, query string) ([]string, error) {
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func quoteIdent(s string) string   { return `"` + strings.ReplaceAll(s, `"`, `""`) + `"` }
func quoteLiteral(s string) string { return `'` + strings.ReplaceAll(s, `'`, `''`) + `'` }

// qualified is the quoted name of an object in public.
func qualified(name string) string { return "public." + quoteIdent(name) }

// copyTarget is a table with its columns, as COPY names them.
func copyTarget(table string, columns []string) string {
	quoted := make([]string, len(columns))
	for i, c := range columns {
		quoted[i] = quoteIdent(c)
	}
	return qualified(table) + " (" + strings.Join(quoted, ", ") + ")"
}
