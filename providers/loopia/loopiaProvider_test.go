package loopia

import (
	"strings"
	"testing"

	"github.com/DNSControl/dnscontrol/v5/models"
	"github.com/stretchr/testify/require"
)

// Deleting a subdomain also deletes the records in it that DNSControl leaves
// alone, so it must only happen when none of them is left.
func TestDeleteSubdomainOnlyWhenEmpty(t *testing.T) {
	testCases := []struct {
		desc          string
		ignored       []*models.UnmanagedConfig
		wantSubdomain bool
	}{
		{"nothing ignored", nil, true},
		{"ignored TXT", []*models.UnmanagedConfig{{LabelPattern: "www", RTypePattern: "TXT"}}, false},
	}

	for _, test := range testCases {
		t.Run(test.desc, func(t *testing.T) {
			dc, err := models.NewDomainConfig(exampleDomain)
			require.NoError(t, err)
			dc.Unmanaged = test.ignored
			var existing models.Records
			for _, r := range []zRec{
				{Type: "A", TTL: 300, Rdata: "192.0.2.1", RecordID: 1},
				{Type: "TXT", TTL: 300, Rdata: "keep", RecordID: 2},
			} {
				rc, err := nativeToRecord(r.SetZR(), dc, "www")
				require.NoError(t, err)
				existing = append(existing, rc)
			}

			corrections, _, err := new(APIClient).GetZoneRecordsCorrections(dc, existing)
			require.NoError(t, err)
			var msgs []string
			for _, c := range corrections {
				if c.F != nil {
					msgs = append(msgs, c.Msg)
				}
			}
			require.Len(t, msgs, 1)
			require.Contains(t, msgs[0], "DELETE www.example.com A 192.0.2.1")
			require.Equal(t, test.wantSubdomain, strings.Contains(msgs[0], "deletion of subdomain"), msgs[0])
		})
	}
}
