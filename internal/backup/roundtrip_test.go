package backup_test

// Tests of what a backup carries and what a restore puts back, each in
// databases of its own on the shared server.

import (
	"archive/tar"
	"bufio"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/apierror"
	"github.com/drzero42/nexorious/internal/backup"
	nexdb "github.com/drzero42/nexorious/internal/db"
	"github.com/drzero42/nexorious/internal/migrate"
	"github.com/drzero42/nexorious/internal/restoremarker"
	"github.com/drzero42/nexorious/internal/testdb"
)

// plainRole is an unprivileged role that owns every database newDatabase makes.
const plainRole = "nexorious_plain"

// newDatabase creates an empty database on the server of admin and connects to
// it as plainRole. settings are ALTER DATABASE ... SET clauses.
func newDatabase(t *testing.T, admin *bun.DB, adminDSN, name string, settings ...string) (*bun.DB, string) {
	t.Helper()
	ctx := context.Background()
	stmts := []string{
		"DO $$ BEGIN CREATE ROLE " + plainRole + " LOGIN PASSWORD 'plain'; EXCEPTION WHEN duplicate_object THEN NULL; END $$",
		"DROP DATABASE IF EXISTS " + name + " WITH (FORCE)",
		"CREATE DATABASE " + name + " OWNER " + plainRole,
	}
	for _, s := range settings {
		stmts = append(stmts, "ALTER DATABASE "+name+" SET "+s)
	}
	for _, stmt := range stmts {
		if _, err := admin.ExecContext(ctx, stmt); err != nil {
			t.Fatalf("%s: %v", stmt, err)
		}
	}
	u, err := url.Parse(adminDSN)
	if err != nil {
		t.Fatal(err)
	}
	u.User = url.UserPassword(plainRole, "plain")
	u.Path = "/" + name
	db := testdb.Connect(u.String())
	t.Cleanup(func() {
		_ = db.Close()
		if _, err := admin.ExecContext(ctx, "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)"); err != nil {
			t.Errorf("drop database %s: %v", name, err)
		}
	})
	return db, u.String()
}

// seededDatabase is a migrated database holding testdata/seed.sql.
func seededDatabase(t *testing.T, admin *bun.DB, adminDSN, name string, settings ...string) (*bun.DB, string) {
	t.Helper()
	db, dsn := newDatabase(t, admin, adminDSN, name, settings...)
	if err := testdb.Migrate(context.Background(), db, testdb.WithRiver()); err != nil {
		t.Fatal(err)
	}
	seed, err := os.ReadFile("testdata/seed.sql")
	if err != nil {
		t.Fatal(err)
	}
	conn, err := db.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	if _, err := conn.ExecContext(context.Background(), string(seed)); err != nil {
		t.Fatalf("seed: %v", err)
	}
	return db, dsn
}

// storageWithCover is a storage directory with one cover in it, and one
// Custom cover, "custom: "+content.
func storageWithCover(t *testing.T, content string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "cover_art"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "cover_art", "1.jpg"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "custom_covers"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "custom_covers", "c.jpg"), []byte("custom: "+content), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

func newService(db *bun.DB, dsn, backupDir, storageDir string) *backup.Service {
	svc := backup.NewService(db, dsn, backupDir, storageDir, "0.1.0")
	svc.SetMigrationWindow(migrate.LatestMigration(), migrate.MinRestorableMigration)
	svc.SetRestoreHooks(backup.RestoreHooks{DropIdleConns: func() { nexdb.DropIdleConns(db) }})
	return svc
}

// takeBackup makes a backup of db and returns the archive and its manifest.
func takeBackup(t *testing.T, db *bun.DB, dsn, storageDir string) (string, *backup.Manifest) {
	t.Helper()
	svc := newService(db, dsn, t.TempDir(), storageDir)
	id, err := svc.CreateBackup(context.Background(), "manual")
	if err != nil {
		t.Fatalf("CreateBackup: %v", err)
	}
	path, err := svc.GetBackupPath(id)
	if err != nil {
		t.Fatal(err)
	}
	m, err := svc.ValidateArchive(path, true, "", "")
	if err != nil {
		t.Fatalf("ValidateArchive: %v", err)
	}
	return path, m
}

