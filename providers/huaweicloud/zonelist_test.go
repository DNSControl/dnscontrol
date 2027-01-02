package huaweicloud

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/DNSControl/dnscontrol/v5/models"
	"github.com/huaweicloud/huaweicloud-sdk-go-v3/core/auth/basic"
	"github.com/huaweicloud/huaweicloud-sdk-go-v3/core/region"
	dnssdk "github.com/huaweicloud/huaweicloud-sdk-go-v3/services/dns/v2"
)

func newTestProvider(t *testing.T, handler http.Handler) *huaweicloudProvider {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)

	auth, err := basic.NewCredentialsBuilder().
		WithAk("test-ak").
		WithSk("test-sk").
		WithProjectId("test-project").
		SafeBuild()
	if err != nil {
		t.Fatal(err)
	}
	reg := region.NewRegion("test-region", srv.URL)
	hcClient, err := dnssdk.DnsClientBuilder().
		WithRegion(reg).
		WithCredential(auth).
		SafeBuild()
	if err != nil {
		t.Fatal(err)
	}
	return &huaweicloudProvider{
		client: dnssdk.NewDnsClient(hcClient),
		region: reg,
	}
}

func TestGetZonesConcurrentSingleFlight(t *testing.T) {
	var listCalls atomic.Int32
	p := newTestProvider(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodGet && r.URL.Path == "/v2/zones" {
			listCalls.Add(1)
			_, _ = w.Write([]byte(`{"zones":[{"id":"z1","name":"a.example.com."},{"id":"z2","name":"b.example.com."}],"links":{}}`))
			return
		}
		if r.Method == http.MethodPost && r.URL.Path == "/v2/zones" {
			_, _ = w.Write([]byte(`{"id":"z3","name":"c.example.com."}`))
			return
		}
		http.NotFound(w, r)
	}))

	var wg sync.WaitGroup
	for i := range 16 {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			domain, wantID := "a.example.com", "z1"
			if i%2 == 1 {
				domain, wantID = "b.example.com", "z2"
			}
			gotID, ok, err := p.getZoneID(domain)
			if err != nil || !ok || gotID != wantID {
				t.Errorf("getZoneID(%q) = (%q, %v, %v), want (%q, true, nil)", domain, gotID, ok, err, wantID)
			}
		}(i)
	}

	wg.Add(2)
	go func() {
		defer wg.Done()
		if _, err := p.ListZones(); err != nil {
			t.Errorf("ListZones() err = %v", err)
		}
	}()
	go func() {
		defer wg.Done()
		dc, _ := models.NewDomainConfig("c.example.com")
		if err := p.EnsureZoneExists(dc); err != nil {
			t.Errorf("EnsureZoneExists() err = %v", err)
		}
	}()
	wg.Wait()

	if got := listCalls.Load(); got != 1 {
		t.Errorf("ListPublicZones called %d times, want 1", got)
	}
}

func TestGetZonesFailureDoesNotPoisonCache(t *testing.T) {
	var page2Fails atomic.Bool
	page2Fails.Store(true)

	p := newTestProvider(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("marker") == "" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"zones":[{"id":"z1","name":"a.example.com."}],"links":{"next":"https://example.invalid/v2/zones?marker=p2"}}`))
			return
		}
		if page2Fails.Swap(false) {
			http.Error(w, "temporary error", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"zones":[{"id":"z2","name":"b.example.com."}],"links":{}}`))
	}))

	if _, _, err := p.getZoneID("a.example.com"); err == nil {
		t.Fatal("first getZoneID expected error on page 2, got nil")
	}
	gotID, ok, err := p.getZoneID("b.example.com")
	if err != nil || !ok || gotID != "z2" {
		t.Fatalf("second getZoneID = (%q, %v, %v), want (\"z2\", true, nil)", gotID, ok, err)
	}
}

func TestListZonesRetriesRateLimit(t *testing.T) {
	origSleep := retrySleep
	retrySleep = time.Millisecond
	t.Cleanup(func() { retrySleep = origSleep })

	var attempts atomic.Int32
	p := newTestProvider(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if attempts.Add(1) == 1 {
			http.Error(w, `{"error_msg":"policy user over ratelimit,limit:100,time:1 minute"}`, http.StatusTooManyRequests)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"zones":[{"id":"z1","name":"a.example.com."}],"links":{}}`))
	}))

	zones, err := p.ListZones()
	if err != nil || len(zones) != 1 || zones[0] != "a.example.com" {
		t.Fatalf("ListZones = (%v, %v), want ([a.example.com], nil)", zones, err)
	}
	if got := attempts.Load(); got != 2 {
		t.Errorf("attempts = %d, want 2", got)
	}
}
