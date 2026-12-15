package questeldomains

import (
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/DNSControl/dnscontrol/v5/models"
)

// fakeAPI is a minimal stand-in for the customer API: one zone, its record sets,
// change requests and jobs.
type fakeAPI struct {
	mu             sync.Mutex
	rrsets         []apiRRset
	open           []changeRequest
	patches        []map[string]any
	cancelled      []int
	submitStatus   string
	jobStatuses    []string
	runningJobs    int
	jobListQueries []string
	crListQueries  []string
	approvalStates []string
	// legacy answers like an API before the open counts in meta.zone and before several
	// statuses in one change request filter.
	legacy bool
	calls  map[string]int
}

func (f *fakeAPI) handler(t *testing.T) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if r.Header.Get("Authorization") != "Bearer secret" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = io.WriteString(w, `{"code":"UNAUTHENTICATED","message":"no token"}`)
			return
		}
		write := func(data any, meta any) {
			w.Header().Set("Content-Type", "application/json")
			body := map[string]any{"data": data}
			if meta != nil {
				body["meta"] = meta
			}
			_ = json.NewEncoder(w).Encode(body)
		}
		path := strings.TrimPrefix(r.URL.Path, "/v1")
		if f.calls == nil {
			f.calls = map[string]int{}
		}
		f.calls[r.Method+" "+path]++
		switch {
		case r.Method == http.MethodGet && path == "/zones/example.com/rrsets":
			last := 1
			meta := map[string]any{"pagination": map[string]any{"page": 1, "last_page": last}}
			if !f.legacy {
				openRequests := 0
				for _, cr := range f.open {
					if cr.Status == "pending_approval" || cr.Status == "scheduled" {
						openRequests++
					}
				}
				meta["zone"] = map[string]any{"open_dns_jobs": f.runningJobs, "open_change_requests": openRequests}
			}
			write(f.rrsets, meta)
		case r.Method == http.MethodGet && path == "/dns-jobs":
			f.jobListQueries = append(f.jobListQueries, r.URL.Query().Get("status"))
			n := 0
			if slices.Contains(strings.Split(r.URL.Query().Get("status"), ","), "queued") && f.runningJobs > 0 {
				n = 1
				f.runningJobs--
			}
			list := make([]map[string]any, n)
			for i := range list {
				list[i] = map[string]any{"id": "dns_1"}
			}
			write(list, nil)
		case r.Method == http.MethodGet && path == "/change-requests":
			filter := r.URL.Query().Get("status")
			f.crListQueries = append(f.crListQueries, filter)
			if f.legacy && strings.Contains(filter, ",") {
				w.WriteHeader(http.StatusUnprocessableEntity)
				_, _ = io.WriteString(w, `{"code":"VALIDATION_FAILED","message":"The selected status is invalid."}`)
				return
			}
			var list []changeRequest
			for _, cr := range f.open {
				if slices.Contains(strings.Split(filter, ","), cr.Status) {
					list = append(list, cr)
				}
			}
			write(list, nil)
		case r.Method == http.MethodGet && strings.HasPrefix(path, "/change-requests/"):
			for _, cr := range f.open {
				if "/change-requests/"+itoa(cr.ID) == path {
					if len(f.approvalStates) > 0 {
						cr.Status = f.approvalStates[0]
						f.approvalStates = f.approvalStates[1:]
						if cr.Status == "applied" {
							id := "dns_9"
							cr.JobID = &id
						}
					}
					write(cr, nil)
					return
				}
			}
			w.WriteHeader(http.StatusNotFound)
		case r.Method == http.MethodPost && strings.HasSuffix(path, "/cancel"):
			id := strings.TrimSuffix(strings.TrimPrefix(path, "/change-requests/"), "/cancel")
			f.cancelled = append(f.cancelled, atoi(id))
			write(map[string]any{"status": "cancelled"}, nil)
		case r.Method == http.MethodPatch && path == "/zones/example.com/rrsets":
			if r.Header.Get("Idempotency-Key") == "" {
				t.Errorf("write without Idempotency-Key")
			}
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			f.patches = append(f.patches, body)
			status := f.submitStatus
			if status == "" {
				status = "applied"
			}
			resp := map[string]any{"change_request_id": 77, "status": status, "next": "..."}
			if status == "applied" {
				resp["job_id"] = "dns_5"
			}
			if status == "pending_approval" {
				f.open = append(f.open, changeRequest{ID: 77, Action: "patch_rrsets", Status: "pending_approval"})
			}
			w.WriteHeader(http.StatusAccepted)
			write(resp, nil)
		case r.Method == http.MethodGet && strings.HasPrefix(path, "/jobs/"):
			status := "succeeded"
			if len(f.jobStatuses) > 0 {
				status = f.jobStatuses[0]
				f.jobStatuses = f.jobStatuses[1:]
			}
			write(map[string]any{"id": strings.TrimPrefix(path, "/jobs/"), "status": status, "final": status == "succeeded" || status == "failed"}, nil)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.String())
			w.WriteHeader(http.StatusNotFound)
		}
	})
}

