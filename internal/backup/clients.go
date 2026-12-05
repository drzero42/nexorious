package backup

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/apierror"
	nexdb "github.com/drzero42/nexorious/internal/db"
	"github.com/drzero42/nexorious/internal/logging"
)

// ClientPathEnv names the environment variable holding extra directories to
// look for PostgreSQL client tools in, separated like PATH. They are searched
// before the distro locations and PATH. It is optional: the container image
// sets it, and an admin sets it only for clients installed somewhere else.
const ClientPathEnv = "PG_CLIENT_PATH"

// distroClientDirs are the locations distributions install versioned client
// tools in: Alpine, Debian/Ubuntu, and the PostgreSQL project's own rpms.
var distroClientDirs = []string{
	"/usr/libexec/postgresql[0-9]*",
	"/usr/lib/postgresql/*/bin",
	"/usr/pgsql-*/bin",
}

// rediscoverInterval is the least time between two searches for clients. A
// server without a usable client asks again on every health check, scheduled
// backup poll and restore request; this keeps that from running --version on
// every candidate each time.
const rediscoverInterval = time.Minute

// ClientVersion is a client tool's version as its --version reports it.
type ClientVersion struct {
	Major int
	Minor int
}

func (v ClientVersion) String() string {
	return fmt.Sprintf("%d.%d", v.Major, v.Minor)
}

// SupportsRestrict reports whether a psql of this version knows \restrict,
// which a restore needs to load a dump safely (see restrictMinMinor).
func (v ClientVersion) SupportsRestrict() bool {
	return v.Minor >= restrictMinMinor(v.Major)
}

// noRestrictRelease is a minor version no release reaches: the minimum of a
// major whose psql never got \restrict.
const noRestrictRelease = 1 << 30

// restrictMinMinor is the first minor version of major whose psql knows
// \restrict: PostgreSQL 18 and newer, 17.6, 16.10 and 15.14. Older majors
// (14.19 and 13.22 have it too) are below the oldest server Nexorious runs on,
// so they count as never having it.
func restrictMinMinor(major int) int {
	switch {
	case major >= 18:
		return 0
	case major == 17:
		return 6
	case major == 16:
		return 10
	case major == 15:
		return 14
	default:
		return noRestrictRelease
	}
}

// versionPattern finds the version in "pg_dump (PostgreSQL) 18.7",
// "psql (PostgreSQL) 17.12 (Debian 17.12-1.pgdg13+1)" or "19beta1".
var versionPattern = regexp.MustCompile(`\(PostgreSQL\) (\d+)(?:\.(\d+))?`)

// parseClientVersion reads a client's --version output.
func parseClientVersion(out string) (ClientVersion, bool) {
	m := versionPattern.FindStringSubmatch(out)
	if m == nil {
		return ClientVersion{}, false
	}
	major, err := strconv.Atoi(m[1])
	if err != nil {
		return ClientVersion{}, false
	}
	minor := 0
	if m[2] != "" {
		if minor, err = strconv.Atoi(m[2]); err != nil {
			return ClientVersion{}, false
		}
	}
	return ClientVersion{Major: major, Minor: minor}, true
}

// Client is a pg_dump and psql pair of one major version, in one directory.
type Client struct {
	Dir     string
	Version ClientVersion // psql's; pg_dump's has the same major
}

// PgDump is the path of the pair's pg_dump.
func (c Client) PgDump() string { return filepath.Join(c.Dir, "pg_dump") }

// Psql is the path of the pair's psql.
func (c Client) Psql() string { return filepath.Join(c.Dir, "psql") }

func (c Client) String() string {
	return fmt.Sprintf("%s (%s)", c.Version, c.Dir)
}

// NoClientError says there is no usable client for the database server: none
// of its major version, or one whose psql lacks \restrict.
type NoClientError struct {
	Server nexdb.ServerVersion
	// TooOld is the client of the server's major version, when there is one,
	// whose psql is below the \restrict minimum.
	TooOld *Client
	// Found is every client discovered, ordered by major version.
	Found []Client
}

func (e *NoClientError) Error() string {
	return fmt.Sprintf("no usable PostgreSQL client tools for the database server (PostgreSQL %s): backup and restore need pg_dump and psql %s; found: %s",
		e.Server, e.Needed(), e.FoundSummary())
}

// Needed names the client the server needs: its major version, with the
// \restrict minimum when a client of that major is below it.
func (e *NoClientError) Needed() string {
	if e.TooOld != nil {
		return fmt.Sprintf("%d.%d or later (%s is too old to restore safely)",
			e.Server.Major(), restrictMinMinor(e.Server.Major()), e.TooOld)
	}
	return strconv.Itoa(e.Server.Major())
}

