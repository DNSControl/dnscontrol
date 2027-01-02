package huaweicloud

import (
	"maps"
	"strings"

	"github.com/DNSControl/dnscontrol/v5/models"
	"github.com/DNSControl/dnscontrol/v5/pkg/printer"
	"github.com/huaweicloud/huaweicloud-sdk-go-v3/services/dns/v2/model"
)

// EnsureZoneExists creates a zone if it does not exist.
func (c *huaweicloudProvider) EnsureZoneExists(dc *models.DomainConfig) error {
	domain := dc.Name

	zones, err := c.getZonesMap()
	if err != nil {
		return err
	}
	if _, ok := zones[domain]; ok {
		return nil
	}

	printer.Printf("Adding zone for %s to huaweicloud account in region %s\n", domain, c.region.Id)
	createPayload := model.CreatePublicZoneRequest{
		Body: &model.CreatePublicZoneReq{
			Name: domain,
		},
	}
	var res *model.CreatePublicZoneResponse
	withRetry(func() error {
		res, err = c.client.CreatePublicZone(&createPayload)
		return err
	})
	if err != nil {
		return err
	}

	c.zoneMu.Lock()
	defer c.zoneMu.Unlock()
	if res.Id == nil {
		// clear cache
		c.zoneIDByDomain = nil
		return nil
	}
	if c.zoneIDByDomain == nil {
		// Cache was invalidated concurrently; keep it nil so the next read reloads all zones.
		return nil
	}
	// Copy-on-write so readers holding a previous snapshot never race with writes.
	updated := maps.Clone(c.zoneIDByDomain)
	updated[domain] = *res.Id
	c.zoneIDByDomain = updated
	return nil
}

// ListZones returns all DNS zones managed by this provider.
func (c *huaweicloudProvider) ListZones() ([]string, error) {
	zoneMap, err := c.getZonesMap()
	if err != nil {
		return nil, err
	}

	zones := make([]string, 0, len(zoneMap))
	for domain := range zoneMap {
		zones = append(zones, domain)
	}
	return zones, nil
}

func (c *huaweicloudProvider) getZoneID(domain string) (string, bool, error) {
	zoneMap, err := c.getZonesMap()
	if err != nil {
		return "", false, err
	}
	zoneID, ok := zoneMap[domain]
	return zoneID, ok, nil
}

// getZonesMap returns an immutable snapshot of the domain -> zoneID map,
// loading it lazily on first access or after cache invalidation.
func (c *huaweicloudProvider) getZonesMap() (map[string]string, error) {
	c.zoneMu.RLock()
	zoneMap := c.zoneIDByDomain
	c.zoneMu.RUnlock()
	if zoneMap != nil {
		return zoneMap, nil
	}

	c.zoneMu.Lock()
	defer c.zoneMu.Unlock()
	if c.zoneIDByDomain != nil {
		return c.zoneIDByDomain, nil
	}
	if err := c.loadZonesLocked(); err != nil {
		return nil, err
	}
	return c.zoneIDByDomain, nil
}

// loadZonesLocked fetches all public zones into a local map before publishing,
// so failed calls never leave a partial cache behind. Caller must hold c.zoneMu.
func (c *huaweicloudProvider) loadZonesLocked() error {
	var nextMarker *string
	zoneIDByDomain := make(map[string]string)

	for {
		listPayload := model.ListPublicZonesRequest{
			Marker: nextMarker,
		}
		var zonesRes *model.ListPublicZonesResponse
		var err error
		withRetry(func() error {
			zonesRes, err = c.client.ListPublicZones(&listPayload)
			return err
		})
		if err != nil {
			return err
		}
		// empty zones
		if zonesRes.Zones == nil {
			c.zoneIDByDomain = zoneIDByDomain
			return nil
		}
		for _, zone := range *zonesRes.Zones {
			// just a safety check
			if zone.Name == nil || zone.Id == nil {
				continue
			}
			domain := strings.TrimSuffix(*zone.Name, ".")
			zoneIDByDomain[domain] = *zone.Id
		}

		// if has next page, continue to get next page
		if zonesRes.Links != nil && zonesRes.Links.Next != nil {
			marker, err := parseMarkerFromURL(*zonesRes.Links.Next)
			if err != nil {
				return err
			}
			nextMarker = &marker
		} else {
			c.zoneIDByDomain = zoneIDByDomain
			return nil
		}
	}
}
