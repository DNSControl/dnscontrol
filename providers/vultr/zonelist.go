package vultr

import (
	"context"

	"github.com/vultr/govultr/v3"
)

// ListZones returns the list of zones (domains) in the account.
func (api *vultrProvider) ListZones() ([]string, error) {
	var zones []string

	listOptions := &govultr.ListOptions{}
	for {
		domains, meta, _, err := api.client.Domain.List(context.Background(), listOptions)
		if err != nil {
			return nil, err
		}
		for _, d := range domains {
			zones = append(zones, d.Domain)
		}
		if meta.Links.Next == "" {
			break
		}
		listOptions.Cursor = meta.Links.Next
	}

	return zones, nil
}
