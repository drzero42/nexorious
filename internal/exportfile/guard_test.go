package exportfile_test

import (
	"go/token"
	"strings"
	"testing"

	"github.com/drzero42/nexorious/internal/repotest"
)

// jobs.file_path is not trusted: a restore loads it as the Backup has it. A
// call that opens, serves or removes the file it names anywhere but here
// reaches whatever file that is (GHSA-46xx-hgx4-hg96).
func TestOnlyThisPackageTakesAFileByAJobsFilePath(t *testing.T) {
	fset := token.NewFileSet()
	scanned := 0
	for _, file := range repotest.SourceFiles(t) {
		if strings.HasSuffix(file.ImportPath, "/internal/exportfile") {
			continue
		}
		scanned++
		for _, pos := range repotest.FileCallsNaming(t, fset, file.Path, nil, "FilePath") {
			t.Errorf("%s takes a file by a Job's FilePath; use exportfile.Open or exportfile.Remove", pos)
		}
	}
	if scanned < 100 {
		t.Fatalf("scanned only %d files; go list output looks wrong", scanned)
	}
}
