package commands

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/DNSControl/dnscontrol/v5/models"
	"github.com/DNSControl/dnscontrol/v5/pkg/js"
	"github.com/DNSControl/dnscontrol/v5/pkg/providers"
	_ "github.com/DNSControl/dnscontrol/v5/pkg/providers/_all"
	"github.com/google/go-cmp/cmp"
)

func TestFormatTypes(t *testing.T) {
	/*
	  Input:                   Converted to:   Should match contents of:
	  test_data/$DOMAIN.zone   js              test_data/$DOMAIN.zone.js
	  test_data/$DOMAIN.zone   tsv             test_data/$DOMAIN.zone.tsv
	  test_data/$DOMAIN.zone   zone            test_data/$DOMAIN.zone.zone
	*/

	for _, domain := range []string{"simple.com", "example.org", "apex.com", "ds.com", "csync.com"} {
		t.Run(domain+"/js", func(t *testing.T) { testFormat(t, domain, "js") })
		t.Run(domain+"/djs", func(t *testing.T) { testFormat(t, domain, "djs") })
		t.Run(domain+"/tsv", func(t *testing.T) { testFormat(t, domain, "tsv") })
		t.Run(domain+"/zone", func(t *testing.T) { testFormat(t, domain, "zone") })
	}
}

func TestGetZonesWithoutCredentialType(t *testing.T) {
	credsFile := t.TempDir() + "/creds.json"
	if err := os.WriteFile(credsFile, []byte(`{"bind":{"directory":"test_data"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	outputFile := t.TempDir() + "/zone.js"
	if err := GetZone(GetZoneArgs{
		ZoneNames:    []string{"simple.com"},
		OutputFormat: "js",
		OutputFile:   outputFile,
		CredName:     "bind",
		ProviderName: "BIND",
		CredsFile:    credsFile,
	}); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(outputFile)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), `NewDnsProvider("bind", "BIND")`) || !strings.Contains(string(got), "DnsProvider(DSP_IMPORTED)") {
		t.Fatalf("missing legacy fallback for credentials without TYPE:\n%s", got)
	}
}

const getZonesTestType = "TEST_GET_ZONES"

// getZonesTestProvider has a zone with one record, with a Cloudflare comment and tags.
type getZonesTestProvider struct {
	syntaxTestProvider
}

func init() {
	providers.Register[*getZonesTestProvider](getZonesTestType, providers.Definition{FriendlyName: "Get-zones test"})
}

func (*getZonesTestProvider) Initialize(map[string]string, json.RawMessage, *providers.CreateOptions) error {
	return nil
}

func (*getZonesTestProvider) GetZoneRecords(dc *models.DomainConfig) (models.Records, error) {
	rc, err := dc.NewRecordConfig("www", 300, "A", "192.0.2.1")
	if err != nil {
		return nil, err
	}
	rc.Metadata = map[string]string{"cloudflare_comment": "web server", "cloudflare_tags": "env:prod,team:web"}
	return models.Records{rc}, nil
}

// The generated file must be valid JavaScript, with the comments and tags in it.
func TestGetZonesCloudflareCommentsAndTags(t *testing.T) {
	credsFile := t.TempDir() + "/creds.json"
	if err := os.WriteFile(credsFile, []byte(`{"account":{"TYPE":"`+getZonesTestType+`"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, format := range []string{"js", "djs"} {
		t.Run(format, func(t *testing.T) {
			outputFile := t.TempDir() + "/zone.js"
			if err := GetZone(GetZoneArgs{
				ZoneNames:    []string{"example.com"},
				OutputFormat: format,
				OutputFile:   outputFile,
				CredName:     "account",
				CredsFile:    credsFile,
			}); err != nil {
				t.Fatal(err)
			}
			script, err := os.ReadFile(outputFile)
			if err != nil {
				t.Fatal(err)
			}
			conf, err := js.ExecuteJavascriptString(script, false, nil)
			if err != nil {
				t.Fatalf("generated file does not parse: %v\n%s", err, script)
			}
			domain := conf.Domains[0]
			if domain.Metadata["cloudflare_manage_comments"] != "true" || domain.Metadata["cloudflare_manage_tags"] != "true" {
				t.Errorf("comments and tags are not managed: %v", domain.Metadata)
			}
			record := domain.Records[0]
			if record.Metadata["cloudflare_comment"] != "web server" || record.Metadata["cloudflare_tags"] != "env:prod,team:web" {
				t.Errorf("wrong comment or tags: %v", record.Metadata)
			}
		})
	}
}

func testFormat(t *testing.T, domain, format string) {
	t.Helper()

	expectedFilename := fmt.Sprintf("test_data/%s.zone.%s", domain, format)
	outputFiletmpl := fmt.Sprintf("%s.zone.%s.*.txt", domain, format)

	outfile, err := os.CreateTemp(t.TempDir(), outputFiletmpl)
	if err != nil {
		t.Fatalf("gz can't TempFile %q: %v", outputFiletmpl, err)
	}
	if err := outfile.Close(); err != nil {
		t.Fatalf("gz can't close TempFile %q: %v", outfile.Name(), err)
	}

	// Convert test data to the experiment output.
	gzargs := GetZoneArgs{
		ZoneNames:    []string{domain},
		OutputFormat: format,
		OutputFile:   outfile.Name(),
		CredName:     "bind",
		CredsFile:    "test_data/bind-creds.json",
	}

	// Read the zonefile and convert
	err = GetZone(gzargs)
	if err != nil {
		t.Fatalf("can't GetZone: %v", err)
	}

	// Read the actual result:
	got, err := os.ReadFile(outfile.Name())
	if err != nil {
		t.Fatalf("can't read actuals %q: %v", outfile.Name(), err)
	}

	// Read the expected result
	want, err := os.ReadFile(expectedFilename)
	if err != nil {
		t.Fatalf("can't read expected %q: %v", expectedFilename, err)
	}

	if diff := cmp.Diff(string(got), string(want)); diff != "" {
		// If the test fails, output a file showing "got"
		err = os.WriteFile(expectedFilename+".ACTUAL", got, 0o644)
		if err != nil {
			t.Fatalf("can't write actual output: %v", err)
		}
		t.Errorf("testFormat mismatch (-got +want):\n%s", diff)
	}
}

func TestFormatDslEscaping(t *testing.T) {
	dc := &models.DomainConfig{Name: "example.com"}
	hostile := `x"), A("injected", "192.0.2.66`

	tests := []struct {
		name  string
		label string
		rtype string
		args  []any
		// badTarget is set if the target is (correctly) rejected by dnsconfig.js
		// for containing invalid characters.
		badTarget bool
	}{
		{"label", hostile, "A", []any{"192.0.2.1"}, false},
		{"ns", "sub", "NS", []any{hostile + ".example.net."}, true},
		{"apex ns", "@", "NS", []any{"ns1.example.net.\n" + hostile}, false},
		{"caa", "@", "CAA", []any{0, "issue", hostile}, false},
		{"caa critical", "@", "CAA", []any{128, "issue", hostile}, false},
		{"https", "svc", "HTTPS", []any{1, ".", "alpn=h2,h3 port=8443 ipv4hint=192.0.2.1,192.0.2.2"}, false},
		{"svcb", "svc", "SVCB", []any{1, "svc.example.net.", "alpn=h2 no-default-alpn"}, false},
		{"svcb alias", "svc", "SVCB", []any{0, "pool.example.net.", ""}, false},
		{"dnskey", "key", "DNSKEY", []any{257, 3, 13, "AABBCCDD"}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rc, err := dc.NewRecordConfig(tt.label, 300, tt.rtype, tt.args...)
			if err != nil {
				t.Fatalf("NewRecordConfig: %v", err)
			}
			line := formatDsl(rc, 300)
			script := fmt.Sprintf("D(\"example.com\", NewRegistrar(\"none\"), DnsProvider(NewDnsProvider(\"none\")),\n%s\n);\n", line)
			conf, err := js.ExecuteJavascriptString([]byte(script), false, nil)
			if tt.badTarget {
				// The error must quote the whole hostile string as a single
				// target, proving it was not split into injected code.
				want := fmt.Sprintf("target (%s.example.net.) includes invalid char", strings.ToLower(hostile))
				if err == nil || !strings.Contains(err.Error(), want) {
					t.Fatalf("got err=%v, want it to contain %q\n%s", err, want, line)
				}
				return
			}
			if err != nil {
				t.Fatalf("generated line does not parse: %v\n%s", err, line)
			}
			records := conf.Domains[0].Records
			if strings.HasPrefix(line, "//") {
				if len(records) != 0 {
					t.Fatalf("commented-out line produced %d records:\n%s", len(records), line)
				}
				return
			}
			if len(records) != 1 {
				t.Fatalf("got %d records, want 1:\n%s", len(records), line)
			}
			if got, want := records[0].GetRDATA().String(), rc.GetRDATA().String(); got != want {
				t.Errorf("RDATA = %q, want %q", got, want)
			}
		})
	}
}
