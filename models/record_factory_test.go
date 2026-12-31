package models

import (
	"slices"
	"strings"
	"testing"

	dnsv2 "codeberg.org/miekg/dns"
)

// TestNewRecordConfigTXTStrings checks the ways a TXT record's text can be
// given to NewRecordConfig.
func TestNewRecordConfigTXTStrings(t *testing.T) {
	long := strings.Repeat("x", 300)
	tests := []struct {
		name string
		arg  any
		want []string
	}{
		{"string", "v=spf1 -all", []string{"v=spf1 -all"}},
		{"long string is cut at 255", long, []string{long[:255], long[255:]}},
		// Like SetTargetTXTs: the strings are joined, then cut at 255.
		{"[]string is joined", []string{"v=spf1 ip4:192.0.2.0/24", " -all"}, []string{"v=spf1 ip4:192.0.2.0/24 -all"}},
		{"[]string is recut at 255", []string{long[:200], long[200:]}, []string{long[:255], long[255:]}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dc := MustNewDomainConfig("example.com")
			rec, err := dc.NewRecordConfig("_spf1", 300, dnsv2.TypeTXT, tt.arg)
			if err != nil {
				t.Fatal(err)
			}
			if got := rec.GetTargetTXTSegmented(); !slices.Equal(got, tt.want) {
				t.Errorf("strings = %q, want %q", got, tt.want)
			}
		})
	}
}