func itoa(i int) string { return strings.TrimSpace(strings.ReplaceAll(jsonString(i), `"`, "")) }
func jsonString(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}
func atoi(s string) int {
	var n int
	_ = json.Unmarshal([]byte(s), &n)
	return n
}

func newTestProvider(t *testing.T, f *fakeAPI, creds map[string]string) *questeldomainsProvider {
	t.Helper()
	server := httptest.NewServer(f.handler(t))
	t.Cleanup(server.Close)
	m := map[string]string{"api_url": server.URL + "/v1", "api_token": "secret"}
	maps.Copy(m, creds)
	// httptest serves http on 127.0.0.1, which Initialize allows for local tests.
	p := &questeldomainsProvider{}
	if err := p.Initialize(m, nil, nil); err != nil {
		t.Fatal(err)
	}
	p.api.sleep = func(time.Duration) {}
	return p
}

func exampleZone() []apiRRset {
	return []apiRRset{
		{Name: "example.com", Type: "SOA", TTL: new(uint32(3600)), Records: []apiRecord{{Content: "ns1.example.net. hostmaster.example.com. 1 7200 900 1209600 3600"}}},
		{Name: "example.com", Type: "NS", TTL: new(uint32(3600)), Records: []apiRecord{{Content: "ns1.example.net."}, {Content: "ns2.example.net."}}},
		{Name: "www.example.com", Type: "A", TTL: new(uint32(300)), Records: []apiRecord{{Content: "192.0.2.1"}}},
		{Name: "example.com", Type: "MX", TTL: new(uint32(3600)), Records: []apiRecord{{Content: "10 mail.example.com."}}},
		{Name: "example.com", Type: "TXT", TTL: new(uint32(3600)), Records: []apiRecord{{Content: `"v=spf1 -all"`}}},
		{Name: "old.example.com", Type: "A", TTL: new(uint32(300)), Records: []apiRecord{{Content: "192.0.2.9"}, {Content: "192.0.2.10", Disabled: true}}},
	}
}

// desired builds the zone dnsconfig.js would describe: www moves, old goes, the rest stays.
func desired(t *testing.T) *models.DomainConfig {
	t.Helper()
	dc := &models.DomainConfig{Name: "example.com"}
	dc.PopulateNamesFromRaw("example.com")
	add := func(label string, ttl uint32, typ, content string) {
		rc, err := dc.NewRecordConfigParse(label, ttl, typ, content)
		if err != nil {
			t.Fatal(err)
		}
		dc.Records = append(dc.Records, rc)
	}
	add("@", 3600, "NS", "ns1.example.net.")
	add("@", 3600, "NS", "ns2.example.net.")
	add("www", 300, "A", "192.0.2.2")
	add("@", 3600, "MX", "10 mail.example.com.")
	add("@", 3600, "TXT", `"v=spf1 -all"`)
	return dc
}

func corrections(t *testing.T, p *questeldomainsProvider) []*models.Correction {
	t.Helper()
	dc := desired(t)
	existing, err := p.GetZoneRecords(dc)
	if err != nil {
		t.Fatal(err)
	}
	cs, _, err := p.GetZoneRecordsCorrections(dc, existing)
	if err != nil {
		t.Fatal(err)
	}
	return cs
}

func runAll(cs []*models.Correction) error {
	for _, c := range cs {
		if c.F != nil {
			if err := c.F(); err != nil {
				return err
			}
		}
	}
	return nil
}

func TestReadsRecordsWithoutSOAAndDisabledValues(t *testing.T) {
	p := newTestProvider(t, &fakeAPI{rrsets: exampleZone()}, nil)
	dc := desired(t)
	existing, err := p.GetZoneRecords(dc)
	if err != nil {
		t.Fatal(err)
	}
	for _, rc := range existing {
		if rc.Type == "SOA" {
			t.Errorf("SOA must not be returned")
		}
		if rc.GetLabel() == "old" && rc.GetTargetField() == "192.0.2.10" {
			t.Errorf("disabled value must not be returned")
		}
	}
	if len(existing) != 6 {
		t.Errorf("expected 6 records, got %d", len(existing))
	}
}

