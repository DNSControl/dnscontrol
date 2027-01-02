package bind

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"

	"github.com/DNSControl/dnscontrol/v5/models"
	"github.com/DNSControl/dnscontrol/v5/pkg/providers"
)

// SurveyZones reports, for each zone, whether its zone file exists. The
// file name comes from filenameformat, so zones with different tags are
// told apart. The ID is the zone file's path. The nameservers are those of
// default_ns in creds.json. A missing directory means that every zone is
// missing, not an error.
func (c *bindProvider) SurveyZones(zones []*providers.ZoneSurvey) error {
	for _, z := range zones {
		if z.DomainConfig == nil {
			z.Err = errors.New("BIND: SurveyZones needs the zone's DomainConfig")
			continue
		}
		path, err := c.zoneFilePath(z.DomainConfig)
		if err != nil {
			z.Err = err
			continue
		}
		fi, err := os.Stat(path)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			continue // Missing.
		case err != nil:
			z.Err = err
			continue
		case fi.IsDir():
			z.Err = fmt.Errorf("BIND: zone file %q is a directory", path)
			continue
		}
		z.Exists, z.ID = true, path
		z.Nameservers, z.NameserversKnown = slices.Clone(c.nameservers), true
		if z.Nameservers == nil {
			z.Nameservers = []*models.Nameserver{}
		}
	}
	return nil
}
