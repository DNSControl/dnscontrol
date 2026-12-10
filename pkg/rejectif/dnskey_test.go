package rejectif

import (
	"testing"

	dnsv2 "codeberg.org/miekg/dns"
	"github.com/DNSControl/dnscontrol/v5/models"
)

func TestDnskeyNotAtApex(t *testing.T) {
	dc := models.MustNewDomainConfig("example.com")

	tests := []struct {
		name    string
		label   string
		wantErr bool
	}{
		{name: "apex as @", label: "@", wantErr: false},
		{name: "apex as empty string", label: "", wantErr: false},
		{name: "subname", label: "key1", wantErr: true},
		{name: "deep subname", label: "a.b.c", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rc := dc.MustNewRecordConfig(tt.label, 300, dnsv2.TypeDNSKEY, 257, 3, 13, "dummykey")
			if err := DnskeyNotAtApex(rc); (err != nil) != tt.wantErr {
				t.Errorf("DnskeyNotAtApex(label=%q) error = %v, wantErr %v", tt.label, err, tt.wantErr)
			}
		})
	}
}
