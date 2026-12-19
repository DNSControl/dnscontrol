package noderings

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/DNSControl/dnscontrol/v5/models"
	"github.com/DNSControl/dnscontrol/v5/pkg/diff2"
	"github.com/DNSControl/dnscontrol/v5/pkg/providers"
)

/*

NodeRings DNS provider (https://noderings.com/geodns).

Info required in `creds.json`:
   - api_token        A NodeRings service account token that can manage DNS.
Optional:
   - organization_id  The organization to act in, for tokens that reach more than one.
   - api_url          The API base URL. Default https://api.noderings.com/v1

*/

const providerName = "NODERINGS"

func init() {
	providers.Register[*noderingsProvider](providerName, providers.Definition{
		FriendlyName: "NodeRings",
		Maintainer:   "@shaygun",
		SupportedTypes: []string{
			"Basic8",
			"ALIAS",
			"DNAME",
			"HTTPS",
			"LOC",
			"NAPTR",
			"OPENPGPKEY",
			"PTR",
			"RP",
			"SMIMEA",
			"SSHFP",
			"SVCB",
			"TLSA",
		},
		DefaultTTL:          300,
		CanDualHost:         providers.Cannot("NodeRings manages the NS records at the zone apex."),
		CanUseDSForChildren: providers.Can(),
		CredFields: []providers.CredsField{
			{
				Key:      "api_token",
				Label:    "API token",
				Help:     "A NodeRings service account token that can manage DNS records.",
				Secret:   true,
				Required: true,
			},
			{
				Key:   "organization_id",
				Label: "Organization ID",
				Help:  "Only needed when the token can reach more than one organization.",
			},
			{
				Key:   "api_url",
				Label: "API URL",
				Help:  "Leave empty for https://api.noderings.com/v1.",
			},
		},
		PortalURL:       "https://noderings.com/geodns",
		VendorAPIDocURL: "https://docs.noderings.com/docs/client-api",
	})
}

// noderingsProvider is the NodeRings DNSServiceProvider.
type noderingsProvider struct {
	client   *apiClient
	observer providers.ConversionObserver

	mu    sync.Mutex
	zones map[string]zone // by lower-case name without the trailing dot
}

// Initialize initializes a fresh provider instance.
func (p *noderingsProvider) Initialize(m map[string]string, _ json.RawMessage, options *providers.CreateOptions) error {
	token := strings.TrimSpace(m["api_token"])
	if token == "" {
		return errors.New("NodeRings: missing api_token in creds.json")
	}
	baseURL := strings.TrimSpace(m["api_url"])
	if baseURL == "" {
		baseURL = defaultBaseURL
	}
	*p = noderingsProvider{
		client: newAPIClient(baseURL, token, strings.TrimSpace(m["organization_id"])),
	}
	p.SetConversionObserver(options.WithDefaults().ConversionObserver)
	return nil
}

// SetConversionObserver installs the observer that records conversions for the golden tests.
func (p *noderingsProvider) SetConversionObserver(observer providers.ConversionObserver) {
	p.observer = observer
}

func zoneKey(name string) string {
	return strings.ToLower(strings.TrimSuffix(strings.TrimSpace(name), "."))
}

// loadZones fills the zone cache. A zero value reload keeps an existing cache.
func (p *noderingsProvider) loadZones(reload bool) (map[string]zone, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.zones != nil && !reload {
		return p.zones, nil
	}
	list, err := p.client.listZones()
	if err != nil {
		return nil, err
	}
	p.zones = make(map[string]zone, len(list))
	for _, z := range list {
		p.zones[zoneKey(z.Name)] = z
	}
	return p.zones, nil
}

func (p *noderingsProvider) getZone(name string) (zone, bool, error) {
	zones, err := p.loadZones(false)
	if err != nil {
		return zone{}, false, err
	}
	z, ok := zones[zoneKey(name)]
	return z, ok, nil
}

// GetNameservers returns the name servers NodeRings assigned to the zone.
func (p *noderingsProvider) GetNameservers(domain string) ([]*models.Nameserver, error) {
	z, ok, err := p.getZone(domain)
	if err != nil {
		return nil, err
	}
	if !ok {
		// The zone is created by EnsureZoneExists; until then there is nothing to report.
		return nil, nil
	}
	ns := make([]string, 0, len(z.AssignedNameservers))
	for _, n := range z.AssignedNameservers {
		ns = append(ns, strings.TrimSuffix(n, "."))
	}
	return models.ToNameservers(ns)
}

