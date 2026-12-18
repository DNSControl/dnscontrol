package rejectif

import (
	"testing"

	dnsv2 "codeberg.org/miekg/dns"
	dnsrdatav2 "codeberg.org/miekg/dns/rdata"
	"github.com/DNSControl/dnscontrol/v5/models"
)

func TestCaaValidators(t *testing.T) {
	dc := models.MustNewDomainConfig("example.com")

	newCAA := func(flag uint8, tag, value string) *models.RecordConfig {
		return dc.MustNewRecordConfig("@", 300, dnsv2.TypeCAA, flag, tag, value)
	}

	// The maker rejects unknown tags, so an empty tag can only be built by
	// setting the RDATA directly.
	newCAAEmptyTag := func(value string) *models.RecordConfig {
		rc := newCAA(0, "issue", value)
		rc.SetRDATA(dnsrdatav2.CAA{Flag: 0, Tag: "", Value: value})
		return rc
	}

	tests := []struct {
		name    string
		rc      *models.RecordConfig
		check   func(*models.RecordConfig) error
		wantErr bool
	}{
		{name: "CaaFlagIsNonZero: zero flag passes", rc: newCAA(0, "issue", "letsencrypt.org"), check: CaaFlagIsNonZero, wantErr: false},
		{name: "CaaFlagIsNonZero: non-zero flag fails", rc: newCAA(128, "issue", "letsencrypt.org"), check: CaaFlagIsNonZero, wantErr: true},
		{name: "CaaTargetContainsWhitespace: no whitespace passes", rc: newCAA(0, "issue", "letsencrypt.org"), check: CaaTargetContainsWhitespace, wantErr: false},
		{name: "CaaTargetContainsWhitespace: space fails", rc: newCAA(0, "issue", "two words"), check: CaaTargetContainsWhitespace, wantErr: true},
		{name: "CaaTargetContainsWhitespace: tab fails", rc: newCAA(0, "issue", "two\twords"), check: CaaTargetContainsWhitespace, wantErr: true},
		{name: "CaaTargetContainsWhitespace: newline fails", rc: newCAA(0, "issue", "two\nwords"), check: CaaTargetContainsWhitespace, wantErr: true},
		{name: "CaaHasEmptyTag: non-empty tag passes", rc: newCAA(0, "issue", "letsencrypt.org"), check: CaaHasEmptyTag, wantErr: false},
		{name: "CaaHasEmptyTag: empty tag fails", rc: newCAAEmptyTag("letsencrypt.org"), check: CaaHasEmptyTag, wantErr: true},
		{name: "CaaHasEmptyTarget: non-empty target passes", rc: newCAA(0, "issue", "letsencrypt.org"), check: CaaHasEmptyTarget, wantErr: false},
		{name: "CaaHasEmptyTarget: empty target fails", rc: newCAA(0, "issue", ""), check: CaaHasEmptyTarget, wantErr: true},
		{name: "CaaTargetHasSemicolon: no semicolon passes", rc: newCAA(0, "iodef", "mailto:admin@example.com"), check: CaaTargetHasSemicolon, wantErr: false},
		{name: "CaaTargetHasSemicolon: semicolon fails", rc: newCAA(0, "iodef", "mailto:admin@example.com;extra"), check: CaaTargetHasSemicolon, wantErr: true},
		{name: "CaaTargetHasSemicolon: non-CAA record passes", rc: dc.MustNewRecordConfig("@", 300, dnsv2.TypeTXT, "semi;colon"), check: CaaTargetHasSemicolon, wantErr: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.check(tt.rc); (err != nil) != tt.wantErr {
				t.Errorf("%s: error = %v, wantErr %v", tt.name, err, tt.wantErr)
			}
		})
	}
}
