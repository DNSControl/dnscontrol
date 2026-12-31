package normalize

import (
	"errors"
	"strings"
	"testing"

	"github.com/DNSControl/dnscontrol/v5/models"
)

func TestCheckGlue(t *testing.T) {
	type rec struct{ label, typ, target string }
	tests := []struct {
		name        string
		domain      string
		nameservers []string
		records     []rec
		ignores     []*models.UnmanagedConfig
		want        []string // "W:" warning or "I:" info, then a substring
	}{
		{
			name:        "out-of-zone nameservers need nothing",
			nameservers: []string{"ns1.example.net"},
			records:     []rec{{"sub", "NS", "ns.other.org."}},
		},
		{
			name:        "apex NAMESERVER with glue",
			nameservers: []string{"ns1.example.com", "ns2.example.com"},
			records:     []rec{{"ns1", "A", "192.0.2.1"}, {"ns2", "AAAA", "2001:db8::2"}},
		},
		{
			name:        "apex NAMESERVER missing glue",
			nameservers: []string{"ns1.example.com"},
			want:        []string{"W:nameserver ns1.example.com needs glue"},
		},
		{
			name:    "child delegation with glue",
			records: []rec{{"sub", "NS", "ns1.sub.example.com."}, {"ns1.sub", "A", "192.0.2.1"}},
		},
		{
			name:    "child delegation missing glue",
			records: []rec{{"sub", "NS", "ns1.sub.example.com."}},
			want:    []string{"W:nameserver ns1.sub.example.com needs glue"},
		},
		{
			name:    "in-zone but outside the cut still needs an address",
			records: []rec{{"a", "NS", "ns.b.example.com."}},
			want:    []string{"W:nameserver ns.b.example.com needs glue"},
		},
		{
			name:    "nameserver at the apex itself",
			records: []rec{{"sub", "NS", "example.com."}, {"@", "A", "192.0.2.1"}},
		},
		{
			name:    "wildcard does not count",
			records: []rec{{"sub", "NS", "ns1.sub.example.com."}, {"*.sub", "A", "192.0.2.1"}},
			want:    []string{"W:nameserver ns1.sub.example.com needs glue"},
		},
		{
			name:    "other address-like types do not count",
			records: []rec{{"sub", "NS", "ns1.example.com."}, {"ns1", "TXT", "192.0.2.1"}},
			want:    []string{"W:nameserver ns1.example.com needs glue"},
		},
		{
			name:    "case and trailing dot are ignored",
			records: []rec{{"sub", "NS", "NS1.Example.COM."}, {"ns1", "A", "192.0.2.1"}},
		},
		{
			name:    "CNAME at the nameserver name",
			records: []rec{{"sub", "NS", "ns1.example.com."}, {"ns1", "CNAME", "host.example.net."}},
			want:    []string{"W:nameserver ns1.example.com is a CNAME"},
		},
		{
			name:        "reported once when NAMESERVER and NS name it",
			nameservers: []string{"ns1.example.com"},
			records:     []rec{{"@", "NS", "ns1.example.com."}, {"sub", "NS", "ns1.example.com."}},
			want:        []string{"W:nameserver ns1.example.com needs glue"},
		},
		{
			name:    "IGNORE of the label makes it informational",
			records: []rec{{"sub", "NS", "ns1.example.com."}},
			ignores: []*models.UnmanagedConfig{{LabelPattern: "ns*"}},
			want:    []string{"I:nameserver ns1.example.com needs glue"},
		},
		{
			name:    "IGNORE of A only makes it informational",
			records: []rec{{"sub", "NS", "ns1.example.com."}},
			ignores: []*models.UnmanagedConfig{{LabelPattern: "ns1", RTypePattern: "MX, A"}},
			want:    []string{"I:nameserver ns1.example.com needs glue"},
		},
		{
			name:    "IGNORE of other types does not",
			records: []rec{{"sub", "NS", "ns1.example.com."}},
			ignores: []*models.UnmanagedConfig{{LabelPattern: "ns1", RTypePattern: "MX,TXT"}},
			want:    []string{"W:nameserver ns1.example.com needs glue"},
		},
		{
			name:    "IGNORE of another label does not",
			records: []rec{{"sub", "NS", "ns1.example.com."}},
			ignores: []*models.UnmanagedConfig{{LabelPattern: "www"}},
			want:    []string{"W:nameserver ns1.example.com needs glue"},
		},
		{
			name:        "split horizon uses the bare domain name",
			domain:      "example.com!inside",
			nameservers: []string{"ns1.example.com"},
			want:        []string{"W:nameserver ns1.example.com needs glue"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			domain := tt.domain
			if domain == "" {
				domain = "example.com"
			}
			dc := models.MustNewDomainConfig(domain)
			for _, ns := range tt.nameservers {
				dc.Nameservers = append(dc.Nameservers, &models.Nameserver{Name: ns})
			}
			for _, r := range tt.records {
				dc.AddRecordConfig(dc.MustNewRecordConfigParse(r.label, 300, r.typ, r.target))
			}
			dc.Unmanaged = tt.ignores

			errs := checkGlue(dc)
			if len(errs) != len(tt.want) {
				t.Fatalf("got %d messages, want %d: %v", len(errs), len(tt.want), errs)
			}
			for i, err := range errs {
				kind, text, _ := strings.Cut(tt.want[i], ":")
				switch kind {
				case "W":
					if !IsWarning(err) {
						t.Errorf("message %d is not a warning: %v", i, err)
					}
				case "I":
					if !IsInfo(err) {
						t.Errorf("message %d is not informational: %v", i, err)
					}
				}
				if !strings.Contains(err.Error(), text) {
					t.Errorf("message %d = %q, want it to contain %q", i, err, text)
				}
			}
		})
	}
}

// A missing glue record is blamed on the NS() record, so the message shows
// where it is in dnsconfig.js.
func TestCheckGlueReportsRecord(t *testing.T) {
	dc := models.MustNewDomainConfig("example.com")
	ns := dc.MustNewRecordConfigParse("sub", 300, "NS", "ns1.sub.example.com.")
	ns.FilePos = "dnsconfig.js:4:5"
	dc.AddRecordConfig(ns)

	errs := checkGlue(dc)
	if len(errs) != 1 {
		t.Fatalf("got %d messages, want 1: %v", len(errs), errs)
	}
	var ve *ValidationError
	if !errors.As(errs[0], &ve) || ve.Rec != ns {
		t.Errorf("message is not about the NS record: %v", errs[0])
	}
	if !strings.HasPrefix(errs[0].Error(), "dnsconfig.js:4:5: ") {
		t.Errorf("message %q does not start with the record's position", errs[0])
	}
}
