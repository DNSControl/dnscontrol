package mustbe

import (
	"testing"

	"github.com/DNSControl/dnscontrol/v5/pkg/nrc"
)

// recovered returns the value fn panicked with, or nil.
func recovered(fn func()) (r any) {
	defer func() { r = recover() }()
	fn()
	return nil
}

func TestInvalidInputPanicsWithConversionError(t *testing.T) {
	tests := []struct {
		name string
		fn   func()
		want string
	}{
		{"overflow", func() { Uint8(300) }, "value 300 overflows uint8"},
		{"not a number", func() { Uint16("abc") }, "value abc is not a number (uint16 wanted)"},
		{"wrong type", func() { Uint32([]string{"x"}) }, "value [x] is type []string, expected uint32"},
		{"bad bool", func() { Bool("maybe") }, "Bool: invalid boolean string: maybe"},
		{"bool wrong type", func() { Bool(3.0) }, "Bool: unhandled type: float64"},
		{"IPv4 wrong type", func() { _, _ = IPv4(true) }, "mustbe.IPv4: unhandled type: bool"},
		{"IPv6 wrong type", func() { _, _ = IPv6(true) }, "mustbe.IPv6: unhandled type: bool"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := recovered(tt.fn)
			ce, ok := r.(*ConversionError)
			if !ok {
				t.Fatalf("panicked with %T (%v), want *ConversionError", r, r)
			}
			if got := ce.Error(); got != tt.want {
				t.Errorf("Error() = %q, want %q", got, tt.want)
			}
		})
	}
}

// A mistake by the programmer, not the user, is not a ConversionError.
func TestProgrammerErrorIsNotConversionError(t *testing.T) {
	tests := []struct {
		name string
		fn   func()
	}{
		{"args not spread", func() { ValidArgs([]any{[]any{"a", "b"}}) }},
		{"origin with trailing dot", func() { _, _ = TargetHost("example.com.", nrc.Flags{}, "www") }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := recovered(tt.fn)
			if r == nil {
				t.Fatal("did not panic")
			}
			if _, ok := r.(*ConversionError); ok {
				t.Errorf("panicked with a *ConversionError: %v", r)
			}
		})
	}
}
