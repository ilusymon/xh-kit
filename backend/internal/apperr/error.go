// Package apperr defines semantic errors shared by application domains.
package apperr

import (
	"errors"
	"fmt"
)

var (
	ErrNotFound        = errors.New("resource not found")
	ErrForbidden       = errors.New("no active household membership")
	ErrUnauthenticated = errors.New("no active session")
	ErrInviteInvalid   = errors.New("invitation is no longer valid")
)

// ValidationError identifies a field and a reason that is safe to show to the user.
type ValidationError struct {
	Field  string
	Reason string
}

func (e *ValidationError) Error() string {
	return fmt.Sprintf("invalid field %q: %s", e.Field, e.Reason)
}
