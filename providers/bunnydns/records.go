package bunnydns

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/DNSControl/dnscontrol/v5/models"
	"github.com/DNSControl/dnscontrol/v5/pkg/diff2"
	"github.com/DNSControl/dnscontrol/v5/pkg/printer"
	"github.com/DNSControl/dnscontrol/v5/pkg/providers"
)

func (b *bunnydnsProvider) GetZoneRecords(dc *models.DomainConfig) (models.Records, error) {
	domain := dc.Name

	zone, err := b.findZoneByDomain(domain)
	if err != nil {
		return nil, err
	}

	nativeRecs, err := b.getAllRecords(zone.ID)
	if err != nil {
		return nil, err
	}

	recs := make(models.Records, 0, len(nativeRecs))

	// Define a list of record types that are currently not supported by this provider.
	unsupportedTypes := []recordType{
		recordTypeFlatten,
	}

	// Loop through all native records and convert them to standardized RecordConfigs
	// Unsupported record types are ignored with a warning and will remain untouched in the zone.
	for _, nativeRec := range nativeRecs {
		if slices.Contains(unsupportedTypes, nativeRec.Type) {
			printer.Warnf("BUNNY_DNS: ignoring unsupported record type %s\n", recordTypeToString(nativeRec.Type))
			continue
		}

		before := providers.BeginToRC(b.observer, "toRecordConfig", nativeRec)
		rc, err := b.toRecordConfig(dc, nativeRec)
		providers.EndToRC(b.observer, "toRecordConfig", before, nativeRec, models.Records{rc}, err)
		if err != nil {
			return nil, err
		}
		recs = append(recs, rc)
	}

	return recs, nil
}

func (b *bunnydnsProvider) GetZoneRecordsCorrections(dc *models.DomainConfig, existing models.Records) ([]*models.Correction, int, error) {
	zone, err := b.findZoneByDomain(dc.Name)
	if err != nil {
		return nil, 0, err
	}

	removeApexNS(dc, zone)

	for _, rc := range dc.Records {
		if rc.Type == "BUNNY_DNS_RDR" {
			rc.TTL = 0
		}

		if rc.Type == "ALIAS" {
			rc.ChangeTypeToCNAME(dc, rc.AsALIAS().Target)
		}
	}

	instructions, actualChangeCount, err := diff2.ByRecord(existing, dc, comparableFunc)
	if err != nil {
		return nil, 0, err
	}

	var corrections []*models.Correction
	for _, inst := range instructions {
		switch inst.Type {
		case diff2.REPORT:
			corrections = append(corrections, &models.Correction{
				Msg: inst.MsgsJoined,
			})
		case diff2.CREATE:
			corrections = append(corrections, b.mkCreateCorrection(
				zone.ID, inst.New[0], inst.Msgs[0],
			))
		case diff2.CHANGE:
			corrections = append(corrections, b.mkChangeCorrection(
				zone.ID, inst.Old[0], inst.New[0], inst.Msgs[0],
			))
		case diff2.DELETE:
			corrections = append(corrections, b.mkDeleteCorrection(
				zone.ID, inst.Old[0], inst.Msgs[0],
			))
		default:
			panic(fmt.Sprintf("unhandled inst.Type %s", inst.Type))
		}
	}

	dnssecCorrections, err := b.getDNSSECCorrections(dc, zone)
	if err != nil {
		return nil, 0, err
	}
	corrections = append(corrections, dnssecCorrections...)

	return corrections, actualChangeCount, nil
}

// resolveScriptID sets the script ID of a native record backing a
// BUNNY_DNS_SCRIPT RecordConfig. Managed scripts are referenced by name and
// code only; the ID is fetched or created as needed. This mutates external
// state and must only be called while actually applying corrections, never
// while generating records, and it is deliberately kept outside the
// fromRecordConfig observation so recorded conversions stay pure.
func (b *bunnydnsProvider) resolveScriptID(rc *models.RecordConfig, desired *record) error {
	if rc.Type != "BUNNY_DNS_SCRIPT" {
		return nil
	}
	scriptID, err := b.deployScript(scriptNameForRecord(rc), rc.GetTargetField())
	if err != nil {
		return err
	}
	desired.ScriptID = scriptID
	return nil
}

