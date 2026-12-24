package dnskitchen

import (
	"testing"

	"github.com/DNSControl/dnscontrol/v5/models"
	"github.com/DNSControl/dnscontrol/v5/pkg/providers"
)

func TestToRCNames(t *testing.T) {
	dc := models.MustNewDomainConfig("example.com")
	tests := []struct {
		name      string
		wantLabel string
		wantFQDN  string
	}{
		{"@", "@", "example.com"},
		{"", "@", "example.com"},
		{"www", "www", "www.example.com"},
		{"WWW", "www", "www.example.com"},
		{"a.b", "a.b", "a.b.example.com"},
		{"example.com.", "@", "example.com"},
		{"www.example.com.", "www", "www.example.com"},
		{"WWW.Example.COM.", "www", "www.example.com"},
	}
	for _, tt := range tests {
		t.Run("name="+tt.name, func(t *testing.T) {
			rc, err := toRC(dc, apiRecord{ID: "1", Name: tt.name, TTL: 300, Type: "A", Data: "192.0.2.1"})
			if err != nil {
				t.Fatalf("toRC(%q): %v", tt.name, err)
			}
			if got := rc.GetLabel(); got != tt.wantLabel {
				t.Errorf("toRC(%q) label = %q, want %q", tt.name, got, tt.wantLabel)
			}
			if got := rc.GetLabelFQDN(); got != tt.wantFQDN {
				t.Errorf("toRC(%q) FQDN = %q, want %q", tt.name, got, tt.wantFQDN)
			}
		})
	}
}

func TestALIASAndRPRoundTrip(t *testing.T) {
	dc := models.MustNewDomainConfig("example.com")
	tests := []struct {
		name     string
		rtype    string
		data     string
		wantData string
	}{
		{"@", "ALIAS", "target.example.net.", "target.example.net."},
		{"@", "ALIAS", "www", "www.example.com."},
		{"contact", "RP", "user.example.com. info.example.com.", "user.example.com. info.example.com."},
		{"contact", "RP", "user info", "user.example.com. info.example.com."},
	}
	for _, tt := range tests {
		t.Run(tt.rtype+"="+tt.data, func(t *testing.T) {
			rc, err := toRC(dc, apiRecord{ID: "1", Name: tt.name, TTL: 300, Type: tt.rtype, Data: tt.data})
			if err != nil {
				t.Fatalf("toRC(%s %q): %v", tt.rtype, tt.data, err)
			}
			req := toNative(rc)
			if req.Type != tt.rtype {
				t.Errorf("toNative type = %q, want %q", req.Type, tt.rtype)
			}
			if req.Data != tt.wantData {
				t.Errorf("toNative data = %q, want %q", req.Data, tt.wantData)
			}
		})
	}
}

func TestIsManagedType(t *testing.T) {
	def, ok := providers.GetDefinition("DNSKITCHEN")
	if !ok {
		t.Fatal("DNSKITCHEN is not registered")
	}
	tests := map[string]bool{
		"A": true, "CNAME": true, "NS": true, "ALIAS": true, "RP": true, "TLSA": true, "DS": true,
		"SOA": false, "DNSKEY": false, "SPF": false, "NOTATYPE": false,
	}
	for rtype, want := range tests {
		if got := isManagedType(def, rtype); got != want {
			t.Errorf("isManagedType(%s) = %v, want %v", rtype, got, want)
		}
	}
}

func mustRC(t *testing.T, dc *models.DomainConfig, name, rtype, data string) *models.RecordConfig {
	t.Helper()
	rc, err := toRC(dc, apiRecord{ID: "1", Name: name, TTL: 300, Type: rtype, Data: data})
	if err != nil {
		t.Fatalf("toRC(%s %s %q): %v", name, rtype, data, err)
	}
	return rc
}

func TestAuditALIAS(t *testing.T) {
	dc := models.MustNewDomainConfig("example.com")
	p := &dnskitchenProvider{}
	tests := []struct {
		name    string
		records models.Records
		want    int
	}{
		{"apex alone", models.Records{mustRC(t, dc, "@", "ALIAS", "target.example.net.")}, 0},
		{"apex beside MX", models.Records{mustRC(t, dc, "@", "ALIAS", "target.example.net."), mustRC(t, dc, "@", "MX", "10 mx.example.net.")}, 0},
		{"www alone", models.Records{mustRC(t, dc, "www", "ALIAS", "target.example.net."), mustRC(t, dc, "@", "A", "192.0.2.1")}, 0},
		{"www beside TXT", models.Records{mustRC(t, dc, "www", "ALIAS", "target.example.net."), mustRC(t, dc, "www", "TXT", "hello")}, 1},
		{"two at www", models.Records{mustRC(t, dc, "www", "ALIAS", "a.example.net."), mustRC(t, dc, "www", "ALIAS", "b.example.net.")}, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := len(p.AuditRecords(tt.records)); got != tt.want {
				t.Errorf("AuditRecords gave %d errors, want %d", got, tt.want)
			}
		})
	}
}

func TestALIASBelowApexBecomesCNAME(t *testing.T) {
	dc := models.MustNewDomainConfig("example.com")
	dc.Records = models.Records{
		mustRC(t, dc, "@", "ALIAS", "target.example.net."),
		mustRC(t, dc, "www", "ALIAS", "target.example.net."),
	}
	existing := models.Records{
		mustRC(t, dc, "@", "ALIAS", "target.example.net."),
		mustRC(t, dc, "www", "CNAME", "target.example.net."),
	}
	p := &dnskitchenProvider{}
	corrections, count, err := p.GetZoneRecordsCorrections(dc, existing)
	if err != nil {
		t.Fatal(err)
	}
	if count != 0 || len(corrections) != 0 {
		t.Errorf("got %d changes and %d corrections, want none", count, len(corrections))
	}
	if dc.Records[0].Type != "ALIAS" || dc.Records[1].Type != "CNAME" {
		t.Errorf("types are %s and %s, want ALIAS and CNAME", dc.Records[0].Type, dc.Records[1].Type)
	}
}
