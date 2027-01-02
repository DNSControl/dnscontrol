package normalize

import (
	"testing"

	"github.com/DNSControl/dnscontrol/v5/models"
)

func TestCheckZoneGroups(t *testing.T) {
	tests := []struct {
		name     string
		groups   []string
		wantErrs int
	}{
		{"none", nil, 0},
		{"valid", []string{"primary", "eu"}, 0},
		{"reserved", []string{"all"}, 1},
		{"bad char", []string{"a,b", "ok"}, 1},
		{"duplicate", []string{"eu", "eu"}, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dc := models.MustNewDomainConfig("example.com")
			dc.ZoneGroups = tt.groups
			if errs := checkZoneGroups(dc); len(errs) != tt.wantErrs {
				t.Errorf("checkZoneGroups(%q) = %v, want %d errors", tt.groups, errs, tt.wantErrs)
			}
		})
	}
}
