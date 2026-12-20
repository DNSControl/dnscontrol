package netcupv2

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"

	"golang.org/x/net/idna"

	"github.com/DNSControl/dnscontrol/v5/models"
	"github.com/DNSControl/dnscontrol/v5/pkg/diff2"
	"github.com/DNSControl/dnscontrol/v5/pkg/printer"
	"github.com/DNSControl/dnscontrol/v5/pkg/providers"
	"github.com/DNSControl/dnscontrol/v5/pkg/zonecache"
)

func init() {
	providers.Register[*netcupv2Provider]("NETCUP_V2", providers.Definition{
		FriendlyName: "netcup CloudDNS",
		Maintainer:   "@kordianbruck",
		CredFields: []providers.CredsField{
			{
				Key:      "api-key",
				Label:    "API key",
				Help:     "Your netcup CloudDNS REST API key (from CCP -> Master Data -> API).",
				Secret:   true,
				Required: true,
			},
		},
		SupportedTypes: []string{
			"Basic8",
			"OPENPGPKEY",
			"SMIMEA",
			"SSHFP",
			"TLSA",
		},
		CanDualHost:         providers.Cannot("Apex NS records are immutable in netcup CloudDNS"),
		CanUseDSForChildren: providers.Can("A DS record requires NS delegation records at the same child label."),
		DocsURL:             "https://docs.dnscontrol.org/provider/netcupv2",
		PortalURL:           "https://www.customercontrolpanel.de",
	})
}

type netcupv2Provider struct {
	zoneCache zonecache.ZoneCache[*apiDomain]
	client    *apiClient

	apexNSMu sync.Mutex
	apexNS   map[int][]string
}

// Initialize initializes a fresh provider instance.
func (p *netcupv2Provider) Initialize(settings map[string]string, _ json.RawMessage, _ *providers.CreateOptions) error {
	apiKey := settings["api-key"]
	if apiKey == "" {
		return errors.New("missing NETCUP_V2 api-key")
	}

	*p = netcupv2Provider{
		client: newAPIClient(apiKey),
		apexNS: make(map[int][]string),
	}
	p.zoneCache = zonecache.New(p.fetchAllZones)
	return nil
}

func (p *netcupv2Provider) fetchAllZones() (map[string]*apiDomain, error) {
	domains, err := p.client.listDomains()
	if err != nil {
		return nil, err
	}
	zones := make(map[string]*apiDomain, len(domains))
	for i := range domains {
		d := domains[i]
		if !d.IsDnsManaged {
			continue
		}
		name := strings.ToLower(strings.TrimSuffix(d.FQDN, "."))
		zones[name] = &d
	}
	return zones, nil
}

// ListZones lists the CloudDNS-managed zones on this account.
func (p *netcupv2Provider) ListZones() ([]string, error) {
	return p.zoneCache.GetZoneNames()
}

func (p *netcupv2Provider) fetchActiveRecords(domain string) (*apiDomain, []apiRecord, error) {
	encoded, err := idna.ToASCII(domain)
	if err != nil {
		return nil, nil, err
	}
	dom, err := p.zoneCache.GetZone(strings.ToLower(strings.TrimSuffix(encoded, ".")))
	if err != nil {
		return nil, nil, err
	}
	rev, err := p.client.getActiveRevision(dom.ID)
	if err != nil {
		return nil, nil, err
	}
	recs, err := p.client.listRecords(dom.ID, rev.Identifier)
	if err != nil {
		return nil, nil, err
	}
	p.setCachedApexNS(dom.ID, extractApexNS(recs))
	return dom, recs, nil
}

func (p *netcupv2Provider) setCachedApexNS(domainID int, ns []string) {
	p.apexNSMu.Lock()
	defer p.apexNSMu.Unlock()
	if p.apexNS == nil {
		p.apexNS = make(map[int][]string)
	}
	p.apexNS[domainID] = ns
}

func (p *netcupv2Provider) getCachedApexNS(domainID int) ([]string, bool) {
	p.apexNSMu.Lock()
	defer p.apexNSMu.Unlock()
	ns, ok := p.apexNS[domainID]
	return ns, ok
}

func extractApexNS(records []apiRecord) []string {
	var ns []string
	for _, r := range records {
		if r.Name == "@" && strings.EqualFold(r.Type, "NS") {
			ns = append(ns, strings.TrimSuffix(r.Rdata, "."))
		}
	}
	slices.Sort(ns)
	return ns
}

