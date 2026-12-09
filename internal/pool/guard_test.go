package pool

import (
	"go/token"
	"strings"
	"testing"

	"github.com/drzero42/nexorious/internal/repotest"
)

// The guards of ADR 0012: this package is the only non-test Go code that
// writes pools and pool_games, and it links none of the Job process or the
// HTTP layer.

const modulePath = "github.com/drzero42/nexorious"

var writes = repotest.NewWriteScanner([]string{"pools", "pool_games"}, []string{"Pool", "PoolGame"})

// TestOnlyThisPackageWritesPools is the write guard: no non-test Go file
// outside this package writes pools or pool_games.
func TestOnlyThisPackageWritesPools(t *testing.T) {
	self := modulePath + "/internal/pool"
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
		t.Errorf("%s\n\twrites to pools and pool_games belong in internal/pool (ADR 0012)", v)
	}
}

// TestWriteGuardMatcher pins what the write guard catches, and that reads
// and the tables whose names merely contain pools are not taken for writes.
func TestWriteGuardMatcher(t *testing.T) {
	cases := []struct {
		name  string
		sql   string
		write bool
	}{
		{"pool insert", "INSERT INTO pools (id, user_id, name) VALUES (?, ?, ?)", true},
		{"pool reorder", "UPDATE pools SET position = ? WHERE id = ?", true},
		{"pool delete", "DELETE FROM pools WHERE id = ? AND user_id = ?", true},
		{"member insert", "INSERT INTO pool_games (id, pool_id, user_game_id) VALUES (?, ?, ?)", true},
		{"queue update", "UPDATE pool_games SET position = NULL WHERE pool_id = ?", true},
		{"leave pools", "DELETE FROM pool_games WHERE user_game_id = ?", true},
		{"truncate", "TRUNCATE users, pools CASCADE", true},

		{"list read", "SELECT p.id FROM pools p LEFT JOIN pool_games pg ON pg.pool_id = p.id", false},
		{"subquery read", "DELETE FROM user_games WHERE id IN (SELECT user_game_id FROM pool_games)", false},
		{"longer table name", "INSERT INTO pools_archive (id) VALUES (?)", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := writes.MatchSQL(tc.sql); got != tc.write {
				t.Errorf("match(%q) = %v, want %v", tc.sql, got, tc.write)
			}
		})
	}
}

// TestWriteGuardSourceScan pins the Go-level part of the guard: the
// query-builder chain the update handler used before this package owned the
// rows, and the models.
func TestWriteGuardSourceScan(t *testing.T) {
	cases := []struct {
		name  string
		body  string
		write bool
	}{
		{"raw literal", "db.NewRaw(`DELETE FROM pool_games WHERE user_game_id = ?`, id)", true},
		{"builder update on table", `db.NewUpdate().TableExpr("pools").Set("name = ?", n).Where("id = ?", id)`, true},
		{"builder insert on model", "db.NewInsert().Model(&models.PoolGame{})", true},
		{"builder delete on model", "db.NewDelete().Model((*models.Pool)(nil)).Where(\"id = ?\", id)", true},

		{"builder read on table", `db.NewSelect().Table("pools").Where("id = ?", id)`, false},
		{"other model update", "db.NewUpdate().Model((*models.UserGame)(nil)).Set(\"x = 1\")", false},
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
	out := repotest.GoList(t, "-deps", modulePath+"/internal/pool")
	forbidden := []string{
		modulePath + "/internal/joblifecycle",
		modulePath + "/internal/worker/tasks",
		modulePath + "/internal/api",
	}
	for line := range strings.Lines(out) {
		dep := strings.TrimSpace(line)
		for _, f := range forbidden {
			if dep == f || strings.HasPrefix(dep, f+"/") {
				t.Errorf("internal/pool links %s", dep)
			}
		}
	}
}
