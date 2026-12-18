package models

import (
	"fmt"
	"runtime/debug"

	"github.com/DNSControl/dnscontrol/v5/pkg/mustbe"
)

// PanicError reports a panic that was recovered while processing user
// input, and that was not caused by the input being invalid. It is a bug in
// dnscontrol. It is returned as an error, not left to crash dnscontrol, so
// that the user is told which record triggered it.
type PanicError struct {
	// Value is the value the code panicked with.
	Value any
	// Stack is the stack trace of the goroutine that panicked.
	Stack []byte
}

// Error returns the panic value and the stack trace.
func (e *PanicError) Error() string {
	return fmt.Sprintf("internal error (this is a bug in dnscontrol; please report it): %v\n%s", e.Value, e.Stack)
}

// recoveredError turns a value returned by recover() into an error. It
// must be called from the deferred function that called recover(), so that
// the stack trace includes the code that panicked.
//
// A *mustbe.ConversionError means the user's input is invalid, and is
// returned as is. Anything else is a bug, and is returned as a *PanicError.
func recoveredError(r any) error {
	if ce, ok := r.(*mustbe.ConversionError); ok {
		return ce
	}
	return &PanicError{Value: r, Stack: debug.Stack()}
}
