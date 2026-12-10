package loginlimit

import (
	"context"
	"sync"
	"testing"
	"time"
)

// attempt begins a login attempt and returns how long it must wait.
func attempt(t *testing.T, addr, username string) time.Duration {
	t.Helper()
	d, err := Begin(context.Background(), testDB, addr, username)
	if err != nil {
		t.Fatalf("Begin: %v", err)
	}
	return d
}

// fail makes n attempts that are let through and then fail.
func fail(t *testing.T, n int, addr, username string) {
	t.Helper()
	for i := range n {
		if d := attempt(t, addr, username); d != 0 {
			t.Fatalf("failure %d of %d refused (retry after %v)", i+1, n, d)
		}
	}
}

// ageWindows moves every counting window back by d, as if d had passed.
func ageWindows(t *testing.T, d time.Duration) {
	t.Helper()
	if _, err := testDB.ExecContext(context.Background(),
		`UPDATE login_failures SET window_start = window_start - ? * interval '1 second'`, d.Seconds()); err != nil {
		t.Fatalf("age windows: %v", err)
	}
}

// 20 failures from one address block it, for any username, and no other address.
func TestAddressLimit(t *testing.T) {
	truncateAllTables(t)
	for i := range 20 {
		fail(t, 1, "203.0.113.7", string(rune('a'+i)))
	}
	d := attempt(t, "203.0.113.7", "someone")
	if d <= 14*time.Minute || d > Window {
		t.Fatalf("after 20 failures: retry after %v, want just under %v", d, Window)
	}
	if d := attempt(t, "203.0.113.8", "someone"); d != 0 {
		t.Errorf("another address is blocked (retry after %v)", d)
	}
}

// 50 failures for one username block it from any address, whether or not the
// user exists, and no other username; usernames are compared as submitted.
func TestUsernameLimit(t *testing.T) {
	truncateAllTables(t)
	for i := range 50 {
		fail(t, 1, "198.51.100."+string(rune('0'+i%10)), "Alice")
	}
	if d := attempt(t, "192.0.2.50", "Alice"); d == 0 {
		t.Fatal("not blocked after 50 failures")
	}
	if d := attempt(t, "192.0.2.50", "alice"); d != 0 {
		t.Errorf("username %q blocked by %q's failures", "alice", "Alice")
	}
}

// An attempt that did not fail is taken back: it does not count towards the
// limit, and neither does a refused one.
func TestForgiveAndRefusalsDoNotCount(t *testing.T) {
	truncateAllTables(t)
	fail(t, 19, "203.0.113.7", "carol")
	for range 5 {
		fail(t, 1, "203.0.113.7", "carol")
		if err := Forgive(context.Background(), testDB, "203.0.113.7", "carol"); err != nil {
			t.Fatalf("Forgive: %v", err)
		}
	}
	fail(t, 1, "203.0.113.7", "carol") // the 20th failure
	for range 5 {
		if d := attempt(t, "203.0.113.7", "carol"); d == 0 {
			t.Fatal("attempt after 20 failures let through")
		}
	}
	// The refusals did not count towards the username's limit.
	var n int
	if err := testDB.QueryRowContext(context.Background(),
		`SELECT failures FROM login_failures WHERE kind = 'username'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 20 {
		t.Errorf("username failures = %d, want 20", n)
	}
}

// Attempts made at the same time cannot pass the limit together: with 19
// failures counted, exactly one of many parallel attempts is let through.
func TestParallelAttemptsCannotPassTheLimit(t *testing.T) {
	truncateAllTables(t)
	fail(t, 19, "203.0.113.7", "dave")

	const parallel = 20
	var wg sync.WaitGroup
	var mu sync.Mutex
	letThrough := 0
	for range parallel {
		wg.Go(func() {
			d, err := Begin(context.Background(), testDB, "203.0.113.7", "dave")
			if err != nil {
				t.Errorf("Begin: %v", err)
				return
			}
			if d == 0 {
				mu.Lock()
				letThrough++
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	if letThrough != 1 {
		t.Errorf("%d of %d parallel attempts let through, want 1", letThrough, parallel)
	}
}

// A block lasts until the window has passed, then counting starts over.
func TestWindowExpires(t *testing.T) {
	truncateAllTables(t)
	fail(t, 20, "203.0.113.7", "bob")
	ageWindows(t, Window-time.Minute)
	if d := attempt(t, "203.0.113.7", "bob"); d <= 0 || d > time.Minute {
		t.Fatalf("one minute before the window ends: retry after %v", d)
	}
	ageWindows(t, time.Minute)
	fail(t, 19, "203.0.113.7", "bob")
}

// DeleteExpired removes the counts whose window has passed, and only those.
func TestDeleteExpired(t *testing.T) {
	truncateAllTables(t)
	fail(t, 3, "203.0.113.7", "old")
	ageWindows(t, Window+time.Second)
	fail(t, 3, "203.0.113.9", "new")

	n, err := DeleteExpired(context.Background(), testDB)
	if err != nil {
		t.Fatalf("DeleteExpired: %v", err)
	}
	if n != 2 {
		t.Errorf("deleted %d rows, want 2 (the old address and username)", n)
	}
	var left int
	if err := testDB.QueryRowContext(context.Background(), `SELECT count(*) FROM login_failures`).Scan(&left); err != nil {
		t.Fatal(err)
	}
	if left != 2 {
		t.Errorf("%d rows left, want 2 (the new address and username)", left)
	}
}
