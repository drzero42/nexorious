package igdbgame

import (
	"go/token"
	"strings"
	"testing"

	"github.com/drzero42/nexorious/internal/repotest"
)

// The guards of ADR 0011: this package is the only non-test Go code that
// writes the games table, and it links none of the Job process or the HTTP
// layer.

const modulePath = "github.com/drzero42/nexorious"

var writes = repotest.NewWriteScanner([]string{"games"}, []string{"Game"})

// TestOnlyThisPackageWritesGames is the write guard: no non-test Go file
// outside this package writes the games table.
func TestOnlyThisPackageWritesGames(t *testing.T) {
	self := modulePath + "/internal/igdbgame"
	fset := token.NewFileSet()
	scanned := 0
	var violations []string
	for _, file := range repotest.SourceFiles(t) {
		if file.ImportPath == self {
			continue
		}
		scanned++
		violations = append(violations, writes.WritesInFile(t, fset, file.Path, nil)...)
	}
	if scanned < 100 {
		t.Fatalf("scanned only %d files; go list output looks wrong", scanned)
	}
	for _, v := range violations {
		t.Errorf("%s\n\twrites to games belong in internal/igdbgame (ADR 0011)", v)
	}
}

// TestWriteGuardMatcher pins what the write guard catches, and that the
// tables whose names end in games are not taken for it.
func TestWriteGuardMatcher(t *testing.T) {
	cases := []struct {
		name  string
		sql   string
		write bool
	}{
		{"stub insert", "INSERT INTO games (id, title, last_updated, created_at) VALUES (?, ?, now(), now())", true},
		{"cover update", "UPDATE games SET cover_art_url = ? WHERE id = ?", true},
		{"cleanup delete", "DELETE FROM games g WHERE NOT EXISTS (SELECT 1 FROM user_games ug WHERE ug.game_id = g.id)", true},
		{"schema and quotes", `UPDATE public."games" SET title = ?`, true},
		{"truncate", "TRUNCATE games CASCADE", true},
		{"truncate table list", "TRUNCATE users, games CASCADE", true},

		{"user games update", "UPDATE user_games SET play_status = ? WHERE id = ?", false},
		{"external games update", "UPDATE external_games SET title = ? WHERE id = ?", false},
		{"longer table name", "INSERT INTO games_archive (id) VALUES (?)", false},
		{"read", "SELECT id, title FROM games WHERE id = ?", false},
		{"locking read", "SELECT id FROM games WHERE id = ? FOR UPDATE", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := writes.MatchSQL(tc.sql); got != tc.write {
				t.Errorf("match(%q) = %v, want %v", tc.sql, got, tc.write)
			}
		})
	}
}

// TestWriteGuardSourceScan pins the Go-level part of the guard for the games
// model: the query-builder chains the handlers used before this package
// owned the row.
func TestWriteGuardSourceScan(t *testing.T) {
	cases := []struct {
		name  string
		body  string
		write bool
	}{
		{"raw literal", "db.NewRaw(`UPDATE games SET cover_art_url = ? WHERE id = ?`, p, id)", true},
		{"builder insert on model", "db.NewInsert().Model(&models.Game{}).On(\"CONFLICT (id) DO NOTHING\")", true},
		{"builder update on model", "db.NewUpdate().Model((*models.Game)(nil)).Set(\"title = ?\", x).Where(\"id = ?\", id)", true},
		{"builder delete on table", `db.NewDelete().TableExpr("games AS g").Where("g.id = ?", id)`, true},

		{"builder read on model", "db.NewSelect().Model((*models.Game)(nil)).Where(\"id = ?\", id)", false},
		{"user game update", "db.NewUpdate().Model((*models.UserGame)(nil)).Set(\"x = 1\")", false},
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
	out := repotest.GoList(t, "-deps", modulePath+"/internal/igdbgame")
	forbidden := []string{
		modulePath + "/internal/joblifecycle",
		modulePath + "/internal/worker/tasks",
		modulePath + "/internal/api",
	}
	for line := range strings.Lines(out) {
		dep := strings.TrimSpace(line)
		for _, f := range forbidden {
			if dep == f || strings.HasPrefix(dep, f+"/") {
				t.Errorf("internal/igdbgame links %s", dep)
			}
		}
	}
}
