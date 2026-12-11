package api

import (
	"testing"
	"time"
)

// SetUploadReadTimeoutForTest shortens the read deadline of the upload routes
// for the length of the test, so a test of it does not wait for minutes.
func SetUploadReadTimeoutForTest(t *testing.T, d time.Duration) {
	t.Helper()
	prev := uploadReadTimeout
	uploadReadTimeout = d
	t.Cleanup(func() { uploadReadTimeout = prev })
}
