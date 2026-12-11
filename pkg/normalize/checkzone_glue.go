package normalize

import (
	"strings"

	"github.com/DNSControl/dnscontrol/v5/models"
	"github.com/gobwas/glob"
)

// checkGlue warns about nameservers that need glue but have no address in
// the zone.
//
// A nameserver whose name is inside the zone it serves (or inside any zone
// this one delegates to) can't be found without asking that nameserver
// first. The parent breaks the loop by publishing its address as glue. For
// a delegation within this zone (NS("sub", "ns1.sub.example.com.")) this
// zone is the parent, so the A/AAAA record must be here. For the zone's own
// delegation (NAMESERVER("ns1.example.com")) the registry publishes the
// glue, and this zone holds the authoritative copy it should match.
//
// Every nameserver inside the zone must have an A or AAAA record at exactly
// its name. Wildcards don't count: a parent can only publish real records.
// If an IGNORE() could cover the missing record, it may exist at the
// provider without being in dnsconfig.js, so the message is informational.
//
// A nameserver name must also not be a CNAME (RFC 2181 §10.3).
//
// Nameservers a provider supplies at push time are not known yet. They are
// rarely inside the zone, so they are not checked.
func checkGlue(dc *models.DomainConfig) (errs []error) {
	zone := strings.ToLower(strings.TrimSuffix(dc.Name, "."))

	addrs := map[string]bool{}
	cnames := map[string]bool{}
	for _, r := range dc.Records {
		name := strings.ToLower(r.GetLabelFQDN())
		switch r.Type {
		case "A", "AAAA":
			addrs[name] = true
		case "CNAME":
			cnames[name] = true
		}
	}

	// Each nameserver is checked once. It is reported against the first
	// NS() record that names it, which knows its position in dnsconfig.js,
	// or else against NAMESERVER().
	type nsRef struct {
		name string
		rec  *models.RecordConfig // nil for NAMESERVER()
	}
	var refs []*nsRef
	byName := map[string]*nsRef{}
	add := func(name string, rec *models.RecordConfig) {
		name = strings.ToLower(strings.TrimSuffix(name, "."))
		if ref, ok := byName[name]; ok {
			if ref.rec == nil {
				ref.rec = rec
			}
			return
		}
		ref := &nsRef{name: name, rec: rec}
		byName[name] = ref
		refs = append(refs, ref)
	}
	for _, ns := range dc.Nameservers {
		add(ns.Name, nil)
	}
	for _, r := range dc.Records {
		if r.Type == "NS" {
			add(r.GetTargetField(), r)
		}
	}

	for _, ref := range refs {
		if ref.name != zone && !strings.HasSuffix(ref.name, "."+zone) {
			continue // Out of zone: no glue needed here.
		}
		if cnames[ref.name] {
			errs = append(errs, glueMsg(recordWarningf, warningf, ref.rec,
				"nameserver %s is a CNAME; a nameserver name must have A/AAAA records, not be an alias (RFC 2181 §10.3)", ref.name))
			continue
		}
		if addrs[ref.name] {
			continue
		}
		if ignoresAddress(dc.Unmanaged, dc.ToShort(ref.name)) {
			errs = append(errs, glueMsg(recordInfof, infof, ref.rec,
				"nameserver %s needs glue but has no A or AAAA record in %s; an IGNORE() may cover it if it is managed outside dnsconfig.js", ref.name, dc.Name))
			continue
		}
		errs = append(errs, glueMsg(recordWarningf, warningf, ref.rec,
			"nameserver %s needs glue but has no A or AAAA record in %s; add one", ref.name, dc.Name))
	}
	return errs
}

// glueMsg reports with recf when there is a record to blame, else with f.
func glueMsg(
	recf func(*models.RecordConfig, string, ...any) error,
	f func(string, ...any) error,
	rec *models.RecordConfig, format string, a ...any,
) error {
	if rec != nil {
		return recf(rec, format, a...)
	}
	return f(format, a...)
}

// ignoresAddress reports whether any IGNORE() could cover an A or AAAA
// record at label. The target pattern is not considered, since the address
// is unknown.
func ignoresAddress(ucs []*models.UnmanagedConfig, label string) bool {
	for _, uc := range ucs {
		if !ignoreTypesIncludeAddress(uc.RTypePattern) {
			continue
		}
		if uc.LabelPattern == "" || uc.LabelPattern == "*" {
			return true
		}
		g, err := glob.Compile(uc.LabelPattern, '.')
		if err != nil {
			continue // A bad pattern is reported when IGNORE() is applied.
		}
		if g.Match(label) {
			return true
		}
	}
	return false
}

// ignoreTypesIncludeAddress reports whether an IGNORE() type list covers A
// or AAAA records.
func ignoreTypesIncludeAddress(pattern string) bool {
	if pattern == "" || pattern == "*" {
		return true
	}
	for part := range strings.SplitSeq(pattern, ",") {
		switch strings.ToUpper(strings.TrimSpace(part)) {
		case "A", "AAAA":
			return true
		}
	}
	return false
}
