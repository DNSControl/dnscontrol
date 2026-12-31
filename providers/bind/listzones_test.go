package bind

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/DNSControl/dnscontrol/v5/models"
)

func Test_ListZones(t *testing.T) {
	zones := []string{
		"0/26.2.0.192.in-addr.arpa",
		"2.0.192.in-addr.arpa",
		"64/26.2.0.192.in-addr.arpa",
		"example.com",
	}
	for _, format := range []string{"%c.zone", "%U.zone", "db_%f", "db_%a%?_%T"} {
		t.Run(format, func(t *testing.T) {
			c := &bindProvider{directory: t.TempDir(), filenameformat: format}
			for _, zone := range zones {
				fname, err := c.zoneFilePath(&models.DomainConfig{Name: zone, NameRaw: zone, NameUnicode: zone, UniqueName: zone})
				if err != nil {
					t.Fatal(err)
				}
				writeFile(t, fname)
			}
			// Files that are not zones of this provider.
			writeFile(t, filepath.Join(c.directory, "backup", "db_example.net"))
			writeFile(t, filepath.Join(c.directory, "backup", "example.net.zone"))

			got, err := c.ListZones()
			if err != nil {
				t.Fatal(err)
			}
			slices.Sort(got)
			if !slices.Equal(got, zones) {
				t.Errorf("ListZones() = %q, want %q", got, zones)
			}
		})
	}
}

func writeFile(t *testing.T, name string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(name), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, nil, 0o600); err != nil {
		t.Fatal(err)
	}
}
