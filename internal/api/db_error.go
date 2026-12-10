package api

import (
	"html/template"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode"

	"github.com/labstack/echo/v5"

	nexdb "github.com/drzero42/nexorious/internal/db"
	"github.com/drzero42/nexorious/internal/migrate"
	"github.com/drzero42/nexorious/ui"
)

// DBErrorHandler serves the error page for the states request gate 1 holds:
// database unavailable, restore failed and database server too old.
type DBErrorHandler struct {
	migrator    *migrate.Migrator
	redactedDSN string
	tmpl        *template.Template
}

// NewDBErrorHandler creates a DBErrorHandler that renders the db-error page.
// resolvedDatabaseURL is the raw DATABASE_URL — the password is redacted before display.
func NewDBErrorHandler(resolvedDatabaseURL string, migrator *migrate.Migrator) *DBErrorHandler {
	redacted := redactDSN(resolvedDatabaseURL)
	tmpl := template.Must(template.ParseFS(ui.DBErrorBox, "db-error/index.html"))
	return &DBErrorHandler{migrator: migrator, redactedDSN: redacted, tmpl: tmpl}
}

// HandleDBError serves the error page in a state that stops at /db-error
// (AppState.StopsAtDBError), or redirects to the `from` query param (sanitised to local
// paths only) when the DB has recovered.
func (h *DBErrorHandler) HandleDBError(c *echo.Context) error {
	state := h.migrator.State()
	if !state.StopsAtDBError() {
		from := c.QueryParam("from")
		if !isLocalPath(from) {
			from = "/"
		}
		return c.Redirect(http.StatusFound, from)
	}

	lastStr := "unknown"
	if t := h.migrator.LastUnavailableAt(); !t.IsZero() {
		lastStr = t.UTC().Format(time.RFC3339)
	}

	data := struct {
		RedactedDSN        string
		LastUnavailableAt  string
		Reason             string
		RestoreFailed      bool
		VersionUnsupported bool
		ServerVersion      string
		MinMajor           int
		RefusedMajor       int
		BackupID           string
		PreRestoreBackup   string
		MarkerUpdatedAt    string
	}{
		RedactedDSN:        h.redactedDSN,
		LastUnavailableAt:  lastStr,
		Reason:             h.migrator.UnavailableReason(),
		RestoreFailed:      state == migrate.AppStateRestoreFailed,
		VersionUnsupported: state == migrate.AppStateDBVersionUnsupported,
		ServerVersion:      h.migrator.ServerVersion().String(),
		MinMajor:           nexdb.MinServerVersion.Major(),
		RefusedMajor:       nexdb.LastRefusedMajor(),
	}
	if m := h.migrator.RestoreMarker(); m != nil && data.RestoreFailed {
		data.BackupID = m.BackupID
		data.PreRestoreBackup = m.PreRestoreBackupID
		if !m.UpdatedAt.IsZero() {
			data.MarkerUpdatedAt = m.UpdatedAt.UTC().Format(time.RFC3339)
		}
	}

	c.Response().Header().Set("Content-Type", "text/html; charset=utf-8")
	return h.tmpl.Execute(c.Response(), data)
}

// isLocalPath reports whether a redirect to target stays on this server. A
// target a browser reads as another host is not local: //host is
// protocol-relative, a backslash counts as a slash, and tabs and newlines are
// dropped before the URL is parsed.
func isLocalPath(target string) bool {
	if !strings.HasPrefix(target, "/") || strings.HasPrefix(target, "//") {
		return false
	}
	return !strings.ContainsFunc(target, func(r rune) bool {
		return r == '\\' || unicode.IsControl(r)
	})
}

// redactDSN replaces the password in a postgres DSN and scrubs password-like query params.
func redactDSN(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "<invalid DSN>"
	}
	if u.User != nil {
		if _, hasPass := u.User.Password(); hasPass {
			u.User = url.UserPassword(u.User.Username(), "***")
		}
	}
	q := u.Query()
	for key := range q {
		lower := strings.ToLower(key)
		if strings.Contains(lower, "password") || strings.Contains(lower, "secret") || strings.Contains(lower, "key") {
			q.Set(key, "***")
		}
	}
	u.RawQuery = q.Encode()
	// url.UserPassword percent-encodes '*' as '%2A'; undo that for readability.
	return strings.ReplaceAll(u.String(), "%2A%2A%2A", "***")
}
