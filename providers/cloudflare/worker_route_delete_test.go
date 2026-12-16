package cloudflare

import (
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/DNSControl/dnscontrol/v5/models"
	privatetypesrdata "github.com/DNSControl/dnscontrol/v5/pkg/privatetypes/rdata"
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

// Cloudflare's Worker route list can still include a route shortly after it
// was deleted. Such a route must not be listed.
func TestDeleteWorkerRouteWithStaleList(t *testing.T) {
	c := newWorkerRouteTestProvider(t, func(r *http.Request) (int, string) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/zones/zone-id/workers/routes":
			// The list is stale: route "gone" is always present.
			return http.StatusOK, `{"success":true,"result":[` +
				`{"id":"keep","pattern":"keep.example.com/*","script":"keep_script"},` +
				`{"id":"gone","pattern":"gone.example.com/*","script":"gone_script"}]}`
		case r.Method == http.MethodDelete && r.URL.Path == "/zones/zone-id/workers/routes/gone":
			return http.StatusOK, `{"success":true,"result":{"id":"gone"}}`
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL)
			return http.StatusInternalServerError, `{"success":false}`
		}
	})
	dc, err := models.NewDomainConfig("example.com")
	if err != nil {
		t.Fatal(err)
	}

	recs, err := c.getWorkerRoutes("zone-id", dc)
	if err != nil {
		t.Fatal(err)
	}
	if len(recs) != 2 {
		t.Fatalf("before delete: expected 2 routes, got %d", len(recs))
	}

	if err := c.deleteWorkerRoute("gone", "zone-id"); err != nil {
		t.Fatalf("delete: %v", err)
	}

	recs, err = c.getWorkerRoutes("zone-id", dc)
	if err != nil {
		t.Fatal(err)
	}
	if len(recs) != 1 || recs[0].Original.(cloudflare.WorkerRoute).ID != "keep" {
		t.Fatalf("after delete: expected only route \"keep\", got %d routes", len(recs))
	}
}

// Creating a Worker route waits before returning, so that the route list has
// time to include the new route.
func TestCreateWorkerRouteWaits(t *testing.T) {
	const delay = 50 * time.Millisecond
	defer func(d time.Duration) { workerRouteCreateDelay = d }(workerRouteCreateDelay)
	workerRouteCreateDelay = delay

	fail := false
	c := newWorkerRouteTestProvider(t, func(r *http.Request) (int, string) {
		if r.Method != http.MethodPost || r.URL.Path != "/zones/zone-id/workers/routes" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL)
		}
		if fail {
			return http.StatusBadRequest, `{"result":null,"success":false,"errors":[{"code":10020,"message":"duplicate route"}],"messages":[]}`
		}
		return http.StatusOK, `{"success":true,"result":{"id":"new","pattern":"new.example.com/*","script":"new_script"}}`
	})
	rd := privatetypesrdata.CFWORKERROUTE{When: "new.example.com/*", Then: "new_script"}

	start := time.Now()
	if err := c.createWorkerRoute("zone-id", rd); err != nil {
		t.Fatalf("create: %v", err)
	}
	if elapsed := time.Since(start); elapsed < delay {
		t.Fatalf("create returned after %v, expected it to wait at least %v", elapsed, delay)
	}

	// A failed create must not wait.
	fail = true
	workerRouteCreateDelay = time.Hour
	if err := c.createWorkerRoute("zone-id", rd); err == nil {
		t.Fatal("a failed create should return an error")
	}
}
