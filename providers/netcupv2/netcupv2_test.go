package netcupv2

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/DNSControl/dnscontrol/v5/models"
	"github.com/DNSControl/dnscontrol/v5/pkg/providers"
)

func newTestProvider(t *testing.T, handler http.HandlerFunc) (*netcupv2Provider, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)

	dns, err := providers.CreateDNSProvider("NETCUP_V2", map[string]string{"api-key": "test-token-123"}, nil)
	if err != nil {
		t.Fatalf("CreateDNSProvider failed: %v", err)
	}
	p := dns.(*netcupv2Provider)
	p.client.baseURL = srv.URL + "/v1"
	p.client.httpClient = srv.Client()
	return p, srv
}

func TestInitializeMissingAPIKey(t *testing.T) {
	_, err := providers.CreateDNSProvider("NETCUP_V2", map[string]string{}, nil)
	if err == nil {
		t.Fatal("expected error for missing api-key, got nil")
	}
}

func TestDefinitionBindsZoneCacheToRuntimeInstance(t *testing.T) {
	for _, domain := range []string{"one.example", "two.example"} {
		calls := 0
		p, _ := newTestProvider(t, func(w http.ResponseWriter, r *http.Request) {
			calls++
			if got := r.Header.Get("Authorization"); got != "Bearer test-token-123" {
				t.Errorf("Authorization header = %q, want Bearer test-token-123", got)
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"success":true,"errors":[],"messages":[],"meta":{"pagination":{"page":1,"perPage":100,"totalEntries":1,"previousPage":1,"nextPage":1,"lastPage":1}},"result":[{"id":1,"fqdn":"` + domain + `","isDnsManaged":true}]}`))
		})

		for range 2 {
			zones, err := p.ListZones()
			if err != nil || !reflect.DeepEqual(zones, []string{domain}) {
				t.Fatalf("%s: zones = %v, err = %v", domain, zones, err)
			}
		}
		if calls != 1 {
			t.Fatalf("%s: expected 1 API call (cached), got %d", domain, calls)
		}
	}
}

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

func TestGetNameserversAndGetZoneRecords(t *testing.T) {
	p, _ := newTestProvider(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/domain":
			_, _ = w.Write([]byte(`{
				"success": true, "errors": [], "messages": [],
				"meta": {"pagination": {"page": 1, "perPage": 100, "totalEntries": 1, "previousPage": 1, "nextPage": 1, "lastPage": 1}},
				"result": [{"id": 734633, "fqdn": "cooleurope.at", "isDnsManaged": true}]
			}`))
		case "/v1/domain/734633/dns/revision":
			_, _ = w.Write([]byte(`{
				"success": true, "errors": [], "messages": [],
				"meta": {"pagination": {"page": 1, "perPage": 100, "totalEntries": 2, "previousPage": 1, "nextPage": 1, "lastPage": 1}},
				"result": [
					{"identifier": "draft-1", "state": "draft", "serial": null},
					{"identifier": "rev-active", "state": "active", "serial": 1}
				]
			}`))
		case "/v1/domain/734633/dns/revision/rev-active/record":
			_, _ = w.Write([]byte(`{
				"success": true, "errors": [], "messages": [],
				"meta": {"pagination": {"page": 1, "perPage": 1000, "totalEntries": 7, "previousPage": 1, "nextPage": 1, "lastPage": 1}},
				"result": [
					{"identifier": "soa-1", "name": "@", "type": "SOA", "rdata": "netcup.firstns.cc. dnsadmin.netcup.net. 1 28800 7200 1209600 86400", "ttl": null, "immutable": true},
					{"identifier": "ns-1", "name": "@", "type": "NS", "rdata": "netcup.secondns.at.", "ttl": 86400, "immutable": true},
					{"identifier": "ns-2", "name": "@", "type": "NS", "rdata": "netcup.firstns.cc.", "ttl": 86400, "immutable": true},
					{"identifier": "a-1", "name": "@", "type": "A", "rdata": "91.204.46.175", "ttl": 3600, "immutable": false},
					{"identifier": "txt-1", "name": "@", "type": "TXT", "rdata": "\"v=spf1 ~all\"", "ttl": 3600, "immutable": false},
					{"identifier": "mx-1", "name": "@", "type": "MX", "rdata": "10 mail.cooleurope.at.", "ttl": 3600, "immutable": false},
					{"identifier": "sub-ns", "name": "sub", "type": "NS", "rdata": "ns1.other.example.", "ttl": 3600, "immutable": false}
				]
			}`))
		default:
			t.Errorf("unexpected path: %s", r.URL.Path)
			http.NotFound(w, r)
		}
	})

	ns, err := p.GetNameservers("cooleurope.at")
	if err != nil {
		t.Fatalf("GetNameservers failed: %v", err)
	}
	gotNS := make([]string, len(ns))
	for i, n := range ns {
		gotNS[i] = n.Name
	}
	wantNS := []string{"netcup.firstns.cc", "netcup.secondns.at"}
	if !reflect.DeepEqual(gotNS, wantNS) {
		t.Fatalf("GetNameservers() = %v, want %v", gotNS, wantNS)
	}

	dc := &models.DomainConfig{Name: "cooleurope.at"}
	recs, err := p.GetZoneRecords(dc)
	if err != nil {
		t.Fatalf("GetZoneRecords failed: %v", err)
	}
	if len(recs) != 4 {
		t.Fatalf("expected 4 mutable records (SOA and immutable apex NS filtered), got %d: %v", len(recs), recs)
	}
}

func TestGetZoneRecordsCorrectionsChangeset(t *testing.T) {
	var captured apiChangesetRequest
	changesetCalled := false

	p, _ := newTestProvider(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v1/domain":
			_, _ = w.Write([]byte(`{
				"success": true, "errors": [], "messages": [],
				"meta": {"pagination": {"page": 1, "perPage": 100, "totalEntries": 1, "previousPage": 1, "nextPage": 1, "lastPage": 1}},
				"result": [{"id": 42, "fqdn": "example.com", "isDnsManaged": true}]
			}`))
		case r.Method == http.MethodGet && r.URL.Path == "/v1/domain/42/dns/revision":
			_, _ = w.Write([]byte(`{
				"success": true, "errors": [], "messages": [],
				"meta": {"pagination": {"page": 1, "perPage": 100, "totalEntries": 1, "previousPage": 1, "nextPage": 1, "lastPage": 1}},
				"result": [{"identifier": "rev-1", "state": "active", "serial": 1}]
			}`))
		case r.Method == http.MethodGet && r.URL.Path == "/v1/domain/42/dns/revision/rev-1/record":
			_, _ = w.Write([]byte(`{
				"success": true, "errors": [], "messages": [],
				"meta": {"pagination": {"page": 1, "perPage": 100, "totalEntries": 4, "previousPage": 1, "nextPage": 1, "lastPage": 1}},
				"result": [
					{"identifier": "ns-1", "name": "@", "type": "NS", "rdata": "netcup.firstns.cc.", "ttl": 86400, "immutable": true},
					{"identifier": "a-old", "name": "old", "type": "A", "rdata": "1.1.1.1", "ttl": 300, "immutable": false},
					{"identifier": "a-chg", "name": "www", "type": "A", "rdata": "2.2.2.2", "ttl": 300, "immutable": false},
					{"identifier": "a-keep", "name": "keep", "type": "A", "rdata": "3.3.3.3", "ttl": 300, "immutable": false}
				]
			}`))
		case r.Method == http.MethodPost && r.URL.Path == "/v1/domain/42/changeset":
			changesetCalled = true
			if err := json.NewDecoder(r.Body).Decode(&captured); err != nil {
				t.Fatalf("decode changeset request: %v", err)
			}
			_, _ = w.Write([]byte(`{
				"success": true, "errors": [], "messages": [], "meta": null,
				"result": {"identifier": "rev-2", "state": "active", "serial": 2}
			}`))
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
		}
	})

	dc := &models.DomainConfig{Name: "example.com"}
	existing, err := p.GetZoneRecords(dc)
	if err != nil {
		t.Fatalf("GetZoneRecords failed: %v", err)
	}

	// Desired state: keep apex NS (different TTL to verify it's ignored), keep "keep",
	// change "www", delete "old", create "new".
	dc.Records = models.Records{
		dc.MustNewRecordConfig("@", 300, "NS", "netcup.firstns.cc."),
		dc.MustNewRecordConfig("keep", 300, "A", "3.3.3.3"),
		dc.MustNewRecordConfig("www", 600, "A", "2.2.2.9"),
		dc.MustNewRecordConfig("new", 300, "TXT", "hello world"),
	}

	corrections, changeCount, err := p.GetZoneRecordsCorrections(dc, existing)
	if err != nil {
		t.Fatalf("GetZoneRecordsCorrections failed: %v", err)
	}
	if changeCount != 3 {
		t.Fatalf("actualChangeCount = %d, want 3", changeCount)
	}
	if len(corrections) != 1 {
		t.Fatalf("len(corrections) = %d, want 1 atomic changeset", len(corrections))
	}

	if err := corrections[0].F(); err != nil {
		t.Fatalf("correction.F() failed: %v", err)
	}
	if !changesetCalled {
		t.Fatal("expected POST /v1/domain/42/changeset to be called")
	}
	if !captured.AutoCommit || !captured.Strict {
		t.Fatalf("expected autoCommit=true and strict=true, got autoCommit=%v strict=%v", captured.AutoCommit, captured.Strict)
	}
	if len(captured.Delete) != 2 {
		t.Fatalf("expected 2 deletes (old + previous www), got %+v", captured.Delete)
	}
	if len(captured.Create) != 2 {
		t.Fatalf("expected 2 creates (updated www + new), got %+v", captured.Create)
	}
	foundTXT := false
	for _, c := range captured.Create {
		if c.Name == "new" && c.Type == "TXT" && c.Rdata == `"hello world"` && c.TTL == 300 {
			foundTXT = true
		}
	}
	if !foundTXT {
		t.Fatalf("expected quoted TXT record in creates, got %+v", captured.Create)
	}
}

func TestAPIErrorFormatting(t *testing.T) {
	p, _ := newTestProvider(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"success":false,"errors":[{"code":"unauthorized","message":"Invalid token"}],"messages":[],"meta":null,"result":null}`))
	})

	_, err := p.ListZones()
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if !strings.Contains(err.Error(), "unauthorized: Invalid token") {
		t.Fatalf("unexpected error string: %v", err)
	}
}

func TestAuditRecords(t *testing.T) {
	p := &netcupv2Provider{}
	dc := &models.DomainConfig{Name: "example.com"}

	validHash := strings.Repeat("a", 56) + "._smimecert"
	good := models.Records{
		dc.MustNewRecordConfig("@", 300, "TXT", "plain text with 'single' and `backtick`"),
		dc.MustNewRecordConfig(validHash, 300, "SMIMEA", uint8(3), uint8(1), uint8(1), "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"),
	}
	if errs := p.AuditRecords(good); len(errs) != 0 {
		t.Fatalf("expected no audit errors for valid records, got %v", errs)
	}

	bad := models.Records{
		dc.MustNewRecordConfig("dq", 300, "TXT", `has "double" quotes`),
		dc.MustNewRecordConfig("bs", 300, "TXT", `has \backslash`),
		dc.MustNewRecordConfig("_443._tcp", 300, "SMIMEA", uint8(3), uint8(1), uint8(1), "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"),
	}
	if errs := p.AuditRecords(bad); len(errs) != 3 {
		t.Fatalf("expected 3 audit errors, got %d: %v", len(errs), errs)
	}
}
