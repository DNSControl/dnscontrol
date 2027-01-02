package openprovider

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestListZonesPagination(t *testing.T) {
	offsets := []string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/auth/login" {
			writeJSON(t, w, http.StatusOK, `{"code":0,"data":{"token":"token"},"desc":""}`)
			return
		}
		offsets = append(offsets, r.URL.Query().Get("offset"))
		if r.URL.Query().Get("provider") != "openprovider" {
			t.Error("zone listing did not select the standard Openprovider DNS service")
		}
		start := 0
		count := pageSize
		if offsets[len(offsets)-1] == "500" {
			start = 500
			count = 1
		}
		zones := make([]apiZone, 0, count)
		for i := range count {
			zones = append(zones, apiZone{ID: int64(start + i), Name: fmt.Sprintf("zone-%03d.example", start+i)})
		}
		data, _ := json.Marshal(zoneListResponse{Results: zones, Total: 501})
		writeJSON(t, w, http.StatusOK, `{"code":0,"data":`+string(data)+`,"desc":""}`)
	}))
	defer server.Close()

	zones, err := testAPIClient(t, server.URL).listZones()
	if err != nil {
		t.Fatalf("listZones: %v", err)
	}
	if len(zones) != 501 {
		t.Fatalf("listZones returned %d zones, want 501", len(zones))
	}
	if strings.Join(offsets, ",") != "0,500" {
		t.Errorf("offsets = %v, want [0 500]", offsets)
	}
}

func TestListZones(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/auth/login" {
			writeJSON(t, w, http.StatusOK, `{"code":0,"data":{"token":"token"},"desc":""}`)
			return
		}
		writeJSON(t, w, http.StatusOK, `{"code":0,"data":{"total":2,"results":[{"id":2,"name":"z.example."},{"id":1,"name":"a.example"}]},"desc":""}`)
	}))
	defer server.Close()

	provider := &openproviderProvider{client: testAPIClient(t, server.URL)}
	zones, err := provider.ListZones()
	if err != nil {
		t.Fatal(err)
	}
	if len(zones) != 2 || zones[0] != "a.example" || zones[1] != "z.example" {
		t.Errorf("zones = %v", zones)
	}
}