func restoreArchive(db *bun.DB, dsn, backupDir, storageDir, archive string) (backup.RestoreResult, error) {
	return newService(db, dsn, backupDir, storageDir).RestoreFromArchive(archive, backup.RestoreOpts{})
}

// assertSameData compares what two backups say about the database, down to the
// checksum of every table's rows.
func assertSameData(t *testing.T, got, want *backup.Manifest) {
	t.Helper()
	if got.MigrationVersion != want.MigrationVersion {
		t.Errorf("migration version = %s, want %s", got.MigrationVersion, want.MigrationVersion)
	}
	tables := func(m *backup.Manifest) map[string]string {
		out := make(map[string]string)
		for _, tab := range m.Tables {
			out[tab.Name] = fmt.Sprintf("%d rows, %s, %s", tab.Rows, strings.Join(tab.Columns, ","), tab.Checksum)
		}
		return out
	}
	g, w := tables(got), tables(want)
	for _, name := range slices.Sorted(maps.Keys(w)) {
		if g[name] != w[name] {
			t.Errorf("table %s = %q, want %q", name, g[name], w[name])
		}
	}
	if len(g) != len(w) {
		t.Errorf("%d tables, want %d", len(g), len(w))
	}
	if !slices.Equal(got.Sequences, want.Sequences) {
		t.Errorf("sequences = %v, want %v", got.Sequences, want.Sequences)
	}
}

// assertJobsGoneAndIDsRising: a restore brings back none of River's jobs, but
// the next job's id is higher than any before the backup.
func assertJobsGoneAndIDsRising(t *testing.T, db *bun.DB) {
	t.Helper()
	var jobs, next int
	if err := db.QueryRowContext(context.Background(),
		"SELECT (SELECT count(*) FROM river_job), nextval('river_job_id_seq')").Scan(&jobs, &next); err != nil {
		t.Fatal(err)
	}
	if jobs != 0 || next != 4712 {
		t.Errorf("river jobs = %d, next id = %d; want 0 and 4712", jobs, next)
	}
}

// roundTrip backs a seeded database up, restores it into an empty one with
// other settings, possibly on another server, and compares the two.
func roundTrip(t *testing.T, srcAdmin *bun.DB, srcDSN string, dstAdmin *bun.DB, dstDSN string) {
	t.Helper()
	src, srcURL := seededDatabase(t, srcAdmin, srcDSN, "round_trip_src",
		"timezone = 'Asia/Tokyo'", "datestyle = 'ISO, DMY'", "intervalstyle = 'iso_8601'", "extra_float_digits = -15", "bytea_output = 'escape'")
	archive, before := takeBackup(t, src, srcURL, storageWithCover(t, "a cover"))
	for _, tab := range before.Tables {
		if strings.HasPrefix(tab.Name, "river_") || strings.HasPrefix(tab.Name, "bun_") {
			t.Errorf("the backup holds table %s", tab.Name)
		}
	}

	var tables, sequences int
	if err := src.QueryRowContext(context.Background(), `SELECT
		count(*) FILTER (WHERE relkind = 'r' AND relname !~ '^(river_|bun_)'),
		count(*) FILTER (WHERE relkind = 'S' AND relname !~ '^bun_')
		FROM pg_class WHERE relnamespace = 'public'::regnamespace`).Scan(&tables, &sequences); err != nil {
		t.Fatal(err)
	}
	if len(before.Tables) != tables || len(before.Sequences) != sequences {
		t.Errorf("the backup holds %d tables and %d sequences, the database %d and %d",
			len(before.Tables), len(before.Sequences), tables, sequences)
	}

	dst, dstURL := newDatabase(t, dstAdmin, dstDSN, "round_trip_dst", "timezone = 'America/New_York'", "datestyle = 'ISO, MDY'")
	storage := storageWithCover(t, "another cover")
	res, err := restoreArchive(dst, dstURL, t.TempDir(), storage, archive)
	if err != nil {
		t.Fatalf("restore: %v", err)
	}
	if res.PreRestoreBackupID != "" {
		t.Error("an empty database was backed up before the restore")
	}
	if cover, err := os.ReadFile(filepath.Join(storage, "cover_art", "1.jpg")); err != nil || string(cover) != "a cover" {
		t.Errorf("cover = %q, %v; want the backup's", cover, err)
	}
	if cover, err := os.ReadFile(filepath.Join(storage, "custom_covers", "c.jpg")); err != nil || string(cover) != "custom: a cover" {
		t.Errorf("custom cover = %q, %v; want the backup's", cover, err)
	}
	_, after := takeBackup(t, dst, dstURL, storage)
	if after.CustomCoverCount != 1 || after.CustomCoverChecksum != before.CustomCoverChecksum {
		t.Errorf("custom covers after = %d %s, want 1 %s", after.CustomCoverCount, after.CustomCoverChecksum, before.CustomCoverChecksum)
	}
	assertSameData(t, after, before)
	assertJobsGoneAndIDsRising(t, dst)

	var refill, float string
	if err := dst.QueryRowContext(context.Background(),
		"SELECT last_refill::text, tokens::text FROM rate_limiter_tokens").Scan(&refill, &float); err != nil {
		t.Fatal(err)
	}
	if refill != "infinity" || float != "0.30000000000000004" {
		t.Errorf("last_refill = %s, tokens = %s; want infinity and 0.30000000000000004", refill, float)
	}
}

