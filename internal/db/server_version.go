package db

import (
	"context"
	"fmt"

	"github.com/uptrace/bun"
)

// MinServerVersion is the oldest PostgreSQL server Nexorious runs on. The
// schema needs PostgreSQL 15 (the baseline migration uses NULLS NOT DISTINCT).
const MinServerVersion ServerVersion = 150000

// ServerVersion is a PostgreSQL server's version as it reports it in
// server_version_num (140025 for 14.25). The number is compared, never the
// server_version string, which distributions and betas decorate.
type ServerVersion int

// Supported reports whether Nexorious runs on a server of this version.
func (v ServerVersion) Supported() bool {
	return v >= MinServerVersion
}

// String is the version as PostgreSQL writes it: "14.25" from version 10 on,
// "9.6.24" before.
func (v ServerVersion) String() string {
	if v >= 100000 {
		return fmt.Sprintf("%d.%d", v/10000, v%10000)
	}
	return fmt.Sprintf("%d.%d.%d", v/10000, v/100%100, v%100)
}

// ReadServerVersion reads the version of the server at the other end of q. A
// PostgreSQL-compatible server is judged by the number it reports.
func ReadServerVersion(ctx context.Context, q bun.IDB) (ServerVersion, error) {
	var n int
	if err := q.NewRaw("SELECT current_setting('server_version_num')::int").Scan(ctx, &n); err != nil {
		return 0, fmt.Errorf("read server version: %w", err)
	}
	return ServerVersion(n), nil
}

// Major is the version's major number: 14 for 14.25, 9 for 9.6.24.
func (v ServerVersion) Major() int {
	return int(v) / 10000
}

// LastRefusedMajor is the newest PostgreSQL major version Nexorious refuses:
// the one before MinServerVersion's.
func LastRefusedMajor() int {
	return MinServerVersion.Major() - 1
}

// UnsupportedServerMessage is the refusal for a server older than
// MinServerVersion, naming its version. The startup log, the migrate commands
// and the migration run all give it.
func UnsupportedServerMessage(v ServerVersion) string {
	return fmt.Sprintf("the database server runs PostgreSQL %s, and Nexorious does not run on PostgreSQL %d or older; "+
		"upgrade the server to PostgreSQL %d or newer (see \"Deploying Nexorious\" in the admin guide)",
		v, LastRefusedMajor(), MinServerVersion.Major())
}
