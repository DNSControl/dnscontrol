package normalize

import (
	"errors"
	"fmt"
	"testing"

	dnsv2 "codeberg.org/miekg/dns"
	"github.com/DNSControl/dnscontrol/v5/models"
	"github.com/DNSControl/dnscontrol/v5/pkg/spflib"
)

// fakeSPFCache is an spflib.CachingResolver that never uses the network.
type fakeSPFCache map[string]string

func (c fakeSPFCache) GetSPF(name string) (string, error) {
	spf, ok := c[name]
	if !ok {
		return "", fmt.Errorf("%s has no SPF record", name)
	}
	return spf, nil
}
func (fakeSPFCache) ChangedRecords() []string { return nil }
func (fakeSPFCache) ResolveErrors() []error   { return nil }
func (fakeSPFCache) Save(string) error        { return nil }
func (fakeSPFCache) IsCachePreserved() bool   { return false }

// useSPFCache makes flattenSPFs use cache for the rest of the test, and counts
// how many times flattenSPFs asks for one.
func useSPFCache(t *testing.T, cache spflib.CachingResolver) *int {
	t.Helper()
	calls := 0
	orig := newSPFCache
	newSPFCache = func() (spflib.CachingResolver, error) {
		calls++
		return cache, nil
	}
	t.Cleanup(func() { newSPFCache = orig })
	return &calls
}

func TestFlattenSPFs(t *testing.T) {
	useSPFCache(t, fakeSPFCache{
		"_spf.example.net": "v=spf1 ip4:192.0.2.0/24 ip4:198.51.100.0/24 ip4:203.0.113.0/24 ~all",
	})

	dc := models.MustNewDomainConfig("example.com")
	txt := dc.AddTestRC(t, "@", 300, dnsv2.TypeTXT, "v=spf1 include:_spf.example.net -all")
	txt.Metadata["flatten"] = "_spf.example.net"
	txt.Metadata["split"] = "_spf%d"
	txt.Metadata["txtMaxSize"] = "60"
	txt.FilePos = "[line:7:5]"
	txt.SubDomain = "sub"

	errs := flattenSPFs(&models.DNSConfig{Domains: []*models.DomainConfig{dc}})
	if len(errs) != 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}

	want := map[string]string{
		"example.com":       "v=spf1 ip4:192.0.2.0/24 include:_spf1.example.com -all",
		"_spf1.example.com": "v=spf1 ip4:198.51.100.0/24 ip4:203.0.113.0/24 -all",
	}
	if len(dc.Records) != len(want) {
		t.Fatalf("got %d records, want %d: %v", len(dc.Records), len(want), dc.Records)
	}
	for _, rec := range dc.Records {
		if got := rec.GetTargetTXTJoined(); got != want[rec.GetLabelFQDN()] {
			t.Errorf("%s = %q, want %q", rec.GetLabelFQDN(), got, want[rec.GetLabelFQDN()])
		}
		// All four name fields must agree, or the IR does not round-trip.
		if rec.NameUnicode != rec.GetLabel() || rec.NameFQDNUnicode != rec.GetLabelFQDN() {
			t.Errorf("%s Unicode names = %q, %q; want %q, %q", rec.GetLabelFQDN(), rec.NameUnicode, rec.NameFQDNUnicode, rec.GetLabel(), rec.GetLabelFQDN())
		}
		if rec.Metadata["split"] != "_spf%d" || rec.FilePos != "[line:7:5]" || rec.SubDomain != "sub" {
			t.Errorf("%s did not keep the original's metadata, FilePos and SubDomain: %v %q %q", rec.GetLabelFQDN(), rec.Metadata, rec.FilePos, rec.SubDomain)
		}
		if rec.TTL != 300 {
			t.Errorf("%s TTL = %d, want 300", rec.GetLabelFQDN(), rec.TTL)
		}
	}
}

// Records without flatten or split metadata are left alone, and no cache is
// created (so spfcache.json is not read or written).
func TestFlattenSPFsNoMetadata(t *testing.T) {
	calls := useSPFCache(t, fakeSPFCache{})

	dc := models.MustNewDomainConfig("example.com")
	dc.AddTestRC(t, "@", 300, dnsv2.TypeTXT, "v=spf1 include:_spf.example.net -all")

	if errs := flattenSPFs(&models.DNSConfig{Domains: []*models.DomainConfig{dc}}); len(errs) != 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	if *calls != 0 {
		t.Errorf("cache was created %d times, want 0", *calls)
	}
	if got := dc.Records[0].GetTargetTXTJoined(); got != "v=spf1 include:_spf.example.net -all" {
		t.Errorf("record changed to %q", got)
	}
}

// Problems that do not stop processing are reported as warnings.
func TestFlattenSPFsWarnings(t *testing.T) {
	useSPFCache(t, fakeSPFCache{})

	dc := models.MustNewDomainConfig("example.com")
	txt := dc.AddTestRC(t, "@", 300, dnsv2.TypeTXT, "v=spf1 -all")
	txt.Metadata["split"] = "_spf"

	errs := flattenSPFs(&models.DNSConfig{Domains: []*models.DomainConfig{dc}})
	var ve *ValidationError
	if len(errs) != 1 || !errors.As(errs[0], &ve) || ve.Severity != SeverityWarning {
		t.Errorf("expected one warning, got %v", errs)
	}
}
