package gandiv5

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/DNSControl/dnscontrol/v5/pkg/providers"
)

var _ providers.ZoneSurveyor = &gandiv5Provider{}

// fakeLiveDNS serves the LiveDNS domain list and nameservers, and records
// the paths it was asked for.
func fakeLiveDNS(t *testing.T, list string, ns map[string]string) (*gandiv5Provider, func() []string) {
	t.Helper()
	var mu sync.Mutex
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		paths = append(paths, r.URL.Path)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/livedns/domains"):
			_, _ = w.Write([]byte(list))
		case strings.HasSuffix(r.URL.Path, "/nameservers"):
			name := strings.TrimSuffix(r.URL.Path[strings.Index(r.URL.Path, "/domains/")+len("/domains/"):], "/nameservers")
			body, ok := ns[name]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				_, _ = w.Write([]byte(`{"code":404,"message":"not found","object":"domain","cause":"Not Found"}`))
				return
			}
			_, _ = w.Write([]byte(body))
		default:
			t.Errorf("unexpected request %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	return &gandiv5Provider{token: "test", apiurl: srv.URL}, func() []string {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(paths)
	}
}

func TestSurveyZones(t *testing.T) {
	client, paths := fakeLiveDNS(t,
		`[{"fqdn":"example.com"},{"fqdn":"xn--d1a.com"},{"fqdn":"nodeleg.com"}]`,
		map[string]string{"example.com": `["ns-1.gandi.net","ns-2.gandi.net"]`, "xn--d1a.com": `[]`},
	)
	zs := []*providers.ZoneSurvey{
		{Name: "example.com", UniqueName: "example.com", WantNameservers: true},
		{Name: "xn--d1a.com", UniqueName: "xn--d1a.com", WantNameservers: true},
		{Name: "nodeleg.com", UniqueName: "nodeleg.com", WantNameservers: false},
		{Name: "missing.com", UniqueName: "missing.com", WantNameservers: true},
	}
	if err := client.SurveyZones(zs); err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, ns := range zs[0].Nameservers {
		names = append(names, ns.Name)
	}
	if !zs[0].Exists || zs[0].ID != "example.com" || !zs[0].NameserversKnown || !slices.Equal(names, []string{"ns-1.gandi.net", "ns-2.gandi.net"}) {
		t.Errorf("example.com: %+v, nameservers %v", zs[0], names)
	}
	if !zs[1].Exists || !zs[1].NameserversKnown || zs[1].Nameservers == nil || len(zs[1].Nameservers) != 0 {
		t.Errorf("xn--d1a.com: %+v", zs[1])
	}
	if !zs[2].Exists || zs[2].NameserversKnown {
		t.Errorf("nodeleg.com: %+v", zs[2])
	}
	if zs[3].Exists || zs[3].ID != "" || zs[3].Err != nil {
		t.Errorf("missing.com: %+v", zs[3])
	}
	// One list call, and nameservers only for zones that exist and want them.
	var nsPaths []string
	lists := 0
	for _, p := range paths() {
		if strings.HasSuffix(p, "/livedns/domains") {
			lists++
		} else {
			nsPaths = append(nsPaths, p[strings.Index(p, "/domains/"):])
		}
	}
	if lists != 1 || !slices.Equal(nsPaths, []string{"/domains/example.com/nameservers", "/domains/xn--d1a.com/nameservers"}) {
		t.Errorf("requests: %d lists, nameservers %v", lists, nsPaths)
	}
}

func TestSurveyZonesNameserverError(t *testing.T) {
	client, _ := fakeLiveDNS(t, `[{"fqdn":"example.com"}]`, nil)
	z := &providers.ZoneSurvey{Name: "example.com", UniqueName: "example.com", WantNameservers: true}
	if err := client.SurveyZones([]*providers.ZoneSurvey{z}); err != nil {
		t.Fatal(err)
	}
	if z.Err == nil {
		t.Errorf("want an error for the zone, got %+v", z)
	}
}
