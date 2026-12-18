package rejectif

import (
	"testing"

	dnsv2 "codeberg.org/miekg/dns"
	"github.com/DNSControl/dnscontrol/v5/models"
)

func TestLabelIsWildcard(t *testing.T) {
	dc := models.MustNewDomainConfig("example.com")

	tests := []struct {
		name    string
		label   string
		wantErr bool
	}{
		{name: "wildcard label", label: "*.foo", wantErr: true},
		{name: "bare wildcard", label: "*", wantErr: true},
		{name: "plain label", label: "foo", wantErr: false},
		{name: "apex", label: "@", wantErr: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rc := dc.MustNewRecordConfig(tt.label, 300, dnsv2.TypeA, "192.0.2.1")
			if err := LabelIsWildcard(rc); (err != nil) != tt.wantErr {
				t.Errorf("LabelIsWildcard(label=%q) error = %v, wantErr %v", tt.label, err, tt.wantErr)
			}
		})
	}
}

func TestLabelNotApex(t *testing.T) {
	dc := models.MustNewDomainConfig("example.com")

	tests := []struct {
		name    string
		label   string
		wantErr bool
	}{
		{name: "apex", label: "@", wantErr: false},
		{name: "subname", label: "foo", wantErr: true},
		{name: "deep subname", label: "a.b.c", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rc := dc.MustNewRecordConfig(tt.label, 300, dnsv2.TypeA, "192.0.2.1")
			if err := LabelNotApex(rc); (err != nil) != tt.wantErr {
				t.Errorf("LabelNotApex(label=%q) error = %v, wantErr %v", tt.label, err, tt.wantErr)
			}
		})
	}
}
