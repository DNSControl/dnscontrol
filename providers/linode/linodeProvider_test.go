package linode

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/DNSControl/dnscontrol/v5/models"
)

func TestFixTTL(t *testing.T) {
	for i, test := range []struct {
		given, expected uint32
	}{
		{0, 0},
		{1, 30},
		{30, 30},
		{60, 120},
		{299, 300},
		{300, 300},
		{301, 3600},
		{2419202, 2419200},
		{600, 3600},
		{3600, 3600},
	} {
		found := fixTTL(test.given)
		if found != test.expected {
			t.Errorf("Test %d: Expected %d, but was %d", i, test.expected, found)
		}
	}
}

func TestToRc(t *testing.T) {
	dc, err := models.NewDomainConfig("example.com")
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name       string
		record     domainRecord
		wantTarget string
	}{
		{"A", domainRecord{Name: "www", Type: "A", Target: "192.0.2.1", TTLSec: 300}, "192.0.2.1"},
		{"MX", domainRecord{Name: "@", Type: "MX", Target: "mail.example.net", Priority: 10, TTLSec: 300}, "10 mail.example.net."},
		{"TXT", domainRecord{Name: "@", Type: "TXT", Target: "raw text", TTLSec: 300}, `"raw text"`},
		{"SRV", domainRecord{Name: "_sip._tcp", Type: "SRV", Target: "sip.example.net", Priority: 1, Weight: 2, Port: 5060, TTLSec: 300}, "1 2 5060 sip.example.net."},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			record := tc.record
			rc, err := toRc(dc, &record)
			if err != nil {
				t.Fatal(err)
			}
			if got := rc.GetRDATA().String(); got != tc.wantTarget {
				t.Errorf("target = %q, want %q", got, tc.wantTarget)
			}
		})
	}
}

// handlerTransport serves requests from a handler, without a network listener.
type handlerTransport struct{ h http.Handler }

func (ht handlerTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	w := httptest.NewRecorder()
	ht.h.ServeHTTP(w, r)
	return w.Result(), nil
}

// newTestProvider returns a provider whose API requests are served by h.
func newTestProvider(t *testing.T, h http.Handler) *linodeProvider {
	t.Helper()
	baseURL, err := url.Parse(defaultBaseURL)
	if err != nil {
		t.Fatal(err)
	}
	return &linodeProvider{client: &http.Client{Transport: handlerTransport{h}}, baseURL: baseURL}
}

// Linode's record list can still include a record shortly after it was
// deleted, so deleting a record that is already gone must not be an error.
func TestDeleteAlreadyDeleted(t *testing.T) {
	deleted := false
	api := newTestProvider(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodDelete && r.URL.Path == "/v4/domains/1/records/11":
			if deleted {
				w.WriteHeader(http.StatusBadRequest)
				fmt.Fprint(w, `{"errors":[{"reason":"Domain record not found"}]}`)
				return
			}
			deleted = true
			fmt.Fprint(w, `{}`)
		case r.Method == http.MethodDelete && r.URL.Path == "/v4/domains/1/records/12":
			w.WriteHeader(http.StatusBadRequest)
			fmt.Fprint(w, `{"errors":[{"reason":"Something else is wrong"}]}`)
		case r.Method == http.MethodDelete && r.URL.Path == "/v4/domains/1/records/13":
			w.WriteHeader(http.StatusNotFound)
			fmt.Fprint(w, `{"errors":[{"reason":"Not found"}]}`)
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL)
			w.WriteHeader(http.StatusInternalServerError)
		}
	}))

	if err := api.deleteRecord(1, 11); err != nil {
		t.Fatalf("first delete: %v", err)
	}
	if err := api.deleteRecord(1, 11); err != nil {
		t.Fatalf("deleting an already-deleted record should succeed: %v", err)
	}
	if err := api.deleteRecord(1, 13); err != nil {
		t.Fatalf("a 404 on delete should succeed: %v", err)
	}
	if err := api.deleteRecord(1, 12); err == nil {
		t.Fatal("an unrelated 400 should still be an error")
	}
}

// Linode's record list can still include a record shortly after it was
// deleted. Such a record must not be listed.
func TestDeleteWithStaleList(t *testing.T) {
	api := newTestProvider(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v4/domains/1/records":
			// The list is stale: record 11 is always present.
			fmt.Fprint(w, `{"page":1,"pages":1,"results":2,"data":[`+
				`{"id":10,"type":"A","name":"keep","target":"1.1.1.1"},`+
				`{"id":11,"type":"TXT","name":"gone","target":"simple"}]}`)
		case r.Method == http.MethodDelete && r.URL.Path == "/v4/domains/1/records/11":
			fmt.Fprint(w, `{}`)
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL)
			w.WriteHeader(http.StatusInternalServerError)
		}
	}))

	recs, err := api.getRecords(1)
	if err != nil {
		t.Fatal(err)
	}
	if len(recs) != 2 {
		t.Fatalf("before delete: expected 2 records, got %d", len(recs))
	}

	if err := api.deleteRecord(1, 11); err != nil {
		t.Fatalf("first delete: %v", err)
	}

	recs, err = api.getRecords(1)
	if err != nil {
		t.Fatal(err)
	}
	if len(recs) != 1 || recs[0].ID != 10 {
		t.Fatalf("after delete: expected only record 10, got %+v", recs)
	}
}
