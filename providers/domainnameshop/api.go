package domainnameshop

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/idna"
)

var rootAPIURI = "https://api.domeneshop.no/v0"

// httpClient is shared so connections are reused. The timeout makes a
// stalled request fail instead of hanging forever.
var httpClient = &http.Client{Timeout: 60 * time.Second}

func (api *domainNameShopProvider) getDomains(domainName string) ([]domainResponse, error) {
	uri := rootAPIURI + "/domains"
	if domainName != "" {
		uri += "?domain=" + url.QueryEscape(domainName)
	}
	req, err := http.NewRequest(http.MethodGet, uri, nil)
	if err != nil {
		return nil, err
	}

	req.SetBasicAuth(api.Token, api.Secret)
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("listing domains: unexpected statuscode: %v", resp.StatusCode)
	}
	var domainResp []domainResponse
	err = json.NewDecoder(resp.Body).Decode(&domainResp)
	if err != nil {
		return nil, err
	}
	return domainResp, nil
}

// getDomain returns the domain's ID and nameservers. The answer is cached:
// it does not change during a run, and without the cache every record
// change costs an extra API call.
func (api *domainNameShopProvider) getDomain(domainName string) (domainResponse, error) {
	api.mu.Lock()
	defer api.mu.Unlock()
	if d, ok := api.domains[domainName]; ok {
		return d, nil
	}
	// The ?domain= filter is a substring match ("example.no" also matches
	// "myexample.no"), so it only narrows the list. Pick the exact match.
	candidates, err := api.getDomains(domainName)
	if err != nil {
		return domainResponse{}, err
	}
	for _, d := range candidates {
		if sameDomain(d.Domain, domainName) {
			if api.domains == nil {
				api.domains = map[string]domainResponse{}
			}
			api.domains[domainName] = d
			return d, nil
		}
	}
	return domainResponse{}, fmt.Errorf("domain %q not found in this Domainnameshop account", domainName)
}

// sameDomain compares domain names case-insensitively and across IDN forms
// (blåbær.no and xn--blbr-roac.no are the same domain).
func sameDomain(a, b string) bool {
	if strings.EqualFold(a, b) {
		return true
	}
	aa, errA := idna.ToASCII(a)
	bb, errB := idna.ToASCII(b)
	return errA == nil && errB == nil && strings.EqualFold(aa, bb)
}

func (api *domainNameShopProvider) getDomainID(domainName string) (string, error) {
	d, err := api.getDomain(domainName)
	if err != nil {
		return "", err
	}
	return strconv.Itoa(d.ID), nil
}

func (api *domainNameShopProvider) getNS(domainName string) ([]string, error) {
	d, err := api.getDomain(domainName)
	if err != nil {
		return nil, err
	}
	return d.Nameservers, nil
}

func (api *domainNameShopProvider) getDNS(domainName string) ([]domainNameShopRecord, error) {
	domainID, err := api.getDomainID(domainName)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequest(http.MethodGet, rootAPIURI+"/domains/"+domainID+"/dns", nil)
	if err != nil {
		return nil, err
	}

	req.SetBasicAuth(api.Token, api.Secret)
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("listing DNS records: unexpected statuscode: %v", resp.StatusCode)
	}

	var domainResponse []domainNameShopRecord
	err = json.NewDecoder(resp.Body).Decode(&domainResponse)
	if err != nil {
		return nil, err
	}

	// Post processing of the data received. Converting to correct types and setting default values.
	for i := range domainResponse {
		// Convert priority from string to Uint, defaulting to 0
		record := &domainResponse[i]
		priority, err := strconv.ParseUint(record.Priority, 10, 16)
		if err != nil {
			record.ActualPriority = 0
		}
		record.ActualPriority = uint16(priority)

		// Convert port from string to Uint, defaulting to 0
		port, err := strconv.ParseUint(record.Port, 10, 16)
		if err != nil {
			record.ActualPort = 0
		}
		record.ActualPort = uint16(port)

		// Convert weight from string ti Uint, defaulting to 0
		weight, err := strconv.ParseUint(record.Weight, 10, 16)
		if err != nil {
			record.ActualWeight = 0
		}
		record.ActualWeight = uint16(weight)

		// Converting the CAA flag from string to correct value
		if record.Type == "CAA" {
			CaaFlag, err := strconv.ParseUint(record.ActualCAAFlag, 10, 8)
			if err != nil {
				record.CAAFlag = 0
			}
			record.CAAFlag = CaaFlag
		}

		// Transform data field to punycode if CNAME or ANAME (ALIAS)
		if record.Type == "CNAME" || record.Type == "ANAME" {
			punycodeData, err := idna.ToASCII(record.Data)
			if err != nil {
				return nil, err
			}
			record.Data = punycodeData
			if !strings.HasSuffix(record.Data, ".") {
				record.Data += "."
			}
		}

		// Normalize the TTL.
		record.TTL = fixTTL(record.TTL)

		// Add domain id
		(&domainResponse[i]).DomainID = domainID
	}

	ns, err := api.getNS(domainName)
	if err != nil {
		return nil, err
	}

	// Adds NS as records
	for _, nameserver := range ns {
		domainResponse = append(domainResponse, domainNameShopRecord{
			ID:       0,
			Host:     "@",
			TTL:      300,
			Type:     "NS",
			Data:     nameserver + ".",
			DomainID: domainID,
		})
	}

	return domainResponse, nil
}

