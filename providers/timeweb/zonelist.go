package timeweb

// ListZones returns the domains in the Timeweb account.
func (p *timewebProvider) ListZones() ([]string, error) {
	domains, err := p.api.listDomains()
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(domains))
	for _, d := range domains {
		names = append(names, d.FQDN)
	}
	return names, nil
}
