package migrations

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"
)

var fileNameRE = regexp.MustCompile(`^\d{14}_[0-9a-z_]+\.tx\.(up|down)\.sql$`)

// txControlRE matches a statement that controls the transaction itself.
var txControlRE = regexp.MustCompile(`(?i)^(BEGIN|COMMIT|ROLLBACK|ABORT|END|SAVEPOINT|RELEASE|START\s+TRANSACTION|PREPARE\s+TRANSACTION)\b`)

// noTxRE matches a statement PostgreSQL refuses to run inside a transaction.
var noTxRE = []*regexp.Regexp{
	regexp.MustCompile(`(?i)\bCONCURRENTLY\b`),
	regexp.MustCompile(`(?i)^VACUUM\b`),
	regexp.MustCompile(`(?i)^ALTER\s+TYPE\b.*\bADD\s+VALUE\b`),
	regexp.MustCompile(`(?i)^(CREATE|DROP)\s+(DATABASE|TABLESPACE)\b`),
	regexp.MustCompile(`(?i)^ALTER\s+SYSTEM\b`),
}

// stripSQL blanks comments, string literals, quoted identifiers and
// dollar-quoted bodies (function bodies hold BEGIN ... END of their own), so
// only statement text is left to check.
func stripSQL(src string) string {
	var b strings.Builder
	for i := 0; i < len(src); {
		switch {
		case strings.HasPrefix(src[i:], "--"):
			end := strings.IndexByte(src[i:], '\n')
			if end < 0 {
				return b.String()
			}
			i += end
		case strings.HasPrefix(src[i:], "/*"):
			end := strings.Index(src[i+2:], "*/")
			if end < 0 {
				return b.String()
			}
			i += 2 + end + 2
			b.WriteByte(' ')
		case src[i] == '\'' || src[i] == '"':
			q := src[i]
			j := i + 1
			for j < len(src) {
				if src[j] == q {
					if j+1 < len(src) && src[j+1] == q { // doubled quote
						j += 2
						continue
					}
					break
				}
				j++
			}
			i = j + 1
			b.WriteString(" x ")
		case src[i] == '$':
			if tag := dollarTagRE.FindString(src[i:]); tag != "" {
				end := strings.Index(src[i+len(tag):], tag)
				if end < 0 {
					return b.String()
				}
				i += len(tag) + end + len(tag)
				b.WriteString(" x ")
				continue
			}
			b.WriteByte(src[i])
			i++
		default:
			b.WriteByte(src[i])
			i++
		}
	}
	return b.String()
}

var dollarTagRE = regexp.MustCompile(`^\$[A-Za-z_]*\$`)

// fileProblems reports why a migration file breaks the package's rule.
func fileProblems(name, content string) []string {
	var problems []string
	if !fileNameRE.MatchString(name) {
		problems = append(problems, "is not named YYYYMMDD<nnnnnn>_name.tx.up.sql / .tx.down.sql, so Bun would not run it in a transaction")
	}
	for stmt := range strings.SplitSeq(stripSQL(content), ";") {
		stmt = strings.Join(strings.Fields(stmt), " ")
		if stmt == "" {
			continue
		}
		if txControlRE.MatchString(stmt) {
			problems = append(problems, "controls the transaction itself: "+stmt)
		}
		for _, re := range noTxRE {
			if re.MatchString(stmt) {
				problems = append(problems, "has a statement that cannot run inside a transaction: "+stmt)
			}
		}
	}
	return problems
}

// TestMigrationFilesRunInATransaction checks the rule in the package doc on
// every embedded file.
func TestMigrationFilesRunInATransaction(t *testing.T) {
	entries, err := fs.ReadDir(FS, ".")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) == 0 {
		t.Fatal("no embedded migration files")
	}
	for _, e := range entries {
		content, err := fs.ReadFile(FS, e.Name())
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range fileProblems(e.Name(), string(content)) {
			t.Errorf("%s %s (see the internal/db/migrations package doc)", e.Name(), p)
		}
	}
}

// TestFileProblems checks that the check itself catches what it is for, and
// leaves alone what only looks like it.
func TestFileProblems(t *testing.T) {
	bad := []struct{ name, content string }{
		{"20260101000001_x.up.sql", "SELECT 1;"},
		{"20260101000001_x.down.sql", "SELECT 1;"},
		{"20260101000001_x.tx.up.sql", "BEGIN;\nCREATE TABLE t (id int);\nCOMMIT;"},
		{"20260101000001_x.tx.up.sql", "CREATE TABLE t (id int);\ncommit"},
		{"20260101000001_x.tx.up.sql", "START TRANSACTION; SELECT 1;"},
		{"20260101000001_x.tx.up.sql", "SAVEPOINT a;"},
		{"20260101000001_x.tx.up.sql", "END;"},
		{"20260101000001_x.tx.up.sql", "CREATE INDEX CONCURRENTLY i ON t (id);"},
		{"20260101000001_x.tx.up.sql", "VACUUM ANALYZE t;"},
		{"20260101000001_x.tx.up.sql", "ALTER TYPE kind ADD VALUE 'new';"},
	}
	for _, c := range bad {
		if len(fileProblems(c.name, c.content)) == 0 {
			t.Errorf("%s with %q: no problem reported", c.name, c.content)
		}
	}

	good := []string{
		"-- rollback: drop the table\nDROP TABLE t;",
		"/* COMMIT; */ SELECT 1;",
		"SELECT 'BEGIN; COMMIT;';",
		`CREATE FUNCTION f() RETURNS trigger AS $$ BEGIN RETURN NEW; END; $$ LANGUAGE plpgsql;`,
		`CREATE FUNCTION f() RETURNS int AS $body$ BEGIN COMMIT; END $body$ LANGUAGE plpgsql;`,
		"UPDATE t SET a = CASE WHEN b THEN 1 ELSE 0 END;",
		`CREATE TABLE "commit" (id int);`,
	}
	for _, content := range good {
		if p := fileProblems("20260101000001_x.tx.up.sql", content); len(p) != 0 {
			t.Errorf("%q: %v", content, p)
		}
	}
}
