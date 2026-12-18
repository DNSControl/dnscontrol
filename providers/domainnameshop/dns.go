package domainnameshop

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/DNSControl/dnscontrol/v5/models"
	"github.com/DNSControl/dnscontrol/v5/pkg/diff2"
)

func (api *domainNameShopProvider) GetZoneRecords(dc *models.DomainConfig) (models.Records, error) {
	domain := dc.Name

	records, err := api.getDNS(domain)
	if err != nil {
		return nil, err
	}

	var existingRecords models.Records
	for i := range records {
		rC, err := toRecordConfig(dc, &records[i])
		if err != nil {
			return nil, err
		}
		existingRecords = append(existingRecords, rC)
	}

	domainID, err := api.getDomainID(domain)
	if err != nil {
		return nil, err
	}
	forwards, err := api.getForwards(domainID)
	if err != nil {
		return nil, err
	}
	for i := range forwards {
		rC, err := forwardToRecordConfig(dc, &forwards[i])
		if err != nil {
			return nil, err
		}
		existingRecords = append(existingRecords, rC)
	}

	return existingRecords, nil
}

// GetZoneRecordsCorrections returns a list of corrections that will turn existing records into dc.Records.
func (api *domainNameShopProvider) GetZoneRecordsCorrections(dc *models.DomainConfig, existingRecords models.Records) ([]*models.Correction, int, error) {
	// NB(tlim): Commenting this out. GetTargetTXTJoined() should be sufficient.
	// Merge TXT strings to one string
	// for _, rc := range dc.Records {
	// 	if rc.HasFormatIdenticalToTXT() {
	// 		if err := rc.Set|TargetTXT(rc.GetTargetTXTJoined()); err != nil {
	// 			return nil, 0, err
	// 		}
	// 	}
	// }

	// Domainnameshop doesn't allow arbitrary TTLs they must be a multiple of 60.
	// Forwards (URL, FRAME) have no TTL at all.
	for _, record := range dc.Records {
		if isForwardType(record.Type) {
			record.TTL = 0
			continue
		}
		record.TTL = fixTTL(record.TTL)
	}

	changes, actualChangeCount, err := diff2.ByRecord(existingRecords, dc, nil)
	if err != nil {
		return nil, 0, err
	}

	// A forward cannot be created on a host that still has an A, AAAA, ANAME
	// or CNAME record (and vice versa), so run deletes first, then changes,
	// then creates.
	var reports, deletes, modifies, creates []*models.Correction
	for _, change := range changes {
		switch change.Type {
		case diff2.REPORT:
			reports = append(reports, &models.Correction{Msg: change.MsgsJoined})

		case diff2.CREATE:
			if isForwardType(change.New[0].Type) {
				corr, err := api.forwardCorrection(dc.Name, change)
				if err != nil {
					return nil, 0, err
				}
				creates = append(creates, corr)
				continue
			}
			// Retrieve the domain name that is targeted. I.e. example.com instead of sub.example.com
			des := change.New[0]
			domainName := strings.ReplaceAll(des.GetLabelFQDN(), des.GetLabel()+".", "")

			dnsR, err := api.fromRecordConfig(domainName, des)
			if err != nil {
				return nil, 0, err
			}
			creates = append(creates, &models.Correction{
				Msg: change.Msgs[0],
				F:   func() error { return api.CreateRecord(domainName, dnsR) },
			})

		case diff2.CHANGE:
			if isForwardType(change.Old[0].Type) || isForwardType(change.New[0].Type) {
				corr, err := api.forwardCorrection(dc.Name, change)
				if err != nil {
					return nil, 0, err
				}
				modifies = append(modifies, corr)
				continue
			}
			des := change.New[0]
			domainName := strings.ReplaceAll(des.GetLabelFQDN(), des.GetLabel()+".", "")

			dnsR, err := api.fromRecordConfig(domainName, des)
			if err != nil {
				return nil, 0, err
			}
			dnsR.ID = change.Old[0].Original.(*domainNameShopRecord).ID
			modifies = append(modifies, &models.Correction{
				Msg: change.Msgs[0],
				F:   func() error { return api.UpdateRecord(dnsR) },
			})

		case diff2.DELETE:
			if isForwardType(change.Old[0].Type) {
				corr, err := api.forwardCorrection(dc.Name, change)
				if err != nil {
					return nil, 0, err
				}
				deletes = append(deletes, corr)
				continue
			}
			original := change.Old[0].Original.(*domainNameShopRecord)
			domainID := original.DomainID
			recordID := strconv.Itoa(original.ID)
			deletes = append(deletes, &models.Correction{
				Msg: fmt.Sprintf("%s, record id: %s", change.Msgs[0], recordID),
				F:   func() error { return api.deleteRecord(domainID, recordID) },
			})

		default:
			panic(fmt.Sprintf("unhandled change.Type %s", change.Type))
		}
	}

	corrections := slices.Concat(reports, deletes, modifies, creates)
	return corrections, actualChangeCount, nil
}

// forwardCorrection builds the correction for a change that involves a
// forward (URL or FRAME record). diff2.ByRecord only produces a CHANGE when
// the label and type are unchanged, so a CHANGE here is always forward to
// forward on the same host, which the API supports with an in-place update.
func (api *domainNameShopProvider) forwardCorrection(domainName string, change diff2.Change) (*models.Correction, error) {
	domainID, err := api.getDomainID(domainName)
	if err != nil {
		return nil, err
	}

	switch change.Type {
	case diff2.CREATE:
		fwd, err := forwardFromRecordConfig(domainID, change.New[0])
		if err != nil {
			return nil, err
		}
		return &models.Correction{
			Msg: change.Msgs[0],
			F:   func() error { return api.createForward(fwd) },
		}, nil

	case diff2.CHANGE:
		fwd, err := forwardFromRecordConfig(domainID, change.New[0])
		if err != nil {
			return nil, err
		}
		return &models.Correction{
			Msg: change.Msgs[0],
			F:   func() error { return api.updateForward(fwd) },
		}, nil

	case diff2.DELETE:
		host := change.Old[0].Original.(*domainNameShopForward).Host
		return &models.Correction{
			Msg: fmt.Sprintf("%s, forward host: %s", change.Msgs[0], host),
			F:   func() error { return api.deleteForward(domainID, host) },
		}, nil
	}
	return nil, fmt.Errorf("unhandled forward change type %s", change.Type)
}

func (api *domainNameShopProvider) GetNameservers(domain string) ([]*models.Nameserver, error) {
	ns, err := api.getNS(domain)
	if err != nil {
		return nil, err
	}
	return models.ToNameservers(ns)
}

const (
	minAllowedTTL = 60
	maxAllowedTTL = 604800
	multiplierTTL = 60
)

func fixTTL(ttl uint32) uint32 {
	// if the TTL is larger than the largest allowed value, return the largest allowed value
	if ttl > maxAllowedTTL {
		return maxAllowedTTL
	} else if ttl < 60 {
		return minAllowedTTL
	}

	// Return closest rounded down possible

	return (ttl / multiplierTTL) * multiplierTTL
}
