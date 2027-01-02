package joker

import (
	"fmt"
	"strings"
)

// ListZones returns a list of zones managed by this provider.
func (api *jokerProvider) ListZones() ([]string, error) {
	_, body, err := api.makeRequest("dns-zone-list", nil)
	if err != nil {
		return nil, fmt.Errorf("failed to list zones: %w", err)
	}

	var zones []string
	lines := strings.SplitSeq(strings.TrimSpace(body), "\n")
	for line := range lines {
		line = strings.TrimSpace(line)
		if line != "" && !strings.HasPrefix(line, "#") {
			// dns-zone-list returns domains with expiration dates: "domain.com 2025-12-31"
			// We only need the domain name (first part)
			parts := strings.Fields(line)
			if len(parts) >= 1 {
				zones = append(zones, parts[0])
			}
		}
	}

	return zones, nil
}