func TestBackup_RoundTrip(t *testing.T) { roundTrip(t, testDB, testDSN, testDB, testDSN) }

// restoreVersion1 restores every version 1 archive in testdata into the server
// of admin. A table's rows must come back as the very COPY text pg_dump wrote.
func restoreVersion1(t *testing.T, admin *bun.DB, adminDSN string) {
	t.Helper()
	for _, major := range []string{"17", "18", "19"} {
		t.Run("pg_dump "+major, func(t *testing.T) {
			archive := filepath.Join("testdata", "v1-pg_dump-"+major+".tar.gz")
			db, dsn := newDatabase(t, admin, adminDSN, "restore_v1")
			// The archives are from before there were Custom covers: the
			// server's own must be gone afterwards.
			storage := storageWithCover(t, "the server's own")
			if _, err := restoreArchive(db, dsn, t.TempDir(), storage, archive); err != nil {
				t.Fatalf("restore: %v", err)
			}
			want := copyBlockSums(t, archive)
			if want["users"] == "" || want["games"] == "" {
				t.Fatalf("found no rows of users and games in database.sql: %v", want)
			}
			_, m := takeBackup(t, db, dsn, storage)
			for _, tab := range m.Tables {
				if tab.Checksum != want[tab.Name] {
					t.Errorf("table %s: %s, want pg_dump's %s", tab.Name, tab.Checksum, want[tab.Name])
				}
			}
			assertJobsGoneAndIDsRising(t, db)
			if _, err := os.Stat(filepath.Join(storage, "custom_covers")); !os.IsNotExist(err) {
				t.Errorf("custom covers are left after restoring a backup without any: %v", err)
			}
			if cover, err := os.ReadFile(filepath.Join(storage, "cover_art", "1.jpg")); err != nil || !strings.HasPrefix(string(cover), "cover") {
				t.Errorf("cover = %q, %v; want the backup's", cover, err)
			}
		})
	}
}

func TestRestore_Version1(t *testing.T) { restoreVersion1(t, testDB, testDSN) }

// copyBlockSums hashes the rows of each table in an archive's database.sql,
// read independently of the code under test.
func copyBlockSums(t *testing.T, archive string) map[string]string {
	t.Helper()
	files := readArchive(t, archive)
	sums := make(map[string]string)
	r := bufio.NewReader(strings.NewReader(files["database.sql"]))
	table, h := "", sha256.New()
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return sums
		}
		switch {
		case table == "" && strings.HasPrefix(line, "COPY public."):
			table, _, _ = strings.Cut(strings.TrimPrefix(line, "COPY public."), " ")
			h.Reset()
		case table != "" && line == "\\.\n":
			sums[table] = "sha256:" + hex.EncodeToString(h.Sum(nil))
			table = ""
		case table != "":
			_, _ = io.WriteString(h, line)
		}
	}
}

// readArchive returns an archive's files by their path in the backup.
func readArchive(t *testing.T, path string) map[string]string {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	gr, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	files := make(map[string]string)
	for tr := tar.NewReader(gr); ; {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return files
		}
		if err != nil {
			t.Fatal(err)
		}
		if hdr.Typeflag != tar.TypeReg {
			continue
		}
		body, err := io.ReadAll(tr)
		if err != nil {
			t.Fatal(err)
		}
		_, name, _ := strings.Cut(hdr.Name, "/")
		files[name] = string(body)
	}
}