func TestPushSendsOneChangeRequestAndWaitsForTheJob(t *testing.T) {
	f := &fakeAPI{rrsets: exampleZone(), jobStatuses: []string{"queued", "processing", "succeeded"}}
	p := newTestProvider(t, f, nil)
	cs := corrections(t, p)
	if err := runAll(cs); err != nil {
		t.Fatal(err)
	}
	if len(f.patches) != 1 {
		t.Fatalf("expected one PATCH, got %d", len(f.patches))
	}
	ops := f.patches[0]["operations"].([]any)
	got := map[string]string{}
	for _, raw := range ops {
		op := raw.(map[string]any)
		got[op["name"].(string)+" "+op["type"].(string)] = op["changetype"].(string)
	}
	if got["www.example.com. A"] != "replace" || got["old.example.com. A"] != "delete" || len(got) != 2 {
		t.Errorf("unexpected operations %v", got)
	}
	if len(f.jobStatuses) != 0 {
		t.Errorf("job was not followed to the end")
	}
}

func TestJobPollingStartsFastThenBacksOff(t *testing.T) {
	f := &fakeAPI{rrsets: exampleZone(), jobStatuses: []string{"queued", "processing", "processing", "processing", "processing", "processing", "succeeded"}}
	p := newTestProvider(t, f, nil)
	var slept []time.Duration
	p.api.sleep = func(d time.Duration) { slept = append(slept, d) }
	if err := p.api.waitForJob("dns_5", time.Hour); err != nil {
		t.Fatal(err)
	}
	want := []time.Duration{500 * time.Millisecond, 500 * time.Millisecond, time.Second, 2 * time.Second, 3 * time.Second, 3 * time.Second}
	if !slices.Equal(slept, want) {
		t.Errorf("poll delays = %v, want %v", slept, want)
	}
}

func TestPendingApprovalFailsThePushWithoutWaiting(t *testing.T) {
	f := &fakeAPI{rrsets: exampleZone(), submitStatus: "pending_approval"}
	p := newTestProvider(t, f, nil)
	err := runAll(corrections(t, p))
	if err == nil || !strings.Contains(err.Error(), "change request 77 waits for approval") {
		t.Fatalf("expected the pending approval as error, got %v", err)
	}
}

func TestWaitsForTheApprovalWhenAsked(t *testing.T) {
	f := &fakeAPI{rrsets: exampleZone(), submitStatus: "pending_approval", approvalStates: []string{"pending_approval", "applied"}}
	p := newTestProvider(t, f, map[string]string{"wait_for_approval": "true"})
	if err := runAll(corrections(t, p)); err != nil {
		t.Fatal(err)
	}
}

func TestDoesNotFileTheSameChangeTwice(t *testing.T) {
	f := &fakeAPI{rrsets: exampleZone()}
	open := changeRequest{ID: 12, Action: "patch_rrsets", Status: "pending_approval"}
	open.Payload.Operations = append(open.Payload.Operations,
		struct {
			Name       string      `json:"name"`
			Type       string      `json:"type"`
			TTL        *uint32     `json:"ttl"`
			ChangeType string      `json:"changetype"`
			Records    []apiRecord `json:"records"`
		}{Name: "www.example.com.", Type: "A", TTL: new(uint32(300)), ChangeType: "update", Records: []apiRecord{{Content: "192.0.2.2"}}},
		struct {
			Name       string      `json:"name"`
			Type       string      `json:"type"`
			TTL        *uint32     `json:"ttl"`
			ChangeType string      `json:"changetype"`
			Records    []apiRecord `json:"records"`
		}{Name: "old.example.com.", Type: "A", ChangeType: "delete"},
	)
	f.open = []changeRequest{open}
	p := newTestProvider(t, f, nil)
	err := runAll(corrections(t, p))
	if err == nil || !strings.Contains(err.Error(), "change request 12 waits for approval") {
		t.Fatalf("expected the open request as error, got %v", err)
	}
	if len(f.patches) != 0 {
		t.Errorf("the same change must not be submitted again")
	}
}

func TestADifferentOpenChangeBlocksUnlessOwnAndWithdrawn(t *testing.T) {
	other := changeRequest{ID: 13, Action: "patch_rrsets", Status: "scheduled", CanCancel: true}
	f := &fakeAPI{rrsets: exampleZone(), open: []changeRequest{other}}
	p := newTestProvider(t, f, nil)
	err := runAll(corrections(t, p))
	if err == nil || !strings.Contains(err.Error(), "open change request 13") {
		t.Fatalf("expected a conflict, got %v", err)
	}
	if len(f.patches) != 0 {
		t.Fatalf("nothing may be submitted on a conflict")
	}

	f2 := &fakeAPI{rrsets: exampleZone(), open: []changeRequest{other}}
	p2 := newTestProvider(t, f2, map[string]string{"withdraw_own_open": "true"})
	if err := runAll(corrections(t, p2)); err != nil {
		t.Fatal(err)
	}
	if len(f2.cancelled) != 1 || f2.cancelled[0] != 13 || len(f2.patches) != 1 {
		t.Errorf("expected request 13 withdrawn and one new submission, got cancelled=%v patches=%d", f2.cancelled, len(f2.patches))
	}
}

