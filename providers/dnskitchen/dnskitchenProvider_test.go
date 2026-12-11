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