// tampered rewrites an archive: change edits the manifest and the files, and
// every table's checksum is made to match again, as whoever tampers would.
func tampered(t *testing.T, archive string, change func(m *backup.Manifest, files map[string]string)) string {
	t.Helper()
	files := readArchive(t, archive)
	var m backup.Manifest
	if err := json.Unmarshal([]byte(files["manifest.json"]), &m); err != nil {
		t.Fatal(err)
	}
	change(&m, files)
	for i, tab := range m.Tables {
		sum := sha256.Sum256([]byte(files[tab.File]))
		m.Tables[i].Checksum = "sha256:" + hex.EncodeToString(sum[:])
	}
	manifest, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	files["manifest.json"] = string(manifest)
	out := make(map[string]string, len(files))
	for name, body := range files {
		out["tampered/"+name] = body
	}
	return createTarGzWithFiles(t, t.TempDir(), out)
}

func tableNamed(t *testing.T, m *backup.Manifest, name string) *backup.ManifestTable {
	t.Helper()
	i := slices.IndexFunc(m.Tables, func(tab backup.ManifestTable) bool { return tab.Name == name })
	if i < 0 {
		t.Fatalf("the backup holds no table %s", name)
	}
	return &m.Tables[i]
}

// An archive that does not fit the schema is refused, and the database is as it
// was before: the same rows in every table.
func TestRestore_ArchiveThatDoesNotFitChangesNothing(t *testing.T) {
	db, dsn := seededDatabase(t, testDB, testDSN, "does_not_fit")
	storage := storageWithCover(t, "a cover")
	archive, before := takeBackup(t, db, dsn, storage)

	addTable := func(m *backup.Manifest, files map[string]string, name string) {
		tab := backup.ManifestTable{Name: name, File: "data/" + name + ".copy", Columns: []string{"id"}}
		m.Tables = append(m.Tables, tab)
		files[tab.File] = ""
	}
	for _, tc := range []struct {
		name   string
		change func(m *backup.Manifest, files map[string]string)
		// early: refused before anything is stopped or backed up.
		early bool
		want  string
	}{
		{name: "unknown table", want: `table "surprise"`,
			change: func(m *backup.Manifest, files map[string]string) { addTable(m, files, "surprise") }},
		{name: "table name that is SQL", want: "which the schema does not have",
			change: func(m *backup.Manifest, files map[string]string) {
				addTable(m, files, `tags" (id) FROM stdin; DROP TABLE users; --`)
			}},
		{name: "table of River's", want: `table "river_job"`,
			change: func(m *backup.Manifest, files map[string]string) { addTable(m, files, "river_job") }},
		{name: "missing table", want: `no table "tags"`,
			change: func(m *backup.Manifest, files map[string]string) {
				delete(files, "data/tags.copy")
				m.Tables = slices.DeleteFunc(m.Tables, func(tab backup.ManifestTable) bool { return tab.Name == "tags" })
			}},
		{name: "unknown column", want: `columns of table "tags"`,
			change: func(m *backup.Manifest, _ map[string]string) {
				tab := tableNamed(t, m, "tags")
				tab.Columns[0] = "surprise"
			}},
		{name: "one column too few", want: `columns of table "tags"`,
			change: func(m *backup.Manifest, _ map[string]string) {
				tab := tableNamed(t, m, "tags")
				tab.Columns = tab.Columns[1:]
			}},
		{name: "fewer rows than the manifest says", want: "the backup says 3",
			change: func(m *backup.Manifest, files map[string]string) {
				files["data/user_game_tags.copy"], tableNamed(t, m, "user_game_tags").Rows = "", 3
			}},
		{name: "a row that breaks a foreign key", want: "violates foreign key",
			change: func(m *backup.Manifest, files map[string]string) {
				files["data/users.copy"], tableNamed(t, m, "users").Rows = "", 0
			}},
		{name: "unknown sequence", want: `sequence "surprise"`,
			change: func(m *backup.Manifest, _ map[string]string) {
				m.Sequences = append(m.Sequences, backup.ManifestSequence{Name: "surprise", Value: 1})
			}},
		{name: "file outside the backup", early: true, want: "manifest names table",
			change: func(m *backup.Manifest, _ map[string]string) {
				tableNamed(t, m, "tags").File = "../../etc/passwd"
			}},
		{name: "migration no release has", early: true, want: "does not have",
			change: func(m *backup.Manifest, _ map[string]string) { m.MigrationVersion = "20260620999999" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res, err := restoreArchive(db, dsn, t.TempDir(), storage, tampered(t, archive, tc.change))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want one about %q", err, tc.want)
			}
			if res.RolledBack == tc.early || res.Restarting == tc.early {
				t.Errorf("result = %+v, want refused early = %v", res, tc.early)
			}
			if m, err := restoremarker.Read(context.Background(), db); err != nil || (m != nil && m.Restoring()) {
				t.Errorf("marker = %+v, %v; want a whole database", m, err)
			}
			_, after := takeBackup(t, db, dsn, storage)
			assertSameData(t, after, before)
		})
	}
}