func TestWaitsForRunningJobsBeforeReading(t *testing.T) {
	f := &fakeAPI{rrsets: exampleZone(), runningJobs: 2}
	p := newTestProvider(t, f, nil)
	if _, err := p.GetZoneRecords(desired(t)); err != nil {
		t.Fatal(err)
	}
	if f.runningJobs != 0 {
		t.Errorf("records were read while jobs were still running")
	}
	// One list call per check, asking for queued and processing jobs together.
	want := []string{"queued,processing", "queued,processing", "queued,processing"}
	if !slices.Equal(f.jobListQueries, want) {
		t.Errorf("job list queries = %q, want %q", f.jobListQueries, want)
	}
}

func TestWaitsForRunningJobsBeforeReadingOnAnOlderAPI(t *testing.T) {
	f := &fakeAPI{rrsets: exampleZone(), runningJobs: 2, legacy: true}
	p := newTestProvider(t, f, nil)
	if _, err := p.GetZoneRecords(desired(t)); err != nil {
		t.Fatal(err)
	}
	if f.runningJobs != 0 {
		t.Errorf("records were read while jobs were still running")
	}
	// Without the count, the second read checks the jobs first, as before.
	if _, err := p.GetZoneRecords(desired(t)); err != nil {
		t.Fatal(err)
	}
	if got := f.calls["GET /zones/example.com/rrsets"]; got != 3 {
		t.Errorf("record set reads = %d, want 3 (one to learn the API has no count, then one per read)", got)
	}
}

func TestAQuietZoneCostsOneReadPerCheck(t *testing.T) {
	f := &fakeAPI{rrsets: exampleZone()}
	p := newTestProvider(t, f, nil)
	if err := runAll(corrections(t, p)); err != nil {
		t.Fatal(err)
	}
	if len(f.patches) != 1 {
		t.Fatalf("expected one submission, got %d", len(f.patches))
	}
	// The record set list reports no open job and no open change request: no separate checks.
	for _, call := range []string{"GET /dns-jobs", "GET /change-requests"} {
		if f.calls[call] != 0 {
			t.Errorf("%s called %d times, want 0", call, f.calls[call])
		}
	}
	if got := f.calls["GET /zones/example.com/rrsets"]; got != 1 {
		t.Errorf("record set reads = %d, want 1", got)
	}
}

func TestOpenChangeRequestsAreListedInOneCall(t *testing.T) {
	other := changeRequest{ID: 13, Action: "patch_rrsets", Status: "scheduled"}
	f := &fakeAPI{rrsets: exampleZone(), open: []changeRequest{other}}
	p := newTestProvider(t, f, nil)
	if err := runAll(corrections(t, p)); err == nil || !strings.Contains(err.Error(), "open change request 13") {
		t.Fatalf("expected a conflict with request 13, got %v", err)
	}
	if want := []string{"pending_approval,scheduled"}; !slices.Equal(f.crListQueries, want) {
		t.Errorf("change request queries = %q, want %q", f.crListQueries, want)
	}

	// An API that takes one status per call is asked per status from then on.
	f2 := &fakeAPI{rrsets: exampleZone(), open: []changeRequest{other}, legacy: true}
	p2 := newTestProvider(t, f2, nil)
	for range 2 {
		if err := runAll(corrections(t, p2)); err == nil || !strings.Contains(err.Error(), "open change request 13") {
			t.Fatalf("expected a conflict with request 13, got %v", err)
		}
	}
	want := []string{"pending_approval,scheduled", "pending_approval", "scheduled", "pending_approval", "scheduled"}
	if !slices.Equal(f2.crListQueries, want) {
		t.Errorf("change request queries = %q, want %q", f2.crListQueries, want)
	}
}

func TestNoChangesNoCorrections(t *testing.T) {
	f := &fakeAPI{rrsets: exampleZone()[:5]}
	f.rrsets[2] = apiRRset{Name: "www.example.com", Type: "A", TTL: new(uint32(300)), Records: []apiRecord{{Content: "192.0.2.2"}}}
	p := newTestProvider(t, f, nil)
	for _, c := range corrections(t, p) {
		if c.F != nil {
			t.Errorf("unexpected correction %q", c.Msg)
		}
	}
}

func TestRejectsPlainHTTP(t *testing.T) {
	p := &questeldomainsProvider{}
	if err := p.Initialize(map[string]string{"api_url": "http://api.example.com/v1", "api_token": "x"}, nil, nil); err == nil {
		t.Error("an http URL must be refused")
	}
	if err := p.Initialize(map[string]string{"api_url": "https://api.example.com/v1"}, nil, nil); err == nil {
		t.Error("a missing token must be refused")
	}
}
