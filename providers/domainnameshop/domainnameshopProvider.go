package domainnameshop

import (
	"encoding/json"
	"errors"
	"sync"

	"github.com/DNSControl/dnscontrol/v5/pkg/providers"
)

/**

Domainnameshop Provider

Info required in 'creds.json':
	- token		API Token
	- secret	API Secret

*/

type domainNameShopProvider struct {
	Token  string // The API token
	Secret string // The API secret

	mu      sync.Mutex                // protects domains
	domains map[string]domainResponse // cache of /domains lookups, by name
}

func init() {
	providers.Register[*domainNameShopProvider]("DOMAINNAMESHOP", providers.Definition{
		FriendlyName: "Domainnameshop",
		CredFields: []providers.CredsField{
			{Key: "secret", Secret: true, Required: true},
			{Key: "token", Secret: true, Required: true},
		},
		Maintainer: "@SimenBai",
		SupportedTypes: []string{
			"Basic8",
			"ALIAS",
			"FRAME",
			"URL",
			"DS:Unimplemented",
			"NAPTR:Cannot:According to Domainnameshop this will probably never be supported",
			"PTR:Cannot:According to Domainnameshop this will probably never be supported",
			"SSHFP:Cannot:Might be supported in the future",
			"TLSA:Unimplemented:Has support but no documentation. Needs to be investigated.",
		},
		CanDualHost:         providers.Unimplemented(),
		CanUseDSForChildren: providers.Unimplemented(),
	})
}

// Initialize initializes a fresh provider instance.
func (api *domainNameShopProvider) Initialize(conf map[string]string, _ json.RawMessage, _ *providers.CreateOptions) error {
	if conf["token"] == "" {
		return errors.New("no Domainnameshop token provided")
	} else if conf["secret"] == "" {
		return errors.New("no Domainnameshop secret provided")
	}

	*api = domainNameShopProvider{
		Token:  conf["token"],
		Secret: conf["secret"],
	}

	// Consider testing if creds work
	return nil
}

type domainResponse struct {
	ID          int      `json:"id"`
	Domain      string   `json:"domain"`
	Nameservers []string `json:"nameservers"`
	Services    struct {
		// DNS is whether Domainnameshop hosts DNS for the domain. It is a
		// pointer so a response without the field is not read as false.
		DNS *bool `json:"dns"`
	} `json:"services"`
}

// The Actual fields are the values in the right format according to what is needed for RecordConfig.
//
//	While the values without Actual are the values directly as received from the Domainnameshop API.
//	This is done to make it easier to use the values at later points.
type domainNameShopRecord struct {
	ID             int    `json:"id"`
	Host           string `json:"host"`
	TTL            uint32 `json:"ttl,omitempty"`
	Type           string `json:"type"`
	Data           string `json:"data"`
	Priority       string `json:"priority,omitempty"`
	ActualPriority uint16
	Weight         string `json:"weight,omitempty"`
	ActualWeight   uint16
	Port           string `json:"port,omitempty"`
	ActualPort     uint16
	CAATag         string `json:"tag,omitempty"`
	ActualCAAFlag  string `json:"flags,omitempty"`
	CAAFlag        uint64
	DomainID       string
}

// domainNameShopForward is an HTTP forward (URL redirect) as used by the
// /domains/{domainId}/forwards API.
type domainNameShopForward struct {
	Host     string `json:"host"`
	Frame    bool   `json:"frame"`
	URL      string `json:"url"`
	DomainID string `json:"-"`
}
