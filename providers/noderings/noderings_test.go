package noderings

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/DNSControl/dnscontrol/v5/models"
	"github.com/DNSControl/dnscontrol/v5/pkg/providers"
)

// fakeAPI is a small in-memory NodeRings DNS API.
type fakeAPI struct {
	mu       sync.Mutex
	zones    []zone
	sets     map[string][]rrset // by zone ID
	requests []string
	failures int // answer this many requests with 429 first
}

func (f *fakeAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.requests = append(f.requests, r.Method+" "+r.URL.Path+"?"+r.URL.RawQuery)
	if r.Header.Get("Authorization") != "Bearer tok" {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, `{"code":16,"message":"Authentication required. Please sign in again."}`)
		return
	}
	if f.failures > 0 {
		f.failures--
		w.WriteHeader(http.StatusTooManyRequests)
		return
	}
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	size, _ := strconv.Atoi(q.Get("pageSize"))
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/") // v1 dns zones [id records]
	switch {
	case len(parts) == 3 && r.Method == http.MethodGet:
		end := min(page*size+size, len(f.zones))
		_ = json.NewEncoder(w).Encode(map[string]any{"zones": f.zones[min(page*size, end):end], "totalCount": strconv.Itoa(len(f.zones))})
	case len(parts) == 3 && r.Method == http.MethodPost:
		var body struct{ Name string }
		_ = json.NewDecoder(r.Body).Decode(&body)
		z := zone{ID: fmt.Sprintf("z%d", len(f.zones)+1), Name: body.Name}
		f.zones = append(f.zones, z)
		_ = json.NewEncoder(w).Encode(map[string]any{"zone": z})
	case len(parts) == 5 && r.Method == http.MethodGet:
		sets := f.sets[parts[3]]
		end := min(page*size+size, len(sets))
		_ = json.NewEncoder(w).Encode(map[string]any{"records": sets[min(page*size, end):end], "totalCount": len(sets)})
	case len(parts) == 5 && r.Method == http.MethodPut:
		var body struct{ Record rrset }
		_ = json.NewDecoder(r.Body).Decode(&body)
		f.remove(parts[3], body.Record.Name, body.Record.Type)
		f.sets[parts[3]] = append(f.sets[parts[3]], body.Record)
		_ = json.NewEncoder(w).Encode(body.Record)
	case len(parts) == 5 && r.Method == http.MethodDelete:
		f.remove(parts[3], q.Get("name"), q.Get("type"))
		_, _ = io.WriteString(w, `{"success":true}`)
	default:
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, `{"code":5,"message":"not found"}`)
	}
}

func (f *fakeAPI) remove(zoneID, name, rtype string) {
	var keep []rrset
	for _, s := range f.sets[zoneID] {
		if s.Name != name || s.Type != rtype {
			keep = append(keep, s)
		}
	}
	f.sets[zoneID] = keep
}

func newTestProvider(t *testing.T, f *fakeAPI) *noderingsProvider {
	t.Helper()
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	p := &noderingsProvider{}
	if err := p.Initialize(map[string]string{"api_token": "tok", "api_url": srv.URL + "/v1", "organization_id": "org"}, nil, &providers.CreateOptions{}); err != nil {
		t.Fatal(err)
	}
	p.client.sleep = func(time.Duration) {}
	return p
}

func TestInitialize(t *testing.T) {
	p := &noderingsProvider{}
	if err := p.Initialize(map[string]string{}, nil, &providers.CreateOptions{}); err == nil {
		t.Fatal("expected an error without api_token")
	}
	if err := p.Initialize(map[string]string{"api_token": "x"}, nil, &providers.CreateOptions{}); err != nil {
		t.Fatal(err)
	}
	if p.client.baseURL != defaultBaseURL {
		t.Errorf("baseURL = %q", p.client.baseURL)
	}
}

