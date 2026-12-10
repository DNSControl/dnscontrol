package nameservers

import (
	"bytes"
	"errors"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/DNSControl/dnscontrol/v5/models"
	"github.com/DNSControl/dnscontrol/v5/pkg/printer"
)

// fakeProvider is a models.DNSProvider that returns canned nameservers.
type fakeProvider struct {
	models.DNSProvider // Embed the interface to satisfy it; only GetNameservers is used.
	nss                []*models.Nameserver
	err                error
	calls              int
}

// GetNameservers returns the canned result.
func (p *fakeProvider) GetNameservers(string) ([]*models.Nameserver, error) {
	p.calls++
	return p.nss, p.err
}

// captureStdout runs fn with os.Stdout redirected to a pipe and returns what was printed.
func captureStdout(t *testing.T, fn func()) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stdout
	os.Stdout = w
	defer func() {
		os.Stdout = old
		r.Close()
	}()
	fn()
	w.Close()
	var buf bytes.Buffer
	if _, err := io.Copy(&buf, r); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

// newProvider returns a provider instance backed by a fakeProvider.
func newProvider(name string, count int, fp *fakeProvider) *models.DNSProviderInstance {
	return &models.DNSProviderInstance{
		ProviderBase:        models.ProviderBase{Name: name},
		Driver:              fp,
		NumberOfNameservers: count,
	}
}

// newDC returns a domain with one explicitly-declared nameserver.
func newDC() *models.DomainConfig {
	dc := models.MustNewDomainConfig("example.com")
	dc.Nameservers = []*models.Nameserver{{Name: "ns0.example.com."}}
	return dc
}

func TestDetermineNameserversForProviders(t *testing.T) {
	t.Run("no providers returns explicit nameservers", func(t *testing.T) {
		dc := newDC()
		ns, err := DetermineNameserversForProviders(dc, nil, true)
		if err != nil {
			t.Fatal(err)
		}
		if len(ns) != 1 || ns[0].Name != "ns0.example.com." {
			t.Errorf("got %v, want only the explicit ns0.example.com.", ns)
		}
	})

	t.Run("provider with zero count is skipped", func(t *testing.T) {
		dc := newDC()
		fp := &fakeProvider{nss: []*models.Nameserver{{Name: "ns1.example.net"}}}
		ns, err := DetermineNameserversForProviders(dc,
			[]*models.DNSProviderInstance{newProvider("skippedprov", 0, fp)}, true)
		if err != nil {
			t.Fatal(err)
		}
		if len(ns) != 1 {
			t.Errorf("got %v, want only the explicit nameserver", ns)
		}
		if fp.calls != 0 {
			t.Errorf("GetNameservers was called %d times, want 0", fp.calls)
		}
	})

	t.Run("negative count takes all provider nameservers", func(t *testing.T) {
		dc := newDC()
		fp := &fakeProvider{nss: []*models.Nameserver{
			{Name: "ns1.example.net"}, {Name: "ns2.example.net"}}}
		ns, err := DetermineNameserversForProviders(dc,
			[]*models.DNSProviderInstance{newProvider("allprov", -1, fp)}, true)
		if err != nil {
			t.Fatal(err)
		}
		if len(ns) != 3 {
			t.Errorf("got %v, want 3 nameservers", ns)
		}
		if ns[0].Name != "ns0.example.com." || ns[1].Name != "ns1.example.net" || ns[2].Name != "ns2.example.net" {
			t.Errorf("got %v, want explicit nameserver followed by both provider nameservers", ns)
		}
	})

	t.Run("positive count limits nameservers taken", func(t *testing.T) {
		dc := newDC()
		fp := &fakeProvider{nss: []*models.Nameserver{
			{Name: "ns1.example.net"}, {Name: "ns2.example.net"}}}
		ns, err := DetermineNameserversForProviders(dc,
			[]*models.DNSProviderInstance{newProvider("limitedprov", 1, fp)}, true)
		if err != nil {
			t.Fatal(err)
		}
		if len(ns) != 2 {
			t.Errorf("got %v, want 2 nameservers", ns)
		}
		if ns[1].Name != "ns1.example.net" {
			t.Errorf("got %v, want the first provider nameserver to be taken", ns)
		}
	})

	t.Run("count larger than available takes all", func(t *testing.T) {
		dc := newDC()
		fp := &fakeProvider{nss: []*models.Nameserver{
			{Name: "ns1.example.net"}, {Name: "ns2.example.net"}}}
		ns, err := DetermineNameserversForProviders(dc,
			[]*models.DNSProviderInstance{newProvider("bigcountprov", 5, fp)}, true)
		if err != nil {
			t.Fatal(err)
		}
		if len(ns) != 3 {
			t.Errorf("got %v, want 3 nameservers", ns)
		}
	})

	t.Run("trailing dot is stripped with a warning", func(t *testing.T) {
		dc := newDC()
		fp := &fakeProvider{nss: []*models.Nameserver{{Name: "ns1.example.net."}}}
		var ns []*models.Nameserver
		var err error
		out := captureStdout(t, func() {
			ns, err = DetermineNameserversForProviders(dc,
				[]*models.DNSProviderInstance{newProvider("dotprov", -1, fp)}, true)
		})
		if err != nil {
			t.Fatal(err)
		}
		if len(ns) != 2 || ns[1].Name != "ns1.example.net" {
			t.Errorf("got %v, want the trailing dot stripped from ns1.example.net", ns)
		}
		if !strings.Contains(out, "issues/491") {
			t.Errorf("expected a trailing-dot warning on stdout, got %q", out)
		}
	})

	t.Run("provider error is wrapped", func(t *testing.T) {
		dc := newDC()
		fp := &fakeProvider{err: errors.New("boom")}
		_, err := DetermineNameserversForProviders(dc,
			[]*models.DNSProviderInstance{newProvider("errprov", -1, fp)}, true)
		if err == nil {
			t.Fatal("expected an error")
		}
		for _, want := range []string{"boom", "example.com", "errprov"} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("error %q does not mention %q", err, want)
			}
		}
	})

	t.Run("verbose mode prints progress", func(t *testing.T) {
		old := printer.SkinnyReport
		printer.SkinnyReport = false
		defer func() { printer.SkinnyReport = old }()

		dc := newDC()
		fp := &fakeProvider{nss: []*models.Nameserver{{Name: "ns1.example.net"}}}
		out := captureStdout(t, func() {
			if _, err := DetermineNameserversForProviders(dc,
				[]*models.DNSProviderInstance{newProvider("verboseprov", -1, fp)}, false); err != nil {
				t.Error(err)
			}
		})
		if !strings.Contains(out, "Getting nameservers from: verboseprov") {
			t.Errorf("expected a progress line on stdout, got %q", out)
		}
	})
}

