package domainnameshop

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/DNSControl/dnscontrol/v5/models"
)

// lookupAPI is a fake API whose /domains filter behaves like the real one:
// it returns every domain whose name contains the filter text.
type lookupAPI struct {
	mu      sync.Mutex
	domains map[string]int // name -> id, listed in the order of order
	order   []string
	posts   []string
}

func (f *lookupAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()

	path := strings.TrimPrefix(r.URL.Path, "/v0")
	switch {
	case r.Method == http.MethodGet && path == "/domains":
		filter := r.URL.Query().Get("domain")
		var parts []string
		for _, name := range f.order {
			if strings.Contains(name, filter) {
				parts = append(parts, `{"id":`+strconv.Itoa(f.domains[name])+`,"domain":"`+name+`","nameservers":["ns1.hyp.net"]}`)
			}
		}
		_, _ = io.WriteString(w, "["+strings.Join(parts, ",")+"]")
	case r.Method == http.MethodGet:
		_, _ = io.WriteString(w, "[]")
	case r.Method == http.MethodPost:
		f.posts = append(f.posts, path)
		w.WriteHeader(http.StatusCreated)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

func startLookupAPI(t *testing.T, names ...string) *lookupAPI {
	t.Helper()
	fake := &lookupAPI{domains: map[string]int{}, order: names}
	for i, n := range names {
		fake.domains[n] = i + 1
	}
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	oldURI := rootAPIURI
	rootAPIURI = srv.URL + "/v0"
	t.Cleanup(func() { rootAPIURI = oldURI })
	return fake
}

// The ?domain= filter is a substring match, so looking up example.no also
// returns myexample.no. The exact match must be used, wherever it is listed.
func TestGetDomainPicksExactMatch(t *testing.T) {
	startLookupAPI(t, "myexample.no", "example.no")
	api := &domainNameShopProvider{Token: "t", Secret: "s"}

	id, err := api.getDomainID("example.no")
	if err != nil {
		t.Fatal(err)
	}
	if id != "2" {
		t.Errorf("domain ID = %s, want 2 (example.no)", id)
	}

	if _, err := api.getDomainID("other.no"); err == nil {
		t.Error("lookup of a domain not on the account: expected an error")
	}
}

func TestSameDomain(t *testing.T) {
	for _, tc := range []struct {
		a, b string
		want bool
	}{
		{"example.no", "example.no", true},
		{"Example.NO", "example.no", true},
		{"blåbær.no", "xn--blbr-roah.no", true},
		{"example.no", "myexample.no", false},
	} {
		if got := sameDomain(tc.a, tc.b); got != tc.want {
			t.Errorf("sameDomain(%q, %q) = %v, want %v", tc.a, tc.b, got, tc.want)
		}
	}
}

// Records whose label also appears inside the domain name (a in data.no)
// used to be sent to a mangled domain name ("datno").
func TestCreateRecordLabelInsideDomainName(t *testing.T) {
	fake := startLookupAPI(t, "data.no")
	api := &domainNameShopProvider{Token: "t", Secret: "s"}

	dc, err := models.NewDomainConfig("data.no")
	if err != nil {
		t.Fatal(err)
	}
	existing, err := api.GetZoneRecords(dc)
	if err != nil {
		t.Fatal(err)
	}
	dc.Records = models.Records{
		dc.MustNewRecordConfig("@", 300, "NS", "ns1.hyp.net."),
		dc.MustNewRecordConfig("a", 300, "A", "1.2.3.4"),
	}

	corrections, _, err := api.GetZoneRecordsCorrections(dc, existing)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range corrections {
		if c.F == nil {
			continue
		}
		if err := c.F(); err != nil {
			t.Fatalf("%s: %v", c.Msg, err)
		}
	}
	if strings.Join(fake.posts, ",") != "/domains/1/dns" {
		t.Errorf("POSTs = %v, want [/domains/1/dns]", fake.posts)
	}
}
