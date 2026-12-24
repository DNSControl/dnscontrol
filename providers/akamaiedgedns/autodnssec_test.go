package akamaiedgedns

import (
	"context"
	"reflect"
	"testing"

	"github.com/DNSControl/dnscontrol/v5/models"
	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/dns"
)

// fakeZoneClient answers GetZone and records the DNSSEC state sent by UpdateZone.
type fakeZoneClient struct {
	dns.DNS
	signed bool
	sent   []bool
}

func (c *fakeZoneClient) GetZone(_ context.Context, r dns.GetZoneRequest) (*dns.GetZoneResponse, error) {
	return &dns.GetZoneResponse{Zone: r.Zone, Type: "PRIMARY", SignAndServe: c.signed}, nil
}

func (c *fakeZoneClient) UpdateZone(_ context.Context, r dns.UpdateZoneRequest) error {
	c.sent = append(c.sent, r.CreateZone.SignAndServe)
	return nil
}

func TestAutoDNSSECCorrections(t *testing.T) {
	tests := []struct {
		name       string
		signed     bool
		autoDNSSEC string
		wantMsgs   []string
		wantSent   []bool
	}{
		{"signed, not set", true, "", nil, nil},
		{"signed, on", true, "on", nil, nil},
		{"signed, off", true, "off", []string{"Disable AutoDnsSec\n"}, []bool{false}},
		{"unsigned, not set", false, "", nil, nil},
		{"unsigned, on", false, "on", []string{"Enable AutoDnsSec\n"}, []bool{true}},
		{"unsigned, off", false, "off", nil, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := &fakeZoneClient{signed: tt.signed}
			p := &edgeDNSProvider{client: client}
			dc := models.MustNewDomainConfig("example.com")
			dc.AutoDNSSEC = tt.autoDNSSEC

			corrections, _, err := p.GetZoneRecordsCorrections(dc, nil)
			if err != nil {
				t.Fatal(err)
			}

			var msgs []string
			for _, c := range corrections {
				msgs = append(msgs, c.Msg)
				if err := c.F(); err != nil {
					t.Fatal(err)
				}
			}
			if !reflect.DeepEqual(msgs, tt.wantMsgs) {
				t.Errorf("corrections = %q, want %q", msgs, tt.wantMsgs)
			}
			if !reflect.DeepEqual(client.sent, tt.wantSent) {
				t.Errorf("SignAndServe sent = %v, want %v", client.sent, tt.wantSent)
			}
		})
	}
}
