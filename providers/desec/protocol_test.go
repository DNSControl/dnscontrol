package desec

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

var errNoResponse = errors.New("no response")

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestRequestErrorIsReturned(t *testing.T) {
	transport := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = transport })

	offline := roundTripFunc(func(*http.Request) (*http.Response, error) { return nil, errNoResponse })
	// secondPageFails asks for pagination, and then gets no response.
	secondPageFails := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.RawQuery != "" {
			return nil, errNoResponse
		}
		link := "<" + r.URL.String() + `?cursor=>; rel="first"`
		return &http.Response{
			StatusCode: http.StatusBadRequest,
			Header:     http.Header{"Link": {link}},
			Body:       io.NopCloser(strings.NewReader(`{"detail":"Pagination required."}`)),
		}, nil
	})

	for _, tt := range []struct {
		name      string
		transport http.RoundTripper
		call      func(c *desecProvider) error
	}{
		{"domains", offline, func(c *desecProvider) error { _, err := c.ListZones(); return err }},
		{"records", offline, func(c *desecProvider) error { _, err := c.getRecords("example.com"); return err }},
		{"records, second page", secondPageFails, func(c *desecProvider) error { _, err := c.getRecords("example.com"); return err }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			http.DefaultTransport = tt.transport
			if err := tt.call(&desecProvider{}); !errors.Is(err, errNoResponse) {
				t.Errorf("error = %v, want %v", err, errNoResponse)
			}
		})
	}
}
