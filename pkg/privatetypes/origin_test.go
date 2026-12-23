package privatetypes

import (
	"testing"

	"github.com/DNSControl/dnscontrol/v5/pkg/mustbe"
)

func TestParseOriginTargetHost(t *testing.T) {
	tests := []struct {
		origin, target, want string
	}{
		{"example.com.", "www", "www.example.com."},
		{"example.com.", "@", "example.com."},
		{"example.com.", "target.example.net.", "target.example.net."},
		{".", "target.example.net", "target.example.net."},
		{".", "target.example.net.", "target.example.net."},
	}
	for _, tt := range tests {
		origin, isEnabled := parseOrigin(tt.origin)
		got, err := mustbe.TargetHost(origin, isEnabled, tt.target)
		if err != nil {
			t.Fatalf("TargetHost(%q) with origin %q: %v", tt.target, tt.origin, err)
		}
		if got != tt.want {
			t.Errorf("TargetHost(%q) with origin %q = %q, want %q", tt.target, tt.origin, got, tt.want)
		}
	}
}
