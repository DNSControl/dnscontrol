package normalize

import (
	"strings"
	"testing"

	dnsv2 "codeberg.org/miekg/dns"

	"github.com/DNSControl/dnscontrol/v5/models"
	"github.com/DNSControl/dnscontrol/v5/pkg/privatetypes"
)

func TestCNAMECloudflareProxied(t *testing.T) {
	dc := models.MustNewDomainConfig("example.com")
	// A proxied (flattened) CNAME should be allowed alongside other record types.
	recCNAME := dc.MustNewRecordConfig("mail", 0, dnsv2.TypeCNAME, "example.com.")
	recCNAME.Metadata["cloudflare_proxy"] = "on"
	dc.AddRecordConfig(recCNAME)
	recMX := dc.MustNewRecordConfig("mail", 0, dnsv2.TypeMX, 10, "smtp.example.com.")
	dc.AddRecordConfig(recMX)
	errs := checkCNAMEs(dc, nil)
	if len(errs) != 0 {
		t.Errorf("Expected no errors for proxied CNAME + MX, got: %v", errs)
	}

	// A non-proxied CNAME should still fail.
	dc2 := models.MustNewDomainConfig("example.com")
	recCNAME2 := dc2.MustNewRecordConfig("mail", 0, dnsv2.TypeCNAME, "example.com.")
	//recCNAME2.SetLabel("mail", "mail.example.com")
	recMX2 := dc2.MustNewRecordConfig("mail", 0, dnsv2.TypeMX, 10, "smtp.example.com.")
	dc2.AddRecordConfig(recCNAME2)
	dc2.AddRecordConfig(recMX2)
	errs2 := checkCNAMEs(dc2, nil)
	if len(errs2) == 0 {
		t.Error("Expected error for non-proxied CNAME + MX, got none")
	}
}

func TestCNAMER53AliasWithRecordIdentity(t *testing.T) {
	dc := models.MustNewDomainConfig("example.com")
	cname := dc.MustNewRecordConfig("www", 300, dnsv2.TypeCNAME, "de.example.net.")
	alias := dc.MustNewRecordConfig("www", 300, privatetypes.TypeR53ALIAS, "CNAME", "fr.example.net.", "false", "Z1")
	aliasA := dc.MustNewRecordConfig("www", 300, privatetypes.TypeR53ALIAS, "A", "lb.example.net.", "false", "Z1")
	a := dc.MustNewRecordConfig("www", 300, dnsv2.TypeA, "192.0.2.1")
	id := func(r *models.RecordConfig) string { return r.Metadata["r53_set_identifier"] }
	for _, tc := range []struct {
		name          string
		first, second *models.RecordConfig
		secondID      string
		identity      func(*models.RecordConfig) string
		want          string
	}{
		{"distinct identities", cname, alias, "fr", id, ""},
		{"duplicate identity", cname, alias, "de", id, "multiple CNAMEs"},
		{"CNAME and alias A", cname, aliasA, "fr", id, "cannot have CNAME and R53_ALIAS"},
		{"alias CNAME and A", alias, a, "fr", id, "cannot have CNAME and A"},
		{"CNAME without identity", cname, alias, "fr", nil, "multiple CNAMEs"},
		{"A without identity", alias, a, "fr", nil, "cannot have CNAME and A"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dc.Records = models.Records{tc.first, tc.second}
			tc.first.Metadata["r53_set_identifier"] = "de"
			tc.second.Metadata["r53_set_identifier"] = tc.secondID
			errs := checkCNAMEs(dc, tc.identity)
			if tc.want == "" && len(errs) == 0 {
				return
			}
			if tc.want == "" || len(errs) != 1 || !strings.Contains(errs[0].Error(), tc.want) {
				t.Fatalf("errors = %v, want %q", errs, tc.want)
			}
		})
	}
}