// FoundSummary lists the clients found, or says there are none.
func (e *NoClientError) FoundSummary() string {
	if len(e.Found) == 0 {
		return "none"
	}
	names := make([]string, len(e.Found))
	for i, c := range e.Found {
		names[i] = c.String()
	}
	return strings.Join(names, ", ")
}

// Coded is the API error an admin is answered with.
func (e *NoClientError) Coded() *apierror.Error {
	return apierror.New(apierror.PgClientUnavailable,
		apierror.P("server", e.Server.String()), apierror.P("needed", e.Needed()), apierror.P("found", e.FoundSummary()))
}

// clientRegistry holds the clients last discovered and searches again, at
// most once per rediscoverInterval, when asked for one it lacks.
type clientRegistry struct {
	mu       sync.Mutex
	clients  []Client // first found per major, ordered by major
	scanned  time.Time
	fixed    bool // set by OverrideClients: never search
	now      func() time.Time
	dirs     func() []string
	probeVer func(path string) (ClientVersion, error)
}

var registry = newClientRegistry()

func newClientRegistry() *clientRegistry {
	return &clientRegistry{now: time.Now, dirs: candidateDirs, probeVer: probeVersion}
}

// candidateDirs lists the directories to search, in order: PG_CLIENT_PATH,
// the distro locations, then PATH.
func candidateDirs() []string {
	var dirs []string
	dirs = append(dirs, filepath.SplitList(os.Getenv(ClientPathEnv))...)
	for _, pattern := range distroClientDirs {
		matches, err := filepath.Glob(pattern)
		if err != nil {
			continue
		}
		slices.Sort(matches)
		dirs = append(dirs, matches...)
	}
	dirs = append(dirs, filepath.SplitList(os.Getenv("PATH"))...)
	return dirs
}

// probeVersion runs path --version.
func probeVersion(path string) (ClientVersion, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, path, "--version").Output() //nolint:gosec // path is pg_dump or psql in a directory the operator configured or the system provides
	if err != nil {
		return ClientVersion{}, err
	}
	v, ok := parseClientVersion(string(out))
	if !ok {
		return ClientVersion{}, fmt.Errorf("unrecognised version output %q", strings.TrimSpace(string(out)))
	}
	return v, nil
}

// isExecutable reports whether path is a regular file with an execute bit,
// following symlinks.
func isExecutable(path string) bool {
	fi, err := os.Stat(path)
	return err == nil && fi.Mode().IsRegular() && fi.Mode().Perm()&0o111 != 0
}

// discover searches every candidate directory and replaces the clients.
func (r *clientRegistry) discover(ctx context.Context) []Client {
	byMajor := map[int]Client{}
	seen := map[string]bool{}
	for _, dir := range r.dirs() {
		if dir == "" {
			continue
		}
		dir = filepath.Clean(dir)
		if seen[dir] {
			continue
		}
		seen[dir] = true
		c, ok := r.probeDir(ctx, dir)
		if !ok {
			continue
		}
		if _, have := byMajor[c.Version.Major]; !have {
			byMajor[c.Version.Major] = c
		}
	}
	clients := make([]Client, 0, len(byMajor))
	for _, c := range byMajor {
		clients = append(clients, c)
	}
	slices.SortFunc(clients, func(a, b Client) int { return a.Version.Major - b.Version.Major })
	r.clients = clients
	r.scanned = r.now()
	return slices.Clone(clients)
}

// probeDir returns the pair in dir: both tools present and of one major.
func (r *clientRegistry) probeDir(ctx context.Context, dir string) (Client, bool) {
	c := Client{Dir: dir}
	if !isExecutable(c.PgDump()) || !isExecutable(c.Psql()) {
		return Client{}, false
	}
	dumpV, err := r.probeVer(c.PgDump())
	if err != nil {
		slog.DebugContext(ctx, "backup: skipping pg_dump", "path", c.PgDump(), logging.KeyErr, err)
		return Client{}, false
	}
	psqlV, err := r.probeVer(c.Psql())
	if err != nil {
		slog.DebugContext(ctx, "backup: skipping psql", "path", c.Psql(), logging.KeyErr, err)
		return Client{}, false
	}
	if dumpV.Major != psqlV.Major {
		slog.DebugContext(ctx, "backup: skipping a pg_dump and psql of different major versions", "dir", dir,
			"pg_dump", dumpV.String(), "psql", psqlV.String())
		return Client{}, false
	}
	c.Version = psqlV
	return c, true
}

// resolve returns the usable client for server, searching again first when
// there is none and the last search is old enough.
func (r *clientRegistry) resolve(ctx context.Context, server nexdb.ServerVersion) (Client, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	c, err := r.match(server)
	if err != nil && !r.fixed && r.now().Sub(r.scanned) >= rediscoverInterval {
		r.discover(ctx)
		c, err = r.match(server)
	}
	return c, err
}

