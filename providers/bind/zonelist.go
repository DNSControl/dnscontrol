package bind

import (
	"fmt"
	"io/fs"
	"os"
)

// ListZones returns all the zones in an account.
func (c *bindProvider) ListZones() ([]string, error) {
	if _, err := os.Stat(c.directory); os.IsNotExist(err) {
		return nil, fmt.Errorf("directory %q does not exist", c.directory)
	}

	entries, err := os.ReadDir(c.directory)
	if err != nil {
		return nil, fmt.Errorf("bind ListZones readdir %q: %w",
			c.directory, err)
	}
	var filenames []string
	for _, entry := range entries {
		if !entry.IsDir() {
			filenames = append(filenames, entry.Name())
		}
	}

	// The zone file of a classless reverse zone (RFC2317) is in a
	// subdirectory, because the name of the zone contains a slash.
	// Unreadable subdirectories are skipped.
	subFilenames, err := fs.Glob(os.DirFS(c.directory), "*/*")
	if err != nil {
		return nil, fmt.Errorf("bind ListZones glob %q: %w", c.directory, err)
	}

	zones := extractZonesFromFilenames(c.filenameformat, filenames)
	for _, zone := range extractZonesFromFilenames(c.filenameformat, subFilenames) {
		// Other files in subdirectories (backups, for example) are not
		// zones that DNSControl wrote.
		if classlessReverseZone.MatchString(zone) {
			zones = append(zones, zone)
		}
	}
	return zones, nil
}
