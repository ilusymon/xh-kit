// Package apperr defines semantic errors shared by application domains.
package apperr

import (
	"errors"
	"fmt"
)

var (
	ErrNotFound         = errors.New("resource not found")
	ErrForbidden        = errors.New("no active household membership")
	ErrUnauthenticated  = errors.New("no active session")
	ErrInviteInvalid    = errors.New("invitation is no longer valid")
	ErrOwnerRequired    = errors.New("household owner is required")
	ErrOwnerCannotLeave = errors.New("household owner cannot leave without dissolving")
)

// ValidationError identifies a field and a reason that is safe to show to the user.
type ValidationError struct {
	Field  string
	Reason string
}

func (e *ValidationError) Error() string {
	return fmt.Sprintf("invalid field %q: %s", e.Field, e.Reason)
}

// WeChatLoginError preserves the upstream code without retaining credentials or response text.
type WeChatLoginError struct {
	Code  int
	Cause error
}

func (e *WeChatLoginError) Error() string {
	return fmt.Sprintf("WeChat login failed (errcode=%d)", e.Code)
}

func (e *WeChatLoginError) Unwrap() error { return e.Cause }