func (b *bunnydnsProvider) mkCreateCorrection(zoneID int64, newRec *models.RecordConfig, msg string) *models.Correction {
	return &models.Correction{
		Msg: msg,
		F: func() error {
			input := models.Records{newRec}
			before := providers.BeginToNative(b.observer, "fromRecordConfig", input)
			desired, err := fromRecordConfig(newRec)
			providers.EndToNative(b.observer, "fromRecordConfig", before, input, desired, err)
			if err != nil {
				return err
			}
			if err := b.resolveScriptID(newRec, desired); err != nil {
				return err
			}

			return b.createRecord(zoneID, desired)
		},
	}
}

func (b *bunnydnsProvider) mkChangeCorrection(zoneID int64, oldRec, newRec *models.RecordConfig, msg string) *models.Correction {
	return &models.Correction{
		Msg: msg,
		F: func() error {
			existingID := oldRec.Original.(int64)
			input := models.Records{newRec}
			before := providers.BeginToNative(b.observer, "fromRecordConfig", input)
			desired, err := fromRecordConfig(newRec)
			providers.EndToNative(b.observer, "fromRecordConfig", before, input, desired, err)
			if err != nil {
				return err
			}
			if err := b.resolveScriptID(newRec, desired); err != nil {
				return err
			}

			return b.modifyRecord(zoneID, existingID, desired)
		},
	}
}

func (b *bunnydnsProvider) mkDeleteCorrection(zoneID int64, oldRec *models.RecordConfig, msg string) *models.Correction {
	return &models.Correction{
		Msg: msg,
		F: func() error {
			existingID := oldRec.Original.(int64)
			if err := b.deleteRecord(zoneID, existingID); err != nil {
				return err
			}
			// Deleting a BUNNY_DNS_SCRIPT record also deletes the script
			// backing it. Only scripts created by DNSControl are removed.
			if oldRec.Type == "BUNNY_DNS_SCRIPT" {
				if err := b.deleteManagedScript(scriptNameForRecord(oldRec)); err != nil {
					return err
				}
			}
			return nil
		},
	}
}

// removeApexNS removes the apex NS records from the desired state.
// Bunny DNS manages them itself: the API neither lists them nor accepts changes to them.
// A record naming anything other than the zone's own nameservers can not be honored, so it is reported.
func removeApexNS(dc *models.DomainConfig, zone *zone) {
	nameservers := zone.Nameservers()

	recs := make(models.Records, 0, len(dc.Records))
	for _, rc := range dc.Records {
		if rc.Type == "NS" && rc.GetLabel() == "@" {
			ns := strings.TrimSuffix(rc.AsNS().Ns, ".")
			if !slices.ContainsFunc(nameservers, func(zoneNS string) bool {
				return strings.EqualFold(strings.TrimSuffix(zoneNS, "."), ns)
			}) {
				printer.Warnf("BUNNY_DNS: apex NS records cannot be changed. Ignoring %s on %s\n", ns, dc.Name)
			}
			continue
		}
		recs = append(recs, rc)
	}
	dc.Records = recs
}

func comparableFunc(rec *models.RecordConfig) string {
	var metadataKeys []string
	switch rec.Type {
	case "A", "AAAA":
		metadataKeys = []string{metaSmartRoutingType, metaGeolocationLatitude, metaGeolocationLongitude, metaLatencyZone, metaMonitorType}
	case "CNAME":
		metadataKeys = []string{metaMonitorType}
	default:
		return ""
	}

	metadata := make(map[string]string)
	for _, key := range metadataKeys {
		if value, ok := rec.Metadata[key]; ok {
			metadata[key] = value
		}
	}
	if len(metadata) == 0 {
		return ""
	}

	result, err := json.Marshal(metadata)
	if err != nil {
		printer.Warnf("BUNNY_DNS: Cannot serialize metadata of record %s", rec)
		return ""
	}

	return string(result)
}
