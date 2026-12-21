package dnskitchen

import (
	"testing"

	"github.com/DNSControl/dnscontrol/v5/models"
)

func TestToRCNames(t *testing.T) {
	dc := models.MustNewDomainConfig("example.com")
	tests := []struct {
		name      string
		wantLabel string
		wantFQDN  string
	}{
		{"@", "@", "example.com"},
		{"", "@", "example.com"},
		{"www", "www", "www.example.com"},
		{"WWW", "www", "www.example.com"},
		{"a.b", "a.b", "a.b.example.com"},
		{"example.com.", "@", "example.com"},
		{"www.example.com.", "www", "www.example.com"},
		{"WWW.Example.COM.", "www", "www.example.com"},
	}
	for _, tt := range tests {
		t.Run("name="+tt.name, func(t *testing.T) {
			rc, err := toRC(dc, apiRecord{ID: "1", Name: tt.name, TTL: 300, Type: "A", Data: "192.0.2.1"})
			if err != nil {
				t.Fatalf("toRC(%q): %v", tt.name, err)
			}
			if got := rc.GetLabel(); got != tt.wantLabel {
				t.Errorf("toRC(%q) label = %q, want %q", tt.name, got, tt.wantLabel)
			}
			if got := rc.GetLabelFQDN(); got != tt.wantFQDN {
				t.Errorf("toRC(%q) FQDN = %q, want %q", tt.name, got, tt.wantFQDN)
			}
		})
	}
}

func TestALIASAndRPRoundTrip(t *testing.T) {
	dc := models.MustNewDomainConfig("example.com")
	tests := []struct {
		name     string
		rtype    string
		data     string
		wantData string
	}{
		{"@", "ALIAS", "target.example.net.", "target.example.net."},
		{"@", "ALIAS", "www", "www.example.com."},
		{"contact", "RP", "user.example.com. info.example.com.", "user.example.com. info.example.com."},
		{"contact", "RP", "user info", "user.example.com. info.example.com."},
	}
	for _, tt := range tests {
		t.Run(tt.rtype+"="+tt.data, func(t *testing.T) {
			rc, err := toRC(dc, apiRecord{ID: "1", Name: tt.name, TTL: 300, Type: tt.rtype, Data: tt.data})
			if err != nil {
				t.Fatalf("toRC(%s %q): %v", tt.rtype, tt.data, err)
			}
			req := toNative(rc)
			if req.Type != tt.rtype {
				t.Errorf("toNative type = %q, want %q", req.Type, tt.rtype)
			}
			if req.Data != tt.wantData {
				t.Errorf("toNative data = %q, want %q", req.Data, tt.wantData)
			}
		})
	}
}
