package mustbe

import "fmt"

// ConversionError is the value that the functions in this package panic
// with when they are given a value they cannot convert. The values come
// from dnsconfig.js, so it means the user's input is invalid.
//
// Code that recovers from panics can use it to tell invalid input from a
// bug: any other panic value is a bug.
type ConversionError struct {
	msg string
}

// Error returns a description of the value and why it was rejected.
func (e *ConversionError) Error() string { return e.msg }

// conversionErrorf returns a ConversionError with a formatted message.
func conversionErrorf(format string, a ...any) *ConversionError {
	return &ConversionError{msg: fmt.Sprintf(format, a...)}
}
