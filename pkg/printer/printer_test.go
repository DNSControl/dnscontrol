package printer

import (
	"bufio"
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/DNSControl/dnscontrol/v5/models"
	"github.com/stretchr/testify/assert"
)

// TestDefaultPrinter checks that the DefaultPrinter properly controls output from the package-level
// Warnf/Printf/Debugf functions.
func TestDefaultPrinter(t *testing.T) {
	old := DefaultPrinter
	defer func() {
		DefaultPrinter = old
	}()

	output := &bytes.Buffer{}
	DefaultPrinter = &ConsolePrinter{
		Writer:  output,
		Verbose: true,
	}

	Warnf("warn\n")
	Printf("output\n")
	Debugf("debugging\n")
	assert.Equal(t, "WARNING: warn\noutput\ndebugging\n", output.String())
}

func TestVerbose(t *testing.T) {
	output := &bytes.Buffer{}
	p := ConsolePrinter{
		Writer:  output,
		Verbose: false,
	}

	// Test that verbose output is suppressed.
	p.Warnf("a dire warning!\n")
	p.Printf("output\n")
	p.Debugf("debugging\n")
	assert.Equal(t, "WARNING: a dire warning!\noutput\n", output.String())

	// Test that Verbose output can be dynamically enabled.
	p.Verbose = true
	p.Debugf("more debugging\n")
	assert.Equal(t, "WARNING: a dire warning!\noutput\nmore debugging\n", output.String())
}

// setSkinnyReport sets SkinnyReport for the duration of a test.
func setSkinnyReport(t *testing.T, v bool) {
	t.Helper()
	old := SkinnyReport
	SkinnyReport = v
	t.Cleanup(func() { SkinnyReport = old })
}

// useDefaultPrinter points DefaultPrinter at a buffer for the duration of a test.
func useDefaultPrinter(t *testing.T) *bytes.Buffer {
	t.Helper()
	old := DefaultPrinter
	output := &bytes.Buffer{}
	DefaultPrinter = &ConsolePrinter{Writer: output}
	t.Cleanup(func() { DefaultPrinter = old })
	return output
}

func TestPackagePrintfIf(t *testing.T) {
	output := useDefaultPrinter(t)

	PrintfIf(false, "hidden %d\n", 1)
	assert.Empty(t, output.String())

	PrintfIf(true, "shown %d\n", 2)
	assert.Equal(t, "shown 2\n", output.String())
}

// TestPackagePrintln checks that every line passed to Println reaches the
// writer and that the output ends with a newline.
func TestPackagePrintln(t *testing.T) {
	output := useDefaultPrinter(t)

	Println("first", "second")
	got := output.String()
	assert.Contains(t, got, "first")
	assert.Contains(t, got, "second")
	assert.True(t, strings.HasSuffix(got, "\n"))
}

func TestErrorf(t *testing.T) {
	output := &bytes.Buffer{}
	p := ConsolePrinter{Writer: output}

	p.Errorf("bad %s\n", "thing")
	assert.Equal(t, "ERROR: bad thing\n", output.String())
}

func TestStartDomain(t *testing.T) {
	output := &bytes.Buffer{}
	p := ConsolePrinter{Writer: output}

	p.StartDomain(&models.DomainConfig{DisplayName: "example.com!inside"})
	assert.Equal(t, "******************** Domain: example.com!inside\n", output.String())
}

// TestPrintCorrectionAndReport checks that corrections are numbered from 1
// and that reports are distinguished from mutating corrections.
func TestPrintCorrectionAndReport(t *testing.T) {
	output := &bytes.Buffer{}
	p := ConsolePrinter{Writer: output}

	p.PrintCorrection(0, &models.Correction{Msg: "CREATE A www 192.0.2.1"})
	p.PrintReport(2, &models.Correction{Msg: "zone is fine"})
	assert.Equal(t, "#1: CREATE A www 192.0.2.1\nINFO#3: zone is fine\n", output.String())
}

