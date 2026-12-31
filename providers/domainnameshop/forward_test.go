package domainnameshop

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/DNSControl/dnscontrol/v5/models"
)

func TestToRecordConfigANAME(t *testing.T) {
	dc, err := models.NewDomainConfig("example.com")
	if err != nil {
		t.Fatal(err)
	}
	rc, err := toRecordConfig(dc, &domainNameShopRecord{Host: "@", Type: "ANAME", Data: "target.example.net.", TTL: 300})
	if err != nil {
		t.Fatal(err)
	}
	if rc.Type != "ALIAS" {
		t.Errorf("type = %q, want ALIAS", rc.Type)
	}
	if got := rc.GetRDATA().String(); got != "target.example.net." {
		t.Errorf("target = %q, want %q", got, "target.example.net.")
	}
}

func TestForwardRoundTrip(t *testing.T) {
	dc, err := models.NewDomainConfig("example.com")
	if err != nil {
		t.Fatal(err)
	}

	for _, fwd := range []domainNameShopForward{
		{Host: "@", Frame: false, URL: "https://www.example.org"},
		{Host: "www", Frame: true, URL: "https://framed.example.org/path?q=1"},
	} {
		rc, err := forwardToRecordConfig(dc, &fwd)
		if err != nil {
			t.Fatal(err)
		}
		wantType := "URL"
		if fwd.Frame {
			wantType = "FRAME"
		}
		if rc.Type != wantType {
			t.Errorf("%s: type = %q, want %q", fwd.Host, rc.Type, wantType)
		}
		if rc.TTL != 0 {
			t.Errorf("%s: TTL = %d, want 0", fwd.Host, rc.TTL)
		}

		back, err := forwardFromRecordConfig("42", rc)
		if err != nil {
			t.Fatal(err)
		}
		if back.Host != fwd.Host || back.Frame != fwd.Frame || back.URL != fwd.URL || back.DomainID != "42" {
			t.Errorf("round trip = %+v, want %+v (domain 42)", *back, fwd)
		}
	}
}

func TestForwardCollisions(t *testing.T) {
	dc, err := models.NewDomainConfig("example.com")
	if err != nil {
		t.Fatal(err)
	}

	ok := models.Records{
		dc.MustNewRecordConfig("@", 0, "URL", "https://example.org"),
		dc.MustNewRecordConfig("@", 300, "MX", 10, "mail.example.org."),
		dc.MustNewRecordConfig("@", 300, "TXT", "v=spf1 -all"),
		dc.MustNewRecordConfig("www", 300, "CNAME", "example.org."),
		dc.MustNewRecordConfig("old", 0, "FRAME", "https://example.org"),
	}
	if errs := forwardCollisions(ok); len(errs) != 0 {
		t.Errorf("unexpected errors: %v", errs)
	}

	for _, conflict := range []*models.RecordConfig{
		dc.MustNewRecordConfig("@", 300, "A", "1.2.3.4"),
		dc.MustNewRecordConfig("@", 300, "AAAA", "2001:db8::1"),
		dc.MustNewRecordConfig("@", 300, "ALIAS", "example.org."),
		dc.MustNewRecordConfig("@", 0, "FRAME", "https://example.net"),
	} {
		recs := models.Records{dc.MustNewRecordConfig("@", 0, "URL", "https://example.org"), conflict}
		if errs := forwardCollisions(recs); len(errs) == 0 {
			t.Errorf("URL + %s on same name: expected an error", conflict.Type)
		}
	}
}

// fakeAPI is a minimal in-memory Domainnameshop API that logs mutating requests.
type fakeAPI struct {
	mu       sync.Mutex
	records  []domainNameShopRecord
	forwards []domainNameShopForward
	log      []string
	bodies   []string
}

