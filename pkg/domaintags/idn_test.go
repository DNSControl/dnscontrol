package domaintags_test

import (
	"testing"

	"github.com/DNSControl/dnscontrol/v5/pkg/domaintags"
)

func TestEfficientToASCII(t *testing.T) {
	tests := []struct {
		name string // description of this test case
		// Named input parameters for target function.
		iname string
		want  string
	}{
		{name: "simple", iname: `foo`, want: `foo`},
		{name: "case", iname: `SIMPLE`, want: `simple`},
		{name: "mixed", iname: `SIMекамплеPLE`, want: `xn--simple-5nf3bb2cml3b`},
		{name: "uppercase unicode", iname: `ДОМЕН.рф`, want: `xn--d1acufc.xn--p1ai`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := domaintags.EfficientToASCII(tt.iname)
			if got != tt.want {
				t.Errorf("EfficientToASCII(%q) = %q, want %q", tt.iname, got, tt.want)
			}
		})
	}
}

func TestToASCIILower(t *testing.T) {
	tests := []struct {
		in, want string
		wantErr  bool
	}{
		// ASCII: lowercased only.
		{"example.com", "example.com", false},
		{"EXAMPLE.Com", "example.com", false},
		{"XN--D1A.com", "xn--d1a.com", false},
		{"_dmarc.Example.com", "_dmarc.example.com", false},
		{"*.example.com", "*.example.com", false},
		{"-foo.ab--cd.com", "-foo.ab--cd.com", false}, // Legal in DNS; UTS #46 would reject.
		{"@", "@", false},
		{"foo.", "foo.", false},
		{"", "", false},
		{"xn--zz.com", "", true}, // Invalid punycode.

		// Non-ASCII: mapped before conversion.
		{"д.com", "xn--d1a.com", false},
		{"Д.COM", "xn--d1a.com", false}, // Uppercase Cyrillic (was xn--g0a.com).
		{"ДОМЕН.РФ", "xn--d1acufc.xn--p1ai", false},
		{"ΣΑΣ.gr", "xn--mxa9ab.gr", false},
		{"ｅｘａｍｐｌｅ.com", "example.com", false}, // Fullwidth.
		{"a\u0301.com", "xn--1ca.com", false}, // Decomposed á is composed (NFC).
		{"straße.de", "xn--strae-oqa.de", false},
		{"*.Д.com", "*.xn--d1a.com", false},
		{"_dmarc.Д.com", "_dmarc.xn--d1a.com", false},
		{"ab--cd.Д.com", "ab--cd.xn--d1a.com", false}, // ASCII labels keep the ASCII rules.
		{"\u200d.com", "", true},                      // Zero-width joiner: invalid.
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			got, err := domaintags.ToASCIILower(tt.in)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ToASCIILower(%q) error = %v, wantErr %v", tt.in, err, tt.wantErr)
			}
			if !tt.wantErr && got != tt.want {
				t.Errorf("ToASCIILower(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}
