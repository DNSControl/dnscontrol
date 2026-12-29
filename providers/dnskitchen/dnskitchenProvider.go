// Package dnskitchen implements a DNSControl provider for DNS Kitchen (https://dns.kitchen).
package dnskitchen

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/DNSControl/dnscontrol/v5/models"
	"github.com/DNSControl/dnscontrol/v5/pkg/diff2"
	"github.com/DNSControl/dnscontrol/v5/pkg/printer"
	"github.com/DNSControl/dnscontrol/v5/pkg/providers"
)

var defaultNameservers = []string{
	"ns1.dns.kitchen",
	"ns2.dns.kitchen",
	"ns3.dns.kitchen",
}

type dnskitchenProvider struct {
	client   *apiClient
	observer providers.ConversionObserver
}

// SetConversionObserver installs the observer that records conversions for golden tests.
func (p *dnskitchenProvider) SetConversionObserver(observer providers.ConversionObserver) {
	p.observer = observer
}

func init() {
	providers.Register[*dnskitchenProvider]("DNSKITCHEN", providers.Definition{
		FriendlyName: "DNS Kitchen",
		Maintainer:   "@newbold",
		SupportedTypes: []string{
			"Basic8",
			"ALIAS",
			"DNAME",
			"HTTPS",
			"LOC",
			"NAPTR",
			"PTR",
			"RP",
			"SMIMEA",
			"SSHFP",
			"SVCB",
			"TLSA",
		},
		DefaultTTL:          300,
		CanDualHost:         providers.Cannot("DNS Kitchen manages the NS records at the zone apex."),
		CanUseDSForChildren: providers.Can("A DS record needs NS records at the same name. The DS for the zone itself goes at your registrar."),
		CredFields: []providers.CredsField{
			{
				Key:      "api_token",
				Label:    "API key",
				Help:     "Your DNS Kitchen API key, from the Kitchen Counter.",
				Secret:   true,
				Required: true,
			},
			{
				Key:   "api_base_url",
				Label: "API base URL",
				Help:  "Leave blank to use https://dns.kitchen.",
			},
		},
		PortalURL:       "https://dns.kitchen/countertop",
		VendorAPIDocURL: "https://dns.kitchen/api",
	})
}

// Initialize sets up the provider from the creds.json fields.
func (p *dnskitchenProvider) Initialize(m map[string]string, _ json.RawMessage, options *providers.CreateOptions) error {
	p.SetConversionObserver(options.WithDefaults().ConversionObserver)
	token := strings.TrimSpace(m["api_token"])
	if token == "" {
		return errors.New("DNS Kitchen: missing api_token in creds.json")
	}
	base := strings.TrimSpace(m["api_base_url"])
	if base == "" {
		base = "https://dns.kitchen"
	}
	p.client = newAPIClient(base, token)
	return nil
}

// GetNameservers returns the nameservers for a domain.
func (*dnskitchenProvider) GetNameservers(_ string) ([]*models.Nameserver, error) {
	return models.ToNameservers(defaultNameservers)
}

// ListZones returns the names of the zones on this account.
func (p *dnskitchenProvider) ListZones() ([]string, error) {
	return p.client.listZones()
}

// GetZoneRecords returns the records of a zone in RecordConfig format.
func (p *dnskitchenProvider) GetZoneRecords(dc *models.DomainConfig) (models.Records, error) {
	records, err := p.client.getRecords(dc.Name)
	if err != nil {
		return nil, err
	}

	def, _ := providers.GetDefinition("DNSKITCHEN")
	out := make(models.Records, 0, len(records))
	for _, r := range records {
		if !isManagedType(def, strings.ToUpper(r.Type)) {
			printer.Warnf("DNS Kitchen: leaving the %s record at %s alone, because DNSControl can't manage that type here.\n", r.Type, r.Name)
			continue
		}
		before := providers.BeginToRC(p.observer, "toRC", &r)
		rc, err := toRC(dc, r)
		providers.EndToRC(p.observer, "toRC", before, &r, models.Records{rc}, err)
		if err != nil {
			return nil, err
		}
		if isApexNS(dc, rc) {
			continue
		}
		out = append(out, rc)
	}
	return out, nil
}

func toRC(dc *models.DomainConfig, r apiRecord) (*models.RecordConfig, error) {
	name := strings.ToLower(strings.TrimSpace(r.Name))
	switch {
	case name == "" || name == "@":
		name = "@"
	case strings.HasSuffix(name, "."):
		name = dc.LabelFromFQDNWithDot(name)
	default:
		name = dc.LabelFromShort(name)
	}

	rtype := strings.ToUpper(strings.TrimSpace(r.Type))
	data := r.Data
	if rtype != "TXT" {
		data = strings.TrimSpace(data)
	}
	if rtype == "ALIAS" {
		data = dc.ToFqdnWithDot(data)
	}
	rc, err := dc.NewRecordConfigParse(name, r.TTL, rtype, data)
	if err != nil {
		return nil, fmt.Errorf("DNS Kitchen: could not read the %s record %q at %q (ID %s): %w", rtype, r.Data, r.Name, r.ID, err)
	}
	rc.Original = r
	return rc, nil
}

