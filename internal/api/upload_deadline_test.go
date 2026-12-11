package api_test

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/drzero42/nexorious/internal/api"
	"github.com/drzero42/nexorious/internal/apierror"
	"github.com/drzero42/nexorious/internal/backup"
)

// The deadlines the tests shorten the server's to: the read deadline every
// request starts with (ReadTimeout, 30 seconds in production) and the one an
// upload route extends it to (10 minutes in production).
const (
	testReadTimeout   = 300 * time.Millisecond
	testUploadTimeout = 3 * time.Second
)

// slowReader hands out its data in ten pieces spread over about d, the way a
// slow connection delivers a body.
type slowReader struct {
	data  []byte
	piece int
	pause time.Duration
}

func newSlowReader(data []byte, d time.Duration) *slowReader {
	const pieces = 10
	return &slowReader{data: data, piece: len(data)/pieces + 1, pause: d / pieces}
}

func (r *slowReader) Read(p []byte) (int, error) {
	if len(r.data) == 0 {
		return 0, io.EOF
	}
	time.Sleep(r.pause)
	n := copy(p, r.data[:min(len(r.data), r.piece)])
	r.data = r.data[n:]
	return n, nil
}

// startDeadlineServer serves handler on a real listener whose read deadline
// is testReadTimeout, with the upload routes' deadline shortened to
// uploadTimeout.
func startDeadlineServer(t *testing.T, handler http.Handler, uploadTimeout time.Duration) *httptest.Server {
	t.Helper()
	api.SetUploadReadTimeoutForTest(t, uploadTimeout)
	srv := httptest.NewUnstartedServer(handler)
	srv.Config.ReadTimeout = testReadTimeout
	srv.Start()
	t.Cleanup(srv.Close)
	return srv
}

// multipartFile returns a multipart body with content as its "file" field,
// and its content type.
func multipartFile(t *testing.T, content []byte) ([]byte, string) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, err := mw.CreateFormFile("file", "upload.bin")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fw.Write(content); err != nil {
		t.Fatal(err)
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes(), mw.FormDataContentType()
}

// sendSlowly posts body to path on srv, spreading it over d, and returns the
// response status and body.
func sendSlowly(t *testing.T, srv *httptest.Server, path, contentType string, body []byte, d time.Duration, token string) (int, string) {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, srv.URL+path, newSlowReader(body, d))
	if err != nil {
		t.Fatal(err)
	}
	req.ContentLength = int64(len(body))
	req.Header.Set("Content-Type", contentType)
	if token != "" {
		req.AddCookie(&http.Cookie{Name: "session_id", Value: token})
	}
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read response: %v", err)
	}
	return resp.StatusCode, string(b)
}

// responseCode is the "code" of a coded error response.
func responseCode(t *testing.T, body string) string {
	t.Helper()
	var v struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal([]byte(body), &v); err != nil {
		t.Fatalf("response is not JSON: %s", body)
	}
	return v.Code
}

// An upload whose body takes longer than the server's read deadline to
// arrive is read to the end on the upload routes.
func TestUploadDeadline_SlowUploadSucceeds(t *testing.T) {
	t.Run("import", func(t *testing.T) {
		truncateAllTables(t)
		e := newTestEchoConfiguredIGDB(t, testDB, testCfg(), testIGDBClient(true))
		_, token := setupTagUser(t, testDB, e, "deadline-import")
		srv := startDeadlineServer(t, e, testUploadTimeout)

		body, contentType := multipartFile(t, []byte("title,platform\nHalf-Life,pc\n"))
		status, resp := sendSlowly(t, srv, "/api/import/csv/inspect", contentType, body, 4*testReadTimeout, token)
		if status != http.StatusOK {
			t.Fatalf("status = %d, want 200: %s", status, resp)
		}
	})

	t.Run("setup restore", func(t *testing.T) {
		truncateAllTables(t) // no users, so the setup zone is open
		useMatchingClient(t)
		e := newTestEchoBackup(t, testDB, backup.NewService(testDB, "", t.TempDir(), t.TempDir(), "0.1.0"))
		srv := startDeadlineServer(t, e, testUploadTimeout)

		// Not an archive: the handler reads the whole file and refuses it
		// as damaged, which shows the upload arrived.
		body, contentType := multipartFile(t, []byte("not an archive"))
		status, resp := sendSlowly(t, srv, "/api/auth/setup/restore", contentType, body, 4*testReadTimeout, "")
		if status != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400: %s", status, resp)
		}
		if code := responseCode(t, resp); code != apierror.BackupDamaged.ID() {
			t.Fatalf("code = %q, want %s: %s", code, apierror.BackupDamaged.ID(), resp)
		}
	})
}

