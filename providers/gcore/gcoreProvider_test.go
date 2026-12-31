package gcore

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"testing"

	"github.com/DNSControl/dnscontrol/v5/models"
	dnssdk "github.com/G-Core/gcore-dns-sdk-go"
)

// The zone list of the G-Core API is paginated. Accounts with more zones than
// fit in one page must still see all of them.
func TestZoneListPagination(t *testing.T) {
	var zones []dnssdk.Zone
	for i := range 1500 {
		zones = append(zones, dnssdk.Zone{Name: fmt.Sprintf("zone%04d.example", i)})
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("unexpected %s %s: the zone already exists", r.Method, r.URL)
			return
		}
		offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		page := zones[min(offset, len(zones)):min(offset+limit, len(zones))]
		_ = json.NewEncoder(w).Encode(dnssdk.ListZones{Zones: page, TotalAmount: len(zones)})
	}))
	defer srv.Close()

	client := dnssdk.NewClient(dnssdk.PermanentAPIKeyAuth("fake"))
	client.BaseURL, _ = url.Parse(srv.URL)
	c := &gcoreProvider{provider: client, ctx: context.Background()}

	got, err := c.ListZones()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(zones) {
		t.Errorf("ListZones() returned %d zones, want %d", len(got), len(zones))
	}

	if err := c.EnsureZoneExists(&models.DomainConfig{Name: zones[len(zones)-1].Name}); err != nil {
		t.Fatal(err)
	}
}
