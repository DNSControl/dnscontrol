package netcupv2

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/DNSControl/dnscontrol/v5/pkg/version"
)

const (
	defaultBaseURL = "https://api.netcup.com/v1"
	defaultPerPage = 50
)

type apiClient struct {
	baseURL    string
	apiKey     string
	httpClient *http.Client
	userAgent  string
}

func newAPIClient(apiKey string) *apiClient {
	return &apiClient{
		baseURL: defaultBaseURL,
		apiKey:  apiKey,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
		userAgent: "dnscontrol/" + version.Version(),
	}
}

func doJSON[T any](c *apiClient, method, path string, reqBody any) (T, *apiMeta, error) {
	var zero T

	var bodyReader io.Reader
	if reqBody != nil {
		b, err := json.Marshal(reqBody)
		if err != nil {
			return zero, nil, fmt.Errorf("netcup_v2: marshal request body: %w", err)
		}
		bodyReader = bytes.NewReader(b)
	}

	req, err := http.NewRequest(method, strings.TrimRight(c.baseURL, "/")+path, bodyReader)
	if err != nil {
		return zero, nil, fmt.Errorf("netcup_v2: create request %s %s: %w", method, path, err)
	}
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("Accept", "application/json")
	if c.userAgent != "" {
		req.Header.Set("User-Agent", c.userAgent)
	}
	if reqBody != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return zero, nil, fmt.Errorf("netcup_v2: %s %s: %w", method, path, err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return zero, nil, fmt.Errorf("netcup_v2: read response for %s %s: %w", method, path, err)
	}

	var env apiEnvelope[T]
	if err := json.Unmarshal(raw, &env); err != nil {
		if resp.StatusCode >= 400 {
			return zero, nil, fmt.Errorf("netcup_v2: %s %s returned HTTP %d: %s", method, path, resp.StatusCode, strings.TrimSpace(string(raw)))
		}
		return zero, nil, fmt.Errorf("netcup_v2: unmarshal response for %s %s: %w", method, path, err)
	}

	if resp.StatusCode >= 400 || !env.Success {
		return zero, env.Meta, formatAPIError(method, path, resp.StatusCode, env.Errors)
	}

	return env.Result, env.Meta, nil
}

func formatAPIError(method, path string, statusCode int, errs []apiMessage) error {
	if len(errs) == 0 {
		return fmt.Errorf("netcup_v2: %s %s failed with HTTP %d", method, path, statusCode)
	}
	parts := make([]string, 0, len(errs))
	for _, e := range errs {
		if e.Code != "" && e.Message != "" {
			parts = append(parts, fmt.Sprintf("%s: %s", e.Code, e.Message))
		} else if e.Message != "" {
			parts = append(parts, e.Message)
		} else if e.Code != "" {
			parts = append(parts, e.Code)
		}
	}
	return fmt.Errorf("netcup_v2: %s %s failed (HTTP %d): %s", method, path, statusCode, strings.Join(parts, "; "))
}

func (c *apiClient) listDomains() ([]apiDomain, error) {
	var all []apiDomain
	for page := 1; ; page++ {
		path := fmt.Sprintf("/domain?page=%d&perPage=%d", page, defaultPerPage)
		items, meta, err := doJSON[[]apiDomain](c, http.MethodGet, path, nil)
		if err != nil {
			return nil, err
		}
		all = append(all, items...)
		if meta == nil || meta.Pagination == nil || page >= meta.Pagination.LastPage {
			break
		}
	}
	return all, nil
}

func (c *apiClient) getActiveRevision(domainID int) (*apiRevision, error) {
	for page := 1; ; page++ {
		path := fmt.Sprintf("/domain/%d/dns/revision?page=%d&perPage=%d", domainID, page, defaultPerPage)
		revs, meta, err := doJSON[[]apiRevision](c, http.MethodGet, path, nil)
		if err != nil {
			return nil, err
		}
		for i := range revs {
			if strings.EqualFold(revs[i].State, "active") {
				return &revs[i], nil
			}
		}
		if meta == nil || meta.Pagination == nil || page >= meta.Pagination.LastPage {
			break
		}
	}
	return nil, fmt.Errorf("netcup_v2: no active DNS revision found for domain ID %d", domainID)
}

func (c *apiClient) listRecords(domainID int, revisionID string) ([]apiRecord, error) {
	path := fmt.Sprintf("/domain/%d/dns/revision/%s/record", domainID, revisionID)
	items, _, err := doJSON[[]apiRecord](c, http.MethodGet, path, nil)
	if err != nil {
		return nil, err
	}
	return items, nil
}

func (c *apiClient) applyChangeset(domainID int, req apiChangesetRequest) (*apiRevision, error) {
	path := fmt.Sprintf("/domain/%d/changeset", domainID)
	rev, _, err := doJSON[*apiRevision](c, http.MethodPost, path, req)
	if err != nil {
		return nil, err
	}
	return rev, nil
}
