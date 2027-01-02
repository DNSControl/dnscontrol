package autodns

func (api *autoDNSProvider) ListZones() ([]string, error) {
	return api.getZones()
}