// GetNameservers returns the nameservers for a domain.
func (p *netcupv2Provider) GetNameservers(domain string) ([]*models.Nameserver, error) {
	_, recs, err := p.fetchActiveRecords(domain)
	if err != nil {
		return nil, err
	}
	return models.ToNameservers(extractApexNS(recs))
}

// GetZoneRecords gets the records of a zone and returns them in RecordConfig format.
func (p *netcupv2Provider) GetZoneRecords(dc *models.DomainConfig) (models.Records, error) {
	_, recs, err := p.fetchActiveRecords(dc.Name)
	if err != nil {
		return nil, err
	}

	existingRecords := make(models.Records, 0, len(recs))
	for i := range recs {
		rec := recs[i]
		// SOA and immutable system records (such as apex NS) cannot be modified via the API.
		if strings.EqualFold(rec.Type, "SOA") || rec.Immutable {
			continue
		}
		rc, err := toRecordConfig(dc, &rec)
		if err != nil {
			return nil, err
		}
		existingRecords = append(existingRecords, rc)
	}
	return existingRecords, nil
}

// GetZoneRecordsCorrections returns a list of corrections that will turn existing records into dc.Records.
func (p *netcupv2Provider) GetZoneRecordsCorrections(dc *models.DomainConfig, existingRecords models.Records) ([]*models.Correction, int, error) {
	encoded, err := idna.ToASCII(dc.Name)
	if err != nil {
		return nil, 0, err
	}
	dom, err := p.zoneCache.GetZone(strings.ToLower(strings.TrimSuffix(encoded, ".")))
	if err != nil {
		return nil, 0, err
	}

	zoneNS, ok := p.getCachedApexNS(dom.ID)
	if !ok {
		_, recs, err := p.fetchActiveRecords(dc.Name)
		if err != nil {
			return nil, 0, err
		}
		zoneNS = extractApexNS(recs)
	}

	dcForDiff, err := dc.Copy()
	if err != nil {
		return nil, 0, err
	}
	removeApexNS(dcForDiff, zoneNS)

	instructions, actualChangeCount, err := diff2.ByRecord(existingRecords, dcForDiff, nil)
	if err != nil {
		return nil, 0, err
	}

	var (
		creates     []apiRecordInput
		deletes     []apiRecordInput
		msgs        []string
		corrections []*models.Correction
	)

	for _, inst := range instructions {
		switch inst.Type {
		case diff2.REPORT:
			corrections = append(corrections, &models.Correction{Msg: inst.MsgsJoined})
		case diff2.CREATE:
			creates = append(creates, fromRecordConfig(inst.New[0]))
			msgs = append(msgs, inst.MsgsJoined)
		case diff2.DELETE:
			deletes = append(deletes, toDeleteInput(inst.Old[0]))
			msgs = append(msgs, inst.MsgsJoined)
		case diff2.CHANGE:
			deletes = append(deletes, toDeleteInput(inst.Old[0]))
			creates = append(creates, fromRecordConfig(inst.New[0]))
			msgs = append(msgs, inst.MsgsJoined)
		}
	}

	if len(creates) > 0 || len(deletes) > 0 {
		domainID := dom.ID
		req := apiChangesetRequest{
			AutoCommit: true,
			Strict:     true,
			Create:     creates,
			Delete:     deletes,
		}
		corrections = append(corrections, &models.Correction{
			Msg: strings.Join(msgs, "\n"),
			F: func() error {
				_, err := p.client.applyChangeset(domainID, req)
				return err
			},
		})
	}

	return corrections, actualChangeCount, nil
}

// removeApexNS strips apex NS records from desired state because apex NS records are immutable in netcup CloudDNS.
func removeApexNS(dc *models.DomainConfig, zoneNameservers []string) {
	recs := make(models.Records, 0, len(dc.Records))
	for _, rc := range dc.Records {
		if rc.Type == "NS" && rc.GetLabel() == "@" {
			ns := strings.TrimSuffix(rc.AsNS().Ns, ".")
			if !slices.ContainsFunc(zoneNameservers, func(zoneNS string) bool {
				return strings.EqualFold(strings.TrimSuffix(zoneNS, "."), ns)
			}) {
				printer.Warnf("NETCUP_V2: apex NS records are immutable and cannot be changed. Ignoring %s on %s\n", ns, dc.Name)
			}
			continue
		}
		recs = append(recs, rc)
	}
	dc.Records = recs
}
