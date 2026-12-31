package r53meta

import (
	"testing"

	dnsv2 "codeberg.org/miekg/dns"
	"github.com/DNSControl/dnscontrol/v5/models"
	"github.com/DNSControl/dnscontrol/v5/pkg/privatetypes"
)

func TestRoutingMetadata(t *testing.T) {
	for _, tc := range []struct {
		name        string
		meta        map[string]string
		key, weight bool
		scope       string
	}{
		{"nil", nil, false, false, ""},
		{"unrelated", map[string]string{SetIdentifier: "id"}, false, false, ""},
		{"empty weight", map[string]string{Weight: ""}, false, false, ""},
		{"zero weight", map[string]string{Weight: "0"}, false, true, ""},
		{"empty country", map[string]string{GeoCountry: ""}, true, false, ""},
		{"empty continent", map[string]string{GeoContinent: ""}, true, false, ""},
		{"empty subdivision", map[string]string{GeoSubdivision: ""}, true, false, ""},
		{"continent", map[string]string{GeoContinent: "EU"}, true, false, "continent:EU"},
		{"country", map[string]string{GeoCountry: "DE"}, true, false, "country:DE"},
		{"default", map[string]string{GeoCountry: "*"}, true, false, "default"},
		{"subdivision", map[string]string{GeoCountry: "US", GeoSubdivision: "CA"}, true, false, "subdivision:US-CA"},
		{"subdivision only", map[string]string{GeoSubdivision: "CA"}, true, false, "subdivision:-CA"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rc := &models.RecordConfig{Metadata: tc.meta}
			if HasGeolocationKey(rc) != tc.key || HasGeolocation(rc) != (tc.scope != "") || HasWeight(rc) != tc.weight || GeolocationScope(rc) != tc.scope {
				t.Errorf("metadata %v: key=%t geo=%t weight=%t scope=%q", tc.meta, HasGeolocationKey(rc), HasGeolocation(rc), HasWeight(rc), GeolocationScope(rc))
			}
		})
	}
}

func TestEffectiveType(t *testing.T) {
	dc := models.MustNewDomainConfig("example.com")
	for _, tc := range []struct {
		record *models.RecordConfig
		want   string
	}{
		{dc.MustNewRecordConfig("www", 300, dnsv2.TypeA, "192.0.2.1"), "A"},
		{dc.MustNewRecordConfig("www", 300, privatetypes.TypeR53ALIAS, "CNAME", "target.example.net.", "false", "Z1"), "CNAME"},
		{&models.RecordConfig{Type: "R53_ALIAS"}, "R53_ALIAS"},
	} {
		if got := EffectiveType(tc.record); got != tc.want {
			t.Errorf("EffectiveType(%s) = %q, want %q", tc.record.Type, got, tc.want)
		}
	}
}

func TestAWSLocations(t *testing.T) {
	if len(continents) != 7 || len(usSubdivisions) != 51 {
		t.Errorf("got %d continents and %d US subdivisions, want 7 and 51", len(continents), len(usSubdivisions))
	}
	for _, tc := range []struct {
		name               string
		valid              func(string) bool
		accepted, rejected []string
	}{
		{"continent", IsContinent, []string{"AF", "AN", "AS", "EU", "NA", "OC", "SA"}, []string{"XX", "eu", "", "US"}},
		{"country", IsCountry, []string{"DE", "US", "GB", "JP", "AQ", "XK"}, []string{"UK", "ZZ", "de", "*", "", "BV", "CX", "EH", "HM"}},
		{"US subdivision", IsUSSubdivision, []string{"CA", "DC", "WY"}, []string{"ON", "ZZ", "ca", ""}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, code := range tc.accepted {
				if !tc.valid(code) {
					t.Errorf("rejected %q", code)
				}
			}
			for _, code := range tc.rejected {
				if tc.valid(code) {
					t.Errorf("accepted %q", code)
				}
			}
		})
	}
}
