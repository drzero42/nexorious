package api

import (
	"net/http"
	"strings"

	"github.com/labstack/echo/v5"

	"github.com/drzero42/nexorious/internal/apierror"
)

// validateName trims a user-supplied name and enforces the common rules shared
// by the pool, tag, and notification-channel endpoints: the trimmed value must
// be non-empty, and (when maxLen > 0) at most maxLen characters. It returns the
// trimmed name, or a coded 400 (name_required, name_too_long). A
// maxLen of 0 disables the length check.
func validateName(name string, maxLen int) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", apierror.New(apierror.NameRequired)
	}
	if maxLen > 0 && len(name) > maxLen {
		return "", apierror.New(apierror.NameTooLong, apierror.P("max", maxLen))
	}
	return name, nil
}

// errNoFieldsToUpdate is the canonical 400 returned by partial-update handlers
// when the request body carries no recognized fields to change.
func errNoFieldsToUpdate() error {
	return echo.NewHTTPError(http.StatusBadRequest, "no fields to update")
}
