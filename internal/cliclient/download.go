package cliclient

import (
	"context"
	"fmt"
	"io"
	"mime"
	"net/http"
	"path/filepath"
)

// openDownload GETs path for a file download. It does not go through doBearer
// because the body is a raw file stream, not JSON. It returns the
// server-suggested filename (from Content-Disposition, "" when absent) and the
// open body, which the caller must Close. On a non-2xx response the body is
// closed and a nil body is returned alongside the error.
func (c *Client) openDownload(ctx context.Context, key, path string) (filename string, body io.ReadCloser, err error) {
	req, err := c.newRequest(ctx, http.MethodGet, path, nil, bearer(key))
	if err != nil {
		return "", nil, err
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		return "", nil, fmt.Errorf("request: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		defer func() { _ = resp.Body.Close() }()
		return "", nil, httpError(resp)
	}
	return filenameFromContentDisposition(resp.Header.Get("Content-Disposition")), resp.Body, nil
}

// filenameFromContentDisposition extracts a safe basename from a
// Content-Disposition header value, or "" when the header is absent,
// unparseable, or carries no filename. The result is always a bare basename
// (directory components are stripped) so a server-supplied name can never be
// used to write outside the intended directory.
func filenameFromContentDisposition(header string) string {
	if header == "" {
		return ""
	}
	_, params, err := mime.ParseMediaType(header)
	if err != nil {
		return ""
	}
	name := filepath.Base(params["filename"])
	if name == "." || name == string(filepath.Separator) {
		return ""
	}
	return name
}
