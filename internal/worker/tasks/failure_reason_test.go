package tasks

import (
	"errors"
	"fmt"
	"testing"

	"github.com/drzero42/nexorious/internal/externalgame"
	"github.com/drzero42/nexorious/internal/jobfailure"
	igdbsvc "github.com/drzero42/nexorious/internal/services/igdb"
	"github.com/drzero42/nexorious/internal/usergame"
)

// Among the library write's refusals only a game removed while the sync ran
// has a code; the others stay raw text. The error is recognised wrapped, never
// by its text, and its text is the stored message either way.
func TestWriteFailure(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want jobfailure.Code
	}{
		{fmt.Errorf("write: %w", externalgame.ErrNotFound), jobfailure.ExternalGameRemoved},
		{externalgame.ErrUnmatched, jobfailure.Code{}},
		{usergame.ErrConflict, jobfailure.Code{}},
		{errors.New("external game not found"), jobfailure.Code{}},
	} {
		got := writeFailure(tc.err)
		if got.Code != tc.want || got.Message != tc.err.Error() {
			t.Errorf("writeFailure(%v) = %q %q, want %q %q", tc.err, got.Code.ID(), got.Message, tc.want.ID(), tc.err.Error())
		}
	}
}

// The permanent refresh errors have a code and are not retried; any other
// error has none and is.
func TestMetadataFailure(t *testing.T) {
	for _, tc := range []struct {
		err       error
		want      jobfailure.Code
		permanent bool
	}{
		{errGameGone, jobfailure.GameRemoved, true},
		{fmt.Errorf("fetch: %w", igdbsvc.ErrGameNotFound), jobfailure.IGDBGameNotFound, true},
		{fmt.Errorf("token: %w", igdbsvc.ErrTwitchCredentialsRejected), jobfailure.IGDBCredentialsRejected, true},
		{igdbsvc.ErrIGDBNotConfigured, jobfailure.IGDBNotConfigured, true},
		{errors.New("IGDB unreachable"), jobfailure.Code{}, false},
	} {
		got, permanent := metadataFailure(tc.err)
		if got.Code != tc.want || permanent != tc.permanent || got.Message != tc.err.Error() {
			t.Errorf("metadataFailure(%v) = %q %q %v, want %q %q %v", tc.err,
				got.Code.ID(), got.Message, permanent, tc.want.ID(), tc.err.Error(), tc.permanent)
		}
	}
}
