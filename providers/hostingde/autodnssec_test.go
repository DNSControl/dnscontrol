package hostingde

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path"
	"reflect"
	"testing"

	"github.com/DNSControl/dnscontrol/v5/models"
)

func TestAutoDNSSECCorrections(t *testing.T) {
	const key = `{"keyData":{"flags":257,"protocol":3,"algorithm":8,"publicKey":"AwEAAQ=="},"keyTag":1}`

	tests := []struct {
		name       string
		mode       string
		autoDNSSEC string
		addRecord  bool
		// The calls that change something, with the DNSSEC mode of a zoneUpdate.
		want []string
	}{
		{"signed, not set", "automatic", "", false, nil},
		{"signed, not set, new record", "automatic", "", true, []string{"zoneUpdate automatic"}},
		{"signed, on", "automatic", "on", false, nil},
		{"signed, off", "automatic", "off", false, []string{"zoneUpdate off", "dnsSecKeyModify"}},
		{"unsigned, not set", "off", "", false, nil},
		{"unsigned, on", "off", "on", false, []string{"zoneUpdate automatic"}},
		{"unsigned, off", "off", "off", false, nil},
		{"presigned, not set", "presigned", "", false, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				data := `[]`
				switch method := path.Base(r.URL.Path); method {
				case "zonesFind":
					data = fmt.Sprintf(`[{"zoneConfig":{"id":"1","name":"example.com","dnsSecMode":%q,
						"soaValues":{"refresh":86400,"retry":7200,"expire":3600000,"negativeTtl":900,"ttl":86400}}}]`, tt.mode)
				case "dnsSecOptionsFind":
					data = `[{"nsecMode":"nsec3","publishKsk":true,"keys":[` + key + `]}]`
				case "domainsFind":
					data = `[{"name":"example.com","dnsSecEntries":[` + key + `]}]`
				case "zoneUpdate":
					var req request
					if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
						t.Error(err)
						return
					}
					got = append(got, method+" "+req.ZoneConfig.DNSSECMode)
				default:
					got = append(got, method)
				}
				fmt.Fprintf(w, `{"status":"success","response":{"data":%s}}`, data)
			}))
			defer server.Close()

			hp := &hostingdeProvider{baseURL: server.URL}
			dc := models.MustNewDomainConfig("example.com")
			dc.AutoDNSSEC = tt.autoDNSSEC
			if tt.addRecord {
				dc.Records = models.Records{dc.MustNewRecordConfig("www", 300, "A", "192.0.2.1")}
			}

			corrections, _, err := hp.GetZoneRecordsCorrections(dc, nil)
			if err != nil {
				t.Fatal(err)
			}
			for _, c := range corrections {
				if err := c.F(); err != nil {
					t.Fatal(err)
				}
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("calls = %q, want %q", got, tt.want)
			}
		})
	}
}
