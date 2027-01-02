package cnr

// ListZones lists all the.
func (client *Client) ListZones() ([]string, error) {
	var zones []string

	// Basic

	rs := client.client.RequestAllResponsePages(map[string]string{
		"COMMAND": "QueryDNSZoneList",
	})
	for _, r := range rs {
		if r.IsError() {
			return nil, client.GetAPIError("Error while QueryDNSZoneList", "Basic", &r)
		}
		zoneColumn := r.GetColumn("DNSZONE")
		if zoneColumn != nil {
			zones = append(zones, zoneColumn.GetData()...)
		}
	}

	return zones, nil
}
