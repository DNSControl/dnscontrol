package namecheap

func (n *namecheapProvider) ListZones() ([]string, error) {
	var zoneList []string
	page := 1
	for {
		zones, paging, err := n.listZonesPage(page)
		if err != nil {
			return nil, err
		}

		for _, zone := range zones {
			zoneList = append(zoneList, zone.Name)
		}

		if paging.TotalItems == 0 || paging.PageSize == 0 || len(zoneList) >= paging.TotalItems {
			return zoneList, nil
		}

		page++
	}
}
