package questeldomains

import (
	"fmt"
	"slices"
	"strings"

	"github.com/DNSControl/dnscontrol/v5/models"
	"github.com/DNSControl/dnscontrol/v5/pkg/diff2"
)

// toRC converts a record set of the API into one RecordConfig per value.
// Disabled values are left out: they are not published.
func toRC(dc *models.DomainConfig, rrset apiRRset) (models.Records, error) {
	var rcs models.Records
	ttl := uint32(3600)
	if rrset.TTL != nil {
		ttl = *rrset.TTL
	}
	label := dc.LabelFromFQDNNoDot(strings.TrimSuffix(strings.ToLower(rrset.Name), "."))
	for _, record := range rrset.Records {
		if record.Disabled {
			continue
		}
		rc, err := dc.NewRecordConfigParse(label, ttl, strings.ToUpper(rrset.Type), record.Content)
		if err != nil {
			return nil, fmt.Errorf("questeldomains.com: cannot parse %s %s %q: %w", rrset.Name, rrset.Type, record.Content, err)
		}
		rc.Original = rrset
		rcs = append(rcs, rc)
	}
	return rcs, nil
}

// toNative turns the record set changes of diff2.ByRecordSet into the operations of one
// PATCH /zones/{zone}/rrsets call; REPORT entries come back as messages.
func toNative(changes diff2.ChangeList) (ops []patchOperation, msgs []string, reports []string) {
	for _, change := range changes {
		switch change.Type {
		case diff2.REPORT:
			reports = append(reports, change.MsgsJoined)
		case diff2.DELETE:
			ops = append(ops, patchOperation{
				Name:       fqdnWithDot(change.Key.NameFQDN),
				Type:       change.Key.Type,
				ChangeType: "delete",
			})
			msgs = append(msgs, change.Msgs...)
		case diff2.CREATE, diff2.CHANGE:
			op := patchOperation{
				Name:       fqdnWithDot(change.Key.NameFQDN),
				Type:       change.Key.Type,
				ChangeType: "replace",
			}
			for i, rc := range change.New {
				// A record set has one TTL; the smallest wins, as the nameservers would enforce.
				if i == 0 || rc.TTL < op.TTL {
					op.TTL = rc.TTL
				}
				op.Records = append(op.Records, rc.GetRDATA().String())
			}
			ops = append(ops, op)
			msgs = append(msgs, change.Msgs...)
		}
	}
	return ops, msgs, reports
}

func fqdnWithDot(name string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	if strings.HasSuffix(name, ".") {
		return name
	}
	return name + "."
}

// operationKey is the comparable form of one operation: what an open change request will do
// to a record set. The stored request says "update" for replace and keeps value objects.
type operationKey struct {
	Name    string
	Type    string
	Delete  bool
	TTL     uint32
	Records string
}

func keyOf(name, typ, changeType string, ttl uint32, records []string) operationKey {
	del := strings.EqualFold(changeType, "delete")
	k := operationKey{Name: fqdnWithDot(name), Type: strings.ToUpper(typ), Delete: del}
	if !del {
		normalized := make([]string, 0, len(records))
		for _, r := range records {
			normalized = append(normalized, strings.TrimSpace(r))
		}
		slices.Sort(normalized)
		k.TTL = ttl
		k.Records = strings.Join(normalized, "\n")
	}
	return k
}

// sameOperations reports whether an open change request carries exactly the given operations.
func sameOperations(cr *changeRequest, ops []patchOperation) bool {
	if cr.Action != "patch_rrsets" || len(cr.Payload.Operations) != len(ops) {
		return false
	}
	want := make([]operationKey, 0, len(ops))
	for _, op := range ops {
		want = append(want, keyOf(op.Name, op.Type, op.ChangeType, op.TTL, op.Records))
	}
	have := make([]operationKey, 0, len(ops))
	for _, op := range cr.Payload.Operations {
		values := make([]string, 0, len(op.Records))
		for _, r := range op.Records {
			values = append(values, r.Content)
		}
		ttl := uint32(0)
		if op.TTL != nil {
			ttl = *op.TTL
		}
		changeType := op.ChangeType
		if strings.EqualFold(changeType, "add") {
			// Adding to a set is not what this provider sends: never the same request.
			return false
		}
		have = append(have, keyOf(op.Name, op.Type, changeType, ttl, values))
	}
	less := func(a, b operationKey) int {
		return strings.Compare(fmt.Sprintf("%v", a), fmt.Sprintf("%v", b))
	}
	slices.SortFunc(want, less)
	slices.SortFunc(have, less)
	return slices.Equal(want, have)
}
