package ns1

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/DNSControl/dnscontrol/v5/models"
	"gopkg.in/ns1/ns1-go.v2/rest"
)

var errNoResponse = errors.New("no response")

// offlineDoer is an HTTP client that gets no response, except for GET requests
// when readsWork is set.
type offlineDoer struct{ readsWork bool }

func (d offlineDoer) Do(req *http.Request) (*http.Response, error) {
	if d.readsWork && req.Method == http.MethodGet {
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("{}"))}, nil
	}
	return nil, errNoResponse
}

func TestRequestErrorIsReturned(t *testing.T) {
	offline := &nsone{Client: rest.NewClient(offlineDoer{})}
	readOnly := &nsone{Client: rest.NewClient(offlineDoer{readsWork: true})}

	dc := models.MustNewDomainConfig("example.com")
	rc, err := dc.NewRecordConfig("@", 300, "A", "192.0.2.1")
	if err != nil {
		t.Fatal(err)
	}
	recs := models.Records{rc}

	for name, call := range map[string]func() error{
		"ListZones":        func() error { _, err := offline.ListZones(); return err },
		"GetNameservers":   func() error { _, err := offline.GetNameservers(dc.Name); return err },
		"EnsureZoneExists": func() error { return offline.EnsureZoneExists(dc) },
		"GetZoneDNSSEC":    func() error { _, err := offline.GetZoneDNSSEC(dc.Name); return err },
		"configureDNSSEC":  func() error { return readOnly.configureDNSSEC(dc.Name, true) },
		"add":              func() error { return offline.add(recs, dc.Name) },
		"modify":           func() error { return offline.modify(recs, dc.Name) },
		"remove":           func() error { return offline.remove(rc.Key(), dc.Name) },
	} {
		t.Run(name, func(t *testing.T) {
			if err := call(); !errors.Is(err, errNoResponse) {
				t.Errorf("error = %v, want %v", err, errNoResponse)
			}
		})
	}
}
