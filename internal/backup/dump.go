package backup

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/uptrace/bun"
	"github.com/uptrace/bun/driver/pgdriver"

	nexdb "github.com/drzero42/nexorious/internal/db"
	"github.com/drzero42/nexorious/internal/logging"
	"github.com/drzero42/nexorious/internal/migrate"
)

// transferTimeoutBase is the least time writing or loading the database gets;
// transferTimeoutPerMiB is added for every MiB of data. The deadline only guards
// against a server that stopped answering.
const (
	transferTimeoutBase   = 5 * time.Minute
	transferTimeoutPerMiB = 2 * time.Second
)

func transferTimeout(sizeBytes int64) time.Duration {
	return transferTimeoutBase + time.Duration(sizeBytes/(1<<20))*transferTimeoutPerMiB
}

// dumpTimeout scales the deadline of a dump with the database size. The size
// counts indexes and dead rows, which a dump leaves out, so it errs on the
// generous side. When it can't be read, the dump gets the base timeout: a
// database that can't answer this query fails the dump quickly anyway.
func (s *Service) dumpTimeout(ctx context.Context) time.Duration {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	var size int64
	if err := s.db.QueryRowContext(ctx, "SELECT pg_database_size(current_database())").Scan(&size); err != nil {
		slog.WarnContext(ctx, "backup: could not read the database size, using the base timeout",
			logging.KeyErr, err, "timeout", transferTimeoutBase, logging.Cat(logging.CategoryDB))
		return transferTimeoutBase
	}
	return transferTimeout(size)
}

// pinSession fixes, for the transaction it runs in, what the text of a value
// depends on, so a backup does not vary with the server's configuration, and
// lifts the server-side timeouts an admin may have set for the role: the
// context's deadline bounds the work.
const pinSession = `SET LOCAL client_encoding = 'UTF8';
	SET LOCAL TimeZone = 'UTC';
	SET LOCAL DateStyle = 'ISO, YMD';
	SET LOCAL IntervalStyle = 'postgres';
	SET LOCAL extra_float_digits = 1;
	SET LOCAL bytea_output = 'hex';
	SET LOCAL statement_timeout = 0;
	SET LOCAL lock_timeout = 0;
	SET LOCAL idle_in_transaction_session_timeout = 0`

// openConn opens one connection for a dump or a load. closeConn ends it, and a
// transaction still open on it with it.
func (s *Service) openConn(ctx context.Context) (conn bun.Conn, closeConn func(), err error) {
	db := migrate.OpenLongRunning(s.databaseURL, "nexorious-backup")
	conn, err = db.Conn(ctx)
	if err != nil {
		_ = db.Close()
		return bun.Conn{}, nil, fmt.Errorf("connect: %w", err)
	}
	return conn, func() { _ = conn.Close(); _ = db.Close() }, nil
}

// dumpDatabase writes every table's rows into dir and fills in what m says
// about the database. All of it is read from one snapshot. Tests replace it to
// make a backup fail.
var dumpDatabase = func(ctx context.Context, s *Service, dir string, m *Manifest) error {
	ctx, cancel := context.WithTimeout(ctx, s.dumpTimeout(ctx))
	defer cancel()
	if err := os.MkdirAll(filepath.Join(dir, dataDir), 0o750); err != nil {
		return fmt.Errorf("create the data dir: %w", err)
	}
	conn, closeConn, err := s.openConn(ctx)
	if err != nil {
		return err
	}
	defer closeConn()

	if _, err := conn.ExecContext(ctx, "BEGIN ISOLATION LEVEL REPEATABLE READ READ ONLY"); err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	if _, err := conn.ExecContext(ctx, pinSession); err != nil {
		return fmt.Errorf("set up the session: %w", err)
	}
	server, err := nexdb.ReadServerVersion(ctx, conn)
	if err != nil {
		return err
	}
	m.PostgreSQLVersion = server.String()
	if err := conn.QueryRowContext(ctx, "SELECT COALESCE(MAX(name), '') FROM public.bun_migrations").Scan(&m.MigrationVersion); err != nil {
		return fmt.Errorf("read the migration version: %w", err)
	}
	if m.MigrationVersion == "" {
		return errors.New("the database holds no Nexorious schema")
	}

	tables, foreign, err := readTables(ctx, conn)
	if err != nil {
		return err
	}
	if len(foreign) > 0 {
		slog.WarnContext(ctx, "backup: the public schema holds tables that are not Nexorious's; the backup leaves them out, and a restore is refused while they are there",
			"tables", foreign, logging.Cat(logging.CategoryConfig))
	}
	for _, t := range tables {
		entry, err := dumpTable(ctx, conn, dir, t)
		if err != nil {
			return fmt.Errorf("copy table %s: %w", t.name, err)
		}
		m.Tables = append(m.Tables, entry)
		switch t.name {
		case "users":
			m.StatsUsers = int(entry.Rows)
		case "tags":
			m.StatsTags = int(entry.Rows)
		}
	}
	if err := conn.QueryRowContext(ctx, "SELECT COUNT(DISTINCT game_id) FROM public.user_games").Scan(&m.StatsGames); err != nil {
		return fmt.Errorf("count the games: %w", err)
	}

	sequences, err := readSequenceNames(ctx, conn)
	if err != nil {
		return err
	}
	for _, name := range sequences {
		seq := ManifestSequence{Name: name}
		if err := conn.QueryRowContext(ctx, "SELECT last_value, is_called FROM "+qualified(name)).Scan(&seq.Value, &seq.IsCalled); err != nil {
			return fmt.Errorf("read sequence %s: %w", name, err)
		}
		m.Sequences = append(m.Sequences, seq)
	}
	if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	return nil
}

// dumpTable writes one table's rows to its file.
func dumpTable(ctx context.Context, conn bun.Conn, dir string, t schemaTable) (ManifestTable, error) {
	entry := ManifestTable{Name: t.name, File: tableFile(t.name), Columns: t.columns}
	f, err := os.OpenFile(filepath.Join(dir, entry.File), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600) //nolint:gosec // a table name from the catalog, in our own temp dir
	if err != nil {
		return entry, err
	}
	sum := sha256.New()
	res, err := pgdriver.CopyTo(ctx, conn, io.MultiWriter(f, sum), "COPY "+copyTarget(t.name, t.columns)+" TO STDOUT")
	if err := errors.Join(err, f.Close()); err != nil {
		return entry, err
	}
	if entry.Rows, err = res.RowsAffected(); err != nil {
		return entry, err
	}
	entry.Checksum = "sha256:" + hex.EncodeToString(sum.Sum(nil))
	return entry, nil
}
