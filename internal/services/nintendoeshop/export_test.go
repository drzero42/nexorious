package nintendoeshop

import "testing"

// SetPageSizeForTest sets the cards asked for per request for the length of
// a test.
func SetPageSizeForTest(t *testing.T, n int) {
	old := pageSize
	pageSize = n
	t.Cleanup(func() { pageSize = old })
}
