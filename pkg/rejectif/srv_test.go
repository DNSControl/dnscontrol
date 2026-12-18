package rejectif

import (
	"testing"

	dnsv2 "codeberg.org/miekg/dns"
	"github.com/DNSControl/dnscontrol/v5/models"
)

func TestSrvValidators(t *testing.T) {
	dc := models.MustNewDomainConfig("example.com")

	newSRV := func(port uint16, target string) *models.RecordConfig {
		return dc.MustNewRecordConfig("sip", 300, dnsv2.TypeSRV, 10, 20, port, target)
	}

	tests := []struct {
		name    string
		rc      *models.RecordConfig
		check   func(*models.RecordConfig) error
		wantErr bool
	}{
		{name: "SrvHasNullTarget: dot target", rc: newSRV(5060, "."), check: SrvHasNullTarget, wantErr: true},
		{name: "SrvHasNullTarget: regular target", rc: newSRV(5060, "sip.example.com."), check: SrvHasNullTarget, wantErr: false},
		{name: "SrvHasEmptyTarget: empty target", rc: newSRV(5060, ""), check: SrvHasEmptyTarget, wantErr: true},
		{name: "SrvHasEmptyTarget: regular target", rc: newSRV(5060, "sip.example.com."), check: SrvHasEmptyTarget, wantErr: false},
		{name: "SrvHasZeroPort: zero port", rc: newSRV(0, "sip.example.com."), check: SrvHasZeroPort, wantErr: true},
		{name: "SrvHasZeroPort: nonzero port", rc: newSRV(5060, "sip.example.com."), check: SrvHasZeroPort, wantErr: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.check(tt.rc); (err != nil) != tt.wantErr {
				t.Errorf("%s: error = %v, wantErr %v", tt.name, err, tt.wantErr)
			}
		})
	}
}
