package constellix

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/DNSControl/dnscontrol/v5/pkg/zonecache"
)

func TestListZones(t *testing.T) {
	api := newFakeAPI(t)
	api.zones = nil
	for i := range 150 {
		api.zones = append(api.zones, map[string]any{"id": i, "name": fmt.Sprintf("z%d.example", i), "nameservers": testNameservers})
	}
	// Serve the zones in pages of 100, as the API does.
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		page := r.URL.Query().Get("page")
		from := map[string]int{"1": 0, "2": 100}[page]
		to := min(from+100, len(api.zones))
		resp, _ := json.Marshal(map[string]any{"data": api.zones[from:to], "meta": map[string]any{"pagination": map[string]any{"total": len(api.zones)}}})
		_, _ = w.Write(resp)
	}))
	defer server.Close()
	c, _ := testClient(server.URL)
	p := &constellixProvider{client: c}
	p.zones = zonecache.New(p.fetchZones)

	zones, err := p.ListZones()
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, z := range zones {
		seen[z] = true
	}
	if len(zones) != 150 || len(seen) != 150 {
		t.Errorf("ListZones() returned %d zones (%d distinct), want 150", len(zones), len(seen))
	}
}
