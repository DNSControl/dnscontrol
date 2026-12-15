package questeldomains

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// apiClient talks to the questeldomains.com customer API (bearer token, JSON).
// Every DNS write goes through the platform's change requests: approval
// policies, audit and the token's rights apply exactly as in the portal.
type apiClient struct {
	baseURL    string
	token      string
	divisionID string
	http       *http.Client
	// sleep is replaced in tests so polling does not wait.
	sleep func(time.Duration)
	now   func() time.Time

	// legacy is set once the API turned out to lack the open counts in the record set list
	// (meta.zone) or several statuses in one change request filter; it then asks separately.
	legacyCounts   atomic.Bool
	legacyCRFilter atomic.Bool
}

// apiError is the platform's JSON error ({"code": ..., "message": ...}).
type apiError struct {
	Status  int
	Code    string              `json:"code"`
	Message string              `json:"message"`
	Errors  map[string][]string `json:"errors"`
}

func (e *apiError) Error() string {
	var msg strings.Builder
	fmt.Fprintf(&msg, "questeldomains.com API: HTTP %d", e.Status)
	if e.Code != "" {
		msg.WriteString(" " + e.Code)
	}
	if e.Message != "" {
		msg.WriteString(": " + e.Message)
	}
	for field, details := range e.Errors {
		fmt.Fprintf(&msg, " [%s: %s]", field, strings.Join(details, "; "))
	}
	return msg.String()
}

type envelope struct {
	Data json.RawMessage `json:"data"`
	Meta struct {
		Pagination *struct {
			Page     int  `json:"page"`
			LastPage *int `json:"last_page"`
		} `json:"pagination"`
		Zone *zoneState `json:"zone"`
	} `json:"meta"`
}

// zoneState is what the record set list reports about a zone besides its records: its DNS jobs
// that are still queued or processing (counted before the records were read) and its change
// requests that wait for approval or a planned time. A count is nil where the API does not send
// it, for example to a token whose owner may not see jobs or change requests.
type zoneState struct {
	OpenDNSJobs        *int `json:"open_dns_jobs"`
	OpenChangeRequests *int `json:"open_change_requests"`
}

// apiRecord is one value of a record set as the API returns and accepts it.
type apiRecord struct {
	Content  string `json:"content"`
	Disabled bool   `json:"disabled"`
}

// apiRRset is a record set as listed by GET /zones/{zone}/rrsets.
// Name is the FQDN without trailing dot; records are in zone file presentation format.
type apiRRset struct {
	Name    string      `json:"name"`
	Type    string      `json:"type"`
	TTL     *uint32     `json:"ttl"`
	Records []apiRecord `json:"records"`
}

// patchOperation is one record set change of PATCH /zones/{zone}/rrsets.
// "replace" creates or overwrites the whole set, "delete" removes it.
type patchOperation struct {
	Name       string   `json:"name"`
	Type       string   `json:"type"`
	TTL        uint32   `json:"ttl,omitempty"`
	ChangeType string   `json:"changetype"`
	Records    []string `json:"records,omitempty"`
}

// submission is the answer to a DNS write.
type submission struct {
	ChangeRequestID int     `json:"change_request_id"`
	Status          string  `json:"status"`
	JobID           *string `json:"job_id"`
	ExecuteAt       *string `json:"execute_at"`
	Next            string  `json:"next"`
}

// changeRequest is an entry of GET /change-requests (detail adds the payload).
type changeRequest struct {
	ID          int     `json:"id"`
	Action      string  `json:"action"`
	ZoneName    string  `json:"zone_name"`
	Status      string  `json:"status"`
	JobID       *string `json:"job_id"`
	ExecuteAt   *string `json:"execute_at"`
	Overdue     bool    `json:"overdue"`
	CanCancel   bool    `json:"can_cancel"`
	RequestedBy struct {
		ID   int    `json:"id"`
		Name string `json:"name"`
	} `json:"requested_by"`
	Payload struct {
		Operations []struct {
			Name       string      `json:"name"`
			Type       string      `json:"type"`
			TTL        *uint32     `json:"ttl"`
			ChangeType string      `json:"changetype"`
			Records    []apiRecord `json:"records"`
		} `json:"operations"`
	} `json:"payload"`
}

