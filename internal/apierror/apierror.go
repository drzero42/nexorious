// Package apierror is the one place an API error's code is written: each
// Code, with its HTTP status and English message, is declared in this
// package, and New is the one way a handler returns a coded error.
//
// A coded error answers with its English message where the API has always
// put it, plus "code" and, when it has any, "params". The SPA shows the text
// its catalogs hold for the code (ui/frontend/src/i18n/locales/<lang>/errors.json)
// and falls back to the English message for a code it does not know.
// Other clients (nexctl, MCP) read the message and ignore the rest.
//
// The response uses one of the API's two shapes: {"message": …} by default,
// the shape of an echo.HTTPError, or {"error": …} when the error is made with
// InErrorField, for the routes that have always answered that way.
//
// The generic messages ("unauthorized", "not found", "internal server
// error", …) are written only here: guard_test.go fails on one as a string
// literal in non-test Go outside this package, so a handler cannot answer
// with one and leave out its code. A Code is declared only with define, in
// this package's non-test code, so a test cannot add one to Codes.
//
// This package imports nothing of the app's, so the modules that own rules
// (internal/usergame, internal/storefront) can name the codes of their own
// errors without importing internal/api.
package apierror

import (
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
)

// Code is one kind of API error: the stable id the SPA looks up, the HTTP
// status it answers with and its English message. The message may hold
// {{name}} placeholders, filled from the error's params the way the SPA's
// catalogs fill them.
type Code struct {
	id      string
	status  int
	message string
}

// ID is the code as the response carries it.
func (c Code) ID() string { return c.id }

// Status is the HTTP status an error with this code answers with.
func (c Code) Status() int { return c.status }

var registry []Code

// define declares a Code. Several Codes may share an id when the same error
// has always been worded differently on different routes: the SPA shows one
// text for them, other clients keep seeing the wording they saw.
func define(id string, status int, message string) Code {
	c := Code{id: id, status: status, message: message}
	registry = append(registry, c)
	return c
}

// The generic errors.
var (
	Unauthorized       = define("unauthorized", http.StatusUnauthorized, "unauthorized")
	Forbidden          = define("forbidden", http.StatusForbidden, "admin access required")
	NotFound           = define("not_found", http.StatusNotFound, "not found")
	InvalidBody        = define("invalid_body", http.StatusBadRequest, "invalid body")
	InvalidRequestBody = define("invalid_body", http.StatusBadRequest, "invalid request body")
	InvalidJSONBody    = define("invalid_body", http.StatusBadRequest, "invalid JSON body")
	InternalError      = define("internal_error", http.StatusInternalServerError, "internal server error")
	DatabaseError      = define("database_error", http.StatusInternalServerError, "database error")
)

// Sign-in, profile and API keys.
var (
	InvalidCredentials       = define("invalid_credentials", http.StatusUnauthorized, "incorrect username or password")
	AccountDisabled          = define("account_disabled", http.StatusUnauthorized, "user account is disabled")
	CurrentPasswordRequired  = define("current_password_required", http.StatusBadRequest, "current password is required")
	CurrentPasswordIncorrect = define("current_password_incorrect", http.StatusBadRequest, "current password is incorrect")
	PasswordLength           = define("password_length", http.StatusBadRequest, "new password must be between {{min}} and {{max}} characters")
	PasswordUnchanged        = define("password_unchanged", http.StatusBadRequest, "new password must be different from current password")
	UsernameLength           = define("username_length", http.StatusBadRequest, "username must be between {{min}} and {{max}} characters")
	UsernameUnchanged        = define("username_unchanged", http.StatusBadRequest, "new username must be different from current username")
	UsernameTaken            = define("username_taken", http.StatusBadRequest, "username already taken")
	SessionNotFound          = define("not_found", http.StatusNotFound, "session not found")
	APIKeyNotFound           = define("not_found", http.StatusNotFound, "api key not found")
)

// Names of pools, tags, notification channels and API keys.
var (
	NameRequired = define("name_required", http.StatusBadRequest, "name is required")
	NameTooLong  = define("name_too_long", http.StatusBadRequest, "name must be {{max}} characters or less")
)

// Codes returns the distinct code ids declared in this package, sorted.
func Codes() []string {
	ids := make([]string, 0, len(registry))
	for _, c := range registry {
		ids = append(ids, c.id)
	}
	slices.Sort(ids)
	return slices.Compact(ids)
}

// Messages returns the English message of every declared Code.
func Messages() []string {
	msgs := make([]string, 0, len(registry))
	for _, c := range registry {
		msgs = append(msgs, c.message)
	}
	return msgs
}

// Param is a named value an error's text is filled with.
type Param struct {
	Name  string
	Value any
}

// P names a param.
func P(name string, value any) Param { return Param{Name: name, Value: value} }

// Error is a coded API error. Echo answers with its status (StatusCode) and
// writes it with MarshalJSON.
type Error struct {
	code       Code
	params     map[string]any
	errorField bool
}

// New returns the error with code, its text filled from params.
func New(code Code, params ...Param) *Error {
	e := &Error{code: code}
	if len(params) > 0 {
		e.params = make(map[string]any, len(params))
		for _, p := range params {
			e.params[p.Name] = p.Value
		}
	}
	return e
}

// InErrorField makes the response put the English message under "error"
// rather than "message", for a route whose clients have always read it there.
func (e *Error) InErrorField() *Error {
	e.errorField = true
	return e
}

// Code is the error's code.
func (e *Error) Code() Code { return e.code }

// StatusCode is the HTTP status the error answers with (echo.HTTPStatusCoder).
func (e *Error) StatusCode() int { return e.code.status }

// Error is the English message.
func (e *Error) Error() string { return e.Message() }

var placeholder = regexp.MustCompile(`{{\s*([^}\s]+)\s*}}`)

// Message is the English message with its placeholders filled. A
// placeholder with no param is left as it is.
func (e *Error) Message() string {
	if len(e.params) == 0 || !strings.Contains(e.code.message, "{{") {
		return e.code.message
	}
	return placeholder.ReplaceAllStringFunc(e.code.message, func(m string) string {
		v, ok := e.params[placeholder.FindStringSubmatch(m)[1]]
		if !ok {
			return m
		}
		return fmt.Sprint(v)
	})
}

// MarshalJSON writes the response body: the English message under "message"
// (or "error", see InErrorField), the code, and the params when there are any.
func (e *Error) MarshalJSON() ([]byte, error) {
	key := "message"
	if e.errorField {
		key = "error"
	}
	body := map[string]any{key: e.Message(), "code": e.code.id}
	if len(e.params) > 0 {
		body["params"] = e.params
	}
	return json.Marshal(body)
}
