package microsoftstore

import (
	"testing"
	"time"
)

// SetXbox360CheckPauseForTest sets the wait between two ownership questions
// for the length of a test.
func SetXbox360CheckPauseForTest(t *testing.T, d time.Duration) {
	old := xbox360CheckPause
	xbox360CheckPause = d
	t.Cleanup(func() { xbox360CheckPause = old })
}
