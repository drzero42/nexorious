package importer

import (
	"testing"

	"github.com/drzero42/nexorious/internal/repotest"
)

// TestDoesNotLinkTheHTTPLayerOrWorkers is the import guard: the HTTP layer
// and the Job workers sit above this module, so it links neither of them.
func TestDoesNotLinkTheHTTPLayerOrWorkers(t *testing.T) {
	repotest.DoesNotLink(t, "internal/importer", "internal/api", "internal/worker/tasks")
}
