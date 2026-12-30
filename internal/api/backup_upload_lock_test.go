package api_test

import (
	"bytes"
	"context"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/drzero42/nexorious/internal/backup"
	nexdb "github.com/drzero42/nexorious/internal/db"
)

// restoreUploadRoutes are the two routes that take a restore upload. The
// setup route is open only while no user exists.
var restoreUploadRoutes = []struct {
	name  string
	path  string
	admin bool
}{
	{"admin upload", "/api/admin/backups/restore/upload", true},
	{"setup upload", "/api/auth/setup/restore", false},
}

// readCounter counts what is read through it.
type readCounter struct {
	io.Reader
	mu sync.Mutex
	n  int64
}

func (r *readCounter) Read(p []byte) (int, error) {
	n, err := r.Reader.Read(p)
	r.mu.Lock()
	r.n += int64(n)
	r.mu.Unlock()
	return n, err
}

func (r *readCounter) count() int64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.n
}

// newRestoreUpload returns a restore upload of size bytes to path, and the
// counter of how much of its body the server read.
func newRestoreUpload(t *testing.T, path string, size int64, token string) (*http.Request, *readCounter) {
	t.Helper()
	body, contentType, length := streamedUpload(t, size)
	counted := &readCounter{Reader: body}
	req := httptest.NewRequest(http.MethodPost, path, counted)
	req.Header.Set("Content-Type", contentType)
	req.ContentLength = length
	if token != "" {
		req.AddCookie(&http.Cookie{Name: "session_id", Value: token})
	}
	return req, counted
}

// A restore upload that arrives while a backup operation holds the service
// lock is refused before any of its body is read, so it writes nothing to
// temporary storage (#2251). Once the lock is free, an upload is received.
func TestRestoreUpload_RefusedUnreadWhileLocked(t *testing.T) {
	for _, route := range restoreUploadRoutes {
		t.Run(route.name, func(t *testing.T) {
			truncateAllTables(t)
			svc := backup.NewService(testDB, "", t.TempDir(), t.TempDir(), "0.1.0")
			e := newTestEchoBackup(t, testDB, svc)
			token := ""
			if route.admin {
				_, token = loginNewUser(t, e, "upload-locked", true)
			}
			tmp := useTempDir(t)

			req, counted := newRestoreUpload(t, route.path, 40*mib, token)
			rec := httptest.NewRecorder()
			if err := svc.Exclusive(func() error {
				e.ServeHTTP(rec, req)
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			if rec.Code != http.StatusConflict {
				t.Fatalf("status = %d, want 409: %s", rec.Code, rec.Body)
			}
			assertCode(t, rec, "backup_busy")
			if n := counted.count(); n != 0 {
				t.Errorf("the server read %d bytes of a refused upload, want none", n)
			}
			assertEmptyDir(t, tmp)

			// The refusal left the lock free: the next upload is received,
			// and refused only for what it holds.
			req, counted = newRestoreUpload(t, route.path, 40*mib, token)
			rec = httptest.NewRecorder()
			e.ServeHTTP(rec, req)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status after the lock was released = %d, want 400: %s", rec.Code, rec.Body)
			}
			if n := counted.count(); n < 40*mib {
				t.Errorf("the server read %d bytes of the upload, want all of it", n)
			}
			assertEmptyDir(t, tmp)
			if err := svc.Exclusive(func() error { return nil }); err != nil {
				t.Errorf("lock after a damaged upload: %v, want released", err)
			}
		})
	}
}

// Of two restore uploads sent at the same time, the second is refused unread
// while the first is still arriving, and the first is written to temporary
// storage once: straight into the one file the restore reads (#2251).
func TestRestoreUpload_SecondRefusedWhileFirstArrives(t *testing.T) {
	for _, route := range restoreUploadRoutes {
		t.Run(route.name, func(t *testing.T) {
			truncateAllTables(t)
			svc := backup.NewService(testDB, "", t.TempDir(), t.TempDir(), "0.1.0")
			e := newTestEchoBackup(t, testDB, svc)
			token := ""
			if route.admin {
				_, token = loginNewUser(t, e, "upload-twice", true)
			}
			tmp := useTempDir(t)

			// The first upload: its body arrives through a pipe, so the test
			// decides how far it has come.
			const sent = 40 * mib
			full, contentType, _ := streamedUpload(t, sent+mib)
			pr, pw := io.Pipe()
			first := httptest.NewRequest(http.MethodPost, route.path, pr)
			first.Header.Set("Content-Type", contentType)
			first.ContentLength = -1
			if token != "" {
				first.AddCookie(&http.Cookie{Name: "session_id", Value: token})
			}
			firstRec := httptest.NewRecorder()
			done := make(chan struct{})
			go func() {
				defer close(done)
				e.ServeHTTP(firstRec, first)
			}()
			if _, err := io.CopyN(pw, full, sent); err != nil {
				t.Fatal(err)
			}

			// What has arrived is in one file, the archive's.
			entries, err := os.ReadDir(tmp)
			if err != nil {
				t.Fatal(err)
			}
			if len(entries) != 1 || !strings.HasPrefix(entries[0].Name(), "nexorious-") {
				t.Fatalf("temp directory while the upload arrives = %v, want the archive's file alone", entries)
			}

			second, counted := newRestoreUpload(t, route.path, 40*mib, token)
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, second)
			if rec.Code != http.StatusConflict {
				t.Fatalf("second upload: status = %d, want 409: %s", rec.Code, rec.Body)
			}
			assertCode(t, rec, "backup_busy")
			if n := counted.count(); n != 0 {
				t.Errorf("the server read %d bytes of the second upload, want none", n)
			}
			if entries, _ := os.ReadDir(tmp); len(entries) != 1 {
				t.Errorf("temp directory after the refusal = %v, want the first upload's file alone", entries)
			}

			// The first upload was not disturbed: it arrives in full and is
			// refused for what it holds, which frees the lock.
			if _, err := io.Copy(pw, full); err != nil {
				t.Fatal(err)
			}
			_ = pw.Close()
			<-done
			if firstRec.Code != http.StatusBadRequest {
				t.Fatalf("first upload: status = %d, want 400: %s", firstRec.Code, firstRec.Body)
			}
			assertEmptyDir(t, tmp)
			if err := svc.Exclusive(func() error { return nil }); err != nil {
				t.Errorf("lock after the first upload ended: %v, want released", err)
			}
		})
	}
}

