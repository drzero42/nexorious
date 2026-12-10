package api_test

import (
	"bytes"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/drzero42/nexorious/internal/backup"
)

const (
	mib = 1 << 20
	// The limits the server enforces, as the tests expect them.
	wantJSONLimit       = 1 * mib
	wantImportFileLimit = 50 * mib
	wantImportLimit     = wantImportFileLimit + 1*mib
	wantRestoreLimit    = 2<<30 + 1*mib
)

// zeroReader yields an endless run of zero bytes.
type zeroReader struct{}

func (zeroReader) Read(p []byte) (int, error) {
	clear(p)
	return len(p), nil
}

// streamedUpload returns a multipart body carrying a "file" field of size
// bytes, generated as it is read so a test never holds it in memory, with its
// content type and total length.
func streamedUpload(t *testing.T, size int64) (io.Reader, string, int64) {
	t.Helper()
	var head bytes.Buffer
	mw := multipart.NewWriter(&head)
	if _, err := mw.CreateFormFile("file", "upload.bin"); err != nil {
		t.Fatal(err)
	}
	tail := "\r\n--" + mw.Boundary() + "--\r\n"
	length := int64(head.Len()) + size + int64(len(tail))
	body := io.MultiReader(&head, io.LimitReader(zeroReader{}, size), strings.NewReader(tail))
	return body, mw.FormDataContentType(), length
}

// useTempDir points the process temp directory at a fresh directory and
// returns it, so a test can see the files an upload leaves behind.
func useTempDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("TMPDIR", dir)
	return dir
}

// assertEmptyDir fails when dir holds anything.
func assertEmptyDir(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		t.Errorf("left behind in the temp directory: %s", e.Name())
	}
}

// A JSON body over the limit is refused, whether its size is announced in
// Content-Length or only found out while reading it (GHSA-662j-qq4c-wrpj).
func TestBodyLimit_RefusesOversizedJSON(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())

	for _, chunked := range []bool{false, true} {
		name := "content-length"
		if chunked {
			name = "chunked"
		}
		t.Run(name, func(t *testing.T) {
			password := strings.Repeat("a", wantJSONLimit)
			req := httptest.NewRequest(http.MethodPost, "/api/auth/login",
				strings.NewReader(`{"username":"a","password":"`+password+`"}`))
			req.Header.Set("Content-Type", "application/json")
			if chunked {
				req.ContentLength = -1
			}
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)

			if rec.Code != http.StatusRequestEntityTooLarge {
				t.Fatalf("status = %d, want 413: %s", rec.Code, rec.Body)
			}
			assertCode(t, rec, "request_too_large")
		})
	}
}

// A JSON body under the limit reaches the handler.
func TestBodyLimit_AcceptsJSONUnderLimit(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())

	password := strings.Repeat("a", wantJSONLimit-100)
	rec := postJSON(t, e, "/api/auth/login", map[string]string{"username": "nobody", "password": password})

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401 from the handler: %s", rec.Code, rec.Body)
	}
}

// An upload announced as larger than its route allows is refused before any
// of it is read, with the route's own too-large error.
func TestBodyLimit_RefusesOversizedUploadUpFront(t *testing.T) {
	// The body is never read, so a short one with a large Content-Length is
	// enough.
	send := func(e http.Handler, path string, contentLength int64, token string) *httptest.ResponseRecorder {
		body, contentType, _ := streamedUpload(t, 10)
		req := httptest.NewRequest(http.MethodPost, path, body)
		req.Header.Set("Content-Type", contentType)
		req.ContentLength = contentLength
		if token != "" {
			req.AddCookie(&http.Cookie{Name: "session_id", Value: token})
		}
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		return rec
	}

	t.Run("import", func(t *testing.T) {
		truncateAllTables(t)
		e := newTestEchoConfiguredIGDB(t, testDB, testCfg(), testIGDBClient(true))
		_, token := setupTagUser(t, testDB, e, "bodylimit-upfront")

		rec := send(e, "/api/import/nexorious", wantImportLimit+1, token)
		if rec.Code != http.StatusRequestEntityTooLarge {
			t.Fatalf("status = %d, want 413: %s", rec.Code, rec.Body)
		}
		assertCode(t, rec, "file_too_large")
	})

	t.Run("setup restore", func(t *testing.T) {
		truncateAllTables(t) // no users, so the setup zone is open
		useMatchingClient(t)
		e := newTestEchoBackup(t, testDB, backup.NewService(testDB, "", t.TempDir(), t.TempDir(), "0.1.0"))

		rec := send(e, "/api/auth/setup/restore", wantRestoreLimit+1, "")
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400: %s", rec.Code, rec.Body)
		}
		assertCode(t, rec, "file_too_large")
	})

	t.Run("admin restore", func(t *testing.T) {
		truncateAllTables(t)
		useMatchingClient(t)
		e := newTestEchoBackup(t, testDB, backup.NewService(testDB, "", t.TempDir(), t.TempDir(), "0.1.0"))
		_, token := setupAdminUser(t, testDB, e, "bodylimit-restore")

		rec := send(e, "/api/admin/backups/restore/upload", wantRestoreLimit+1, token)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400: %s", rec.Code, rec.Body)
		}
		assertCode(t, rec, "file_too_large")
	})
}