func TestGetZoneRecords(t *testing.T) {
	f := &fakeAPI{
		zones: []zone{{ID: "z1", Name: "example.com.", AssignedNameservers: []string{"ans1.nrings.io.", "ans2.nrings.io."}}},
		sets: map[string][]rrset{"z1": {
			{Name: "@", Type: "SOA", TTL: 3600, RData: []string{"ans1.nrings.io. hostmaster.nrings.io. 1 10800 3600 604800 3600"}, System: true},
			{Name: "@", Type: "NS", TTL: 3600, RData: []string{"ans1.nrings.io.", "ans2.nrings.io."}, System: true},
			{Name: "@", Type: "NS", TTL: 3600, RData: []string{"ns.other.net."}}, // apex NS never shows up
			{Name: "@", Type: "A", TTL: 300, RData: []string{"192.0.2.1", "192.0.2.2"}},
			{Name: "www", Type: "CNAME", TTL: 300, RData: []string{"example.com."}},
			{Name: "mail.example.com.", Type: "MX", TTL: 300, RData: []string{"10 mx.example.com."}},
			{Name: "txt", Type: "TXT", TTL: 300, RData: []string{`"hello" "world"`}},
			{Name: "sub", Type: "NS", TTL: 300, RData: []string{"ns1.other.net."}},
			{Name: "h", Type: "HINFO", TTL: 300, RData: []string{`"cpu" "os"`}}, // not managed
		}},
	}
	p := newTestProvider(t, f)
	dc := &models.DomainConfig{Name: "example.com"}
	recs, err := p.GetZoneRecords(dc)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, rc := range recs {
		got = append(got, fmt.Sprintf("%s %s %s", rc.GetLabel(), rc.Type, rc.GetRDATA().String()))
	}
	want := []string{
		"@ A 192.0.2.1",
		"@ A 192.0.2.2",
		"www CNAME example.com.",
		"mail MX 10 mx.example.com.",
		`txt TXT "helloworld"`,
		"sub NS ns1.other.net.",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("records:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}

	ns, err := p.GetNameservers("example.com")
	if err != nil || len(ns) != 2 || ns[0].Name != "ans1.nrings.io" {
		t.Errorf("GetNameservers = %v, %v", ns, err)
	}
	if ns, err := p.GetNameservers("missing.com"); err != nil || ns != nil {
		t.Errorf("GetNameservers(missing) = %v, %v", ns, err)
	}
	if _, err := p.GetZoneRecords(&models.DomainConfig{Name: "missing.com"}); err == nil {
		t.Error("expected an error for a missing zone")
	}
}

func TestLabelFromAPI(t *testing.T) {
	dc := &models.DomainConfig{Name: "example.com"}
	for in, want := range map[string]string{
		"@": "@", "": "@", "www": "www", "WWW": "www", "a.b": "a.b",
		"a.b.example.com.": "a.b", "example.com.": "@", "a.example.com": "a",
	} {
		if got := labelFromAPI(dc, in); got != want {
			t.Errorf("labelFromAPI(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCorrections(t *testing.T) {
	f := &fakeAPI{
		zones: []zone{{ID: "z1", Name: "example.com"}},
		sets: map[string][]rrset{"z1": {
			{Name: "www", Type: "A", TTL: 300, RData: []string{"192.0.2.1"}},
			{Name: "keep", Type: "A", TTL: 300, RData: []string{"192.0.2.3"}},
		}},
	}
	p := newTestProvider(t, f)
	dc := &models.DomainConfig{Name: "example.com"}
	existing, err := p.GetZoneRecords(dc)
	if err != nil {
		t.Fatal(err)
	}
	dc.Records = models.Records{
		dc.MustNewRecordConfigParse("www", 300, "CNAME", "target.example.net."),
		dc.MustNewRecordConfigParse("keep", 600, "A", "192.0.2.3"),
		dc.MustNewRecordConfigParse("@", 300, "NS", "ans1.nrings.io."), // dropped: apex NS is managed by NodeRings
		dc.MustNewRecordConfigParse("@", 300, "TXT", `"v=spf1 -all"`),
	}
	corrections, count, err := p.GetZoneRecordsCorrections(dc, existing)
	if err != nil {
		t.Fatal(err)
	}
	if count != 4 {
		t.Errorf("count = %d, want 4", count)
	}
	f.requests = nil
	for _, c := range corrections {
		if c.F != nil {
			if err := c.F(); err != nil {
				t.Fatal(err)
			}
		}
	}
	if !strings.HasPrefix(f.requests[0], "DELETE /v1/dns/zones/z1/records?name=www&type=A") {
		t.Errorf("the delete must run first, got %v", f.requests)
	}
	got := map[string]rrset{}
	for _, s := range f.sets["z1"] {
		got[s.Name+" "+s.Type] = s
	}
	if s := got["www CNAME"]; len(s.RData) != 1 || s.RData[0] != "target.example.net." {
		t.Errorf("www CNAME = %+v", s)
	}
	if s := got["keep A"]; s.TTL != 600 {
		t.Errorf("keep A = %+v", s)
	}
	if s := got["@ TXT"]; len(s.RData) != 1 || s.RData[0] != `"v=spf1 -all"` {
		t.Errorf("@ TXT = %+v", s)
	}
	if _, ok := got["@ NS"]; ok {
		t.Error("apex NS must not be written")
	}
}

func TestEnsureZoneExistsAndListZones(t *testing.T) {
	f := &fakeAPI{sets: map[string][]rrset{}}
	for i := range 150 { // two pages
		f.zones = append(f.zones, zone{ID: fmt.Sprintf("p%d", i), Name: fmt.Sprintf("zone%d.test", i)})
	}
	p := newTestProvider(t, f)
	if err := p.EnsureZoneExists(&models.DomainConfig{Name: "new.example"}); err != nil {
		t.Fatal(err)
	}
	if err := p.EnsureZoneExists(&models.DomainConfig{Name: "new.example"}); err != nil {
		t.Fatal(err)
	}
	creates := 0
	for _, r := range f.requests {
		if strings.HasPrefix(r, "POST") {
			creates++
		}
	}
	if creates != 1 {
		t.Errorf("zone created %d times", creates)
	}
	names, err := p.ListZones()
	if err != nil || len(names) != 151 {
		t.Errorf("ListZones: %d names, %v", len(names), err)
	}
}

func TestErrorsAndRetries(t *testing.T) {
	f := &fakeAPI{zones: []zone{{ID: "z1", Name: "example.com"}}, sets: map[string][]rrset{}, failures: 2}
	p := newTestProvider(t, f)
	if _, err := p.ListZones(); err != nil {
		t.Fatalf("429 should be retried: %v", err)
	}

	f.failures = maxAttempts
	if _, err := p.ListZones(); err == nil {
		t.Error("expected an error after the last attempt")
	}

	p.client.token = "wrong"
	_, err := p.ListZones()
	if err == nil || !strings.Contains(err.Error(), "HTTP 401: Authentication required") {
		t.Errorf("err = %v", err)
	}

	p.client.token = "tok"
	err = p.client.do(http.MethodGet, "/nope", nil, nil, nil)
	if !isNotFound(err) {
		t.Errorf("isNotFound(%v) = false", err)
	}
}

func TestFlexInt(t *testing.T) {
	var v struct{ A, B, C flexInt }
	if err := json.Unmarshal([]byte(`{"A":"120","B":300,"C":null}`), &v); err != nil {
		t.Fatal(err)
	}
	if v.A != 120 || v.B != 300 || v.C != 0 {
		t.Errorf("got %+v", v)
	}
	if err := json.Unmarshal([]byte(`{"A":"x"}`), &v); err == nil {
		t.Error("expected an error")
	}
}

func TestAuditRecords(t *testing.T) {
	dc := &models.DomainConfig{Name: "example.com"}
	errs := (&noderingsProvider{}).AuditRecords(models.Records{
		dc.MustNewRecordConfigParse("a", 10, "A", "192.0.2.1"),
		dc.MustNewRecordConfigParse("b", 300, "A", "192.0.2.1"),
		dc.MustNewRecordConfigParse("c", 100000, "A", "192.0.2.1"),
	})
	if len(errs) != 2 {
		t.Errorf("errs = %v", errs)
	}
}

func TestNormalizeRData(t *testing.T) {
	for _, tc := range []struct{ rtype, in, want string }{
		{"HTTPS", `1 test.com. port="80"`, `1 test.com. port=80`},
		{"HTTPS", `3 example.com. alpn="h2,h3" port="999"`, `3 example.com. alpn=h2,h3 port=999`},
		{"SVCB", `1 . ech="AD7+DQ/A=="`, `1 . ech="AD7+DQ/A=="`},
		{"HTTPS", `0 test.com.`, `0 test.com.`},
		{"LOC", "42 21 54.000 N 71 06 18.000 W -24.05m 30m 0.00m 0.00m", "42 21 54.000 N 71 6 18.000 W -24.05m 30.00m 0.00m 0.00m"},
		{"LOC", "52 00 03.500 N 04 53 32.000 E 2m 1m 10000m 10m", "52 0 3.500 N 4 53 32.000 E 2.00m 1.00m 10000.00m 10.00m"},
		{"A", "1.2.3.4", "1.2.3.4"},
	} {
		if got := normalizeRData(tc.rtype, tc.in); got != tc.want {
			t.Errorf("normalizeRData(%s, %q) = %q, want %q", tc.rtype, tc.in, got, tc.want)
		}
	}
}

func TestRetriesDroppedConnection(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls == 1 {
			conn, _, _ := w.(http.Hijacker).Hijack()
			conn.Close() // the connection dies before any answer
			return
		}
		fmt.Fprint(w, `{"zones":[],"totalCount":0}`)
	}))
	defer srv.Close()
	c := newAPIClient(srv.URL, "t", "")
	c.sleep = func(time.Duration) {}
	if _, err := c.listZones(); err != nil {
		t.Fatalf("listZones: %v", err)
	}
	if calls != 2 {
		t.Fatalf("calls = %d, want 2", calls)
	}
}