func toNative(rc *models.RecordConfig) apiRecordRequest {
	return apiRecordRequest{
		Name:  rc.GetLabelFQDN() + ".",
		TTL:   rc.TTL,
		Class: "IN",
		Type:  rc.Type,
		Data:  rc.GetRDATA().String(),
	}
}

func (p *dnskitchenProvider) toNativeObserved(rc *models.RecordConfig) apiRecordRequest {
	input := models.Records{rc}
	before := providers.BeginToNative(p.observer, "toNative", input)
	req := toNative(rc)
	providers.EndToNative(p.observer, "toNative", before, input, req, nil)
	return req
}

func originalID(rc *models.RecordConfig) string {
	if r, ok := rc.Original.(apiRecord); ok {
		return r.ID
	}
	return ""
}

func isManagedType(def *providers.Definition, rtype string) bool {
	if rtype == "DS" {
		return def.CanUseDSForChildren != nil && def.CanUseDSForChildren.HasFeature
	}
	return def.RecordTypeSupport(rtype).HasFeature
}

func isApexNS(dc *models.DomainConfig, rc *models.RecordConfig) bool {
	return rc.Type == "NS" && rc.GetLabelFQDN() == dc.Name
}

func recordSignature(rc *models.RecordConfig) string {
	return fmt.Sprintf("%d %s", rc.TTL, rc.GetRDATA().String())
}

// GetZoneRecordsCorrections returns a list of corrections that will turn existing records into dc.Records.
func (p *dnskitchenProvider) GetZoneRecordsCorrections(dc *models.DomainConfig, existing models.Records) ([]*models.Correction, int, error) {
	desired := make(models.Records, 0, len(dc.Records))
	for _, rc := range dc.Records {
		if rc.Type == "ALIAS" && rc.GetLabel() != "@" {
			rc.ChangeTypeToCNAME(dc, rc.AsALIAS().Target)
		}
		if !isApexNS(dc, rc) {
			desired = append(desired, rc)
		}
	}
	dc.Records = desired

	changes, count, err := diff2.ByRecordSet(existing, dc, nil)
	if err != nil {
		return nil, 0, err
	}

	var first, middle, last diff2.ChangeList
	for _, change := range changes {
		switch {
		case change.Key.Type == "DS" && change.Type == diff2.DELETE:
			first = append(first, change)
		case change.Key.Type == "DS":
			last = append(last, change)
		default:
			middle = append(middle, change)
		}
	}
	changes = append(append(first, middle...), last...)

	zone := dc.Name
	var corrections []*models.Correction
	for _, change := range changes {
		if change.Type == diff2.REPORT {
			corrections = append(corrections, &models.Correction{Msg: change.MsgsJoined})
			continue
		}

		var deletes []string
		var updates []func() error
		var creates []apiRecordRequest

		wanted := map[string]bool{}
		for _, rc := range change.New {
			wanted[recordSignature(rc)] = true
		}
		kept := map[string]bool{}
		var removed models.Records
		for _, rc := range change.Old {
			signature := recordSignature(rc)
			if wanted[signature] && !kept[signature] {
				kept[signature] = true
				continue
			}
			removed = append(removed, rc)
		}
		var added models.Records
		for _, rc := range change.New {
			if !kept[recordSignature(rc)] {
				added = append(added, rc)
			}
		}

		if len(removed) == 1 && len(added) == 1 && len(change.Old) == 1 {
			id := originalID(removed[0])
			req := p.toNativeObserved(added[0])
			updates = append(updates, func() error {
				return p.client.updateRecord(zone, id, req)
			})
		} else {
			for _, rc := range removed {
				deletes = append(deletes, originalID(rc))
			}
			for _, rc := range added {
				creates = append(creates, p.toNativeObserved(rc))
			}
		}

		corrections = append(corrections, &models.Correction{
			Msg: change.MsgsJoined,
			F: func() error {
				for _, id := range deletes {
					if err := p.client.deleteRecord(zone, id); err != nil {
						return err
					}
				}
				for _, update := range updates {
					if err := update(); err != nil {
						return err
					}
				}
				for _, req := range creates {
					if err := p.client.createRecord(zone, req); err != nil {
						return err
					}
				}
				return nil
			},
		})
	}
	return corrections, count, nil
}
