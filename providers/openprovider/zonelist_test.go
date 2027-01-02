package openprovider

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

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