// ListZones returns the zones of the account (used by "dnscontrol get-zones").
func (p *noderingsProvider) ListZones() ([]string, error) {
	zones, err := p.loadZones(true)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(zones))
	for _, z := range zones {
		names = append(names, zoneKey(z.Name))
	}
	return names, nil
}

// EnsureZoneExists creates the zone when the account does not have it yet.
func (p *noderingsProvider) EnsureZoneExists(dc *models.DomainConfig) error {
	_, ok, err := p.getZone(dc.Name)
	if err != nil || ok {
		return err
	}
	z, err := p.client.createZone(dc.Name)
	if err != nil {
		return fmt.Errorf("NodeRings: creating zone %s: %w", dc.Name, err)
	}
	p.mu.Lock()
	p.zones[zoneKey(dc.Name)] = *z
	p.mu.Unlock()
	return nil
}

func (p *noderingsProvider) zoneID(name string) (string, error) {
	z, ok, err := p.getZone(name)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", fmt.Errorf("NodeRings: zone %s not found (create it first, or run with zone creation on)", name)
	}
	return z.ID, nil
}

// GetZoneRecords returns the records of the zone.
func (p *noderingsProvider) GetZoneRecords(dc *models.DomainConfig) (models.Records, error) {
	id, err := p.zoneID(dc.Name)
	if err != nil {
		return nil, err
	}
	sets, err := p.client.listRRsets(id)
	if err != nil {
		return nil, fmt.Errorf("NodeRings: listing the records of %s: %w", dc.Name, err)
	}
	var out models.Records
	for _, set := range sets {
		if skipRRset(set) {
			continue
		}
		before := providers.BeginToRC(p.observer, "toRC", &set)
		rcs, err := toRC(dc, set)
		providers.EndToRC(p.observer, "toRC", before, &set, rcs, err)
		if err != nil {
			return nil, err
		}
		out = append(out, rcs...)
	}
	return out, nil
}

// GetZoneRecordsCorrections returns the changes that turn existing into the
// desired records of dc. The API replaces a whole record set (all values of
// one name and type) in one request, so each change is one PUT or DELETE.
func (p *noderingsProvider) GetZoneRecordsCorrections(dc *models.DomainConfig, existing models.Records) ([]*models.Correction, int, error) {
	// The apex NS records belong to NodeRings and are not visible in existing.
	desired := make(models.Records, 0, len(dc.Records))
	for _, rc := range dc.Records {
		if rc.Type != "NS" || rc.GetLabel() != "@" {
			desired = append(desired, rc)
		}
	}
	dc.Records = desired

	changes, count, err := diff2.ByRecordSet(existing, dc, nil)
	if err != nil {
		return nil, 0, err
	}

	var zoneID string
	if len(changes) > 0 {
		if zoneID, err = p.zoneID(dc.Name); err != nil {
			return nil, 0, err
		}
	}

	// Deletes run first, so a label can switch between CNAME and other types.
	var deletes, others []*models.Correction
	for _, change := range changes {
		switch change.Type {
		case diff2.REPORT:
			others = append(others, &models.Correction{Msg: change.MsgsJoined})
		case diff2.CREATE, diff2.CHANGE:
			input := models.Records(change.New)
			before := providers.BeginToNative(p.observer, "toNative", input)
			set := toNative(change.New)
			providers.EndToNative(p.observer, "toNative", before, input, set, nil)
			others = append(others, &models.Correction{
				Msg: change.MsgsJoined,
				F:   func() error { return p.client.putRRset(zoneID, set) },
			})
		case diff2.DELETE:
			name, rtype := change.Old[0].GetLabel(), change.Key.Type
			deletes = append(deletes, &models.Correction{
				Msg: change.MsgsJoined,
				F:   func() error { return p.client.deleteRRset(zoneID, name, rtype) },
			})
		default:
			panic(fmt.Sprintf("unhandled change.Type %s", change.Type))
		}
	}
	return append(deletes, others...), count, nil
}
