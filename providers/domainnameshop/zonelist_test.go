package domainnameshop

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestListZones(t *testing.T) {
	var gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.RawQuery
		_, _ = io.WriteString(w, `[
			{"id": 1, "domain": "example.com", "services": {"dns": true}},
			{"id": 2, "domain": "example.no"},
			{"id": 3, "domain": "elsewhere.no", "services": {"dns": false}}
		]`)
	}))
	defer srv.Close()
	oldURI := rootAPIURI
	rootAPIURI = srv.URL + "/v0"
	defer func() { rootAPIURI = oldURI }()

	api := &domainNameShopProvider{Token: "t", Secret: "s"}
	zones, err := api.ListZones()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(zones, ",") != "example.com,example.no" {
		t.Errorf("zones = %v", zones)
	}
	if gotQuery != "" {
		t.Errorf("query = %q, want none", gotQuery)
	}
}
