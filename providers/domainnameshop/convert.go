package domainnameshop

import (
	"fmt"
	"strconv"

	dnsrdatav2 "codeberg.org/miekg/dns/rdata"
	"github.com/DNSControl/dnscontrol/v5/models"
	privatetypesrdata "github.com/DNSControl/dnscontrol/v5/pkg/privatetypes/rdata"
)

// Domainnameshop calls ALIAS records "ANAME".
const (
	nativeAliasType = "ANAME"
	aliasType       = "ALIAS"
)

// isForwardType reports whether rtype is managed through the forwards API
// rather than the DNS records API.
func isForwardType(rtype string) bool {
	return rtype == "URL" || rtype == "FRAME"
}

func toRecordConfig(dc *models.DomainConfig, currentRecord *domainNameShopRecord) (*models.RecordConfig, error) {
	label := dc.LabelFromShort(currentRecord.Host)
	ttl := fixTTL(uint32(currentRecord.TTL))
	target := currentRecord.Data

	var rc *models.RecordConfig
	var err error
	switch currentRecord.Type {
	// case "TXT":
	// 	rc, err = dc.NewRecordConfig(label, ttl, currentRecord.Type, target)
	case "MX":
		rc, err = dc.NewRecordConfig(label, ttl, currentRecord.Type, currentRecord.ActualPriority, target)
	case "SRV":
		rc, err = dc.NewRecordConfig(label, ttl, currentRecord.Type, currentRecord.ActualPriority, currentRecord.ActualWeight, currentRecord.ActualPort, target)
	case "CAA":
		tag := "iodef"
		switch currentRecord.CAATag {
		case "0":
			tag = "issue"
		case "1":
			tag = "issuewild"
		}
		rc, err = dc.NewRecordConfig(label, ttl, currentRecord.Type, uint8(currentRecord.CAAFlag), tag, target)
	case nativeAliasType:
		rc, err = dc.NewRecordConfig(label, ttl, aliasType, target)
	default:
		rc, err = dc.NewRecordConfig(label, ttl, currentRecord.Type, target)
	}
	if err != nil {
		return nil, err
	}

	rc.Original = currentRecord

	return rc, nil
}

func (api *domainNameShopProvider) fromRecordConfig(domainName string, rc *models.RecordConfig) (*domainNameShopRecord, error) {
	domainID, err := api.getDomainID(domainName)
	if err != nil {
		return nil, err
	}

	dnsR := &domainNameShopRecord{
		ID:       0,
		Host:     rc.GetLabel(),
		TTL:      uint16(fixTTL(rc.TTL)),
		Type:     rc.Type,
		DomainID: domainID,
	}
	if rc.Type == aliasType {
		dnsR.Type = nativeAliasType
	}

	switch f := rc.GetRDATA().(type) {
	case dnsrdatav2.CAA:
		// Actual CAA FLAG
		switch f.Tag {
		case "issue":
			dnsR.CAATag = "0"
		case "issuewild":
			dnsR.CAATag = "1"
		case "iodef":
			dnsR.CAATag = "2"
		}
		dnsR.CAAFlag = uint64(int(f.Flag))
		dnsR.ActualCAAFlag = strconv.Itoa(int(f.Flag))
		dnsR.Data = f.Value
	case dnsrdatav2.MX:
		dnsR.Priority = strconv.Itoa(int(f.Preference))
		dnsR.Data = f.Mx
	case dnsrdatav2.SRV:
		dnsR.Priority = strconv.Itoa(int(f.Priority))
		dnsR.Weight = strconv.Itoa(int(f.Weight))
		dnsR.Port = strconv.Itoa(int(f.Port))
		dnsR.ActualWeight = f.Weight
		dnsR.ActualPort = f.Port
		dnsR.Data = f.Target
	case dnsrdatav2.TXT:
		dnsR.Data = rc.GetTargetTXTJoined()
	case privatetypesrdata.ALIAS:
		dnsR.Data = f.Target
	default:
		dnsR.Data = rc.GetRDATA().String()
	}

	return dnsR, nil
}

// forwardToRecordConfig converts a Domainnameshop forward to a URL or FRAME record.
// Forwards have no TTL, so the TTL is always 0.
func forwardToRecordConfig(dc *models.DomainConfig, fwd *domainNameShopForward) (*models.RecordConfig, error) {
	rtype := "URL"
	if fwd.Frame {
		rtype = "FRAME"
	}
	rc, err := dc.NewRecordConfig(dc.LabelFromShort(fwd.Host), 0, rtype, fwd.URL)
	if err != nil {
		return nil, err
	}
	rc.Original = fwd
	return rc, nil
}

// forwardFromRecordConfig converts a URL or FRAME record to a Domainnameshop forward.
func forwardFromRecordConfig(domainID string, rc *models.RecordConfig) (*domainNameShopForward, error) {
	fwd := &domainNameShopForward{
		Host:     rc.GetLabel(),
		DomainID: domainID,
	}
	switch rd := rc.GetRDATA().(type) {
	case privatetypesrdata.URL:
		fwd.URL = rd.Location
	case privatetypesrdata.FRAME:
		fwd.URL = rd.Target
		fwd.Frame = true
	default:
		return nil, fmt.Errorf("domainnameshop: %s is not a forward type", rc.Type)
	}
	return fwd, nil
}
