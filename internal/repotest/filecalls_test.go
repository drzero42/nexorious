package repotest

import (
	"go/token"
	"testing"
)

func TestFileCallsNaming(t *testing.T) {
	const src = `package p

func f() {
	os.Open(*job.FilePath)                         // line 4: found
	os.Remove(filepath.Clean(*j.FilePath))         // line 5: found
	c.File(customcover.Path(storage, name))        // line 6: found
	http.ServeFile(w, r, customcover.Path(s, n))   // line 7: found
	exportfile.Open(storage, *job.FilePath)        // the module's own call
	keep(customcover.Path(storage, name))          // opens nothing
	lc.MarkDispatched(ctx, Dispatched{FilePath: &path})
	os.Open(other.Path(storage, name))             // another package's Path
}
`
	got := FileCallsNaming(t, token.NewFileSet(), "p.go", src, "FilePath", "customcover.Path")
	want := []string{"p.go:4:2", "p.go:5:2", "p.go:6:2", "p.go:7:2"}
	if len(got) != len(want) {
		t.Fatalf("found %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("found %v, want %v", got, want)
		}
	}
}
