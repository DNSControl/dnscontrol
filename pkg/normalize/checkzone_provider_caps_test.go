package normalize

import (
	"testing"

	"github.com/DNSControl/dnscontrol/v5/models"
	"github.com/DNSControl/dnscontrol/v5/pkg/providers"
)

const (
	providerAutoDNSSEC       = "CAPS_AUTODNSSEC"
	providerNoAutoDNSSEC     = "CAPS_NO_AUTODNSSEC"
	providerUnimplAutoDNSSEC = "CAPS_UNIMPL_AUTODNSSEC"
)

func init() {
	for name, def := range map[string]providers.Definition{
		providerAutoDNSSEC:       {FriendlyName: providerAutoDNSSEC, CanAutoDNSSEC: providers.Can()},
		providerNoAutoDNSSEC:     {FriendlyName: providerNoAutoDNSSEC},
		providerUnimplAutoDNSSEC: {FriendlyName: providerUnimplAutoDNSSEC, CanAutoDNSSEC: providers.Unimplemented()},
	} {
		providers.Register[*validationProvider](name, def)
	}
}

func TestCheckProviderCapabilities(t *testing.T) {
	if err := providers.Finalize(); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name       string
		autoDNSSEC string
		pTypes     []string
		wantErr    bool
	}{
		{"not used", "", []string{providerNoAutoDNSSEC}, false},
		{"supported", "on", []string{providerAutoDNSSEC}, false},
		{"not supported", "on", []string{providerNoAutoDNSSEC}, true},
		{"unimplemented", "on", []string{providerUnimplAutoDNSSEC}, true},
		{"off still needs support", "off", []string{providerNoAutoDNSSEC}, true},
		{"one of two providers lacks support", "on", []string{providerAutoDNSSEC, providerNoAutoDNSSEC}, true},
		{"unknown provider type", "on", []string{"CAPS_NOT_REGISTERED"}, true},
		{"provider type not yet known", "on", []string{"-"}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dc := models.MustNewDomainConfig("example.com")
			dc.AutoDNSSEC = tt.autoDNSSEC
			for i, p := range tt.pTypes {
				dc.DNSProviderInstances = append(dc.DNSProviderInstances, &models.DNSProviderInstance{
					Name:         p + string(rune('0'+i)),
					ProviderType: p,
				})
			}

			err := checkProviderCapabilities(dc)
			if (err != nil) != tt.wantErr {
				t.Errorf("checkProviderCapabilities() err = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}