// Restore into a database an earlier restore left unfinished: it is not backed
// up, and the marker names the backup taken before that restore until this one
// succeeds.
func TestRestore_OverAnUnfinishedRestore(t *testing.T) {
	db, dsn := seededDatabase(t, testDB, testDSN, "unfinished")
	ctx := context.Background()
	storage := t.TempDir()
	archive, before := takeBackup(t, db, dsn, storage)
	if err := restoremarker.Set(ctx, db, restoremarker.Marker{
		Phase: restoremarker.PhaseRestoring, BackupID: "first", PreRestoreBackupID: "before-first"}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "DROP TABLE user_games CASCADE"); err != nil {
		t.Fatal(err)
	}

	bad := tampered(t, archive, func(m *backup.Manifest, files map[string]string) { tableNamed(t, m, "tags").Rows = 99 })
	if _, err := restoreArchive(db, dsn, t.TempDir(), storage, bad); err == nil {
		t.Fatal("restoring a bad archive succeeded")
	}
	m, err := restoremarker.Read(ctx, db)
	if err != nil || m == nil || !m.Restoring() || m.PreRestoreBackupID != "before-first" {
		t.Fatalf("marker = %+v, %v; want restoring, naming before-first", m, err)
	}

	backups := t.TempDir()
	if _, err := restoreArchive(db, dsn, backups, storage, archive); err != nil {
		t.Fatalf("restore: %v", err)
	}
	if entries, _ := os.ReadDir(backups); len(entries) != 0 {
		t.Errorf("the half-restored database was backed up: %v", entries)
	}
	if m, err := restoremarker.Read(ctx, db); err != nil || m == nil || m.Restoring() {
		t.Errorf("marker = %+v, %v; want cleanup", m, err)
	}
	_, after := takeBackup(t, db, dsn, storage)
	assertSameData(t, after, before)
}

// A failed restore into an empty database leaves it empty.
func TestRestore_FailureLeavesAnEmptyDatabaseEmpty(t *testing.T) {
	src, srcDSN := seededDatabase(t, testDB, testDSN, "fails_src")
	archive, _ := takeBackup(t, src, srcDSN, t.TempDir())
	bad := tampered(t, archive, func(m *backup.Manifest, _ map[string]string) { tableNamed(t, m, "tags").Rows = 99 })
	db, dsn := newDatabase(t, testDB, testDSN, "fails_dst")
	if _, err := restoreArchive(db, dsn, t.TempDir(), t.TempDir(), bad); err == nil {
		t.Fatal("restoring a bad archive succeeded")
	}
	var tables int
	if err := db.QueryRowContext(context.Background(),
		"SELECT count(*) FROM pg_class WHERE relnamespace = 'public'::regnamespace").Scan(&tables); err != nil {
		t.Fatal(err)
	}
	if tables != 0 {
		t.Errorf("%d relations in public, want none", tables)
	}
}

