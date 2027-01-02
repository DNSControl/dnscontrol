package namecheap

import (
	"strings"
	"testing"

	"github.com/DNSControl/dnscontrol/v5/models"
)

func TestToNativeLongTXT(t *testing.T) {
	dc := models.MustNewDomainConfig("example.com")
	rc, err := dc.NewRecordConfig("long", 300, "TXT", strings.Repeat("a", 300))
	if err != nil {
		t.Fatal(err)
	}

	recs, _ := toNative(models.Records{rc})
	if got := recs[0].Address; got != strings.Repeat("a", 300) {
		t.Errorf("address = %q, want the joined value", got)
	}
}
