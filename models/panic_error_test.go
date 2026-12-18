package models

import (
	"errors"
	"strings"
	"testing"

	dnsv2 "codeberg.org/miekg/dns"
	"github.com/DNSControl/dnscontrol/v5/pkg/mustbe"
)

func init() {
	// A builder with a bug: it panics on any input.
	RegisterBuilder("TEST_BUGGY_BUILDER", func(_ *DomainConfig, _ uint32, args []any, _ string) (Records, error) {
		_ = args[len(args)] // Index out of range.
		return nil, nil
	})
	// A builder that is given a value it cannot convert.
	RegisterBuilder("TEST_BAD_INPUT_BUILDER", func(_ *DomainConfig, _ uint32, args []any, _ string) (Records, error) {
		_ = mustbe.Uint16(args[0])
		return nil, nil
	})
}

// Invalid input in dnsconfig.js is an ordinary error, with no stack trace.
func TestInvalidInputIsNotPanicError(t *testing.T) {
	dc := MustNewDomainConfig("example.com")

	_, err := dc.newRecordConfigFromDnsconfigjs("@", 300, dnsv2.TypeMX, []any{"abc", "mx.example.com."}, nil, "")
	if err == nil {
		t.Fatal("expected an error")
	}
	want := "dnsconfigjs: failed to create RDATA for type MX: value abc is not a number (uint16 wanted)"
	if got := err.Error(); got != want {
		t.Errorf("Error() = %q, want %q", got, want)
	}
	if _, ok := errors.AsType[*mustbe.ConversionError](err); !ok {
		t.Errorf("error does not wrap a *mustbe.ConversionError: %#v", err)
	}
	if _, ok := errors.AsType[*PanicError](err); ok {
		t.Errorf("invalid input was reported as a bug: %v", err)
	}
}

func TestRunBuilderInvalidInput(t *testing.T) {
	dc := MustNewDomainConfig("example.com")

	_, err := dc.runBuilder("TEST_BAD_INPUT_BUILDER", 300, []any{"abc"}, "")
	if err == nil {
		t.Fatal("expected an error")
	}
	want := "building TEST_BAD_INPUT_BUILDER record (args=[abc]): value abc is not a number (uint16 wanted)"
	if got := err.Error(); got != want {
		t.Errorf("Error() = %q, want %q", got, want)
	}
	if _, ok := errors.AsType[*PanicError](err); ok {
		t.Errorf("invalid input was reported as a bug: %v", err)
	}
}

// A bug is still an error, not a crash, but it is reported as a bug and
// keeps the stack trace of the code that panicked.
func TestRunBuilderBugIsPanicError(t *testing.T) {
	dc := MustNewDomainConfig("example.com")

	_, err := dc.runBuilder("TEST_BUGGY_BUILDER", 300, []any{"x"}, "")
	if err == nil {
		t.Fatal("expected an error")
	}
	var pe *PanicError
	if !errors.As(err, &pe) {
		t.Fatalf("error does not wrap a *PanicError: %#v", err)
	}
	if !strings.Contains(string(pe.Stack), "panic_error_test.go") {
		t.Errorf("stack trace does not include the code that panicked:\n%s", pe.Stack)
	}
	for _, want := range []string{"building TEST_BUGGY_BUILDER record", "this is a bug in dnscontrol", "index out of range"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("Error() does not contain %q:\n%s", want, err)
		}
	}
}