func TestAddNSRecords(t *testing.T) {
	t.Run("default TTL and record fields", func(t *testing.T) {
		dc := models.MustNewDomainConfig("example.com")
		dc.Nameservers = []*models.Nameserver{{Name: "ns1.example.net"}, {Name: "ns2.example.net"}}

		AddNSRecords(dc)

		if len(dc.Records) != 2 {
			t.Fatalf("got %d NS records, want 2", len(dc.Records))
		}
		for i, want := range []string{"ns1.example.net.", "ns2.example.net."} {
			rc := dc.Records[i]
			if rc.Type != "NS" {
				t.Errorf("rc[%d].Type = %q, want NS", i, rc.Type)
			}
			if rc.Name != "@" {
				t.Errorf("rc[%d].Name = %q, want @", i, rc.Name)
			}
			if rc.TTL != 300 {
				t.Errorf("rc[%d].TTL = %d, want 300", i, rc.TTL)
			}
			if got := rc.AsNS().Ns; got != want {
				t.Errorf("rc[%d] target = %q, want %q", i, got, want)
			}
		}
	})

	t.Run("ns_ttl metadata overrides TTL", func(t *testing.T) {
		dc := models.MustNewDomainConfig("example.com")
		dc.Metadata["ns_ttl"] = "600"
		dc.Nameservers = []*models.Nameserver{{Name: "ns1.example.net"}}

		AddNSRecords(dc)

		if rc := dc.Records[0]; rc.TTL != 600 {
			t.Errorf("TTL = %d, want 600", rc.TTL)
		}
	})

	t.Run("invalid ns_ttl falls back to the default with a warning", func(t *testing.T) {
		dc := models.MustNewDomainConfig("example.com")
		dc.Metadata["ns_ttl"] = "not-a-number"
		dc.Nameservers = []*models.Nameserver{{Name: "ns1.example.net"}}

		out := captureStdout(t, func() { AddNSRecords(dc) })

		if rc := dc.Records[0]; rc.TTL != 300 {
			t.Errorf("TTL = %d, want 300", rc.TTL)
		}
		if !strings.Contains(out, "WARNING") {
			t.Errorf("expected a warning on stdout, got %q", out)
		}
	})
}
