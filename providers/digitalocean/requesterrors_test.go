package digitalocean

import (
	"errors"
	"net/http"
	"testing"

	"github.com/DNSControl/dnscontrol/v5/models"
	"github.com/digitalocean/godo"
)

var errNoResponse = errors.New("no response")

type offlineTransport struct{}

func (offlineTransport) RoundTrip(*http.Request) (*http.Response, error) { return nil, errNoResponse }

func TestRequestErrorIsReturned(t *testing.T) {
	api := &digitaloceanProvider{client: godo.NewClient(&http.Client{Transport: offlineTransport{}})}
	dc := models.MustNewDomainConfig("example.com")

	for name, call := range map[string]func() error{
		"ListZones":        func() error { _, err := api.ListZones(); return err },
		"GetZoneRecords":   func() error { _, err := api.GetZoneRecords(dc); return err },
		"EnsureZoneExists": func() error { return api.EnsureZoneExists(dc) },
	} {
		t.Run(name, func(t *testing.T) {
			if err := call(); !errors.Is(err, errNoResponse) {
				t.Errorf("error = %v, want %v", err, errNoResponse)
			}
		})
	}
}
