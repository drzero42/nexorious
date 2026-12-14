package notifytest_test

import (
	"testing"

	"github.com/drzero42/nexorious/internal/repotest"
)

// TestOnlyTestsLinkNotifyTest keeps the recording sender out of every binary:
// no package imports it outside its tests.
func TestOnlyTestsLinkNotifyTest(t *testing.T) {
	repotest.OnlyTestsImport(t, "github.com/drzero42/nexorious/internal/notify/notifytest")
}
