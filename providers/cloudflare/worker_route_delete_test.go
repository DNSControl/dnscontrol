package cloudflare

import (
	"io"
	"net/http"
	"strings"
	"testing"

	cloudflare "github.com/DNSControl/dnscontrol/v5/providers/cloudflare/cfapi"
)

// newWorkerRouteTestProvider returns a provider whose API requests are served by handler.
func newWorkerRouteTestProvider(t *testing.T, handler func(r *http.Request) (status int, body string)) *cloudflareProvider {
	t.Helper()
	transport := initializationTransport(func(r *http.Request) (*http.Response, error) {
		status, body := handler(r)
		return &http.Response{
			StatusCode: status,
			Header:     http.Header{"Content-Type": {"application/json"}},
			Body:       io.NopCloser(strings.NewReader(body)),
			Request:    r,
		}, nil
	})
	client, err := cloudflare.NewWithAPIToken("test",
		cloudflare.BaseURL("https://cloudflare.invalid"),
		cloudflare.HTTPClient(&http.Client{Transport: transport}),
		cloudflare.UsingRetryPolicy(0, 0, 0))
	if err != nil {
		t.Fatal(err)
	}
	return &cloudflareProvider{cfClient: client, manageWorkers: true}
}

// Cloudflare's Worker route list can still include a route shortly after it
// was deleted, so deleting a route that is already gone must not be an error.
func TestDeleteWorkerRouteAlreadyDeleted(t *testing.T) {
	c := newWorkerRouteTestProvider(t, func(r *http.Request) (int, string) {
		if r.Method != http.MethodDelete {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL)
		}
		switch r.URL.Path {
		case "/zones/zone-id/workers/routes/gone":
			return http.StatusNotFound, `{"result":null,"success":false,"errors":[{"code":10009,"message":"The route you are trying to access does not exist."}],"messages":[]}`
		case "/zones/zone-id/workers/routes/forbidden":
			return http.StatusForbidden, `{"result":null,"success":false,"errors":[{"code":10000,"message":"Authentication error"}],"messages":[]}`
		default:
			return http.StatusOK, `{"success":true,"result":{"id":"present"}}`
		}
	})

	if err := c.deleteWorkerRoute("present", "zone-id"); err != nil {
		t.Fatalf("deleting an existing route: %v", err)
	}
	if err := c.deleteWorkerRoute("gone", "zone-id"); err != nil {
		t.Fatalf("deleting an already-deleted route should succeed: %v", err)
	}
	if err := c.deleteWorkerRoute("forbidden", "zone-id"); err == nil {
		t.Fatal("an unrelated error should still be an error")
	}
}
