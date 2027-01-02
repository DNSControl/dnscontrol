package bind

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/DNSControl/dnscontrol/v5/models"
	"github.com/DNSControl/dnscontrol/v5/pkg/providers"
)

var _ providers.ZoneSurveyor = &bindProvider{}

func TestSurveyZones(t *testing.T) {
	nss, err := models.ToNameservers([]string{"ns1.example.net", "ns2.example.net"})
	if err != nil {
		t.Fatal(err)
	}
	for _, format := range []string{"%c.zone", "%U.zone", "db_%f", "db_%a%?_%T"} {
		t.Run(format, func(t *testing.T) {
			c := &bindProvider{directory: t.TempDir(), filenameformat: format, nameservers: nss}
			dc := func(name string) *models.DomainConfig { return models.MustNewDomainConfig(name) }
			exists := []*models.DomainConfig{dc("example.com"), dc("example.com!inside"), dc("0/26.2.0.192.in-addr.arpa")}
			for _, d := range exists {
				fname, err := c.zoneFilePath(d)
				if err != nil {
					t.Fatal(err)
				}
				writeFile(t, fname)
			}
			var zs []*providers.ZoneSurvey
			for _, d := range append(exists, dc("example.com!outside"), dc("missing.com")) {
				zs = append(zs, &providers.ZoneSurvey{Name: d.Name, Tag: d.Tag, UniqueName: d.UniqueName, DomainConfig: d, WantNameservers: true})
			}
			if err := c.SurveyZones(zs); err != nil {
				t.Fatal(err)
			}
			for i, z := range zs {
				if z.Err != nil {
					t.Errorf("%s: %v", z.UniqueName, z.Err)
					continue
				}
				wantExists := i < len(exists)
				if z.Exists != wantExists {
					t.Errorf("%s: Exists = %v, want %v", z.UniqueName, z.Exists, wantExists)
				}
				if !wantExists {
					if z.ID != "" || z.NameserversKnown {
						t.Errorf("%s: missing zone has ID %q, NameserversKnown %v", z.UniqueName, z.ID, z.NameserversKnown)
					}
					continue
				}
				want, _ := c.zoneFilePath(exists[i])
				if z.ID != want {
					t.Errorf("%s: ID = %q, want %q", z.UniqueName, z.ID, want)
				}
				if !z.NameserversKnown || !slices.Equal(z.Nameservers, nss) {
					t.Errorf("%s: nameservers = %v %v", z.UniqueName, z.NameserversKnown, z.Nameservers)
				}
			}
		})
	}
}

func TestSurveyZonesNoDirectory(t *testing.T) {
	c := &bindProvider{directory: filepath.Join(t.TempDir(), "nonexistent"), filenameformat: "%c.zone"}
	d := models.MustNewDomainConfig("example.com")
	z := &providers.ZoneSurvey{Name: d.Name, UniqueName: d.UniqueName, DomainConfig: d}
	if err := c.SurveyZones([]*providers.ZoneSurvey{z}); err != nil {
		t.Fatal(err)
	}
	if z.Err != nil || z.Exists {
		t.Errorf("got Exists %v, Err %v; want missing", z.Exists, z.Err)
	}
}

func TestSurveyZonesErrors(t *testing.T) {
	c := &bindProvider{directory: t.TempDir(), filenameformat: "%c.zone"}
	d := models.MustNewDomainConfig("example.com")
	fname, _ := c.zoneFilePath(d)
	if err := os.Mkdir(fname, 0o750); err != nil {
		t.Fatal(err)
	}
	zs := []*providers.ZoneSurvey{
		{Name: d.Name, UniqueName: d.UniqueName, DomainConfig: d}, // A directory.
		{Name: "nodc.com", UniqueName: "nodc.com"},                // No DomainConfig.
	}
	if err := c.SurveyZones(zs); err != nil {
		t.Fatal(err)
	}
	for _, z := range zs {
		if z.Err == nil || z.Exists {
			t.Errorf("%s: got Exists %v, Err %v; want an error", z.UniqueName, z.Exists, z.Err)
		}
	}
}
