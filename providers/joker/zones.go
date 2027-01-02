package joker

import (
	"net/url"
	"strings"

	"github.com/DNSControl/dnscontrol/v5/models"
)

// EnsureZoneExists creates a zone if it doesn't exist.
func (api *jokerProvider) EnsureZoneExists(dc *models.DomainConfig) error {
	domain := dc.Name
	// For Joker, all domains you manage automatically have DNS zones available
	// We just need to verify we can access the zone
	_, body, err := api.makeRequest("dns-zone-get", url.Values{"domain": {domain}})
	if err == nil {
		// Zone exists and is accessible - check if it has content
		if strings.TrimSpace(body) != "" {
			// Zone exists with content, no action needed
			return nil
		}
	}

	// Zone doesn't exist or is empty, initialize it
	params := url.Values{}
	params.Set("domain", domain)
	params.Set("zone", "# Zone initialized by dnscontrol")

	_, _, err = api.makeRequest("dns-zone-put", params)
	return err
}