// job is the state of an asynchronous job (GET /jobs/{job}).
type job struct {
	ID           string  `json:"id"`
	Status       string  `json:"status"`
	Final        bool    `json:"final"`
	ErrorMessage *string `json:"error_message"`
}

type zone struct {
	Name string `json:"name"`
}

func newAPIClient(baseURL, token, divisionID string) *apiClient {
	return &apiClient{
		baseURL:    strings.TrimRight(baseURL, "/"),
		token:      token,
		divisionID: divisionID,
		http:       &http.Client{Timeout: 60 * time.Second},
		sleep:      time.Sleep,
		now:        time.Now,
	}
}

func newIdempotencyKey() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 36)
	}
	return "dnscontrol-" + hex.EncodeToString(b)
}

// request sends one call and decodes the envelope. Transient answers (429, 502, 503, 504)
// are retried a few times, honouring Retry-After.
func (c *apiClient) request(method, path string, query url.Values, body any, idempotencyKey string) (*envelope, error) {
	if c.divisionID != "" && method == http.MethodGet {
		if query == nil {
			query = url.Values{}
		}
		if query.Get("division_id") == "" {
			query.Set("division_id", c.divisionID)
		}
	}
	target := c.baseURL + path
	if len(query) > 0 {
		target += "?" + query.Encode()
	}
	var payload []byte
	if body != nil {
		var err error
		if payload, err = json.Marshal(body); err != nil {
			return nil, err
		}
	}

	for attempt := 0; ; attempt++ {
		req, err := http.NewRequest(method, target, bytes.NewReader(payload))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+c.token)
		req.Header.Set("Accept", "application/json")
		req.Header.Set("User-Agent", "dnscontrol-questeldomains")
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		if idempotencyKey != "" {
			req.Header.Set("Idempotency-Key", idempotencyKey)
		}
		resp, err := c.http.Do(req)
		if err != nil {
			if attempt < 3 && (idempotencyKey != "" || method == http.MethodGet) {
				c.sleep(time.Duration(attempt+1) * 2 * time.Second)
				continue
			}
			return nil, err
		}
		raw, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
		resp.Body.Close()
		if err != nil {
			return nil, err
		}
		if (resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 502 && resp.StatusCode <= 504) && attempt < 3 {
			wait := time.Duration(attempt+1) * 2 * time.Second
			if s, convErr := strconv.Atoi(resp.Header.Get("Retry-After")); convErr == nil && s > 0 && s <= 120 {
				wait = time.Duration(s) * time.Second
			}
			c.sleep(wait)
			continue
		}
		if resp.StatusCode >= 400 {
			apiErr := &apiError{Status: resp.StatusCode}
			_ = json.Unmarshal(raw, apiErr)
			return nil, apiErr
		}
		env := &envelope{}
		if len(raw) > 0 {
			if err := json.Unmarshal(raw, env); err != nil {
				return nil, fmt.Errorf("questeldomains.com API: unexpected answer to %s %s: %w", method, path, err)
			}
		}
		return env, nil
	}
}

// getRRsets reads all record sets of a zone, and the zone's open jobs and change requests as the
// first page reports them.
func (c *apiClient) getRRsets(zoneName string) ([]apiRRset, zoneState, error) {
	var all []apiRRset
	var state zoneState
	for page := 1; ; page++ {
		env, err := c.request(http.MethodGet, "/zones/"+url.PathEscape(zoneName)+"/rrsets", url.Values{"page": {strconv.Itoa(page)}, "per_page": {"1000"}}, nil, "")
		if err != nil {
			return nil, zoneState{}, err
		}
		var rrsets []apiRRset
		if err := json.Unmarshal(env.Data, &rrsets); err != nil {
			return nil, zoneState{}, fmt.Errorf("questeldomains.com API: unexpected record sets of %s: %w", zoneName, err)
		}
		if page == 1 && env.Meta.Zone != nil {
			state = *env.Meta.Zone
		}
		all = append(all, rrsets...)
		p := env.Meta.Pagination
		if p == nil || len(rrsets) == 0 || p.LastPage == nil || page >= *p.LastPage {
			return all, state, nil
		}
	}
}

