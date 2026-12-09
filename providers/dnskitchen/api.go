package dnskitchen

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type apiClient struct {
	baseURL string
	token   string
	http    *http.Client
}

type apiRecord struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	TTL  uint32 `json:"ttl"`
	Type string `json:"type"`
	Data string `json:"data"`
}

type apiRecordRequest struct {
	Name  string `json:"name"`
	TTL   uint32 `json:"ttl"`
	Class string `json:"class"`
	Type  string `json:"type"`
	Data  string `json:"data"`
}

type apiResponse struct {
	Error   string      `json:"error"`
	Result  string      `json:"result"`
	Zones   []string    `json:"zones"`
	Records []apiRecord `json:"records"`
}

func newAPIClient(baseURL, token string) *apiClient {
	return &apiClient{
		baseURL: strings.TrimRight(baseURL, "/"),
		token:   token,
		http:    &http.Client{Timeout: 60 * time.Second},
	}
}

func (c *apiClient) do(method, path string, body any, ok ...int) (*apiResponse, int, error) {
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return nil, 0, err
		}
		reader = bytes.NewReader(encoded)
	}

	req, err := http.NewRequest(method, c.baseURL+path, reader)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("User-Agent", "dnscontrol-dnskitchen")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("DNS Kitchen %s %s: %w", method, path, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)

	out := &apiResponse{}
	_ = json.Unmarshal(raw, out)

	if resp.StatusCode/100 == 2 {
		if !json.Valid(raw) {
			return nil, resp.StatusCode, fmt.Errorf("DNS Kitchen %s %s: response was not JSON: %.200s", method, path, raw)
		}
		return out, resp.StatusCode, nil
	}
	for _, code := range ok {
		if resp.StatusCode == code {
			return out, resp.StatusCode, nil
		}
	}

	message := out.Error
	if message == "" {
		message = out.Result
	}
	if message == "" {
		message = strings.TrimSpace(string(raw))
	}
	return nil, resp.StatusCode, fmt.Errorf("DNS Kitchen %s %s: HTTP %d: %s", method, path, resp.StatusCode, message)
}

func zonePath(zone string) string {
	return url.PathEscape(strings.TrimSuffix(zone, "."))
}

func (c *apiClient) listZones() ([]string, error) {
	out, _, err := c.do(http.MethodGet, "/api/dnscontrol/zones", nil)
	if err != nil {
		return nil, err
	}
	return out.Zones, nil
}

func (c *apiClient) getRecords(zone string) ([]apiRecord, error) {
	out, _, err := c.do(http.MethodGet, "/api/dnscontrol/zone/"+zonePath(zone)+"/records", nil)
	if err != nil {
		return nil, err
	}
	return out.Records, nil
}

func (c *apiClient) createRecord(zone string, r apiRecordRequest) error {
	_, _, err := c.do(http.MethodPost, "/api/dnscontrol/zone/"+zonePath(zone)+"/record", r, http.StatusConflict)
	return err
}

func (c *apiClient) updateRecord(zone, id string, r apiRecordRequest) error {
	_, _, err := c.do(http.MethodPut, "/api/zone/"+zonePath(zone)+"/record/"+url.PathEscape(id), r)
	return err
}

func (c *apiClient) deleteRecord(zone, id string) error {
	_, _, err := c.do(http.MethodDelete, "/api/zone/"+zonePath(zone)+"/record/"+url.PathEscape(id), nil, http.StatusNotFound)
	return err
}