// An upload sent without a length stops being read at the limit, and the
// part already spooled to disk is removed.
func TestBodyLimit_RefusesChunkedUploadOverLimit(t *testing.T) {
	truncateAllTables(t)
	tmp := useTempDir(t)
	e := newTestEchoConfiguredIGDB(t, testDB, testCfg(), testIGDBClient(true))
	_, token := setupTagUser(t, testDB, e, "bodylimit-chunked")

	body, contentType, _ := streamedUpload(t, wantImportLimit+mib)
	req := httptest.NewRequest(http.MethodPost, "/api/import/nexorious", body)
	req.Header.Set("Content-Type", contentType)
	req.ContentLength = -1
	req.AddCookie(&http.Cookie{Name: "session_id", Value: token})
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413: %s", rec.Code, rec.Body)
	}
	assertCode(t, rec, "file_too_large")
	assertEmptyDir(t, tmp)
}

// The temporary files an upload is spooled to are removed when the request
// ends, whether the handler refused the file or used it.
func TestBodyLimit_RemovesUploadTempFiles(t *testing.T) {
	t.Run("import refused by the handler", func(t *testing.T) {
		truncateAllTables(t)
		tmp := useTempDir(t)
		e := newTestEchoConfiguredIGDB(t, testDB, testCfg(), testIGDBClient(true))
		_, token := setupTagUser(t, testDB, e, "bodylimit-import")

		// Within the route's limit but over the import's 50 MB file limit,
		// so the form is spooled to disk and then refused.
		body, contentType, length := streamedUpload(t, wantImportFileLimit+100*1024)
		req := httptest.NewRequest(http.MethodPost, "/api/import/nexorious", body)
		req.Header.Set("Content-Type", contentType)
		req.ContentLength = length
		req.AddCookie(&http.Cookie{Name: "session_id", Value: token})
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		if rec.Code != http.StatusRequestEntityTooLarge {
			t.Fatalf("status = %d, want 413: %s", rec.Code, rec.Body)
		}
		assertCode(t, rec, "file_too_large")
		assertEmptyDir(t, tmp)
	})

	t.Run("setup restore read by the handler", func(t *testing.T) {
		truncateAllTables(t) // no users, so the setup zone is open
		useMatchingClient(t)
		e := newTestEchoBackup(t, testDB, backup.NewService(testDB, "", t.TempDir(), t.TempDir(), "0.1.0"))
		tmp := useTempDir(t)

		// Larger than the 32 MB a form keeps in memory, so it is spooled to
		// disk; the handler reads it and refuses it as a damaged archive.
		body, contentType, length := streamedUpload(t, 40*mib)
		req := httptest.NewRequest(http.MethodPost, "/api/auth/setup/restore", body)
		req.Header.Set("Content-Type", contentType)
		req.ContentLength = length
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400: %s", rec.Code, rec.Body)
		}
		assertCode(t, rec, "backup_damaged")
		assertEmptyDir(t, tmp)
	})
}

// Once a body sent without a length hits the limit, the server closes the
// connection rather than reading the rest of the body.
func TestBodyLimit_ClosesConnectionAtLimit(t *testing.T) {
	truncateAllTables(t)
	srv := httptest.NewServer(newTestEcho(t, testDB, testCfg()))
	defer srv.Close()

	body := io.MultiReader(strings.NewReader(`{"username":"a","password":"`),
		io.LimitReader(zeroReader{}, wantJSONLimit+64*1024), strings.NewReader(`"}`))
	req, err := http.NewRequest(http.MethodPost, srv.URL+"/api/auth/login", body)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.ContentLength = -1
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413", resp.StatusCode)
	}
	if !resp.Close {
		t.Error("the server kept the connection open after the body hit the limit")
	}
}
