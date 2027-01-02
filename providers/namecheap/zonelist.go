package namecheap

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	nc "github.com/willpower232/go-namecheap"
)

func (n *namecheapProvider) ListZones() ([]string, error) {
	var zoneList []string
	page := 1
	for {
		zones, paging, err := n.listZonesPage(page)
		if err != nil {
			return nil, err
		}

		for _, zone := range zones {
			zoneList = append(zoneList, zone.Name)
		}

		if paging.TotalItems == 0 || paging.PageSize == 0 || len(zoneList) >= paging.TotalItems {
			return zoneList, nil
		}

		page++
	}
}

func (n *namecheapProvider) listZonesPage(page int) ([]nc.DomainGetListResult, domainsGetListResponsePaging, error) {
	params := url.Values{}
	params.Set("ApiUser", n.client.ApiUser)
	params.Set("ApiKey", n.client.ApiToken)
	params.Set("UserName", n.client.UserName)
	params.Set("ClientIp", n.client.ClientIp)
	params.Set("Command", "namecheap.domains.getList")
	params.Set("Page", strconv.Itoa(page))
	params.Set("PageSize", strconv.Itoa(namecheapListZonesPageSize))

	encodedParams := params.Encode()
	var err error
	var resp *http.Response
	doWithRetry(func() error {
		req, reqErr := http.NewRequest(http.MethodPost, n.client.BaseURL, strings.NewReader(encodedParams))
		if reqErr != nil {
			err = reqErr
			return reqErr
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Content-Length", strconv.Itoa(len(encodedParams)))
		resp, err = n.client.HttpClient.Do(req)
		return err
	})
	if err != nil {
		return nil, domainsGetListResponsePaging{}, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, domainsGetListResponsePaging{}, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, domainsGetListResponsePaging{}, fmt.Errorf("unexpected status code from api: %d", resp.StatusCode)
	}

	parsed := domainsGetListResponse{}
	if err := xml.Unmarshal(body, &parsed); err != nil {
		return nil, domainsGetListResponsePaging{}, err
	}
	if parsed.Status == "ERROR" {
		messages := make([]string, 0, len(parsed.Errors))
		for _, apiErr := range parsed.Errors {
			messages = append(messages, apiErr.Error())
		}
		return nil, domainsGetListResponsePaging{}, errors.New(strings.Join(messages, "\n"))
	}
	if parsed.Status == "" {
		return nil, domainsGetListResponsePaging{}, fmt.Errorf("failed to parse xml from api: %s", bytes.TrimSpace(body))
	}

	return parsed.Domains, parsed.Paging, nil
}
