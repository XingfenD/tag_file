// Package serr carries the error classes the HTTP layer maps to status codes.
// A service wraps its own wording around one of these kinds, so callers keep
// the message and errors.Is still answers "what kind of failure is this".
package serr

import (
	"errors"
	"fmt"
)

var (
	// NotFound: the addressed resource does not exist.
	NotFound = errors.New("not found")
	// Conflict: the request clashes with existing data or a state machine.
	Conflict = errors.New("conflict")
	// Invalid: the request cannot be honoured as sent.
	Invalid = errors.New("invalid")
)

type kindError struct {
	msg  string
	kind error
}

func (e *kindError) Error() string { return e.msg }

func (e *kindError) Unwrap() error { return e.kind }

func newKind(kind error, format string, args ...any) error {
	return &kindError{msg: fmt.Sprintf(format, args...), kind: kind}
}

// NotFoundf words a missing-resource failure.
func NotFoundf(format string, args ...any) error {
	return newKind(NotFound, format, args...)
}

// Conflictf words a failure that clashes with existing data or state.
func Conflictf(format string, args ...any) error {
	return newKind(Conflict, format, args...)
}

// Invalidf words a request the service cannot honour as sent.
func Invalidf(format string, args ...any) error {
	return newKind(Invalid, format, args...)
}

// OnCreateRace resolves a create that failed under a unique constraint:
// recheck repeats the lookup the caller already ran beforehand. A row that
// exists now means a concurrent writer took the name first, so the caller's
// conflict is returned; otherwise the create error goes through wrap. A
// failing recheck never masks the create error.
func OnCreateRace(recheck func() (bool, error), conflict error, createErr error, wrap func(error) error) error {
	if exists, findErr := recheck(); findErr == nil && exists {
		return conflict
	}
	return wrap(createErr)
}
