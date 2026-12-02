package usergame

import (
	"errors"

	"github.com/drzero42/nexorious/internal/apierror"
)

var (
	// ErrNotFound is returned when the target user game (or platform) does not
	// exist for the given user. Maps to HTTP 404. Its text is the message of
	// apierror.UserGameNotFound, the code the API answers it with.
	ErrNotFound = errors.New(apierror.New(apierror.UserGameNotFound).Message())
	// ErrConflict is returned when an operation would violate uniqueness
	// (game already in collection / duplicate platform). Maps to HTTP 409.
	// The error that wraps it is the *apierror.Error the API answers with.
	ErrConflict = errors.New("conflict")
	// ErrValidation is returned for invalid input (bad ownership status, empty
	// platform set where one is required, etc.). Maps to HTTP 400.
	ErrValidation = errors.New("validation")
	// ErrUnprocessable is returned for a well-formed request whose values fail a
	// referential check (e.g. an unknown platform or storefront slug). Maps to
	// HTTP 422. The error that wraps it is the *apierror.Error the API answers
	// with.
	ErrUnprocessable = errors.New("unprocessable")
)
