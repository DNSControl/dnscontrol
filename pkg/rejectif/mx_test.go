package rejectif

import (
	"testing"

	dnsv2 "codeberg.org/miekg/dns"
	"github.com/DNSControl/dnscontrol/v5/models"
)

func TestMxNull(t *testing.T) {
	dc := models.MustNewDomainConfig("example.com")

	tests := []struct {
		name    string
		target  string
		wantErr bool
	}{
		{name: "null MX", target: ".", wantErr: true},
		{name: "regular MX", target: "mail.example.com.", wantErr: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rc := dc.MustNewRecordConfig("@", 300, dnsv2.TypeMX, 10, tt.target)
			if err := MxNull(rc); (err != nil) != tt.wantErr {
				t.Errorf("MxNull(target=%q) error = %v, wantErr %v", tt.target, err, tt.wantErr)
			}
		})
	}
}
