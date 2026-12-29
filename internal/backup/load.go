package backup

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/uptrace/bun"
	"github.com/uptrace/bun/driver/pgdriver"

	"github.com/drzero42/nexorious/internal/migrate"
)

// Server-side limits on dropping the public schema: a drop that waits for a
// lock gives up by itself, so it can never commit after the restore has moved
// on (#1341).
const (
	dropLockTimeout      = 20 * time.Second
	dropStatementTimeout = 45 * time.Second
)

// databaseRows is the database part of an extracted backup of any version.
type databaseRows struct {
	migrationVersion string
	tables           []tableRows
	sequences        []ManifestSequence
	size             int64
}

// tableRows are one table's rows: rows lines of COPY text from open.
type tableRows struct {
	name    string
	columns []string
	rows    int64
	open    func() (io.ReadCloser, error)
}

// readDatabaseRows finds the rows in the backup extracted to dir. It refuses a
// backup this binary cannot build the schema for.
func readDatabaseRows(dir string, m *Manifest) (*databaseRows, error) {
	if !migrate.CanBuildSchemaAt(m.MigrationVersion) {
		return nil, fmt.Errorf("the backup is of migration %q, which this version of Nexorious does not have", m.MigrationVersion)
	}
	data := &databaseRows{}
	if m.Version < 2 {
		var err error
		if data, err = indexSQLDump(filepath.Join(dir, sqlDumpFile)); err != nil {
			return nil, err
		}
	} else {
		data.sequences = m.Sequences
		for _, t := range m.Tables {
			path := filepath.Join(dir, tableFile(t.Name))
			data.tables = append(data.tables, tableRows{name: t.Name, columns: t.Columns, rows: t.Rows,
				open: func() (io.ReadCloser, error) { return os.Open(path) }}) //nolint:gosec // checkTables refused a name that leaves the directory
		}
	}
	data.migrationVersion = m.MigrationVersion
	for _, file := range m.files() {
		info, err := os.Stat(filepath.Join(dir, file))
		if err != nil {
			return nil, err
		}
		data.size += info.Size()
	}
	return data, nil
}

// terminateOthers ends every other client's session on the database, so nothing
// holds a lock the drop needs. The sessions holding the ready lock are spared
// (migrate.ReadyLockPIDs): they have no other lock.
func (s *Service) terminateOthers(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, dropStatementTimeout)
	defer cancel()
	conn, closeConn, err := s.openConn(ctx)
	if err != nil {
		return err
	}
	defer closeConn()
	_, err = conn.ExecContext(ctx, `SELECT pg_terminate_backend(pid) FROM pg_stat_activity
		WHERE datname = current_database() AND backend_type = 'client backend'
		AND pid <> pg_backend_pid() AND pid NOT IN (`+migrate.ReadyLockPIDs+`)`)
	return err
}

// dropPublic replaces the public schema with an empty one, or changes nothing.
// Tests replace it to make a drop fail.
var dropPublic = func(ctx context.Context, s *Service) error {
	return s.dropPublicWithin(ctx, dropLockTimeout, dropStatementTimeout)
}

