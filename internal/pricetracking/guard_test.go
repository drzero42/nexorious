package pricetracking

import (
	"go/token"
	"testing"

	"github.com/drzero42/nexorious/internal/repotest"
)

// The guards of ADR 0024.

var writes = repotest.NewWriteScanner([]string{
	"price_tracking_defaults", "price_targets", "price_target_sellers", "price_listings", "price_quotes",
	"price_seller_outages", "price_wanted_platforms", "price_wanted_storefronts", "price_tracking_switch",
}, nil)

// TestOnlyThisPackageWritesPriceTracking: no non-test Go file outside this
// package writes its tables.
func TestOnlyThisPackageWritesPriceTracking(t *testing.T) {
	const self = "github.com/drzero42/nexorious/internal/pricetracking"
	fset := token.NewFileSet()
	scanned, own := 0, 0
	for _, file := range repotest.SourceFiles(t) {
		found := writes.WritesInFile(t, fset, file.Path, nil)
		if file.ImportPath == self {
			own += len(found)
			continue
		}
		scanned++
		for _, v := range found {
			t.Errorf("%s\n\twrites to price tracking belong in internal/pricetracking (ADR 0024)", v)
		}
	}
	if scanned < 100 || own == 0 {
		t.Fatalf("scanned %d files and found %d writes in this package; the scan looks wrong", scanned, own)
	}
}

// TestDoesNotLinkItsCallers: the packages that call this one are not linked
// by it.
func TestDoesNotLinkItsCallers(t *testing.T) {
	repotest.DoesNotLink(t, "internal/pricetracking",
		"internal/usergame", "internal/joblifecycle", "internal/worker/tasks", "internal/api")
}
