package gcore

// ListZones return all the zones in the account.
func (c *gcoreProvider) ListZones() ([]string, error) {
	zones, err := c.provider.AllZones(c.ctx, nil)
	if err != nil {
		return nil, err
	}

	var zoneList []string
	for _, zone := range zones {
		zoneList = append(zoneList, zone.Name)
	}

	return zoneList, nil
}
