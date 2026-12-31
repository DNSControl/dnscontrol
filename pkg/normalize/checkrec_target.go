package normalize

import (
	"errors"

	"github.com/DNSControl/dnscontrol/v5/models"
	"github.com/DNSControl/dnscontrol/v5/pkg/nameutil"
)

// checkTargets returns zero or more errors when problems are found.
//
// Most record checks belong where the record is created: the Make*()
// functions (models/makers.go) and the mustbe.* helpers they call. A record
// that fails there is reported with the dnsconfig.js line it came from, and
// can never exist in an invalid form. Add new checks there, not here.
//
// The checks here are the exceptions, which are best done after creation:
//
//   - They depend on the record's label as well as its RDATA (for example,
//     no CNAME at the apex). A maker only sees the RDATA.
//   - They must also cover records that are not created from dnsconfig.js,
//     such as those added by the apply phase (IMPORT_TRANSFORM, SPF
//     splitting, A record transforms), which run after import.
func checkTargets(rec *models.RecordConfig, domain string) (errs []error) {
	label := rec.GetLabel()
	check := func(e error) {
		if e != nil {
			errs = append(errs, recordErrorf(rec, "%s %s: %w", rec.Type, rec.GetLabelFQDN(), e))
		}
	}
	switch rec.Type { // #rtype_variations
	case "CNAME":
		if label == "@" {
			check(errors.New("cannot create CNAME record for bare domain. Use ALIAS"))
		}
		labelFQDN := nameutil.ToFqdnNoDot(label, domain)
		targetFQDN := nameutil.ToFqdnNoDot(rec.AsCNAME().Target, domain)
		if labelFQDN == targetFQDN {
			check(errors.New("CNAME loop (target points at itself)"))
		}
	case "NS":
		if label == "@" {
			check(errors.New("cannot create NS record for bare domain. Use NAMESERVER instead"))
		}
	case "SOA":
		if label != "@" {
			check(errors.New("SOA record is only valid for bare domain"))
		}
	}
	return errs
}
