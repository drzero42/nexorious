package testdb_test

import (
	"testing"

	"github.com/drzero42/nexorious/internal/repotest"
)

// TestOnlyTestsLinkTestDB keeps the container helper and its dependencies out
// of every binary: no package imports it outside its tests.
func TestOnlyTestsLinkTestDB(t *testing.T) {
	repotest.OnlyTestsImport(t, "github.com/drzero42/nexorious/internal/testdb")
}
