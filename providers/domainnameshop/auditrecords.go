package domainnameshop

import (
	"fmt"

	"github.com/DNSControl/dnscontrol/v5/models"
	"github.com/DNSControl/dnscontrol/v5/pkg/rejectif"
)

// AuditRecords returns a list of errors corresponding to the records
// that aren't supported by this provider.  If all records are
// supported, an empty list is returned.
func (*domainNameShopProvider) AuditRecords(records models.Records) []error {
	a := rejectif.Auditor{}

	// last verified 2026-08-05
	// DomainNameShop does not allow NS records at the apex: the apex nameservers
	// are managed at the delegation level and are synthesized read-only from
	// the /domains endpoint (see api.go). POSTing an apex NS record returns
	// "400 - DNS record failed validation".
	// NS records at subdomains work fine and are left untouched.
	a.Add("NS", rejectif.NsAtApex)

	errs := a.Audit(records)
	errs = append(errs, forwardCollisions(records)...)
	return errs
}

// forwardCollisions reports URL/FRAME records whose host also has an A, AAAA,
// ALIAS or CNAME record, or another forward. The API rejects these with
// "409 - The forward collides with an existing forwarding or DNS record of
// types A, AAAA, ANAME or CNAME".
// Last verified 2026-12-11 against the API documentation.
func forwardCollisions(records models.Records) []error {
	forwards := map[string]int{}
	addrs := map[string]string{}
	for _, rc := range records {
		label := rc.GetLabelFQDN()
		switch rc.Type {
		case "URL", "FRAME":
			forwards[label]++
		case "A", "AAAA", "ALIAS", "CNAME":
			addrs[label] = rc.Type
		}
	}

	var errs []error
	for _, rc := range records {
		if !isForwardType(rc.Type) {
			continue
		}
		label := rc.GetLabelFQDN()
		if t, ok := addrs[label]; ok {
			errs = append(errs, fmt.Errorf("%s %s cannot coexist with a %s record on the same name", rc.Type, label, t))
		}
		if forwards[label] > 1 {
			errs = append(errs, fmt.Errorf("%s %s: only one URL or FRAME forward is allowed per name", rc.Type, label))
		}
	}
	return errs
}
