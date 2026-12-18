package noderings

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	defaultBaseURL = "https://api.noderings.com/v1"
	pageSize       = 100
	maxAttempts    = 4
)

// zone is a hosted zone of the NodeRings account.
type zone struct {
	ID                  string   `json:"id"`
	Name                string   `json:"name"` // may end with a dot
	AssignedNameservers []string `json:"assignedNameservers"`
}

// rrset is one record set: every value for a name and type. Name is relative
// to the zone ("@" for the apex). Values are in zone file presentation format.
type rrset struct {
	Name   string   `json:"name"`
	Type   string   `json:"type"`
	TTL    flexInt  `json:"ttl"`
	RData  []string `json:"rdata"`
	System bool     `json:"system,omitempty"` // SOA, apex NS and apex DS are managed by NodeRings
}

// flexInt decodes a JSON number or a number sent as a string (the API sends
// 64-bit integers as strings).
type flexInt int64

func (i *flexInt) UnmarshalJSON(b []byte) error {
	s := strings.Trim(string(b), `"`)
	if s == "" || s == "null" {
		*i = 0
		return nil
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return fmt.Errorf("invalid number %q: %w", s, err)
	}
	*i = flexInt(n)
	return nil
}

// apiError is an error answer of the NodeRings API: {"code": <gRPC code>, "message": "..."}.
type apiError struct {
	Status  int
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (e *apiError) Error() string {
	return fmt.Sprintf("NodeRings API HTTP %d: %s", e.Status, e.Message)
}

func isNotFound(err error) bool {
	var ae *apiError
	return errors.As(err, &ae) && (ae.Status == http.StatusNotFound || ae.Code == 5)
}

type apiClient struct {
	baseURL string
	token   string
	orgID   string
	http    *http.Client
	sleep   func(time.Duration)
}

func newAPIClient(baseURL, token, orgID string) *apiClient {
	return &apiClient{
		baseURL: strings.TrimRight(baseURL, "/"),
		token:   token,
		orgID:   orgID,
		http: &http.Client{
			Timeout: 45 * time.Second,
			// Drop idle connections early; a connection that a proxy closed
			// silently makes the next request hang until the timeout.
			Transport: &http.Transport{
				Proxy:               http.ProxyFromEnvironment,
				ForceAttemptHTTP2:   true,
				IdleConnTimeout:     15 * time.Second,
				TLSHandshakeTimeout: 15 * time.Second,
			},
		},
		sleep: time.Sleep,
	}
}

// do sends a request and decodes the answer into out (when out is not nil).
// Rate limits (429) and temporary errors (502, 503, 504) are retried with a
// growing pause.
func (c *apiClient) do(method, path string, query url.Values, body, out any) error {
	var payload []byte
	if body != nil {
		var err error
		if payload, err = json.Marshal(body); err != nil {
			return fmt.Errorf("encoding the request: %w", err)
		}
	}
	u := c.baseURL + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}

	for attempt := 1; ; attempt++ {
		req, err := http.NewRequest(method, u, bytes.NewReader(payload))
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", "Bearer "+c.token)
		req.Header.Set("Accept", "application/json")
		if payload != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		if c.orgID != "" {
			req.Header.Set("X-Organization-ID", c.orgID)
		}

		resp, err := c.http.Do(req)
		if err != nil {
			// Every call here is idempotent (GET, PUT of a whole record set, DELETE),
			// so a timeout or a dropped connection is retried on a fresh connection.
			if attempt < maxAttempts && isTransient(err) {
				c.http.CloseIdleConnections()
				c.sleep(time.Duration(attempt) * time.Second)
				continue
			}
			return fmt.Errorf("NodeRings API %s %s: %w", method, path, err)
		}
		raw, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			return fmt.Errorf("reading the answer of %s %s: %w", method, path, err)
		}

		switch resp.StatusCode {
		case http.StatusTooManyRequests, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
			if attempt < maxAttempts {
				c.sleep(time.Duration(attempt) * time.Second)
				continue
			}
		}

		if resp.StatusCode/100 != 2 {
			ae := &apiError{Status: resp.StatusCode}
			if json.Unmarshal(raw, ae) != nil || ae.Message == "" {
				ae.Message = strings.TrimSpace(string(raw))
				if len(ae.Message) > 300 {
					ae.Message = ae.Message[:300]
				}
			}
			return ae
		}
		if out == nil || len(raw) == 0 {
			return nil
		}
		if err := json.Unmarshal(raw, out); err != nil {
			return fmt.Errorf("decoding the answer of %s %s: %w", method, path, err)
		}
		return nil
	}
}

func (c *apiClient) listZones() ([]zone, error) {
	var all []zone
	for page := 0; ; page++ {
		var resp struct {
			Zones      []zone  `json:"zones"`
			TotalCount flexInt `json:"totalCount"`
		}
		q := url.Values{"page": {strconv.Itoa(page)}, "pageSize": {strconv.Itoa(pageSize)}}
		if err := c.do(http.MethodGet, "/dns/zones", q, nil, &resp); err != nil {
			return nil, err
		}
		all = append(all, resp.Zones...)
		if len(resp.Zones) == 0 || len(all) >= int(resp.TotalCount) {
			return all, nil
		}
	}
}

func (c *apiClient) createZone(name string) (*zone, error) {
	var resp struct {
		Zone zone `json:"zone"`
	}
	if err := c.do(http.MethodPost, "/dns/zones", nil, map[string]string{"name": name}, &resp); err != nil {
		return nil, err
	}
	return &resp.Zone, nil
}

func (c *apiClient) listRRsets(zoneID string) ([]rrset, error) {
	var all []rrset
	path := "/dns/zones/" + url.PathEscape(zoneID) + "/records"
	for page := 0; ; page++ {
		var resp struct {
			Records    []rrset `json:"records"`
			TotalCount flexInt `json:"totalCount"`
		}
		q := url.Values{"page": {strconv.Itoa(page)}, "pageSize": {strconv.Itoa(pageSize)}}
		if err := c.do(http.MethodGet, path, q, nil, &resp); err != nil {
			return nil, err
		}
		all = append(all, resp.Records...)
		if len(resp.Records) == 0 || len(all) >= int(resp.TotalCount) {
			return all, nil
		}
	}
}

// putRRset creates or replaces a whole record set.
func (c *apiClient) putRRset(zoneID string, set rrset) error {
	body := map[string]any{"record": map[string]any{
		"name":  set.Name,
		"type":  set.Type,
		"ttl":   int64(set.TTL),
		"rdata": set.RData,
	}}
	return c.do(http.MethodPut, "/dns/zones/"+url.PathEscape(zoneID)+"/records", nil, body, nil)
}

// deleteRRset removes a record set. Removing a set that does not exist succeeds.
func (c *apiClient) deleteRRset(zoneID, name, rtype string) error {
	q := url.Values{"name": {name}, "type": {rtype}}
	return c.do(http.MethodDelete, "/dns/zones/"+url.PathEscape(zoneID)+"/records", q, nil, nil)
}

// isTransient reports whether a failed request is worth repeating.
func isTransient(err error) bool {
	var ne net.Error
	return errors.As(err, &ne) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, io.EOF)
}
