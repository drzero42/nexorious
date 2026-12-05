package backup

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	nexdb "github.com/drzero42/nexorious/internal/db"
)

// fakeClientDir writes pg_dump and psql scripts that report the given
// versions into a new directory. An empty version leaves that tool out.
func fakeClientDir(t *testing.T, pgDumpVersion, psqlVersion string) string {
	t.Helper()
	dir := t.TempDir()
	for tool, v := range map[string]string{"pg_dump": pgDumpVersion, "psql": psqlVersion} {
		if v == "" {
			continue
		}
		script := "#!/bin/sh\necho '" + tool + " (PostgreSQL) " + v + "'\n"
		if err := os.WriteFile(filepath.Join(dir, tool), []byte(script), 0o755); err != nil { //nolint:gosec // test fixture must be executable
			t.Fatal(err)
		}
	}
	return dir
}

// testRegistry is a registry searching dirs, with a clock the test moves.
func testRegistry(dirs *[]string, now *time.Time) *clientRegistry {
	return &clientRegistry{
		now:      func() time.Time { return *now },
		dirs:     func() []string { return *dirs },
		probeVer: probeVersion,
	}
}

func majors(clients []Client) []int {
	out := make([]int, len(clients))
	for i, c := range clients {
		out[i] = c.Version.Major
	}
	return out
}

func TestDiscover_FirstDirectoryWinsAndHalfPairsDoNotCount(t *testing.T) {
	first18 := fakeClientDir(t, "18.1", "18.1")
	later18 := fakeClientDir(t, "18.7", "18.7")
	only17Dump := fakeClientDir(t, "17.6", "")
	mixed := fakeClientDir(t, "16.10", "17.6")
	ok19 := fakeClientDir(t, "19.0", "19.0")
	missing := filepath.Join(t.TempDir(), "absent")

	dirs := []string{missing, ok19, first18, only17Dump, mixed, later18, first18}
	now := time.Now()
	r := testRegistry(&dirs, &now)
	got := r.discover(t.Context())

	if m := majors(got); len(m) != 2 || m[0] != 18 || m[1] != 19 {
		t.Fatalf("majors = %v, want [18 19] (a lone pg_dump and a mixed pair do not count)", m)
	}
	if got[0].Dir != first18 || got[0].Version != (ClientVersion{18, 1}) {
		t.Errorf("18 = %v, want the first directory's 18.1 in %s", got[0], first18)
	}
}

func TestCandidateDirs_Order(t *testing.T) {
	t.Setenv(ClientPathEnv, "/opt/pg/a"+string(os.PathListSeparator)+"/opt/pg/b")
	t.Setenv("PATH", "/usr/local/bin"+string(os.PathListSeparator)+"/usr/bin")
	got := candidateDirs()
	if len(got) < 4 {
		t.Fatalf("candidateDirs = %v", got)
	}
	if got[0] != "/opt/pg/a" || got[1] != "/opt/pg/b" {
		t.Errorf("candidateDirs starts %v, want %s first", got[:2], ClientPathEnv)
	}
	if tail := got[len(got)-2:]; tail[0] != "/usr/local/bin" || tail[1] != "/usr/bin" {
		t.Errorf("candidateDirs ends %v, want PATH last", tail)
	}
}

func TestResolve_MatchesTheServerMajorOnly(t *testing.T) {
	dirs := []string{fakeClientDir(t, "17.12", "17.12"), fakeClientDir(t, "19.0", "19.0")}
	now := time.Now()
	r := testRegistry(&dirs, &now)
	r.discover(t.Context())

	c, err := r.resolve(t.Context(), 170004)
	if err != nil || c.Version.Major != 17 {
		t.Errorf("resolve(17.4) = %v, %v; want the 17 client", c, err)
	}
	// 18 has a client on either side, but neither is used.
	_, err = r.resolve(t.Context(), 180003)
	var noClient *NoClientError
	if !errors.As(err, &noClient) {
		t.Fatalf("resolve(18.3) error = %v, want a NoClientError", err)
	}
	if noClient.TooOld != nil || len(noClient.Found) != 2 {
		t.Errorf("NoClientError = %+v, want no TooOld and both clients found", noClient)
	}
	for _, want := range []string{"PostgreSQL 18.3", "psql 18;", "17.12 (", "19.0 ("} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not contain %q", err, want)
		}
	}
}

func TestResolve_ClientBelowRestrictMinimumIsUnusable(t *testing.T) {
	dirs := []string{fakeClientDir(t, "16.9", "16.9")}
	now := time.Now()
	r := testRegistry(&dirs, &now)
	r.discover(t.Context())

	_, err := r.resolve(t.Context(), 160013)
	var noClient *NoClientError
	if !errors.As(err, &noClient) || noClient.TooOld == nil {
		t.Fatalf("resolve(16.13) with a 16.9 client = %v, want a NoClientError naming it too old", err)
	}
	if !strings.Contains(err.Error(), "16.10 or later") {
		t.Errorf("error %q does not name the 16.10 minimum", err)
	}
}

