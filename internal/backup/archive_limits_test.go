package backup

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type tarEntry struct {
	name string
	body string
	dir  bool
}

// writeArchive writes the entries, in order, as a .tar.gz at dir/name.
func writeArchive(t *testing.T, dir, name string, entries ...tarEntry) string {
	t.Helper()
	path := filepath.Join(dir, name)
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	gw := gzip.NewWriter(f)
	tw := tar.NewWriter(gw)
	for _, e := range entries {
		hdr := &tar.Header{Typeflag: tar.TypeReg, Name: e.name, Mode: 0o600, Size: int64(len(e.body))}
		if e.dir {
			hdr = &tar.Header{Typeflag: tar.TypeDir, Name: e.name, Mode: 0o750}
		}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(e.body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gw.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

const testManifest = `{"version":1,"created_at":"2026-01-01T00:00:00Z","migration_version":"20260620000001","backup_type":"manual","database_file":"database.sql"}`

// The manifest is read from the first entry only: Nexorious has written it
// first since v0.14.0, so a manifest further in is never looked for.
func TestReadManifestFromArchive_OnlyTheFirstEntry(t *testing.T) {
	dir := t.TempDir()
	first := writeArchive(t, dir, "first.tar.gz",
		tarEntry{name: "b/manifest.json", body: testManifest},
		tarEntry{name: "b/database.sql", body: "-- sql"})
	if _, err := readManifestFromArchive(first); err != nil {
		t.Fatalf("manifest first: %v", err)
	}

	second := writeArchive(t, dir, "second.tar.gz",
		tarEntry{name: "b/database.sql", body: "-- sql"},
		tarEntry{name: "b/manifest.json", body: testManifest})
	if _, err := readManifestFromArchive(second); err == nil {
		t.Fatal("manifest second: got nil error, want the archive refused")
	}
}

// A manifest over maxManifestBytes is refused after reading just past the
// cap. The entry's header claims 4 MiB but the archive ends a little after
// the cap: reading the entry in full would fail with an unexpected EOF
// instead of the size error.
func TestReadManifestFromArchive_RefusesAnOversizedManifestUnread(t *testing.T) {
	path := filepath.Join(t.TempDir(), "big.tar.gz")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	gw := gzip.NewWriter(f)
	tw := tar.NewWriter(gw)
	if err := tw.WriteHeader(&tar.Header{Typeflag: tar.TypeReg, Name: "b/manifest.json", Mode: 0o600, Size: 4 << 20}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write([]byte(`{"version":1` + strings.Repeat(" ", maxManifestBytes+100))); err != nil {
		t.Fatal(err)
	}
	// Leave the tar unterminated: the archive ends mid-entry.
	if err := gw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	if _, err := readManifestFromArchive(path); !errors.Is(err, errManifestTooLarge) {
		t.Fatalf("got %v, want errManifestTooLarge", err)
	}
}

// archiveContainsFile gives up once it has read more than maxArchiveEntries
// entries, rather than walking an archive of millions of them.
func TestArchiveContainsFile_EntryLimit(t *testing.T) {
	orig := maxArchiveEntries
	maxArchiveEntries = 3
	t.Cleanup(func() { maxArchiveEntries = orig })
	dir := t.TempDir()

	within := writeArchive(t, dir, "within.tar.gz",
		tarEntry{name: "b/manifest.json", body: testManifest},
		tarEntry{name: "b/", dir: true},
		tarEntry{name: "b/database.sql", body: "-- sql"})
	if found, err := archiveContainsFile(within, "database.sql"); err != nil || !found {
		t.Fatalf("at the limit: found=%v err=%v, want found", found, err)
	}

	over := writeArchive(t, dir, "over.tar.gz",
		tarEntry{name: "b/manifest.json", body: testManifest},
		tarEntry{name: "b/", dir: true},
		tarEntry{name: "b/cover_art/", dir: true},
		tarEntry{name: "b/database.sql", body: "-- sql"})
	if _, err := archiveContainsFile(over, "database.sql"); err == nil {
		t.Fatal("over the limit: got nil error, want the walk refused")
	}
}

// archiveContainsFile gives up once it has decompressed more than
// maxDecompressedBytes, rather than inflating gigabytes ahead of the file.
func TestArchiveContainsFile_DecompressedByteLimit(t *testing.T) {
	orig := maxDecompressedBytes
	maxDecompressedBytes = 16 << 10
	t.Cleanup(func() { maxDecompressedBytes = orig })
	dir := t.TempDir()

	small := writeArchive(t, dir, "small.tar.gz",
		tarEntry{name: "b/manifest.json", body: testManifest},
		tarEntry{name: "b/cover_art/a.jpg", body: strings.Repeat("x", 4<<10)},
		tarEntry{name: "b/database.sql", body: "-- sql"})
	if found, err := archiveContainsFile(small, "database.sql"); err != nil || !found {
		t.Fatalf("within the limit: found=%v err=%v, want found", found, err)
	}

	big := writeArchive(t, dir, "big.tar.gz",
		tarEntry{name: "b/manifest.json", body: testManifest},
		tarEntry{name: "b/cover_art/a.jpg", body: strings.Repeat("x", 32<<10)},
		tarEntry{name: "b/database.sql", body: "-- sql"})
	if _, err := archiveContainsFile(big, "database.sql"); err == nil {
		t.Fatal("over the limit: got nil error, want the walk refused")
	}
}

// An archive that breaks a limit is treated as an unreadable one: listing skips
// it or marks it not restorable, and a restore refuses it. A backup written by
// createTarGz passes all three.
func TestArchiveLimits_HowServiceTreatsAnArchive(t *testing.T) {
	origEntries, origBytes := maxArchiveEntries, maxDecompressedBytes
	maxArchiveEntries, maxDecompressedBytes = 8, 64<<10
	t.Cleanup(func() { maxArchiveEntries, maxDecompressedBytes = origEntries, origBytes })

	const id = "nexorious-backup-20260101-000000"
	oversized := testManifest[:len(testManifest)-1] + strings.Repeat(" ", maxManifestBytes) + "}"
	entriesAhead := []tarEntry{{name: id + "/manifest.json", body: testManifest}}
	for _, n := range []string{"a", "b", "c", "d", "e", "f", "g", "h"} {
		entriesAhead = append(entriesAhead, tarEntry{name: id + "/cover_art/" + n + ".jpg", body: "x"})
	}
	entriesAhead = append(entriesAhead, tarEntry{name: id + "/database.sql", body: "-- sql"})

	tests := []struct {
		name string
		// archive writes the archive into dir as id+".tar.gz".
		archive func(t *testing.T, dir string)
		// listed is whether ListBackups lists it; reason is the reason
		// ListAvailableArchives gives, "" for restorable.
		listed bool
		reason string
	}{
		{
			name: "written by createTarGz",
			archive: func(t *testing.T, dir string) {
				src := filepath.Join(t.TempDir(), id)
				if err := os.MkdirAll(filepath.Join(src, "cover_art"), 0o750); err != nil {
					t.Fatal(err)
				}
				for name, body := range map[string]string{"manifest.json": testManifest, "database.sql": "-- sql", "cover_art/a.jpg": "x"} {
					if err := os.WriteFile(filepath.Join(src, name), []byte(body), 0o600); err != nil {
						t.Fatal(err)
					}
				}
				if err := createTarGz(filepath.Join(dir, id+".tar.gz"), filepath.Dir(src), id); err != nil {
					t.Fatal(err)
				}
			},
			listed: true,
		},
		{
			name: "manifest not the first entry",
			archive: func(t *testing.T, dir string) {
				writeArchive(t, dir, id+".tar.gz",
					tarEntry{name: id + "/database.sql", body: "-- sql"},
					tarEntry{name: id + "/manifest.json", body: testManifest})
			},
			reason: "unreadable manifest",
		},
		{
			name: "manifest over 1 MiB",
			archive: func(t *testing.T, dir string) {
				writeArchive(t, dir, id+".tar.gz",
					tarEntry{name: id + "/manifest.json", body: oversized},
					tarEntry{name: id + "/database.sql", body: "-- sql"})
			},
			reason: "unreadable manifest",
		},
		{
			name: "too many entries ahead of database.sql",
			archive: func(t *testing.T, dir string) {
				writeArchive(t, dir, id+".tar.gz", entriesAhead...)
			},
			listed: true, // ListBackups reads only the manifest
			reason: "archive is missing database.sql",
		},
		{
			name: "too many bytes ahead of database.sql",
			archive: func(t *testing.T, dir string) {
				writeArchive(t, dir, id+".tar.gz",
					tarEntry{name: id + "/manifest.json", body: testManifest},
					tarEntry{name: id + "/cover_art/a.jpg", body: strings.Repeat("x", 128<<10)},
					tarEntry{name: id + "/database.sql", body: "-- sql"})
			},
			listed: true, // ListBackups reads only the manifest
			reason: "archive is missing database.sql",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			tt.archive(t, dir)
			svc := NewService(nil, "", dir, t.TempDir(), "0.90.0")

			backups, err := svc.ListBackups()
			if err != nil {
				t.Fatalf("ListBackups: %v", err)
			}
			if got := len(backups) == 1; got != tt.listed {
				t.Errorf("ListBackups listed it = %v, want %v", got, tt.listed)
			}

			infos, err := svc.ListAvailableArchives(t.Context(), "", "")
			if err != nil {
				t.Fatalf("ListAvailableArchives: %v", err)
			}
			if len(infos) != 1 {
				t.Fatalf("ListAvailableArchives: got %d archives, want 1", len(infos))
			}
			if infos[0].Restorable != (tt.reason == "") || infos[0].Reason != tt.reason {
				t.Errorf("ListAvailableArchives: restorable=%v reason=%q, want reason %q",
					infos[0].Restorable, infos[0].Reason, tt.reason)
			}

			_, err = svc.ValidateArchive(filepath.Join(dir, id+".tar.gz"), false, "", "")
			if (err == nil) != (tt.reason == "") {
				t.Errorf("ValidateArchive: err=%v, want refused=%v", err, tt.reason != "")
			}
		})
	}
}
