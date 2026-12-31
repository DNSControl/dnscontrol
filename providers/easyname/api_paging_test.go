package easyname

import (
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// fakeDomainAPI serves the easyname domain list endpoint from memory.
type fakeDomainAPI struct {
	total        int  // number of domains in the account
	pageCap      int  // maximum page size the server will return
	ignoreParams bool // ignore offset/limit and always return the first page
}

func (f *fakeDomainAPI) RoundTrip(r *http.Request) (*http.Response, error) {
	off, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	lim, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if f.ignoreParams {
		off, lim = 0, f.pageCap
	}
	if lim > f.pageCap {
		lim = f.pageCap
	}
	var items []string
	for i := off; i < off+lim && i < f.total; i++ {
		items = append(items, fmt.Sprintf(`{"id":%d,"domain":"d%d.com"}`, i, i))
	}
	body := `{"status":{"type":"success"},"data":[` + strings.Join(items, ",") + `]}`
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}}, nil
}

// useFakeDomainAPI routes the provider's HTTP requests to api for the rest of the test.
func useFakeDomainAPI(t *testing.T, api *fakeDomainAPI) {
	t.Helper()
	old := http.DefaultTransport
	http.DefaultTransport = api
	t.Cleanup(func() { http.DefaultTransport = old })
}

func TestFetchDomainListPaging(t *testing.T) {
	tests := []struct {
		name string
		api  fakeDomainAPI
		want int
	}{
		{"many pages, last page partial", fakeDomainAPI{total: 583, pageCap: 50}, 583},
		{"exact multiple of page size", fakeDomainAPI{total: 100, pageCap: 50}, 100},
		{"empty account", fakeDomainAPI{total: 0, pageCap: 50}, 0},
		{"server ignores offset/limit", fakeDomainAPI{total: 583, pageCap: 50, ignoreParams: true}, 50},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			useFakeDomainAPI(t, &tt.api)
			c := &easynameProvider{}
			if err := c.fetchDomainList(); err != nil {
				t.Fatalf("fetchDomainList() error: %v", err)
			}
			if got := len(c.domains); got != tt.want {
				t.Errorf("got %d domains, want %d", got, tt.want)
			}
		})
	}
}

// TestGetDomainConcurrent checks that lookups running while the domain list
// is being fetched wait for the complete list instead of failing.
func TestGetDomainConcurrent(t *testing.T) {
	const total = 583
	useFakeDomainAPI(t, &fakeDomainAPI{total: total, pageCap: 50})
	c := &easynameProvider{}

	var wg sync.WaitGroup
	errs := make(chan error, total)
	for i := range total {
		wg.Go(func() {
			if _, err := c.getDomain(fmt.Sprintf("d%d.com", i)); err != nil {
				errs <- err
			}
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
}
