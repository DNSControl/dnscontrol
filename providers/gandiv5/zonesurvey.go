package gandiv5

import (
	"fmt"
	"strings"

	"github.com/DNSControl/dnscontrol/v5/models"
	"github.com/DNSControl/dnscontrol/v5/pkg/domaintags"
	"github.com/DNSControl/dnscontrol/v5/pkg/providers"
)

// SurveyZones reports which zones exist from the account's LiveDNS domain
// list (one API call). The ID is the zone name, which is what the API
// uses. The list does not include nameservers, so they are fetched for
// each zone that exists and whose delegation will be checked.
func (client *gandiv5Provider) SurveyZones(zones []*providers.ZoneSurvey) error {
	g := newLiveDNSClient(client)
	domains, err := withRetry("list zones", g.ListDomains)
	if err != nil {
		return err
	}
	exists := make(map[string]bool, len(domains))
	for _, d := range domains {
		exists[domaintags.EfficientToASCII(strings.TrimSuffix(d.FQDN, "."))] = true
	}
	for _, z := range zones {
		if !exists[z.Name] {
			continue // Missing.
		}
		z.Exists, z.ID = true, z.Name
		if !z.WantNameservers {
			continue
		}
		names, err := withRetry("get nameservers of "+z.Name, func() ([]string, error) {
			return g.GetDomainNS(z.Name)
		})
		if err != nil {
			z.Err = fmt.Errorf("GANDI_V5: nameservers of %s: %w", z.Name, err)
			continue
		}
		nss, err := models.ToNameservers(names)
		if err != nil {
			z.Err = err
			continue
		}
		z.Nameservers, z.NameserversKnown = nss, true
	}
	return nil
}
