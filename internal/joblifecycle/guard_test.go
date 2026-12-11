package joblifecycle

import (
	"go/token"
	"testing"

	"github.com/drzero42/nexorious/internal/repotest"
)

// The guard of the module's ownership: no non-test Go code outside it
// deletes Jobs, writes river_job with raw SQL, or writes jobs.status with raw
// SQL. internal/restoremarker (which empties river_job after a restore) and
// internal/backup are the exceptions.

const modulePath = "github.com/drzero42/nexorious"

var (
	jobDeletes   = repotest.NewWriteScanner([]string{"jobs"}, []string{"Job"}, repotest.DeletesOnly())
	statusWrites = repotest.NewWriteScanner([]string{"jobs"}, []string{"Job"}, repotest.UpdatesOf("status"))
	riverWrites  = repotest.NewWriteScanner([]string{"river_job"}, nil)
)

var guardExempt = map[string]bool{
	modulePath + "/internal/joblifecycle":  true,
	modulePath + "/internal/restoremarker": true,
	modulePath + "/internal/backup":        true,
}

func guardViolations(t *testing.T, fset *token.FileSet, name string, src any) []string {
	t.Helper()
	var out []string
	for _, s := range []*repotest.WriteScanner{jobDeletes, statusWrites, riverWrites} {
		out = append(out, s.WritesInFile(t, fset, name, src)...)
	}
	return out
}

// TestOnlyTheModuleDeletesJobsAndWritesRiverJobs is the guard: no non-test Go
// file outside the allowed packages deletes from jobs, writes jobs.status, or
// writes river_job.
func TestOnlyTheModuleDeletesJobsAndWritesRiverJobs(t *testing.T) {
	fset := token.NewFileSet()
	scanned := 0
	var violations []string
	for _, file := range repotest.SourceFiles(t) {
		if guardExempt[file.ImportPath] {
			continue
		}
		scanned++
		violations = append(violations, guardViolations(t, fset, file.Path, nil)...)
	}
	if scanned < 100 {
		t.Fatalf("scanned only %d files; go list output looks wrong", scanned)
	}
	for _, v := range violations {
		t.Errorf("%s\n\tdeleting Jobs and writing jobs.status or river_job belong in internal/joblifecycle (docs/job-lifecycle.md)", v)
	}
}

// TestGuardMatcher pins what the guard catches in SQL, and that the writes
// it leaves alone (another jobs column, reads, longer table names) pass.
func TestGuardMatcher(t *testing.T) {
	cases := []struct {
		name  string
		sql   string
		write bool
	}{
		{"delete one job", "DELETE FROM jobs WHERE id = ? AND user_id = ?", true},
		{"delete all jobs", "DELETE FROM jobs", true},
		{"truncate jobs", "TRUNCATE users, jobs CASCADE", true},
		{"status update", "UPDATE jobs SET status = 'failed' WHERE id = ?", true},
		{"status among others", "UPDATE jobs SET file_path = NULL, status = ? WHERE id = ?", true},
		{"qualified status", "UPDATE jobs j SET j.status = ? FROM x WHERE j.id = x.id", true},
		{"river cancel", "UPDATE river_job SET state = 'cancelled' WHERE state IN (?)", true},
		{"river delete", "DELETE FROM river_job WHERE id = ?", true},

		{"alias containing set", "UPDATE jobs AS asset SET status = ? WHERE asset.id = ?", true},

		{"other jobs column", "UPDATE jobs SET file_path = NULL WHERE id IN (?)", false},
		{"other column, alias containing set", "UPDATE jobs AS asset SET file_path = NULL WHERE asset.status = ?", false},
		{"status only in where", "UPDATE jobs SET file_path = NULL WHERE status = 'completed'", false},
		{"longer column name", "UPDATE jobs SET status_note = ? WHERE id = ?", false},
		{"job items delete", "DELETE FROM job_items WHERE job_id = ?", false},
		{"read", "SELECT id FROM jobs WHERE status IN (?)", false},
		{"river read", "SELECT state FROM river_job WHERE id = ?", false},
		{"subquery read", "DELETE FROM user_games WHERE id IN (SELECT id FROM jobs)", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := jobDeletes.MatchSQL(tc.sql) || statusWrites.MatchSQL(tc.sql) || riverWrites.MatchSQL(tc.sql)
			if got != tc.write {
				t.Errorf("match(%q) = %v, want %v", tc.sql, got, tc.write)
			}
		})
	}
}

// TestGuardSourceScan pins the Go-level part of the guard: the query-builder
// chains the delete sites used before the module owned them.
func TestGuardSourceScan(t *testing.T) {
	cases := []struct {
		name  string
		body  string
		write bool
	}{
		{"raw delete", "db.NewRaw(`DELETE FROM jobs WHERE id = ?`, id)", true},
		{"builder delete on model", "tx.NewDelete().Model((*models.Job)(nil)).Where(\"user_id = ?\", u)", true},
		{"builder status set", `db.NewUpdate().TableExpr("jobs").Set("status = ?", s).Where("id = ?", id)`, true},
		{"builder whole-row update", "db.NewUpdate().Model((*models.Job)(nil)).Where(\"id = ?\", id)", true},
		{"builder status column", "db.NewUpdate().Model((*models.Job)(nil)).Column(\"status\").WherePK()", true},
		{"raw river write", "tx.NewRaw(`UPDATE river_job SET state = 'cancelled'`)", true},

		{"builder other column", `db.NewUpdate().TableExpr("jobs").Set("file_path = NULL").Where("id = ?", id)`, false},
		{"builder read", `db.NewSelect().TableExpr("jobs").Where("user_id = ?", u)`, false},
		{"builder insert", "db.NewInsert().Model(&models.Job{})", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			src := "package p\n\nfunc f() {\n" + tc.body + "\n}\n"
			got := guardViolations(t, token.NewFileSet(), "x.go", src)
			if (len(got) > 0) != tc.write {
				t.Errorf("violations = %v, want write=%v", got, tc.write)
			}
		})
	}
}

// TestDoesNotLinkItsCallers is the import guard: the module sits below the
// workers and the HTTP layer.
func TestDoesNotLinkItsCallers(t *testing.T) {
	repotest.DoesNotLink(t, "internal/joblifecycle", "internal/worker/tasks", "internal/api")
}