func (api *domainNameShopProvider) deleteRecord(domainID string, recordID string) error {
	return api.sendChangeRequest(http.MethodDelete, rootAPIURI+"/domains/"+domainID+"/dns/"+recordID, nil)
}

func (api *domainNameShopProvider) CreateRecord(domainName string, dnsR *domainNameShopRecord) error {
	domainID, err := api.getDomainID(domainName)
	if err != nil {
		return err
	}

	payloadBuf := new(bytes.Buffer)
	err = json.NewEncoder(payloadBuf).Encode(&dnsR)
	if err != nil {
		return err
	}

	return api.sendChangeRequest(http.MethodPost, rootAPIURI+"/domains/"+domainID+"/dns", payloadBuf)
}

func (api *domainNameShopProvider) UpdateRecord(dnsR *domainNameShopRecord) error {
	domainID := dnsR.DomainID
	recordID := strconv.Itoa(dnsR.ID)

	payloadBuf := new(bytes.Buffer)
	if err := json.NewEncoder(payloadBuf).Encode(&dnsR); err != nil {
		return err
	}

	return api.sendChangeRequest(http.MethodPut, rootAPIURI+"/domains/"+domainID+"/dns/"+recordID, payloadBuf)
}

func (api *domainNameShopProvider) sendChangeRequest(method string, uri string, payload *bytes.Buffer) error {

	var req *http.Request
	var err error
	if payload != nil {
		req, err = http.NewRequest(method, uri, payload)
	} else {
		req, err = http.NewRequest(method, uri, nil)
	}

	if err != nil {
		return err
	}

	req.SetBasicAuth(api.Token, api.Secret)
	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	// Drain and close the body so the connection (and its HTTP/2 stream)
	// is released.
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)

	switch resp.StatusCode {
	case http.StatusOK:
		// Forward updated successfully
		return nil
	case http.StatusCreated:
		// Created successfully
		return nil
	case http.StatusNoContent:
		// Updated successful
		return nil
	case http.StatusBadRequest:
		return errors.New("DNS record failed validation")
	case http.StatusForbidden:
		return errors.New("not authorized")
	case http.StatusNotFound:
		return errors.New("does not exist")
	case http.StatusConflict:
		return errors.New("collision (a URL forward cannot share a host with an A, AAAA, ALIAS/ANAME or CNAME record)")
	case http.StatusPreconditionFailed:
		return errors.New("forward host was modified")
	default:
		return fmt.Errorf("unknown statuscode: %v", resp.StatusCode)
	}
}

// getForwards returns the HTTP forwards (URL redirects) configured for a domain.
func (api *domainNameShopProvider) getForwards(domainID string) ([]domainNameShopForward, error) {
	req, err := http.NewRequest(http.MethodGet, rootAPIURI+"/domains/"+domainID+"/forwards/", nil)
	if err != nil {
		return nil, err
	}

	req.SetBasicAuth(api.Token, api.Secret)
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("listing forwards: unexpected statuscode: %v", resp.StatusCode)
	}

	var forwards []domainNameShopForward
	if err := json.NewDecoder(resp.Body).Decode(&forwards); err != nil {
		return nil, err
	}
	for i := range forwards {
		forwards[i].DomainID = domainID
	}
	return forwards, nil
}

func forwardURI(domainID, host string) string {
	return rootAPIURI + "/domains/" + domainID + "/forwards/" + url.PathEscape(host)
}

func (api *domainNameShopProvider) createForward(fwd *domainNameShopForward) error {
	payloadBuf := new(bytes.Buffer)
	if err := json.NewEncoder(payloadBuf).Encode(fwd); err != nil {
		return err
	}
	return api.sendChangeRequest(http.MethodPost, rootAPIURI+"/domains/"+fwd.DomainID+"/forwards/", payloadBuf)
}

// updateForward updates the forward for fwd.Host. The API does not allow
// the host of a forward to change; that requires a delete and a create.
func (api *domainNameShopProvider) updateForward(fwd *domainNameShopForward) error {
	payloadBuf := new(bytes.Buffer)
	if err := json.NewEncoder(payloadBuf).Encode(fwd); err != nil {
		return err
	}
	return api.sendChangeRequest(http.MethodPut, forwardURI(fwd.DomainID, fwd.Host), payloadBuf)
}

func (api *domainNameShopProvider) deleteForward(domainID, host string) error {
	return api.sendChangeRequest(http.MethodDelete, forwardURI(domainID, host), nil)
}
