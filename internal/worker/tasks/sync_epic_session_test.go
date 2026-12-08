package tasks_test

import (
	"testing"

	epicgamesstoresvc "github.com/drzero42/nexorious/internal/services/epicgamesstore"
	"github.com/drzero42/nexorious/internal/worker/tasks"
)

// An Epic sync may run until shortly before its dispatch times out, in a
// session directory whose age the stale-session sweep goes by. A sweep that
// could remove a session still in use would delete the sync's sign-in under it.
func TestEpicStaleSessionAgeOutlastsSyncDispatch(t *testing.T) {
	timeout := (&tasks.DispatchSyncWorker{}).Timeout(nil)
	if epicgamesstoresvc.StaleSessionAge <= timeout {
		t.Errorf("StaleSessionAge = %v, want longer than the sync dispatch timeout %v", epicgamesstoresvc.StaleSessionAge, timeout)
	}
}