// readQuietZone returns the record sets of a zone once it has no queued or running DNS job, so
// they are the ones the nameservers keep. The record set list counts the open jobs before it
// reads, so a quiet zone costs one call; with open jobs, it waits for them and reads again.
func (c *apiClient) readQuietZone(zoneName string, timeout time.Duration) ([]apiRRset, zoneState, error) {
	if !c.legacyCounts.Load() {
		rrsets, state, err := c.getRRsets(zoneName)
		if err != nil {
			return nil, zoneState{}, err
		}
		if state.OpenDNSJobs != nil && *state.OpenDNSJobs == 0 {
			return rrsets, state, nil
		}
		if state.OpenDNSJobs == nil {
			c.legacyCounts.Store(true)
		}
	}
	if err := c.waitForQuietZone(zoneName, timeout); err != nil {
		return nil, zoneState{}, err
	}
	return c.getRRsets(zoneName)
}

func (c *apiClient) listZones() ([]string, error) {
	var names []string
	for page := 1; ; page++ {
		env, err := c.request(http.MethodGet, "/zones", url.Values{"page": {strconv.Itoa(page)}, "per_page": {"100"}}, nil, "")
		if err != nil {
			return nil, err
		}
		var zones []zone
		if err := json.Unmarshal(env.Data, &zones); err != nil {
			return nil, fmt.Errorf("questeldomains.com API: unexpected zone list: %w", err)
		}
		for _, z := range zones {
			names = append(names, strings.TrimSuffix(z.Name, "."))
		}
		p := env.Meta.Pagination
		if p == nil || len(zones) == 0 || p.LastPage == nil || page >= *p.LastPage {
			return names, nil
		}
	}
}

func (c *apiClient) patchRRsets(zoneName string, ops []patchOperation, reason string) (*submission, error) {
	body := map[string]any{"operations": ops}
	if reason != "" {
		body["reason"] = reason
	}
	env, err := c.request(http.MethodPatch, "/zones/"+url.PathEscape(zoneName)+"/rrsets", nil, body, newIdempotencyKey())
	if err != nil {
		return nil, err
	}
	s := &submission{}
	if err := json.Unmarshal(env.Data, s); err != nil {
		return nil, fmt.Errorf("questeldomains.com API: unexpected answer to the change of %s: %w", zoneName, err)
	}
	return s, nil
}

// openChangeRequests lists the change requests of a zone that wait for approval or for their planned time.
func (c *apiClient) openChangeRequests(zoneName string) ([]changeRequest, error) {
	statuses := []string{"pending_approval,scheduled"}
	if c.legacyCRFilter.Load() {
		statuses = []string{"pending_approval", "scheduled"}
	}
	var open []changeRequest
	for _, status := range statuses {
		env, err := c.request(http.MethodGet, "/change-requests", url.Values{"zone": {zoneName}, "status": {status}, "per_page": {"100"}}, nil, "")
		var apiErr *apiError
		if errors.As(err, &apiErr) && apiErr.Status == http.StatusUnprocessableEntity && strings.Contains(status, ",") {
			// An API that takes one status per call.
			c.legacyCRFilter.Store(true)
			return c.openChangeRequests(zoneName)
		}
		if err != nil {
			return nil, err
		}
		var list []changeRequest
		if err := json.Unmarshal(env.Data, &list); err != nil {
			return nil, fmt.Errorf("questeldomains.com API: unexpected change request list: %w", err)
		}
		open = append(open, list...)
	}
	return open, nil
}

func (c *apiClient) getChangeRequest(id int) (*changeRequest, error) {
	env, err := c.request(http.MethodGet, "/change-requests/"+strconv.Itoa(id), nil, nil, "")
	if err != nil {
		return nil, err
	}
	cr := &changeRequest{}
	if err := json.Unmarshal(env.Data, cr); err != nil {
		return nil, fmt.Errorf("questeldomains.com API: unexpected change request %d: %w", id, err)
	}
	return cr, nil
}

func (c *apiClient) cancelChangeRequest(id int, comment string) error {
	_, err := c.request(http.MethodPost, "/change-requests/"+strconv.Itoa(id)+"/cancel", nil, map[string]string{"comment": comment}, newIdempotencyKey())
	return err
}

// runningJobs counts the DNS jobs of a zone that are queued or running. The status filter takes
// both statuses at once, so each check costs one call against the token's read limit.
func (c *apiClient) runningJobs(zoneName string) (int, error) {
	env, err := c.request(http.MethodGet, "/dns-jobs", url.Values{"zone": {zoneName}, "status": {"queued,processing"}, "per_page": {"100"}}, nil, "")
	if err != nil {
		return 0, err
	}
	var list []json.RawMessage
	if err := json.Unmarshal(env.Data, &list); err != nil {
		return 0, fmt.Errorf("questeldomains.com API: unexpected DNS job list: %w", err)
	}
	return len(list), nil
}

