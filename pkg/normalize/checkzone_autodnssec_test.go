package normalize

import (
	"errors"
	"testing"

	"github.com/DNSControl/dnscontrol/v5/models"
)

func TestCheckAutoDNSSEC(t *testing.T) {
	tests := []struct {
		name         string
		registrar    string
		autoDNSSEC   string
		providers    []string
		wantWarnings int
	}{
		{"off", "REG", "", []string{"DNS"}, 0},
		{"on, provider is the registrar", "REG", "on", []string{"REG"}, 0},
		{"on, provider is not the registrar", "REG", "on", []string{"DNS"}, 1},
		{"on, one warning per other provider", "REG", "on", []string{"REG", "DNS1", "DNS2"}, 2},
		{"off is not checked", "REG", "off", []string{"DNS"}, 0},
		{"registrar none", "none", "on", []string{"DNS"}, 0},
		{"registrar NONE", "NONE", "on", []string{"DNS"}, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dc := models.MustNewDomainConfig("example.com")
			dc.RegistrarName = tt.registrar
			dc.AutoDNSSEC = tt.autoDNSSEC
			dc.DNSProviderNames = map[string]int{}
			for _, p := range tt.providers {
				dc.DNSProviderNames[p] = -1
			}

			errs := checkAutoDNSSEC(dc)
			if len(errs) != tt.wantWarnings {
				t.Fatalf("checkAutoDNSSEC() returned %d errors, want %d: %v", len(errs), tt.wantWarnings, errs)
			}
			for _, err := range errs {
				var ve *ValidationError
				if !errors.As(err, &ve) || ve.Severity != SeverityWarning {
					t.Errorf("expected a warning, got %v", err)
				}
			}
		})
	}
}
