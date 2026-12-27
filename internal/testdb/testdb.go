// Package testdb starts the PostgreSQL container a package's tests share.
//
// A package that tests against PostgreSQL calls it once from TestMain and
// shares the result across its tests, so each package gets one container per
// go test run. Open gives a database with the app migrations applied, and
// River's too with WithRiver. Start gives a bare container for packages that
// test migrations, connections or roles themselves, and Connect opens a handle
// on one of its databases. The PostgreSQL image is named here and nowhere else
// in the Go code. Under the crossversion build tag, StartOldest starts a second
// image, of the oldest PostgreSQL version Nexorious runs on.
//
// A package's TestMain hands its setup to Main, which opens the database,
// runs the setup, runs the tests, closes the database and exits:
//
//	func TestMain(m *testing.M) {
//		testdb.Main(m, func(db *testdb.DB) error {
//			testDB = db.DB
//			return nil
//		}, testdb.WithRiver())
//	}
//
// A package on a bare container from Start keeps its own TestMain.
//
// Logged wraps a test database so a test can check the SQL the code under
// test sends, through the QueryLog it returns.
//
// Only test code may import this package; its guard test fails otherwise.
// Each package keeps its own truncateAllTables, because each empties the
// tables it writes; it empties them with Empty.
package testdb

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	riverdatabasesql "github.com/riverqueue/river/riverdriver/riverdatabasesql"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivermigrate"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect/pgdialect"
	"github.com/uptrace/bun/driver/pgdriver"

	"github.com/drzero42/nexorious/internal/db/migrations"
)

// image is the PostgreSQL image every test container runs. CI's
// .github/actions/go-pg-setup/action.yaml reads it from this line, then pulls
// and caches it. Renovate updates it through the comment below, which must stay
// right above the line.
//
// renovate: datasource=docker depName=postgres
const image = "postgres:19-alpine"

type containerOptions struct {
	user, password, database string
}

// ContainerOption changes how Start builds the container.
type ContainerOption func(*containerOptions)

// WithSuperuser makes the container's superuser user, with password, and its
// initial database database. The default is user and password "test" and
// database "nexorious_test".
func WithSuperuser(user, password, database string) ContainerOption {
	return func(o *containerOptions) { o.user, o.password, o.database = user, password, database }
}

type migrateOptions struct {
	river bool
}

// MigrateOption changes which migrations Open and Migrate apply.
type MigrateOption func(*migrateOptions)

// WithRiver makes Open and Migrate apply River's migrations after the app's.
func WithRiver() MigrateOption {
	return func(o *migrateOptions) { o.river = true }
}

// Container is a running PostgreSQL container.
type Container struct {
	// DSN connects to the container's initial database as its superuser.
	DSN string
	ctr *tcpostgres.PostgresContainer
}

// Start starts a bare container: no database handle, no migrations.
func Start(ctx context.Context, opts ...ContainerOption) (*Container, error) {
	o := containerOptions{user: "test", password: "test", database: "nexorious_test"}
	for _, opt := range opts {
		opt(&o)
	}
	return start(ctx, image, o)
}

func start(ctx context.Context, image string, o containerOptions) (*Container, error) {
	ctr, err := tcpostgres.Run(ctx, image,
		tcpostgres.WithDatabase(o.database),
		tcpostgres.WithUsername(o.user),
		tcpostgres.WithPassword(o.password),
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").WithOccurrence(2),
		),
	)
	if err != nil {
		// Run can return a container alongside its error; stop it.
		if ctr != nil {
			err = errors.Join(err, ctr.Terminate(ctx))
		}
		return nil, fmt.Errorf("start postgres container: %w", err)
	}
	dsn, err := ctr.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		return nil, errors.Join(fmt.Errorf("postgres connection string: %w", err), ctr.Terminate(ctx))
	}
	return &Container{DSN: dsn, ctr: ctr}, nil
}

// Close stops the container.
func (c *Container) Close() error {
	if err := c.ctr.Terminate(context.Background()); err != nil {
		return fmt.Errorf("stop postgres container: %w", err)
	}
	return nil
}

// DB is a migrated database in its own container.
type DB struct {
	*Container
	// DB is the shared handle on the database at DSN.
	DB *bun.DB
}

// Main is a package's TestMain: it opens the database as Open does, runs setup
// on it, runs the package's tests, closes the database and exits with the
// tests' result. A failed Open or setup exits with 1 before any test runs.
func Main(m *testing.M, setup func(*DB) error, opts ...MigrateOption) {
	os.Exit(runMain(m, setup, opts...))
}

// runMain is Main's body, returning the exit code so the deferred Close runs.
func runMain(m *testing.M, setup func(*DB) error, opts ...MigrateOption) int {
	db, err := Open(context.Background(), opts...)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer func() {
		if err := db.Close(); err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
	}()
	if err := setup(db); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return m.Run()
}

// Open starts a container with the default superuser, opens its database and
// applies the app migrations, and River's with WithRiver.
func Open(ctx context.Context, opts ...MigrateOption) (*DB, error) {
	c, err := Start(ctx)
	if err != nil {
		return nil, err
	}
	d := &DB{Container: c, DB: Connect(c.DSN)}
	if err := Migrate(ctx, d.DB, opts...); err != nil {
		return nil, errors.Join(err, d.Close())
	}
	return d, nil
}

// Migrate applies the app migrations to db, and River's with WithRiver. Open
// calls it; a test that builds its own databases in a bare container calls it
// directly.
func Migrate(ctx context.Context, db *bun.DB, opts ...MigrateOption) error {
	var o migrateOptions
	for _, opt := range opts {
		opt(&o)
	}
	m := migrations.NewMigrator(db, migrations.Migrations)
	if err := m.Init(ctx); err != nil {
		return fmt.Errorf("init migrations: %w", err)
	}
	if _, err := m.Migrate(ctx); err != nil {
		return fmt.Errorf("apply migrations: %w", err)
	}
	if !o.river {
		return nil
	}
	rm, err := rivermigrate.New(riverdatabasesql.New(db.DB), nil)
	if err != nil {
		return fmt.Errorf("river migrator: %w", err)
	}
	if _, err := rm.Migrate(ctx, rivermigrate.DirectionUp, nil); err != nil {
		return fmt.Errorf("apply river migrations: %w", err)
	}
	return nil
}

// Connect opens a handle on the database at dsn. The caller closes it.
func Connect(dsn string) *bun.DB {
	return bun.NewDB(sql.OpenDB(pgdriver.NewConnector(pgdriver.WithDSN(dsn))), pgdialect.New())
}

// Close closes the database handle and stops the container.
func (d *DB) Close() error {
	var errs []error
	if err := d.DB.Close(); err != nil {
		errs = append(errs, fmt.Errorf("close test database: %w", err))
	}
	errs = append(errs, d.Container.Close())
	return errors.Join(errs...)
}

// RiverClient is an insert-only River client on the database at dsn: it is
// never started, so it queues jobs without working them. Its pool closes when
// the test ends.
func RiverClient(t *testing.T, dsn string) *river.Client[pgx.Tx] {
	t.Helper()
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatalf("pgxpool.New: %v", err)
	}
	t.Cleanup(pool.Close)
	rc, err := river.NewClient(riverpgxv5.New(pool), &river.Config{})
	if err != nil {
		t.Fatalf("river.NewClient: %v", err)
	}
	return rc
}
