package commands

import (
	"encoding/json"
	"maps"
	"os"
	"strings"
	"testing"

	"github.com/DNSControl/dnscontrol/v5/models"
	"github.com/DNSControl/dnscontrol/v5/pkg/js"
	"github.com/DNSControl/dnscontrol/v5/pkg/providers"
)

const getZonesR53TestType = "TEST_GET_ZONES_R53"

// getZonesR53TestProvider has a zone with weighted records, with the metadata
// that ROUTE53 gives them.
type getZonesR53TestProvider struct {
	syntaxTestProvider
}

func init() {
	providers.Register[*getZonesR53TestProvider](getZonesR53TestType, providers.Definition{FriendlyName: "Get-zones Route 53 test"})
}

func (*getZonesR53TestProvider) Initialize(map[string]string, json.RawMessage, *providers.CreateOptions) error {
	return nil
}

func (*getZonesR53TestProvider) GetZoneRecords(dc *models.DomainConfig) (models.Records, error) {
	var records models.Records
	for _, r := range []struct {
		label, rtype string
		args         []any
		meta         map[string]string
	}{
		{"www", "A", []any{"192.0.2.1"}, map[string]string{"r53_weight": "70", "r53_set_identifier": "east", "r53_health_check_id": "hc-1"}},
		{"www", "A", []any{"192.0.2.2"}, map[string]string{"r53_weight": "0", "r53_set_identifier": `west "2"`}},
		{"caa", "CAA", []any{0, "issue", "ca.example.net"}, map[string]string{"r53_weight": "10", "r53_set_identifier": "caa"}},
		{"alias", "R53_ALIAS", []any{"A", "lb.example.net.", "false", "Z1"}, map[string]string{"r53_weight": "20", "r53_set_identifier": "alias"}},
		{"plain", "A", []any{"192.0.2.3"}, nil},
	} {
		rc, err := dc.NewRecordConfig(r.label, 300, r.rtype, r.args...)
		if err != nil {
			return nil, err
		}
		rc.Metadata = r.meta
		records = append(records, rc)
	}
	return records, nil
}

func getZonesR53(t *testing.T, format string) string {
	t.Helper()
	dir := t.TempDir()
	credsFile := dir + "/creds.json"
	if err := os.WriteFile(credsFile, []byte(`{"account":{"TYPE":"`+getZonesR53TestType+`"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	outputFile := dir + "/zone"
	if err := GetZone(GetZoneArgs{
		ZoneNames:    []string{"example.com"},
		OutputFormat: format,
		OutputFile:   outputFile,
		CredName:     "account",
		CredsFile:    credsFile,
	}); err != nil {
		t.Fatal(err)
	}
	out, err := os.ReadFile(outputFile)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

// The generated file must give each record the routing metadata of the zone.
func TestGetZonesR53Weighted(t *testing.T) {
	want, err := (&getZonesR53TestProvider{}).GetZoneRecords(&models.DomainConfig{Name: "example.com"})
	if err != nil {
		t.Fatal(err)
	}
	wantMeta := map[string]map[string]string{}
	for _, rc := range want {
		wantMeta[rc.Name+" "+rc.GetRDATA().String()] = rc.Metadata
	}

	for _, format := range []string{"js", "djs"} {
		t.Run(format, func(t *testing.T) {
			script := getZonesR53(t, format)
			conf, err := js.ExecuteJavascriptString([]byte(script), false, nil)
			if err != nil {
				t.Fatalf("generated file does not parse: %v\n%s", err, script)
			}
			records := conf.Domains[0].Records
			if len(records) != len(want) {
				t.Fatalf("got %d records, want %d:\n%s", len(records), len(want), script)
			}
			for _, rc := range records {
				got := map[string]string{}
				for key, value := range rc.Metadata {
					if strings.HasPrefix(key, "r53_") {
						got[key] = value
					}
				}
				key := rc.Name + " " + rc.GetRDATA().String()
				if !maps.Equal(got, wantMeta[key]) {
					t.Errorf("%s: got metadata %v, want %v", key, got, wantMeta[key])
				}
			}
		})
	}

	t.Run("tsv", func(t *testing.T) {
		out := getZonesR53(t, "tsv")
		for _, want := range []string{
			"192.0.2.1\tr53_weight=70,r53_set_identifier=east,r53_health_check_id=hc-1\n",
			"192.0.2.3\n",
		} {
			if !strings.Contains(out, want) {
				t.Errorf("output does not contain %q:\n%s", want, out)
			}
		}
	})
}
