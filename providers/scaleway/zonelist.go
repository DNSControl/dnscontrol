package scaleway

import (
	"fmt"

	domain "github.com/scaleway/scaleway-sdk-go/api/domain/v2beta1"
)

// ListZones returns the zones (domains) managed by this account.
func (s *scalewayProvider) ListZones() ([]string, error) {
	const pageSize = uint32(100)
	page := int32(1)
	var zones []string
	for {
		p := page
		ps := pageSize
		resp, err := s.client.ListDNSZones(&domain.ListDNSZonesRequest{
			Page:     &p,
			PageSize: &ps,
		})
		if err != nil {
			return nil, fmt.Errorf("SCALEWAY: could not list zones: %w", err)
		}
		for _, z := range resp.DNSZones {
			// A Scaleway "DNS Zone" entry consists of a Subdomain and a Domain.
			// The fully qualified zone is `<Subdomain>.<Domain>`, except when
			// Subdomain is empty (apex of the registered domain).
			name := z.Domain
			if z.Subdomain != "" {
				name = z.Subdomain + "." + z.Domain
			}
			zones = append(zones, name)
		}
		if uint32(len(zones)) >= resp.TotalCount {
			break
		}
		page++
	}
	return zones, nil
}
