package nameocean

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestListZones(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"zones":[{"name":"example.com","serial":12,"dnssec":false},{"name":"Example.ORG","serial":3,"dnssec":true}]}`)
	}))
	defer srv.Close()

	p := &nameoceanProvider{}
	if err := p.Initialize(map[string]string{"token": "t", "apiurl": srv.URL}, nil, nil); err != nil {
		t.Fatal(err)
	}
	zones, err := p.ListZones()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(zones, ",") != "example.com,example.org" {
		t.Errorf("ListZones = %v", zones)
	}
}