// On the setup route the check that no user exists comes before the lock: once
// a user exists the upload is refused for that, whatever holds the lock.
func TestSetupRestoreUpload_UserCheckComesBeforeLock(t *testing.T) {
	truncateAllTables(t)
	svc := backup.NewService(testDB, "", t.TempDir(), t.TempDir(), "0.1.0")
	e := newTestEchoBackup(t, testDB, svc)
	loginNewUser(t, e, "setup-done", true)

	req, counted := newRestoreUpload(t, "/api/auth/setup/restore", mib, "")
	rec := httptest.NewRecorder()
	if err := svc.Exclusive(func() error {
		e.ServeHTTP(rec, req)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	assertCode(t, rec, "setup_restore_not_pending")
	if n := counted.count(); n != 0 {
		t.Errorf("the server read %d bytes of a refused upload, want none", n)
	}
}

// Of two restore uploads sent at the same time, the one that came first is
// restored and the other is refused (#2251).
func TestRestoreUpload_FirstOfTwoIsRestored(t *testing.T) {
	truncateAllTables(t)
	dropMarker := func() {
		if _, err := testDB.ExecContext(context.Background(), "DROP SCHEMA IF EXISTS nexorious_restore CASCADE"); err != nil {
			t.Fatalf("drop marker schema: %v", err)
		}
	}
	dropMarker()
	t.Cleanup(dropMarker)

	backupDir, storageDir := t.TempDir(), t.TempDir()
	if err := os.MkdirAll(filepath.Join(storageDir, "cover_art"), 0o750); err != nil {
		t.Fatal(err)
	}
	svc := backup.NewService(testDB, testConnStr, backupDir, storageDir, "0.1.0")
	svc.SetMigrationWindow("99999999999999", "")
	restarted := false
	svc.SetRestoreHooks(backup.RestoreHooks{
		DropIdleConns: func() { nexdb.DropIdleConns(testDB) },
		Restart:       func() { restarted = true },
	})
	e := newTestEchoBackup(t, testDB, svc)

	// The backup holds the admin alone; a second user is added after it.
	_, token := loginNewUser(t, e, "in-backup", true)
	id, err := svc.CreateBackup(context.Background(), backup.TypeManual)
	if err != nil {
		t.Fatalf("CreateBackup: %v", err)
	}
	archive, err := os.ReadFile(filepath.Join(backupDir, id+".tar.gz"))
	if err != nil {
		t.Fatal(err)
	}
	loginNewUser(t, e, "added-later", false)

	var form bytes.Buffer
	mw := multipart.NewWriter(&form)
	fw, err := mw.CreateFormFile("file", "backup.tar.gz")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fw.Write(archive); err != nil {
		t.Fatal(err)
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}

	// The first upload stops halfway until the second has been answered.
	pr, pw := io.Pipe()
	first := httptest.NewRequest(http.MethodPost, "/api/admin/backups/restore/upload", pr)
	first.Header.Set("Content-Type", mw.FormDataContentType())
	first.ContentLength = -1
	first.AddCookie(&http.Cookie{Name: "session_id", Value: token})
	firstRec := httptest.NewRecorder()
	done := make(chan struct{})
	go func() {
		defer close(done)
		e.ServeHTTP(firstRec, first)
	}()
	if _, err := io.CopyN(pw, &form, int64(form.Len()/2)); err != nil {
		t.Fatal(err)
	}

	second, counted := newRestoreUpload(t, "/api/admin/backups/restore/upload", mib, token)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, second)
	if rec.Code != http.StatusConflict {
		t.Fatalf("second upload: status = %d, want 409: %s", rec.Code, rec.Body)
	}
	assertCode(t, rec, "backup_busy")
	if n := counted.count(); n != 0 {
		t.Errorf("the server read %d bytes of the second upload, want none", n)
	}

	if _, err := io.Copy(pw, &form); err != nil {
		t.Fatal(err)
	}
	_ = pw.Close()
	<-done
	if firstRec.Code != http.StatusOK {
		t.Fatalf("first upload: status = %d, want 200: %s", firstRec.Code, firstRec.Body)
	}
	var names []string
	if err := testDB.NewSelect().Table("users").Column("username").Scan(context.Background(), &names); err != nil {
		t.Fatal(err)
	}
	if len(names) != 1 || names[0] != "in-backup" {
		t.Errorf("users after the restore = %v, want [in-backup]", names)
	}
	if !restarted {
		t.Error("the restore did not ask for a restart")
	}
}
