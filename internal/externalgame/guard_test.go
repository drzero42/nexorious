package externalgame

import (
	"go/token"
	"strings"
	"testing"

	"github.com/drzero42/nexorious/internal/repotest"
)

// The guards of ADR 0009: this package is the only non-test Go code that
// writes external_games and external_game_platforms, and it links none of the
// Job process or the HTTP layer. Its test-fixture package egtest also writes
// them, and only test code may link it.

const modulePath = "github.com/drzero42/nexorious"

// writes finds the writes to the two tables.
var writes = repotest.NewWriteScanner(
	[]string{"external_games", "external_game_platforms"},
	[]string{"ExternalGame", "ExternalGamePlatform"},
)

// TestOnlyThisPackageWritesExternalGames is the write guard: no non-test Go
// file outside this package writes external_games or external_game_platforms.
// The files come from go list, not a directory walk, so other branches'
// sources under .worktrees/ are not scanned. Files excluded by build
// constraints are scanned too.
func TestOnlyThisPackageWritesExternalGames(t *testing.T) {
	self := modulePath + "/internal/externalgame"
	fixtures := self + "/egtest"
	fset := token.NewFileSet()
	scanned := 0
	var violations []string
	for _, file := range repotest.SourceFiles(t) {
		if file.ImportPath == self || file.ImportPath == fixtures {
			continue
		}
		scanned++
		violations = append(violations, writes.WritesInFile(t, fset, file.Path, nil)...)
	}
	if scanned < 100 {
		t.Fatalf("scanned only %d files; go list output looks wrong", scanned)
	}
	for _, v := range violations {
		t.Errorf("%s\n\twrites to external_games and external_game_platforms belong in internal/externalgame (ADR 0009)", v)
	}
}

// TestOnlyTestsLinkFixtures keeps the write guard's exemption for egtest from
// becoming a way around it: no package imports egtest outside its tests.
func TestOnlyTestsLinkFixtures(t *testing.T) {
	out := repotest.GoList(t, "-f", `{{.ImportPath}}{{range .Imports}}{{"\t"}}{{.}}{{end}}`, "./...")
	fixtures := modulePath + "/internal/externalgame/egtest"
	listed := 0
	for line := range strings.Lines(out) {
		fields := strings.Split(strings.TrimRight(line, "\n"), "\t")
		listed++
		for _, imp := range fields[1:] {
			if imp == fixtures {
				t.Errorf("%s imports %s; only _test.go files may", fields[0], fixtures)
			}
		}
	}
	if listed < 20 {
		t.Fatalf("listed only %d packages; go list output looks wrong:\n%s", listed, out)
	}
}

// TestWriteGuardMatcher pins what the write guard catches, so a matcher that
// never fires cannot pass silently.
func TestWriteGuardMatcher(t *testing.T) {
	cases := []struct {
		name  string
		sql   string
		write bool
	}{
		{"store link update", "UPDATE external_games SET store_link = ?, updated_at = now() WHERE id = ?", true},
		{"storefront delete", "DELETE FROM external_games WHERE user_id = ? AND storefront = ?", true},
		{"delete all", "DELETE FROM external_games", true},
		{"lower case", "delete from external_games where id = ?", true},
		{"newline and alias", "\n\t\tUPDATE external_games e\n\t\tSET is_skipped = true", true},
		{"insert", "INSERT INTO external_games (id, user_id) VALUES (?, ?)", true},
		{"platform insert", "INSERT INTO external_game_platforms (id, external_game_id) VALUES (?, ?)", true},
		{"platform delete", "DELETE FROM external_game_platforms WHERE external_game_id = ?", true},
		{"schema and quotes", `UPDATE public."external_games" SET title = ?`, true},
		{"quoted schema", `DELETE FROM "public"."external_game_platforms"`, true},
		{"only", "UPDATE ONLY external_games SET title = ?", true},
		{"truncate", "TRUNCATE external_games", true},
		{"truncate table list", "TRUNCATE TABLE jobs, external_game_platforms CASCADE", true},
		{"merge", "MERGE INTO external_games eg USING src ON eg.id = src.id", true},

		{"changes insert", "INSERT INTO changes (id, job_id, external_game_id, kind) VALUES (?, ?, ?, ?)", false},
		{"user game platforms delete", "DELETE FROM user_game_platforms WHERE external_game_id = ?", false},
		{"locking read", "SELECT id FROM external_games WHERE user_id = ? FOR UPDATE", false},
		{"update jobs reading external games", "UPDATE jobs SET status = 'x' WHERE id IN (SELECT job_id FROM external_games eg WHERE eg.id = ?)", false},
		{"upsert on another table", "INSERT INTO user_games (id) VALUES (?) ON CONFLICT (id) DO UPDATE SET external_games_count = 1", false},
		{"longer table name", "UPDATE external_games_archive SET x = 1", false},
		{"plain read", "SELECT * FROM external_games", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := writes.MatchSQL(tc.sql); got != tc.write {
				t.Errorf("match(%q) = %v, want %v", tc.sql, got, tc.write)
			}
		})
	}
}

