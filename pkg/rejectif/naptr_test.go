package rejectif

import (
	"testing"

	dnsv2 "codeberg.org/miekg/dns"
	dnsrdatav2 "codeberg.org/miekg/dns/rdata"
	"github.com/DNSControl/dnscontrol/v5/models"
)

func TestNaptrHasEmptyTarget(t *testing.T) {
	dc := models.MustNewDomainConfig("example.com")

	newNAPTR := func(replacement string) *models.RecordConfig {
		return dc.MustNewRecordConfig("@", 300, dnsv2.TypeNAPTR,
			100, 10, "U", "E2U+sip", "!^.*$!sip:info@example.com!", replacement)
	}

	// The maker normalizes an empty replacement to ".", so the empty case can
	// only be built by setting the RDATA directly.
	rcEmpty := newNAPTR("example")
	rcEmpty.SetRDATA(dnsrdatav2.NAPTR{
		Order:       100,
		Preference:  10,
		Flags:       "U",
		Service:     "E2U+sip",
		Regexp:      "!^.*$!sip:info@example.com!",
		Replacement: "",
	})

	tests := []struct {
		name    string
		rc      *models.RecordConfig
		wantErr bool
	}{
		{name: "replacement target", rc: newNAPTR("example"), wantErr: false},
		{name: "root replacement", rc: newNAPTR("."), wantErr: false},
		{name: "empty replacement", rc: rcEmpty, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := NaptrHasEmptyTarget(tt.rc); (err != nil) != tt.wantErr {
				t.Errorf("NaptrHasEmptyTarget() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}
