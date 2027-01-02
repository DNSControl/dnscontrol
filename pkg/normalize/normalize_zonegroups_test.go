package normalize

import (
	"slices"
	"testing"

	"github.com/DNSControl/dnscontrol/v5/models"
)

func TestNormalizeZoneGroups(t *testing.T) {
	tests := []struct {
		name     string
		groups   []string
		want     []string
		wantErrs int
	}{
		{"nil", nil, nil, 0},
		{"valid", []string{"primary", "eu"}, []string{"primary", "eu"}, 0},
		{"duplicates removed", []string{"eu", "primary", "eu"}, []string{"eu", "primary"}, 0},
		{"case-sensitive", []string{"eu", "EU"}, []string{"eu", "EU"}, 0},
		{"reserved", []string{"all", "eu"}, []string{"eu"}, 1},
		{"bad chars", []string{"a,b", "ok", "!x"}, []string{"ok"}, 2},
		{"empty name", []string{""}, []string{}, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dc := models.MustNewDomainConfig("example.com")
			dc.ZoneGroups = tt.groups
			errs := normalizeZoneGroups(dc)
			if len(errs) != tt.wantErrs {
				t.Errorf("normalizeZoneGroups(%q) errors = %v, want %d", tt.groups, errs, tt.wantErrs)
			}
			if !slices.Equal(dc.ZoneGroups, tt.want) {
				t.Errorf("normalizeZoneGroups(%q) groups = %q, want %q", tt.groups, dc.ZoneGroups, tt.want)
			}
		})
	}
}
