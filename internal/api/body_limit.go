package api

import (
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"github.com/labstack/echo/v5"

	"github.com/drzero42/nexorious/internal/apierror"
	"github.com/drzero42/nexorious/internal/logging"
)

// The largest request body a route without an upload accepts, and how its
// refusal names that size.
const (
	maxRequestBody      = 1 << 20
	maxRequestBodyLabel = "1 MB"
)

// multipartOverhead is what an upload route accepts on top of its file limit,
// for the multipart framing around the file. The handler still checks the
// file itself against the file limit.
const multipartOverhead = 1 << 20

// bodyLimit is the largest body a route accepts and the error that refuses a
// larger one.
type bodyLimit struct {
	bytes    int64
	tooLarge func() error
}

// bodyLimitFor returns the body limit of the route with the given path
// pattern. The upload routes refuse with their own too-large error, so the
// user is told the file limit whether the file was refused here or by the
// handler.
//
// A new route that takes an upload must be listed here, or it gets the
// default limit and refuses any file over 1 MB.
func bodyLimitFor(route string) bodyLimit {
	switch {
	case route == "/api/admin/backups/restore/upload" || route == "/api/auth/setup/restore":
		return bodyLimit{maxRestoreUpload + multipartOverhead, errRestoreTooLarge}
	case strings.HasPrefix(route, "/api/import/"):
		return bodyLimit{maxImportBodyBytes + multipartOverhead, errImportTooLarge}
	default:
		return bodyLimit{maxRequestBody, func() error {
			return apierror.New(apierror.RequestTooLarge, apierror.P("size", maxRequestBodyLabel))
		}}
	}
}

// limitedBody is a request body cut off at the route's limit. It records
// whether the limit was hit, so the middleware can answer with the route's
// too-large error whatever the handler made of the cut-off body.
type limitedBody struct {
	io.ReadCloser
	exceeded bool
}

func (b *limitedBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		b.exceeded = true
	}
	return n, err
}

// serverWriter returns the http.ResponseWriter net/http handed to the server,
// under Echo's and any other wrappers. http.MaxBytesReader tells the server to
// close the connection once the limit is hit only when it is given that
// writer; with a wrapper the server would go on reading the rest of the body.
func serverWriter(w http.ResponseWriter) http.ResponseWriter {
	for {
		u, ok := w.(interface{ Unwrap() http.ResponseWriter })
		if !ok {
			return w
		}
		w = u.Unwrap()
	}
}

// bodyLimitMiddleware limits the size of every request body, so no request
// can exhaust the server's memory or disk. A body announced as larger than the
// route's limit is refused before any of it is read; a body sent without a
// length is read up to the limit and no further.
//
// It also removes the temporary files an upload was spooled to. net/http
// removes them only for the request it handed to the server's handler, and
// the middleware replaces that request with a copy carrying a new context
// before the upload is parsed, so without this they would stay on disk.
func bodyLimitMiddleware() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			limit := bodyLimitFor(c.Path())
			req := c.Request()
			if req.ContentLength > limit.bytes {
				return limit.tooLarge()
			}
			body := &limitedBody{ReadCloser: http.MaxBytesReader(serverWriter(c.Response()), req.Body, limit.bytes)}
			req.Body = body

			err := next(c)

			// The request the handler parsed, which may be a copy of req.
			if form := c.Request().MultipartForm; form != nil {
				if rmErr := form.RemoveAll(); rmErr != nil {
					slog.WarnContext(c.Request().Context(), "removing an upload's temporary files failed", logging.KeyErr, rmErr)
				}
			}
			if body.exceeded {
				if res, uerr := echo.UnwrapResponse(c.Response()); uerr == nil && !res.Committed {
					return limit.tooLarge()
				}
			}
			return err
		}
	}
}