func (s *Service) dropPublicWithin(ctx context.Context, lockTimeout, statementTimeout time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, 2*statementTimeout)
	defer cancel()
	conn, closeConn, err := s.openConn(ctx)
	if err != nil {
		return err
	}
	defer closeConn()
	for _, stmt := range []string{
		"BEGIN",
		fmt.Sprintf("SET LOCAL lock_timeout = '%dms'", lockTimeout.Milliseconds()),
		fmt.Sprintf("SET LOCAL statement_timeout = '%dms'", statementTimeout.Milliseconds()),
		"DROP SCHEMA IF EXISTS public CASCADE",
		"CREATE SCHEMA public",
		"COMMIT",
	} {
		if _, err := conn.ExecContext(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

// loadDatabase builds the schema at the backup's migration version in the empty
// public schema and loads the rows into it. The rows load in one transaction,
// after the backup's tables and columns were checked against the schema's.
// Tests replace it to observe a load or make it fail.
var loadDatabase = func(ctx context.Context, s *Service, data *databaseRows) error {
	ctx, cancel := context.WithTimeout(ctx, transferTimeout(data.size))
	defer cancel()
	db := migrate.OpenLongRunning(s.databaseURL, "nexorious-backup")
	defer func() { _ = db.Close() }()
	if err := migrate.BuildSchemaAt(ctx, db, data.migrationVersion); err != nil {
		return err
	}
	conn, err := db.Conn(ctx)
	if err != nil {
		return fmt.Errorf("connect: %w", err)
	}
	defer func() { _ = conn.Close() }()
	if _, err := conn.ExecContext(ctx, "BEGIN"); err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	if err := loadRows(ctx, conn, data); err != nil {
		// Best effort: closing the connection rolls back too.
		_, rbErr := conn.ExecContext(ctx, "ROLLBACK")
		return errors.Join(err, rbErr)
	}
	if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	return nil
}

// loadRows is loadDatabase's transaction.
func loadRows(ctx context.Context, conn bun.Conn, data *databaseRows) error {
	if _, err := conn.ExecContext(ctx, pinSession); err != nil {
		return fmt.Errorf("set up the session: %w", err)
	}
	schema, _, err := readTables(ctx, conn)
	if err != nil {
		return err
	}
	byName, err := matchTables(schema, data.tables)
	if err != nil {
		return err
	}
	order, err := loadOrder(schema)
	if err != nil {
		return err
	}

	// The migrations put rows into some tables; the backup holds those too.
	quoted := make([]string, len(order))
	for i, name := range order {
		quoted[i] = qualified(name)
	}
	if _, err := conn.ExecContext(ctx, "TRUNCATE "+strings.Join(quoted, ", ")); err != nil {
		return fmt.Errorf("empty the tables: %w", err)
	}
	for _, name := range order {
		if err := loadTable(ctx, conn, byName[name]); err != nil {
			return fmt.Errorf("load table %s: %w", name, err)
		}
	}
	return setSequences(ctx, conn, data.sequences)
}

// matchTables checks that the backup's tables are exactly the schema's, and
// each table's columns exactly that table's. Nothing is skipped: a difference
// means the manifest is wrong or the archive was tampered with. Only names that
// passed are ever used in a statement.
func matchTables(schema []schemaTable, tables []tableRows) (map[string]tableRows, error) {
	byName := make(map[string]tableRows, len(tables))
	for _, t := range tables {
		if _, twice := byName[t.name]; twice {
			return nil, fmt.Errorf("the backup holds table %q twice", t.name)
		}
		byName[t.name] = t
	}
	for _, want := range schema {
		t, ok := byName[want.name]
		if !ok {
			return nil, fmt.Errorf("the backup has no table %q", want.name)
		}
		if !slices.Equal(slices.Sorted(slices.Values(t.columns)), slices.Sorted(slices.Values(want.columns))) {
			return nil, fmt.Errorf("the backup's columns of table %q are %q, the schema's are %q", want.name, t.columns, want.columns)
		}
	}
	if len(byName) > len(schema) {
		for _, t := range tables {
			if !slices.ContainsFunc(schema, func(s schemaTable) bool { return s.name == t.name }) {
				return nil, fmt.Errorf("the backup holds table %q, which the schema does not have", t.name)
			}
		}
	}
	return byName, nil
}

func loadTable(ctx context.Context, conn bun.Conn, t tableRows) error {
	r, err := t.open()
	if err != nil {
		return err
	}
	defer func() { _ = r.Close() }()
	res, err := pgdriver.CopyFrom(ctx, conn, r, "COPY "+copyTarget(t.name, t.columns)+" FROM STDIN")
	if err != nil {
		return err
	}
	loaded, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if loaded != t.rows {
		return fmt.Errorf("%d rows were loaded, the backup says %d", loaded, t.rows)
	}
	return nil
}

// setSequences sets the sequences the backup holds. River's own schema is
// always the newest, so a sequence of River's that is gone is ignored.
func setSequences(ctx context.Context, conn bun.Conn, sequences []ManifestSequence) error {
	names, err := readSequenceNames(ctx, conn)
	if err != nil {
		return err
	}
	for _, seq := range sequences {
		if !slices.Contains(names, seq.Name) {
			if strings.HasPrefix(seq.Name, "river_") {
				continue
			}
			return fmt.Errorf("the backup holds sequence %q, which the schema does not have", seq.Name)
		}
		if _, err := conn.ExecContext(ctx, fmt.Sprintf("SELECT pg_catalog.setval(%s, %d, %t)",
			quoteLiteral(qualified(seq.Name)), seq.Value, seq.IsCalled)); err != nil {
			return fmt.Errorf("set sequence %s: %w", seq.Name, err)
		}
	}
	return nil
}
