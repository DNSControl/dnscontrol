package akamaiedgedns

import "context"

// ListZones returns all DNS zones managed by this provider.
func (a *edgeDNSProvider) ListZones() ([]string, error) {
	ctx := context.Background()
	zones, err := a.listZones(ctx, a.contractID)
	if err != nil {
		return nil, err
	}
	return zones, nil
}
