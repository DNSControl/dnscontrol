package noderings

import (
	"fmt"
	"strings"
	"testing"

	"github.com/DNSControl/dnscontrol/v5/models"
)

func TestEnsureZoneExistsAndListZones(t *testing.T) {
	f := &fakeAPI{sets: map[string][]rrset{}}
	for i := range 150 { // two pages
		f.zones = append(f.zones, zone{ID: fmt.Sprintf("p%d", i), Name: fmt.Sprintf("zone%d.test", i)})
	}
	p := newTestProvider(t, f)
	if err := p.EnsureZoneExists(&models.DomainConfig{Name: "new.example"}); err != nil {
		t.Fatal(err)
	}
	if err := p.EnsureZoneExists(&models.DomainConfig{Name: "new.example"}); err != nil {
		t.Fatal(err)
	}
	creates := 0
	for _, r := range f.requests {
		if strings.HasPrefix(r, "POST") {
			creates++
		}
	}
	if creates != 1 {
		t.Errorf("zone created %d times", creates)
	}
	names, err := p.ListZones()
	if err != nil || len(names) != 151 {
		t.Errorf("ListZones: %d names, %v", len(names), err)
	}
}