// A database that holds something else's tables is never replaced.
func TestRestore_RefusesAnotherApplicationsDatabase(t *testing.T) {
	src, srcDSN := seededDatabase(t, testDB, testDSN, "other_src")
	archive, _ := takeBackup(t, src, srcDSN, t.TempDir())
	db, dsn := newDatabase(t, testDB, testDSN, "other_dst")
	ctx := context.Background()
	if _, err := db.ExecContext(ctx, "CREATE TABLE invoices (id int); INSERT INTO invoices VALUES (1)"); err != nil {
		t.Fatal(err)
	}
	res, err := restoreArchive(db, dsn, t.TempDir(), t.TempDir(), archive)
	if err == nil || !strings.Contains(err.Error(), "invoices") || res.Restarting {
		t.Fatalf("restore = %+v, %v; want it refused, naming the table", res, err)
	}
	var rows int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM invoices").Scan(&rows); err != nil || rows != 1 {
		t.Errorf("invoices = %d rows, %v; want 1", rows, err)
	}
}

// A table of the admin's own in public: a backup leaves it out, so it stays
// restorable, and a restore, which would drop it, is refused.
func TestRestore_ForeignTableBesideNexoriouss(t *testing.T) {
	db, dsn := seededDatabase(t, testDB, testDSN, "foreign_beside")
	ctx := context.Background()
	storage := t.TempDir()
	_, before := takeBackup(t, db, dsn, storage)
	if _, err := db.ExecContext(ctx, "CREATE TABLE my_notes (id serial, body text); INSERT INTO my_notes (body) VALUES ('keep me')"); err != nil {
		t.Fatal(err)
	}
	archive, with := takeBackup(t, db, dsn, storage)
	assertSameData(t, with, before)

	res, err := restoreArchive(db, dsn, t.TempDir(), storage, archive)
	if err == nil || !strings.Contains(err.Error(), "my_notes") || res.Restarting {
		t.Fatalf("restore = %+v, %v; want it refused, naming the table", res, err)
	}
	if coded, ok := errors.AsType[*apierror.Error](err); !ok || coded.Code().ID() != "restore_foreign_tables" {
		t.Errorf("error = %v, want it to carry restore_foreign_tables for the app", err)
	}
	var body string
	if err := db.QueryRowContext(ctx, "SELECT body FROM my_notes").Scan(&body); err != nil || body != "keep me" {
		t.Errorf("my_notes = %q, %v; want it untouched", body, err)
	}

	if _, err := db.ExecContext(ctx, "CREATE SCHEMA mine; ALTER TABLE my_notes SET SCHEMA mine"); err != nil {
		t.Fatal(err)
	}
	if _, err := restoreArchive(db, dsn, t.TempDir(), storage, archive); err != nil {
		t.Fatalf("restore once the table is moved: %v", err)
	}
}

// A backup of an earlier migration restores at that migration, and the
// migrations after it then apply.
func TestRestore_StaysAtTheBackupsMigration(t *testing.T) {
	const old = "20260620000001"
	ctx := context.Background()
	src, srcDSN := newDatabase(t, testDB, testDSN, "older_src")
	if err := migrate.BuildSchemaAt(ctx, src, old); err != nil {
		t.Fatal(err)
	}
	if _, err := src.ExecContext(ctx, "INSERT INTO users (id, username, password_hash) VALUES ('u', 'old user', 'x')"); err != nil {
		t.Fatal(err)
	}
	archive, before := takeBackup(t, src, srcDSN, t.TempDir())
	if before.MigrationVersion != old {
		t.Fatalf("migration version = %s, want %s", before.MigrationVersion, old)
	}

	db, dsn := seededDatabase(t, testDB, testDSN, "older_dst")
	res, err := restoreArchive(db, dsn, t.TempDir(), t.TempDir(), archive)
	if err != nil {
		t.Fatalf("restore: %v", err)
	}
	if res.MigrationVersion != old || res.PreRestoreBackupID == "" {
		t.Errorf("result = %+v, want migration %s and a pre-restore backup", res, old)
	}
	_, after := takeBackup(t, db, dsn, t.TempDir())
	assertSameData(t, after, before)

	mg := migrate.NewMigrator(db, dsn)
	if err := mg.DetermineState(); err != nil {
		t.Fatal(err)
	}
	if mg.State() != migrate.AppStateNeedsMigration {
		t.Fatalf("state = %v, want the migrations pending", mg.State())
	}
	if err := mg.RunMigrations(ctx); err != nil {
		t.Fatalf("RunMigrations: %v", err)
	}
	var name string
	if err := db.QueryRowContext(ctx, "SELECT username FROM users WHERE id = 'u'").Scan(&name); err != nil || name != "old user" {
		t.Errorf("user = %q, %v; want the restored one", name, err)
	}
}
