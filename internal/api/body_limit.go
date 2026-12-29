package api

import (
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/drzero42/nexorious/internal/apierror"
	"github.com/drzero42/nexorious/internal/customcover"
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

// uploadReadTimeout is how long the body of an upload may take to arrive. It
// replaces the server's read deadline (ReadTimeout, 30 seconds) only on the
// upload routes, and only once the handler starts reading the body. A
// variable so tests can shorten it.
var uploadReadTimeout = 10 * time.Minute

// bodyLimit is the largest body a route accepts and the error that refuses a
// larger one. An upload route also gets uploadReadTimeout for its body to
// arrive, and tooSlow answers an upload the read deadline cut off; every other
// route keeps the server's read deadline.
type bodyLimit struct {
	bytes    int64
	tooLarge func() error
	upload   bool
	tooSlow  func() error
}

// bodyLimitFor returns the body limit of the route with the given path
// pattern. The upload routes refuse with their own too-large error, so the
// user is told the file limit whether the file was refused here or by the
// handler.
//
// A new route that takes an upload must be listed here, or it gets the
// default limit and refuses any file over 1 MB, and the server's read
// deadline cuts off any upload that takes longer than 30 seconds.
func bodyLimitFor(route string) bodyLimit {
	switch {
	case route == "/api/admin/backups/restore/upload" || route == "/api/auth/setup/restore":
		return bodyLimit{maxRestoreUpload + multipartOverhead, errRestoreTooLarge, true, errRestoreTooSlow}
	case strings.HasPrefix(route, "/api/import/"):
		return bodyLimit{maxImportBodyBytes + multipartOverhead, errImportTooLarge, true, errUploadTooSlow}
	case route == setCoverRoute || route == coverUploadRoute:
		return bodyLimit{customcover.MaxUploadBytes + multipartOverhead, customcover.ErrTooLarge, true, errUploadTooSlow}
	default:
		return bodyLimit{bytes: maxRequestBody, tooLarge: func() error {
			return apierror.New(apierror.RequestTooLarge, apierror.P("size", maxRequestBodyLabel))
		}}
	}
}

// limitedBody is a request body cut off at the route's limit. It records
// whether the limit was hit, so the middleware can answer with the route's
// too-large error whatever the handler made of the cut-off body, and likewise
// whether the read deadline cut it off.
//
// On an upload route it extends the read deadline on its first read. Only the
// handler reads the body, so a request the authentication and app-state gates
// refuse, or a handler refuses before reading, never gets the longer deadline.
// That holds only while no gate or middleware reads the body (c.FormValue,
// c.Bind): one that did would give the longer deadline to a request before it
// is authenticated.
type limitedBody struct {
	io.ReadCloser
	exceeded bool
	timedOut bool
	// extendDeadline is called on the first read, and nil from then on.
	extendDeadline func()
}

func (b *limitedBody) Read(p []byte) (int, error) {
	if b.extendDeadline != nil {
		b.extendDeadline()
		b.extendDeadline = nil
	}
	n, err := b.ReadCloser.Read(p)
	var tooLarge *http.MaxBytesError
	switch {
	case errors.As(err, &tooLarge):
		b.exceeded = true
	case errors.Is(err, os.ErrDeadlineExceeded):
		b.timedOut = true
	}
	return n, err
}

// extendReadDeadline gives the request in c uploadReadTimeout from now for the
// rest of its body to arrive. When the server cannot extend it, the request
// keeps the server's read deadline.
func extendReadDeadline(c *echo.Context) {
	rc := http.NewResponseController(serverWriter(c.Response()))
	if err := rc.SetReadDeadline(time.Now().Add(uploadReadTimeout)); err != nil {
		slog.WarnContext(c.Request().Context(), "extending an upload's read deadline failed; the server's read deadline applies",
			logging.KeyErr, err)
	}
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
			if limit.upload {
				body.extendDeadline = func() { extendReadDeadline(c) }
			}
			req.Body = body

			err := next(c)

			// The request the handler parsed, which may be a copy of req.
			if form := c.Request().MultipartForm; form != nil {
				if rmErr := form.RemoveAll(); rmErr != nil {
					slog.WarnContext(c.Request().Context(), "removing an upload's temporary files failed", logging.KeyErr, rmErr)
				}
			}
			if body.exceeded && !committed(c) {
				return limit.tooLarge()
			}
			// Whatever the handler made of the cut-off body (a missing file,
			// an unparseable form), the upload took too long. The request log
			// records the refusal; this line says why.
			if body.timedOut && limit.upload {
				slog.InfoContext(c.Request().Context(), "upload cut off by the read deadline",
					"read_deadline", uploadReadTimeout.String(), logging.KeyErr, err)
				if !committed(c) {
					return limit.tooSlow()
				}
			}
			return err
		}
	}
}

// committed reports whether the response in c has been sent, so an error can
// no longer replace it.
func committed(c *echo.Context) bool {
	res, err := echo.UnwrapResponse(c.Response())
	return err != nil || res.Committed
}
