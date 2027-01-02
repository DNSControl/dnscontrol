package tencentdns

import dnspod "github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/dnspod/v20210323"

func (p *tencentdnsProvider) ListZones() ([]string, error) {
	// For simplicity, we just use the API to list all domains.
	// In a real implementation, we might want to handle pagination better.
	request := dnspod.NewDescribeDomainListRequest()
	response, err := p.client.dnspodClient.DescribeDomainList(request)
	if err != nil {
		return nil, err
	}

	var zones []string
	for _, domain := range response.Response.DomainList {
		zones = append(zones, *domain.Name)
	}
	return zones, nil
}