func (c *apiClient) getJob(id string) (*job, error) {
	env, err := c.request(http.MethodGet, "/jobs/"+url.PathEscape(id), nil, nil, "")
	if err != nil {
		return nil, err
	}
	j := &job{}
	if err := json.Unmarshal(env.Data, j); err != nil {
		return nil, fmt.Errorf("questeldomains.com API: unexpected job %s: %w", id, err)
	}
	return j, nil
}

// jobPollDelays is how long to wait between checks of a DNS job. Jobs usually finish within
// a few seconds, so the first checks come quickly instead of always paying a full 3s; after
// that it settles at 3s so a slow job does not hammer the API.
var jobPollDelays = []time.Duration{
	500 * time.Millisecond,
	500 * time.Millisecond,
	1 * time.Second,
	2 * time.Second,
	3 * time.Second,
}

// jobPollDelay returns the delay before poll number attempt+1 (attempt counts from 0).
func jobPollDelay(attempt int) time.Duration {
	if attempt < len(jobPollDelays) {
		return jobPollDelays[attempt]
	}
	return jobPollDelays[len(jobPollDelays)-1]
}

// waitForJob polls a job until it is final. The nameservers have the change once it succeeded.
func (c *apiClient) waitForJob(id string, timeout time.Duration) error {
	deadline := c.now().Add(timeout)
	for attempt := 0; ; attempt++ {
		j, err := c.getJob(id)
		if err != nil {
			return err
		}
		switch {
		case j.Status == "succeeded":
			return nil
		case j.Final || j.Status == "failed" || j.Status == "cancelled":
			msg := j.Status
			if j.ErrorMessage != nil && *j.ErrorMessage != "" {
				msg += ": " + *j.ErrorMessage
			}
			return fmt.Errorf("questeldomains.com: job %s did not succeed (%s)", id, msg)
		}
		if c.now().After(deadline) {
			return fmt.Errorf("questeldomains.com: job %s is still %s after %s; check it with the job id in the portal", id, j.Status, timeout)
		}
		c.sleep(jobPollDelay(attempt))
	}
}

// waitForQuietZone waits until the zone has no queued or running DNS job, so the records read
// afterwards are the ones the nameservers will keep.
func (c *apiClient) waitForQuietZone(zoneName string, timeout time.Duration) error {
	deadline := c.now().Add(timeout)
	for attempt := 0; ; attempt++ {
		n, err := c.runningJobs(zoneName)
		if err != nil {
			return err
		}
		if n == 0 {
			return nil
		}
		if c.now().After(deadline) {
			return fmt.Errorf("questeldomains.com: %d DNS job(s) of %s are still queued or running after %s; try again later", n, zoneName, timeout)
		}
		c.sleep(jobPollDelay(attempt))
	}
}

// waitForApproval polls a change request until it is decided. It returns the job id of an applied
// request; a rejected, cancelled or failed one is an error.
func (c *apiClient) waitForApproval(id int, timeout time.Duration) (string, error) {
	deadline := c.now().Add(timeout)
	for {
		cr, err := c.getChangeRequest(id)
		if err != nil {
			return "", err
		}
		switch cr.Status {
		case "applied":
			if cr.JobID != nil {
				return *cr.JobID, nil
			}
		case "rejected", "cancelled", "failed":
			return "", fmt.Errorf("questeldomains.com: change request %d was %s", id, cr.Status)
		case "scheduled":
			at := ""
			if cr.ExecuteAt != nil {
				at = *cr.ExecuteAt
			}
			return "", fmt.Errorf("questeldomains.com: change request %d was approved and is scheduled for %s", id, at)
		}
		if c.now().After(deadline) {
			return "", errors.New(pendingMessage(id, timeout))
		}
		c.sleep(10 * time.Second)
	}
}

func pendingMessage(id int, waited time.Duration) string {
	msg := fmt.Sprintf("questeldomains.com: change request %d waits for approval in the portal (DNS > Approvals); nothing is published yet", id)
	if waited > 0 {
		msg += fmt.Sprintf(" (waited %s)", waited)
	}
	return msg + ". Run push again after the approval."
}
