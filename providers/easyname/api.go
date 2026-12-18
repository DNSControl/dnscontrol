package easyname

import (
	"bytes"
	"crypto/md5"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

type easynameResponse interface {
	GetStatus() easynameResponseStatus
}

type easynameResponseStatus struct {
	Type    string `json:"type"`
	Code    int64  `json:"code"`
	Message string `json:"message"`
}

type easynameResponseData struct {
	easynameResponseStatus
	Timestamp int64                   `json:"timestamp"`
	Signature string                  `json:"signature"`
	Status    *easynameResponseStatus `json:"status"`
}

func (c easynameResponseData) GetStatus() easynameResponseStatus {
	return *c.Status
}

type easynameDomainList struct {
	easynameResponseData
	Domains []easynameDomain `json:"data"`
}

type easynameDomain struct {
	ID          int    `json:"id"`
	Domain      string `json:"domain"`
	NameServer1 string `json:"nameserver1"`
	NameServer2 string `json:"nameserver2"`
	NameServer3 string `json:"nameserver3"`
	NameServer4 string `json:"nameserver4"`
	NameServer5 string `json:"nameserver5"`
	NameServer6 string `json:"nameserver6"`
}

type easynameNameserveChange struct {
	easynameResponseData
	Nameservers map[string]string `json:"data"`
}

func hashEncodeString(s string) string {
	hash := fmt.Sprintf("%x", md5.Sum([]byte(s)))
	return base64.StdEncoding.EncodeToString([]byte(hash))
}

func (c *easynameProvider) request(method, uri string, body *bytes.Buffer, result easynameResponse) error {
	httpClient := http.Client{}
	req, err := http.NewRequest(method, uri, body)
	if err != nil {
		return err
	}
	req.Header.Set("X-User-ApiKey", c.apikey)
	req.Header.Set("X-User-Authentication", c.apiauth)
	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}

	bodyString, _ := io.ReadAll(resp.Body)
	if err := json.Unmarshal(bodyString, &result); err != nil {
		return err
	}

	status := result.GetStatus()
	if status.Type != "success" && status.Type != "pending" {
		return fmt.Errorf("easyname error (%d): %s", status.Code, status.Message)
	}
	return nil
}

func (c *easynameProvider) updateNameservers(nss []string, domain int) error {
	var signature string
	enc := easynameNameserveChange{Nameservers: map[string]string{}}
	for i, ns := range nss {
		enc.Nameservers[fmt.Sprintf("nameserver%d", i+1)] = ns
		signature += ns
	}

	t := time.Now().Unix()
	enc.Timestamp = t
	signature = fmt.Sprintf("%s%d", signature, t)

	insert := len(signature) / 2
	if len(signature)%2 == 1 {
		insert++
	}
	signingkey := signature[:insert] + c.signSalt + signature[insert:]
	enc.Signature = hashEncodeString(signingkey)

	body, err := json.Marshal(enc)
	if err != nil {
		return err
	}

	er := easynameResponseData{}
	if err = c.request("POST", fmt.Sprintf("https://api.easyname.com/domain/%d/nameserverchange", domain), bytes.NewBuffer(body), &er); err != nil {
		return err
	}

	return nil
}

func (c *easynameProvider) getDomain(domain string) (easynameDomain, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.domains == nil {
		if err := c.fetchDomainList(); err != nil {
			return easynameDomain{}, err
		}
	}

	d, ok := c.domains[domain]
	if !ok {
		return easynameDomain{}, fmt.Errorf("the domain %s was not found in the easyname account", domain)
	}
	return d, nil
}

const (
	// domainListPageSize is the maximum number of domains the easyname API
	// returns per request.
	domainListPageSize = 50
	// domainListMaxOffset is a safety cap so a misbehaving API cannot make
	// fetchDomainList loop forever.
	domainListMaxOffset = 100000
)

// fetchDomainList loads all domains of the account. It builds the complete
// list before assigning c.domains, so callers never see a partial list.
// Callers must hold c.mu.
func (c *easynameProvider) fetchDomainList() error {
	all := map[string]easynameDomain{}
	prevFirst := -1
	for offset := 0; offset < domainListMaxOffset; offset += domainListPageSize {
		domains := easynameDomainList{}
		uri := fmt.Sprintf("https://api.easyname.com/domain?offset=%d&limit=%d", offset, domainListPageSize)
		if err := c.request("GET", uri, &bytes.Buffer{}, &domains); err != nil {
			return err
		}
		// Stop at the end of the list, or if the server ignores offset and
		// returns the same page again.
		if len(domains.Domains) == 0 || domains.Domains[0].ID == prevFirst {
			break
		}
		prevFirst = domains.Domains[0].ID
		for _, domain := range domains.Domains {
			all[domain.Domain] = domain
		}
	}
	c.domains = all
	return nil
}
