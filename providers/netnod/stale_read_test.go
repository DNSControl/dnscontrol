package netnod

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/DNSControl/dnscontrol/v5/models"
	netnodPrimaryDNS "github.com/netnod/netnod-primary-dns-client"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// The API can still return a record set shortly after it was deleted. Such a
// record set must not be listed, unless this process has written it again.
func TestDeletedRRsetHiddenFromStaleRead(t *testing.T) {
	// The zone read is stale: it always returns both record sets.
	const staleZone = `{"name":"example.com.","rrsets":[` +
		`{"name":"keep.example.com.","type":"A","ttl":300,"records":[{"content":"1.1.1.1"}]},` +
		`{"name":"gone.example.com.","type":"A","ttl":300,"records":[{"content":"2.2.2.2"}]}]}`

	client := netnodPrimaryDNS.NewClient("https://netnod.invalid", "test")
	client.SetHTTPClient(&http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		resp := &http.Response{Header: http.Header{"Content-Type": {"application/json"}}, Request: r}
		switch r.Method {
		case http.MethodGet:
			resp.StatusCode = http.StatusOK
			resp.Body = io.NopCloser(strings.NewReader(staleZone))
		case http.MethodPatch:
			resp.StatusCode = http.StatusNoContent
			resp.Body = io.NopCloser(strings.NewReader(""))
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL)
			resp.StatusCode = http.StatusInternalServerError
			resp.Body = io.NopCloser(strings.NewReader(""))
		}
		return resp, nil
	})})
	dsp := &netnodProvider{client: client}

	keep := netnodPrimaryDNS.Record{Content: "1.1.1.1"}
	gone := netnodPrimaryDNS.Record{Content: "2.2.2.2"}

	// push makes the zone contain exactly the wanted records, and returns how
	// many records the provider listed before and after.
	push := func(wantGone bool) (before, after int) {
		t.Helper()
		dc := models.MustNewDomainConfig("example.com")
		existing, err := dsp.GetZoneRecords(dc)
		if err != nil {
			t.Fatal(err)
		}
		rc, err := toRecordConfig(dc, keep, 300, "keep.example.com.", "A")
		if err != nil {
			t.Fatal(err)
		}
		dc.Records = append(dc.Records, rc)
		if wantGone {
			rc, err := toRecordConfig(dc, gone, 300, "gone.example.com.", "A")
			if err != nil {
				t.Fatal(err)
			}
			dc.Records = append(dc.Records, rc)
		}
		corrections, _, err := dsp.GetZoneRecordsCorrections(dc, existing)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range corrections {
			if c.F != nil {
				if err := c.F(); err != nil {
					t.Fatal(err)
				}
			}
		}
		reread, err := dsp.GetZoneRecords(models.MustNewDomainConfig("example.com"))
		if err != nil {
			t.Fatal(err)
		}
		return len(existing), len(reread)
	}

	if before, after := push(false); before != 2 || after != 1 {
		t.Fatalf("delete: listed %d records before and %d after, expected 2 and 1", before, after)
	}
	if before, after := push(false); before != 1 || after != 1 {
		t.Fatalf("no change: listed %d records before and %d after, expected 1 and 1", before, after)
	}
	if before, after := push(true); before != 1 || after != 2 {
		t.Fatalf("re-create: listed %d records before and %d after, expected 1 and 2", before, after)
	}
}