func (r *clientRegistry) match(server nexdb.ServerVersion) (Client, error) {
	for _, c := range r.clients {
		if c.Version.Major != server.Major() {
			continue
		}
		if !c.Version.SupportsRestrict() {
			return Client{}, &NoClientError{Server: server, TooOld: &c, Found: slices.Clone(r.clients)}
		}
		return c, nil
	}
	return Client{}, &NoClientError{Server: server, Found: slices.Clone(r.clients)}
}

// DiscoverClients searches for clients now, replacing those found before, and
// returns them ordered by major version. The server calls it at startup.
func DiscoverClients(ctx context.Context) []Client {
	registry.mu.Lock()
	defer registry.mu.Unlock()
	if registry.fixed {
		return slices.Clone(registry.clients)
	}
	return registry.discover(ctx)
}

// ClientAvailable reports whether any client was found. It does not ask the
// database which one it needs.
func ClientAvailable() bool {
	registry.mu.Lock()
	defer registry.mu.Unlock()
	return len(registry.clients) > 0
}

// ResolveClient returns the usable client for a server of version server, or
// a *NoClientError. A client of another major version is never returned.
func ResolveClient(ctx context.Context, server nexdb.ServerVersion) (Client, error) {
	return registry.resolve(ctx, server)
}

// serverVersionTimeout bounds reading the server's version before a backup,
// a restore or a health check.
const serverVersionTimeout = 10 * time.Second

// readServerVersion reads the version of the server at the other end of q,
// giving up after serverVersionTimeout.
func readServerVersion(ctx context.Context, q bun.IDB) (nexdb.ServerVersion, error) {
	ctx, cancel := context.WithTimeout(ctx, serverVersionTimeout)
	defer cancel()
	return nexdb.ReadServerVersion(ctx, q)
}

// ClientFor reads the version of the server at the other end of q and returns
// its usable client. The version is read every time: the server can move to
// another major version while Nexorious runs.
func ClientFor(ctx context.Context, q bun.IDB) (Client, error) {
	server, err := readServerVersion(ctx, q)
	if err != nil {
		return Client{}, err
	}
	return ResolveClient(ctx, server)
}

// OverrideClients replaces the discovered clients with clients and stops
// searching, until the returned function puts the previous state back. It is
// for tests of packages that use backup and restore.
func OverrideClients(clients ...Client) (restore func()) {
	registry.mu.Lock()
	defer registry.mu.Unlock()
	old, oldFixed := registry.clients, registry.fixed
	registry.clients = slices.Clone(clients)
	registry.fixed = true
	return func() {
		registry.mu.Lock()
		defer registry.mu.Unlock()
		registry.clients, registry.fixed = old, oldFixed
	}
}

// dumpHeaderPrefix starts the header line of a plain dump that names the
// pg_dump that wrote it: "-- Dumped by pg_dump version 18.7".
const dumpHeaderPrefix = "-- Dumped by pg_dump version "

// dumpHeaderLines bounds how far into a dump its header is looked for.
const dumpHeaderLines = 64

// dumpVersion is the version of the pg_dump that wrote a dump, as its header
// names it. known is false for a dump whose header names none (or none
// readable).
type dumpVersion struct {
	version ClientVersion
	known   bool
}

// readDumpVersion reads the pg_dump version from the header of the dump at
// path.
func readDumpVersion(path string) dumpVersion {
	f, err := os.Open(path) //nolint:gosec // path is database.sql inside our own extraction temp dir
	if err != nil {
		return dumpVersion{}
	}
	defer func() { _ = f.Close() }()
	v, ok := scanDumpVersion(f)
	return dumpVersion{version: v, known: ok}
}

func scanDumpVersion(r io.Reader) (ClientVersion, bool) {
	sc := bufio.NewScanner(r)
	for i := 0; i < dumpHeaderLines && sc.Scan(); i++ {
		if rest, ok := strings.CutPrefix(sc.Text(), dumpHeaderPrefix); ok {
			return parseClientVersion("(PostgreSQL) " + rest)
		}
	}
	return ClientVersion{}, false
}

// NewerDumpError says a dump written by a pg_dump of a newer major version
// than the server failed to load into it. PostgreSQL does not promise that
// such a dump loads into an older server.
type NewerDumpError struct {
	Dump   ClientVersion
	Server nexdb.ServerVersion
	Err    error
}

func (e *NewerDumpError) Error() string {
	return fmt.Sprintf("the backup was made by pg_dump %s, newer than the database server (PostgreSQL %s): %v", e.Dump, e.Server, e.Err)
}

func (e *NewerDumpError) Unwrap() error { return e.Err }

// Coded is the API error the restore is answered with.
func (e *NewerDumpError) Coded() *apierror.Error {
	return apierror.New(apierror.BackupFromNewerPostgres,
		apierror.P("dump", e.Dump.String()), apierror.P("server", e.Server.String()),
		apierror.P("dump_major", strconv.Itoa(e.Dump.Major)))
}
