package domainnameshop

// ListZones returns the domains on the account that use Domainnameshop DNS.
// It lets `get-zones` use the "all" feature.
func (api *domainNameShopProvider) ListZones() ([]string, error) {
	domains, err := api.getDomains("")
	if err != nil {
		return nil, err
	}
	zones := make([]string, 0, len(domains))
	for _, d := range domains {
		if d.Services.DNS != nil && !*d.Services.DNS {
			// DNS for this domain is hosted elsewhere.
			continue
		}
		zones = append(zones, d.Domain)
	}
	return zones, nil
}