func TestEndCorrection(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want string
	}{
		{name: "success", err: nil, want: "SUCCESS!\n"},
		{name: "failure", err: errors.New("boom"), want: "FAILURE! boom\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			output := &bytes.Buffer{}
			p := ConsolePrinter{Writer: output}
			p.EndCorrection(tt.err)
			assert.Equal(t, tt.want, output.String())
		})
	}
}

func TestPromptToRun(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  bool
	}{
		{name: "lowercase y", input: "y\n", want: true},
		{name: "uppercase Y", input: "Y\n", want: true},
		{name: "surrounding whitespace", input: "  y \n", want: true},
		{name: "n", input: "n\n", want: false},
		{name: "yes is not y", input: "yes\n", want: false},
		{name: "empty line", input: "\n", want: false},
		{name: "y without newline", input: "y", want: false},
		{name: "EOF", input: "", want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			output := &bytes.Buffer{}
			p := ConsolePrinter{
				Reader: bufio.NewReader(strings.NewReader(tt.input)),
				Writer: output,
			}
			assert.Equal(t, tt.want, p.PromptToRun())
			assert.Equal(t, !tt.want, strings.Contains(output.String(), "Skipping"))
		})
	}
}

// TestStartProviderAndRegistrar checks that the provider and registrar
// banners are only printed when SkinnyReport is off.
func TestStartProviderAndRegistrar(t *testing.T) {
	tests := []struct {
		name   string
		skinny bool
		skip   bool
		want   string
	}{
		{name: "skinny", skinny: true, skip: false, want: ""},
		{name: "skinny skipping", skinny: true, skip: true, want: ""},
		{
			name: "full", skinny: false, skip: false,
			want: "----- DNS Provider: dnsp...\n----- Registrar: reg...\n",
		},
		{
			name: "full skipping", skinny: false, skip: true,
			want: "----- DNS Provider: dnsp... (skipping)\n----- Registrar: reg... (skipping)\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setSkinnyReport(t, tt.skinny)
			output := &bytes.Buffer{}
			p := ConsolePrinter{Writer: output}
			p.StartDNSProvider("dnsp", tt.skip)
			p.StartRegistrar("reg", tt.skip)
			assert.Equal(t, tt.want, output.String())
		})
	}
}

// TestEndProvider covers both EndProvider and EndProvider2, which share the
// correction-count reporting rules.
func TestEndProvider(t *testing.T) {
	tests := []struct {
		name   string
		skinny bool
		n      int
		want   string
	}{
		{name: "skinny zero is silent", skinny: true, n: 0, want: ""},
		{name: "full zero", skinny: false, n: 0, want: "0 corrections (prov)\n"},
		{name: "singular", skinny: true, n: 1, want: "1 correction (prov)\n"},
		{name: "plural", skinny: true, n: 3, want: "3 corrections (prov)\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setSkinnyReport(t, tt.skinny)

			output := &bytes.Buffer{}
			p := ConsolePrinter{Writer: output}
			p.EndProvider("prov", tt.n, nil)
			assert.Equal(t, tt.want, output.String(), "EndProvider")

			output.Reset()
			p.EndProvider2("prov", tt.n)
			assert.Equal(t, tt.want, output.String(), "EndProvider2")
		})
	}
}

// TestEndProviderError checks that an error is reported even when
// SkinnyReport would otherwise suppress a zero-correction summary.
func TestEndProviderError(t *testing.T) {
	setSkinnyReport(t, true)

	output := &bytes.Buffer{}
	p := ConsolePrinter{Writer: output}
	p.EndProvider("prov", 0, errors.New("boom"))
	got := output.String()
	assert.Contains(t, got, "ERROR")
	assert.Contains(t, got, "prov")
	assert.NotContains(t, got, "correction (")
}

// TestConsolePrinterIsCLI ensures ConsolePrinter keeps satisfying the CLI
// interface that commands/ depends on.
func TestConsolePrinterIsCLI(t *testing.T) {
	var _ CLI = ConsolePrinter{}
}