// TestWriteGuardSourceScan pins the Go-level part of the guard: literals,
// concatenations, comments and query-builder chains.
func TestWriteGuardSourceScan(t *testing.T) {
	cases := []struct {
		name  string
		body  string
		write bool
	}{
		{"raw literal", "db.NewRaw(`UPDATE external_games SET title = ? WHERE id = ?`, t, id)", true},
		{"concatenated with a call", "db.NewRaw(`UPDATE external_games eg SET resolved_igdb_id = ? WHERE eg.id = ? AND `+Undecided(\"eg\"), a, b)", true},
		{"split across literals", `db.NewRaw("DELETE FROM " + "external_games")`, true},
		{"builder update on model", "db.NewUpdate().Model((*models.ExternalGame)(nil)).Set(\"title = ?\", x).Where(\"id = ?\", id)", true},
		{"builder insert on platforms model", "db.NewInsert().Model(&models.ExternalGamePlatform{})", true},
		{"builder delete on table expr", `db.NewDelete().TableExpr("external_game_platforms AS p").Where("p.id = ?", id)`, true},
		{"builder delete on quoted table", `db.NewDelete().Table("public.external_games").Where("id = ?", id)`, true},
		{"builder truncate", "db.NewTruncateTable().Model((*models.ExternalGame)(nil))", true},

		{"comment only", "// UPDATE external_games SET title = ?\n_ = 1", false},
		{"builder read", `db.NewSelect().TableExpr("external_games AS eg").Where("eg.id = ?", id)`, false},
		{"builder read on model", "db.NewSelect().Model((*models.ExternalGame)(nil))", false},
		{"usergame unlink", `db.NewDelete().TableExpr("user_game_platforms").Where("external_game_id = ?", id)`, false},
		{"changes insert", "db.NewRaw(`INSERT INTO changes (id, external_game_id) VALUES (?, ?)`, a, b)", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			src := "package p\n\nfunc f() {\n" + tc.body + "\n}\n"
			got := writes.WritesInFile(t, token.NewFileSet(), "x.go", src)
			if (len(got) > 0) != tc.write {
				t.Errorf("writes = %v, want write=%v", got, tc.write)
			}
		})
	}
}

// TestDoesNotLinkTheJobProcess is the import guard: this package sits below
// the Job process and the HTTP layer, so it links neither.
func TestDoesNotLinkTheJobProcess(t *testing.T) {
	out := repotest.GoList(t, "-deps", modulePath+"/internal/externalgame")
	forbidden := []string{
		modulePath + "/internal/joblifecycle",
		modulePath + "/internal/worker/tasks",
		modulePath + "/internal/api",
	}
	for line := range strings.Lines(out) {
		dep := strings.TrimSpace(line)
		for _, f := range forbidden {
			if dep == f || strings.HasPrefix(dep, f+"/") {
				t.Errorf("internal/externalgame links %s", dep)
			}
		}
	}
}