// lockedBuffer is a bytes.Buffer safe to write from the server's goroutines
// while the test reads it.
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// An upload that takes longer than the upload deadline is answered and
// logged as a timeout, not as a missing file or an unparseable form.
func TestUploadDeadline_TooSlowUploadIsTimeout(t *testing.T) {
	cases := []struct {
		name string
		path string
		auth bool
	}{
		{"import", "/api/import/csv/inspect", true},
		{"setup restore", "/api/auth/setup/restore", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			truncateAllTables(t)
			var e http.Handler
			token := ""
			if tc.auth {
				e = newTestEchoConfiguredIGDB(t, testDB, testCfg(), testIGDBClient(true))
				_, token = setupTagUser(t, testDB, e, "deadline-timeout")
			} else {
				useMatchingClient(t)
				e = newTestEchoBackup(t, testDB, backup.NewService(testDB, "", t.TempDir(), t.TempDir(), "0.1.0"))
			}
			uploadTimeout := 2 * testReadTimeout
			srv := startDeadlineServer(t, e, uploadTimeout)

			var logs lockedBuffer
			prev := slog.Default()
			slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, nil)))
			t.Cleanup(func() { slog.SetDefault(prev) })

			body, contentType := multipartFile(t, bytes.Repeat([]byte("x"), 4096))
			status, resp := sendSlowly(t, srv, tc.path, contentType, body, 4*uploadTimeout, token)
			if status != http.StatusRequestTimeout {
				t.Fatalf("status = %d, want 408: %s", status, resp)
			}
			if code := responseCode(t, resp); code != apierror.UploadTimeout.ID() {
				t.Fatalf("code = %q, want %s: %s", code, apierror.UploadTimeout.ID(), resp)
			}
			if !strings.Contains(logs.String(), "read deadline") {
				t.Errorf("no log line names the read deadline: %s", logs.String())
			}
		})
	}
}

// A request to a route that takes no upload keeps the server's read
// deadline: a body that takes longer to arrive fails.
func TestUploadDeadline_NonUploadRouteKeepsReadTimeout(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	insertAuthTestUser(t, testDB, "u-deadline-login", "deadline-login", "pass123", true, false)
	srv := startDeadlineServer(t, e, testUploadTimeout)

	body := []byte(`{"username":"deadline-login","password":"pass123"}`)
	req, err := http.NewRequest(http.MethodPost, srv.URL+"/api/auth/login", newSlowReader(body, 4*testReadTimeout))
	if err != nil {
		t.Fatal(err)
	}
	req.ContentLength = int64(len(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	// The same login sent at once succeeds; cut off by the read deadline, its
	// body cannot be parsed. Not the upload timeout: only uploads get that.
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400: %s", resp.StatusCode, b)
	}
	if code := responseCode(t, string(b)); code != apierror.InvalidBody.ID() {
		t.Fatalf("code = %q, want %s: %s", code, apierror.InvalidBody.ID(), b)
	}
}

// An upload route refuses an unauthenticated request without extending its
// read deadline: the server stops waiting for the body after the normal read
// deadline, not the upload's.
func TestUploadDeadline_UnauthenticatedUploadKeepsReadTimeout(t *testing.T) {
	truncateAllTables(t)
	e := newTestEchoConfiguredIGDB(t, testDB, testCfg(), testIGDBClient(true))
	uploadTimeout := 10 * time.Second
	srv := startDeadlineServer(t, e, uploadTimeout)

	conn, err := net.Dial("tcp", srv.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()

	// Announce a body, send a little of it and then stall, the way a slow
	// upload does.
	_, err = fmt.Fprintf(conn, "POST /api/import/csv/inspect HTTP/1.1\r\nHost: test\r\n"+
		"Content-Type: multipart/form-data; boundary=x\r\nContent-Length: 10000\r\n\r\n--x\r\n")
	if err != nil {
		t.Fatal(err)
	}

	// The server answers once it gives up on the rest of the body. Waiting
	// for the upload's deadline would mean the refused request got it.
	start := time.Now()
	if err := conn.SetReadDeadline(start.Add(uploadTimeout / 2)); err != nil {
		t.Fatal(err)
	}
	resp, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		t.Fatalf("no response within %s: %v", uploadTimeout/2, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", resp.StatusCode)
	}
}
