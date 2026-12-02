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
// by its text.
func TestWriteFailureReason(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want jobfailure.Code
	}{
		{fmt.Errorf("write: %w", externalgame.ErrNotFound), jobfailure.ExternalGameRemoved},
		{externalgame.ErrUnmatched, jobfailure.Code{}},
		{usergame.ErrConflict, jobfailure.Code{}},
		{errors.New("external game not found"), jobfailure.Code{}},
	} {
		if got := writeFailureReason(tc.err).Code; got != tc.want {
			t.Errorf("writeFailureReason(%v) = %q, want %q", tc.err, got.ID(), tc.want.ID())
		}
	}
}

func TestMetadataFailureReason(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want jobfailure.Code
	}{
		{errGameGone, jobfailure.GameRemoved},
		{fmt.Errorf("fetch: %w", igdbsvc.ErrGameNotFound), jobfailure.IGDBGameNotFound},
		{fmt.Errorf("token: %w", igdbsvc.ErrTwitchCredentialsRejected), jobfailure.IGDBCredentialsRejected},
		{igdbsvc.ErrIGDBNotConfigured, jobfailure.IGDBNotConfigured},
		{errors.New("IGDB unreachable"), jobfailure.Code{}},
	} {
		if got := metadataFailureReason(tc.err).Code; got != tc.want {
			t.Errorf("metadataFailureReason(%v) = %q, want %q", tc.err, got.ID(), tc.want.ID())
		}
	}
}