func TestResolve_RediscoversAtMostOnceAMinute(t *testing.T) {
	var dirs []string
	now := time.Now()
	r := testRegistry(&dirs, &now)
	r.discover(t.Context())

	// A client is installed while Nexorious runs.
	dirs = []string{fakeClientDir(t, "18.7", "18.7")}
	if _, err := r.resolve(t.Context(), 180001); err == nil {
		t.Fatal("found a client before the rediscovery interval passed")
	}
	now = now.Add(rediscoverInterval)
	if c, err := r.resolve(t.Context(), 180001); err != nil || c.Version.Major != 18 {
		t.Fatalf("after the interval resolve = %v, %v; want the new 18 client", c, err)
	}

	// A found client is used without searching again, even after the interval.
	dirs = nil
	now = now.Add(time.Hour)
	if _, err := r.resolve(t.Context(), 180001); err != nil {
		t.Errorf("resolve with a known client = %v, want no new search", err)
	}
}

func TestParseClientVersion(t *testing.T) {
	cases := []struct {
		out  string
		want ClientVersion
		ok   bool
	}{
		{"pg_dump (PostgreSQL) 18.7\n", ClientVersion{18, 7}, true},
		{"psql (PostgreSQL) 17.12 (Debian 17.12-1.pgdg13+1)", ClientVersion{17, 12}, true},
		{"pg_dump (PostgreSQL) 19beta1", ClientVersion{19, 0}, true},
		{"pg_dump (PostgreSQL) 9.6.24", ClientVersion{9, 6}, true},
		{"command not found", ClientVersion{}, false},
	}
	for _, tc := range cases {
		got, ok := parseClientVersion(tc.out)
		if got != tc.want || ok != tc.ok {
			t.Errorf("parseClientVersion(%q) = %v, %v; want %v, %v", tc.out, got, ok, tc.want, tc.ok)
		}
	}
}

func TestSupportsRestrict(t *testing.T) {
	cases := map[ClientVersion]bool{
		{19, 0}: true, {18, 0}: true,
		{17, 6}: true, {17, 5}: false,
		{16, 10}: true, {16, 9}: false,
		{15, 14}: true, {15, 13}: false,
		{14, 99}: false,
	}
	for v, want := range cases {
		if got := v.SupportsRestrict(); got != want {
			t.Errorf("%v.SupportsRestrict() = %v, want %v", v, got, want)
		}
	}
}

func TestScanDumpVersion(t *testing.T) {
	cases := []struct {
		name string
		dump string
		want ClientVersion
		ok   bool
	}{
		{"header", "--\n-- PostgreSQL database dump\n--\n\n\\restrict abc\n\n-- Dumped from database version 18.7\n-- Dumped by pg_dump version 19.0\n", ClientVersion{19, 0}, true},
		{"beta", "-- Dumped by pg_dump version 19beta2\n", ClientVersion{19, 0}, true},
		{"no header", "SET statement_timeout = 0;\n", ClientVersion{}, false},
		{"unparseable", "-- Dumped by pg_dump version unknown\n", ClientVersion{}, false},
		{"header too far in", strings.Repeat("--\n", dumpHeaderLines) + "-- Dumped by pg_dump version 18.7\n", ClientVersion{}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := scanDumpVersion(strings.NewReader(tc.dump))
			if got != tc.want || ok != tc.ok {
				t.Errorf("scanDumpVersion = %v, %v; want %v, %v", got, ok, tc.want, tc.ok)
			}
		})
	}
}

func TestNewerDumpError_Coded(t *testing.T) {
	e := &NewerDumpError{Dump: ClientVersion{18, 7}, Server: nexdb.ServerVersion(160013), Err: errors.New("load failed")}
	msg := e.Coded().Message()
	for _, want := range []string{"pg_dump 18.7", "PostgreSQL 16.13", "PostgreSQL 18 or newer"} {
		if !strings.Contains(msg, want) {
			t.Errorf("message %q does not contain %q", msg, want)
		}
	}
}

// Only a failed load of a dump from a newer pg_dump major than the server is
// explained as such; everything else keeps its own error.
func TestExplainLoadFailure(t *testing.T) {
	server := nexdb.ServerVersion(170004)
	loadFailed := fmt.Errorf("%w: %w", errPsqlLoad, errors.New(`unrecognized configuration parameter "transaction_timeout"`))
	cases := []struct {
		name  string
		err   error
		dump  dumpVersion
		newer bool
	}{
		{"newer dump", loadFailed, dumpVersion{ClientVersion{18, 7}, true}, true},
		{"same major", loadFailed, dumpVersion{ClientVersion{17, 2}, true}, false},
		{"older dump", loadFailed, dumpVersion{ClientVersion{16, 9}, true}, false},
		{"unknown version", loadFailed, dumpVersion{}, false},
		{"not the load", errors.New("mark the restored database whole: boom"), dumpVersion{ClientVersion{18, 7}, true}, false},
		{"psql too old", fmt.Errorf("%w: %w", errPsqlLoad, ErrPsqlTooOld), dumpVersion{ClientVersion{18, 7}, true}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := explainLoadFailure(tc.err, tc.dump, server)
			var newer *NewerDumpError
			if isNewer := errors.As(got, &newer); isNewer != tc.newer {
				t.Fatalf("explainLoadFailure = %v; NewerDumpError %v, want %v", got, isNewer, tc.newer)
			}
			if !errors.Is(got, tc.err) {
				t.Errorf("explainLoadFailure = %v, does not wrap the load error", got)
			}
		})
	}
}