func (f *fakeAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()

	path := strings.TrimPrefix(r.URL.Path, "/v0")
	if r.Method != http.MethodGet {
		body, _ := io.ReadAll(r.Body)
		f.log = append(f.log, r.Method+" "+path)
		f.bodies = append(f.bodies, strings.TrimSpace(string(body)))
	}

	switch {
	case r.Method == http.MethodGet && path == "/domains":
		_ = json.NewEncoder(w).Encode([]domainResponse{{ID: 1, Domain: "example.com", Nameservers: []string{"ns1.hyp.net"}}})
	case r.Method == http.MethodGet && path == "/domains/1/dns":
		_ = json.NewEncoder(w).Encode(f.records)
	case r.Method == http.MethodGet && path == "/domains/1/forwards/":
		_ = json.NewEncoder(w).Encode(f.forwards)
	case r.Method == http.MethodPost:
		w.WriteHeader(http.StatusCreated)
	case r.Method == http.MethodPut && strings.Contains(path, "/forwards/"):
		w.WriteHeader(http.StatusOK)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

func TestForwardCorrections(t *testing.T) {
	fake := &fakeAPI{
		records: []domainNameShopRecord{
			{ID: 10, Host: "@", Type: "A", Data: "1.2.3.4", TTL: 3600},
			{ID: 11, Host: "app", Type: "ANAME", Data: "old.example.net", TTL: 3600},
		},
		forwards: []domainNameShopForward{
			{Host: "www", Frame: false, URL: "https://old.example.org"},
			{Host: "gone", Frame: true, URL: "https://gone.example.org"},
		},
	}
	srv := httptest.NewServer(fake)
	defer srv.Close()
	oldURI := rootAPIURI
	rootAPIURI = srv.URL + "/v0"
	defer func() { rootAPIURI = oldURI }()

	api := &domainNameShopProvider{Token: "t", Secret: "s"}
	dc, err := models.NewDomainConfig("example.com")
	if err != nil {
		t.Fatal(err)
	}

	existing, err := api.GetZoneRecords(dc)
	if err != nil {
		t.Fatal(err)
	}

	dc.Records = models.Records{
		dc.MustNewRecordConfig("@", 300, "NS", "ns1.hyp.net."),
		// Replace the apex A record with a forward: the delete must run first.
		dc.MustNewRecordConfig("@", 300, "URL", "https://example.org"),
		// Change an existing forward's target in place.
		dc.MustNewRecordConfig("www", 300, "URL", "https://new.example.org"),
		// Change an ALIAS target.
		dc.MustNewRecordConfig("app", 3600, "ALIAS", "new.example.net."),
		// New ALIAS.
		dc.MustNewRecordConfig("cdn", 3600, "ALIAS", "cdn.example.net."),
	}

	// Skip the apex NS record: it mirrors the nameservers the API reports and
	// is rejected by AuditRecords.
	if errs := api.AuditRecords(dc.Records[1:]); len(errs) != 0 {
		t.Fatalf("audit: %v", errs)
	}

	corrections, n, err := api.GetZoneRecordsCorrections(dc, existing)
	if err != nil {
		t.Fatal(err)
	}
	if n != 6 {
		t.Errorf("actual change count = %d, want 6", n)
	}
	for _, c := range corrections {
		if c.F == nil {
			continue
		}
		if err := c.F(); err != nil {
			t.Fatalf("%s: %v", c.Msg, err)
		}
	}

	want := []string{
		"DELETE /domains/1/dns/10",
		"DELETE /domains/1/forwards/gone",
		"PUT /domains/1/dns/11",
		"PUT /domains/1/forwards/www",
		"POST /domains/1/forwards/",
		"POST /domains/1/dns",
	}
	if strings.Join(fake.log, "\n") != strings.Join(want, "\n") {
		t.Errorf("requests:\n%s\nwant:\n%s", strings.Join(fake.log, "\n"), strings.Join(want, "\n"))
	}

	bodies := map[string]string{}
	for i, l := range fake.log {
		bodies[l] = fake.bodies[i]
	}
	if got := bodies["PUT /domains/1/forwards/www"]; got != `{"host":"www","frame":false,"url":"https://new.example.org"}` {
		t.Errorf("forward update body = %s", got)
	}
	if got := bodies["POST /domains/1/forwards/"]; got != `{"host":"@","frame":false,"url":"https://example.org"}` {
		t.Errorf("forward create body = %s", got)
	}
	for _, l := range []string{"PUT /domains/1/dns/11", "POST /domains/1/dns"} {
		var rec map[string]any
		if err := json.Unmarshal([]byte(bodies[l]), &rec); err != nil {
			t.Fatalf("%s: %v", l, err)
		}
		if rec["type"] != "ANAME" {
			t.Errorf("%s: type = %v, want ANAME", l, rec["type"])
		}
	}
}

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
