package cliclient

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestFilenameFromContentDisposition(t *testing.T) {
	cases := []struct {
		name   string
		header string
		want   string
	}{
		{"typical attachment", `attachment; filename="nexorious-backup-20260102-150405.tar.gz"`, "nexorious-backup-20260102-150405.tar.gz"},
		{"unquoted filename", `attachment; filename=export.csv`, "export.csv"},
		{"empty header", "", ""},
		{"no filename param", "attachment", ""},
		{"unparseable", "=not a valid header=", ""},
		{"strips directory traversal", `attachment; filename="../../etc/passwd"`, "passwd"},
		{"strips leading path", `attachment; filename="/abs/path/file.tar.gz"`, "file.tar.gz"},
		{"bare dot is dropped", `attachment; filename="."`, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := filenameFromContentDisposition(tc.header); got != tc.want {
				t.Errorf("filenameFromContentDisposition(%q) = %q, want %q", tc.header, got, tc.want)
			}
		})
	}
}

// TestOpenDownloads drives both download openers against the path each must
// request (ids path-escaped), checking the bearer key, the streamed body and
// the server's filename.
func TestOpenDownloads(t *testing.T) {
	openers := []struct {
		name string
		path string
		open func(c *Client) (string, io.ReadCloser, error)
	}{
		{"backup", "/api/admin/backups/bk%201/download", func(c *Client) (string, io.ReadCloser, error) {
			return c.OpenBackupDownload(t.Context(), "k", "bk 1")
		}},
		{"export", "/api/export/exp%201/download", func(c *Client) (string, io.ReadCloser, error) {
			return c.OpenExportDownload(t.Context(), "k", "exp 1")
		}},
	}
	for _, o := range openers {
		t.Run(o.name, func(t *testing.T) {
			const payload = "\x1f\x8bfile-bytes"
			mux := http.NewServeMux()
			mux.HandleFunc("GET "+o.path, func(w http.ResponseWriter, r *http.Request) {
				if got := r.Header.Get("Authorization"); got != "Bearer k" {
					t.Errorf("Authorization = %q, want %q", got, "Bearer k")
				}
				w.Header().Set("Content-Disposition", `attachment; filename="server-name.tar.gz"`)
				_, _ = w.Write([]byte(payload))
			})
			srv := httptest.NewServer(mux)
			t.Cleanup(srv.Close)

			name, body, err := o.open(New(srv.URL))
			if err != nil {
				t.Fatalf("open: %v", err)
			}
			defer func() { _ = body.Close() }()
			if name != "server-name.tar.gz" {
				t.Errorf("filename = %q, want server-name.tar.gz", name)
			}
			got, err := io.ReadAll(body)
			if err != nil {
				t.Fatalf("read body: %v", err)
			}
			if string(got) != payload {
				t.Errorf("body = %q, want %q", got, payload)
			}
		})
	}
}

func TestOpenDownloadWithoutFilename(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("data"))
	}))
	t.Cleanup(srv.Close)

	name, body, err := New(srv.URL).openDownload(t.Context(), "k", "/x")
	if err != nil {
		t.Fatalf("openDownload: %v", err)
	}
	defer func() { _ = body.Close() }()
	if name != "" {
		t.Errorf("filename = %q, want empty when header absent", name)
	}
}

func TestOpenDownloadNonOK(t *testing.T) {
	name, body, err := New(errServer(t, http.StatusNotFound).URL).openDownload(t.Context(), "k", "/x")
	if body != nil {
		_ = body.Close()
		t.Error("body is non-nil on error")
	}
	var he *HTTPError
	if !errors.As(err, &he) || he.Status != http.StatusNotFound {
		t.Fatalf("err = %v, want a 404 *HTTPError", err)
	}
	if name != "" {
		t.Errorf("filename = %q, want empty on error", name)
	}
}
