package netcupv2

import (
	"net/http"
	"reflect"
	"slices"
	"testing"
)

func TestListZonesPaginationAndFiltering(t *testing.T) {
	p, _ := newTestProvider(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Query().Get("page") {
		case "1":
			_, _ = w.Write([]byte(`{
				"success": true, "errors": [], "messages": [],
				"meta": {"pagination": {"page": 1, "perPage": 100, "totalEntries": 3, "previousPage": 1, "nextPage": 2, "lastPage": 2}},
				"result": [
					{"id": 1, "fqdn": "Alpha.Example", "isDnsManaged": true},
					{"id": 2, "fqdn": "legacy.example", "isDnsManaged": false}
				]
			}`))
		case "2":
			_, _ = w.Write([]byte(`{
				"success": true, "errors": [], "messages": [],
				"meta": {"pagination": {"page": 2, "perPage": 100, "totalEntries": 3, "previousPage": 1, "nextPage": 2, "lastPage": 2}},
				"result": [
					{"id": 3, "fqdn": "beta.example", "isDnsManaged": true}
				]
			}`))
		default:
			t.Errorf("unexpected page query: %q", r.URL.RawQuery)
			http.Error(w, "bad page", http.StatusBadRequest)
		}
	})

	zones, err := p.ListZones()
	if err != nil {
		t.Fatalf("ListZones failed: %v", err)
	}
	slices.Sort(zones)
	want := []string{"alpha.example", "beta.example"}
	if !reflect.DeepEqual(zones, want) {
		t.Fatalf("ListZones() = %v, want %v", zones, want)
	}
}
