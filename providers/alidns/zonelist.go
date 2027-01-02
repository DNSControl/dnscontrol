package alidns

func (a *aliDNSDsp) ListZones() ([]string, error) {
	return a.describeDomainsAll()
}
