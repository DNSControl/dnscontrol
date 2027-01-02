package cloudflare

import (
	"errors"
	"slices"
	"testing"

	"github.com/DNSControl/dnscontrol/v5/models"
	"github.com/DNSControl/dnscontrol/v5/pkg/providers"
	"github.com/DNSControl/dnscontrol/v5/pkg/zonecache"
	cloudflare "github.com/DNSControl/dnscontrol/v5/providers/cloudflare/cfapi"
)

var _ providers.ZoneSurveyor = &cloudflareProvider{}

func TestSurveyZones(t *testing.T) {
	calls := 0
	c := &cloudflareProvider{}
	c.zoneCache = zonecache.New(func() (map[string]cloudflare.Zone, error) {
		calls++
		return map[string]cloudflare.Zone{
			"example.com": {ID: "zone-1", Name: "example.com", NameServers: []string{"ana.ns.cloudflare.com", "bob.ns.cloudflare.com"}},
			"xn--d1a.com": {ID: "zone-2", Name: "д.com"},
		}, nil
	})
	var zs []*providers.ZoneSurvey
	for _, n := range []string{"example.com", "xn--d1a.com", "missing.com"} {
		zs = append(zs, &providers.ZoneSurvey{Name: n, UniqueName: n, DomainConfig: models.MustNewDomainConfig(n), WantNameservers: true})
	}
	if err := c.SurveyZones(zs); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Errorf("the zone list was fetched %d times, want 1", calls)
	}
	var names []string
	for _, ns := range zs[0].Nameservers {
		names = append(names, ns.Name)
	}
	if !zs[0].Exists || zs[0].ID != "zone-1" || !zs[0].NameserversKnown || !slices.Equal(names, []string{"ana.ns.cloudflare.com", "bob.ns.cloudflare.com"}) {
		t.Errorf("example.com: %+v, nameservers %v", zs[0], names)
	}
	if !zs[1].Exists || zs[1].ID != "zone-2" || !zs[1].NameserversKnown || len(zs[1].Nameservers) != 0 {
		t.Errorf("xn--d1a.com: %+v", zs[1])
	}
	if zs[2].Exists || zs[2].ID != "" || zs[2].NameserversKnown || zs[2].Err != nil {
		t.Errorf("missing.com: %+v", zs[2])
	}
}

func TestSurveyZonesError(t *testing.T) {
	c := &cloudflareProvider{}
	c.zoneCache = zonecache.New(func() (map[string]cloudflare.Zone, error) {
		return nil, errors.New("forbidden")
	})
	z := &providers.ZoneSurvey{Name: "example.com", UniqueName: "example.com"}
	if err := c.SurveyZones([]*providers.ZoneSurvey{z}); err == nil {
		t.Error("SurveyZones() should fail")
	}
}
