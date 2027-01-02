package cloudflare

import (
	"errors"

	"github.com/DNSControl/dnscontrol/v5/models"
	"github.com/DNSControl/dnscontrol/v5/pkg/providers"
	"github.com/DNSControl/dnscontrol/v5/pkg/zonecache"
)

// SurveyZones reports which zones exist, with their IDs and nameservers,
// from the account's zone list: one API call for all the zones.
func (c *cloudflareProvider) SurveyZones(zones []*providers.ZoneSurvey) error {
	for _, z := range zones {
		zone, err := c.zoneCache.GetZone(z.Name)
		if errors.Is(err, zonecache.ErrZoneNotFound) {
			continue // Missing.
		}
		if err != nil {
			return err
		}
		nss, err := models.ToNameservers(zone.NameServers)
		if err != nil {
			z.Err = err
			continue
		}
		z.Exists, z.ID = true, zone.ID
		z.Nameservers, z.NameserversKnown = nss, true
	}
	return nil
}
