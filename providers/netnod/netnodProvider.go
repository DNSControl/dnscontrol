package netnod

import (
	"encoding/json"
	"errors"
	"sync"

	"github.com/DNSControl/dnscontrol/v5/models"
	"github.com/DNSControl/dnscontrol/v5/pkg/providers"
	netnodPrimaryDNS "github.com/netnod/netnod-primary-dns-client"
)

func init() {
	providers.Register[*netnodProvider]("NETNOD", providers.Definition{
		FriendlyName: "Netnod",
		Maintainer:   "@Netnod @vilhelmprytz",
		SupportedTypes: []string{
			"Basic8",
			"ALIAS",
			"CSYNC",
			"HTTPS",
			"NAPTR",
			"PTR",
			"SSHFP",
			"SVCB",
			"TLSA",
		},
		CanUseDSForChildren: providers.Can(),
		CredFields: []providers.CredsField{
			{
				Key:      "apiKey",
				Label:    "API key",
				Help:     "API key for the Netnod Primary DNS API.",
				Secret:   true,
				Required: true,
			},
			{
				Key:     "apiUrl",
				Label:   "API URL",
				Help:    "Base URL of the Netnod Primary DNS API. Leave blank to use the default.",
				Default: "https://primarydnsapi.netnod.se",
			},
		},
		PortalURL: "https://www.netnod.se/dns/dns-enterprise-services",
		Notes:     "An API key is required. The API URL defaults to https://primarydnsapi.netnod.se and can be omitted.",
	})
}

// netnodProvider represents the netnodProvider DNSServiceProvider.
type netnodProvider struct {
	client            *netnodPrimaryDNS.Client
	APIKey            string
	APIUrl            string
	DefaultNS         []string `json:"default_ns"`
	AlsoNotify        []string `json:"also_notify"`
	AllowTransferKeys []string `json:"allow_transfer_keys"`

	nameservers []*models.Nameserver

	// deletedRRsets holds the record sets deleted by this process, so that a
	// stale zone read doesn't bring them back. See rrsetKey for the key.
	deletedRRsets   map[string]struct{}
	deletedRRsetsMu sync.Mutex
}

// Initialize initializes a fresh provider instance.
func (dsp *netnodProvider) Initialize(m map[string]string, metadata json.RawMessage, _ *providers.CreateOptions) error {
	dsp.APIKey = m["apiKey"]
	if dsp.APIKey == "" {
		return errors.New("netnod API key is required")
	}

	dsp.APIUrl = m["apiUrl"]

	// load js config
	if len(metadata) != 0 {
		err := json.Unmarshal(metadata, dsp)
		if err != nil {
			return err
		}
	}
	var nss []string
	for _, ns := range dsp.DefaultNS {
		nss = append(nss, ns[0:len(ns)-1])
	}
	var err error
	dsp.nameservers, err = models.ToNameservers(nss)
	if err != nil {
		return err
	}

	dsp.client = netnodPrimaryDNS.NewClient(dsp.APIUrl, dsp.APIKey)
	return nil
}
