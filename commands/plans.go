package commands

import (
	"fmt"
	"strings"

	"github.com/DNSControl/dnscontrol/v5/models"
	"github.com/DNSControl/dnscontrol/v5/pkg/printer"
	"github.com/DNSControl/dnscontrol/v5/pkg/zonefilter"
)

// Plan is the work newpreview/newpush will do.
type Plan struct {
	// Providers is the GATHER PHASE: the (zone, SERVICE()) pairs, grouped
	// by provider type, then by creds.json entry.
	Providers []ProviderPlan

	// Zones is the CHANGE PHASE: each zone with at least one pair in
	// Providers, in dnsconfig.js order. Delegations are updated here.
	Zones []ZoneChange

	// PopulateOff means the populate phase does not run (--no-populate),
	// so ZonePlan.SkipPopulate is always true and is not worth displaying.
	PopulateOff bool

	// Out is where the plan and its phases print. A nil Out prints nothing.
	Out *printer.Output

	// Gathered reports that Gather has filled in the ZonePlans' Existence,
	// ZoneID and nameservers.
	Gathered bool
}

// ProviderPlan is the work to be done for one provider type (BIND, GANDI_V5, etc.).
type ProviderPlan struct {
	ProviderType string // "BIND", "GANDI_V5", etc. NoDNSProvider for zones with no SERVICE().
	Creds        []CredPlan
}

// NoDNSProvider is the ProviderType (and CredEntry) under which a plan
// lists the zones that have no SERVICE().
const NoDNSProvider = ""

// CredPlan is the work to be done using one credentials entry (a key in creds.json).
type CredPlan struct {
	CredEntry string // The name of the entry in creds.json.
	Zones     []ZonePlan
}

// ZonePlan is the work to be done on one zone by one credentials entry.
type ZonePlan struct {
	Name       string // Zone name (no trailing dot).
	UniqueName string // Name + "!" + Tag (no "!tag" if Tag is "").
	Tag        string // Split horizon tag.

	Domain      *models.DomainConfig
	DNSProvider *models.DNSProviderInstance // The SERVICE() instance for CredEntry; nil if the zone has no SERVICE().

	SkipPopulate bool // Do not create the zone at this provider (--populate-zones).
	SkipRecords  bool // Do not update the zone's records at this provider (--update-records).

	// Set by Plan.Gather (see providers.ZoneSurvey):

	Existence        ZoneExistence                     // Whether the zone exists at the provider.
	ZoneID           string                            // The provider's ID for the zone; "" unless Existence is ZoneExists.
	Nameservers      []*models.Nameserver              // The nameservers the provider adds to the delegation. Ignored unless NameserversKnown.
	NameserversKnown bool                              // Nameservers was gathered.
	NameserverAddrs  map[string]models.NameserverAddrs // The nameservers' addresses, by name, for those that are known.
}

// ZoneExistence is whether a zone exists at a provider.
type ZoneExistence int

// The values of ZoneExistence.
const (
	ExistenceUnknown ZoneExistence = iota // Not gathered, or the provider can not tell.
	ZoneExists
	ZoneMissing
)

// String returns "unknown", "exists" or "missing".
func (e ZoneExistence) String() string {
	switch e {
	case ZoneExists:
		return "exists"
	case ZoneMissing:
		return "missing"
	default:
		return "unknown"
	}
}

// ZoneChange is the CHANGE PHASE work for one zone.
type ZoneChange struct {
	Name       string
	UniqueName string
	Domain     *models.DomainConfig

	// DNSProviders are the zone's SERVICE()s that are in the plan, in the
	// order the SERVICE() calls appear.
	DNSProviders []*models.DNSProviderInstance

	SkipDelegation bool // Do not update the delegation at the registrar (--update-delegations).
}

// GeneratePlan decides which (zone, SERVICE()) pairs are in the plan,
// using pf (nil selects everything), and marks what each phase skips. The
// plan prints to out (see Plan.Out).
//
// The pairs are grouped by DNS provider type, then by credentials entry.
// Registrars (REGISTRAR()) do not make pairs; a zone with no SERVICE() makes
// one pair with no DNS provider, listed under NoDNSProvider. Everything is
// listed in the order it is first seen in dnsconfig.js, including the order
// of the SERVICE() calls within a D() (see
// DomainConfig.DNSProviderInstancesInOrder).
func GeneratePlan(cfg *models.DNSConfig, pf *PlanFilters, out *printer.Output) Plan {
	if pf == nil {
		pf = &PlanFilters{}
	}
	type credKey struct{ ptype, cred string }
	var ptypes []string                  // In first-seen order.
	credsByType := map[string][]string{} // ptype -> creds, in first-seen order.
	zones := map[credKey][]ZonePlan{}    // In first-seen order.
	plan := Plan{PopulateOff: pf.PopulateOff, Out: out}

	for _, dc := range cfg.Domains {
		services := dc.DNSProviderInstancesInOrder()
		if len(services) == 0 {
			services = []*models.DNSProviderInstance{nil}
		}
		zc := ZoneChange{Name: dc.Name, UniqueName: dc.UniqueName, Domain: dc}
		inPlan := false
		for _, p := range services {
			k := credKey{NoDNSProvider, NoDNSProvider}
			if p != nil {
				k = credKey{p.ProviderType, p.Name}
			}
			if !match(pf.Zones, dc, k.cred) || !match(pf.Providers, dc, k.cred) {
				continue
			}
			inPlan = true
			if p != nil {
				zc.DNSProviders = append(zc.DNSProviders, p)
			}
			if _, ok := zones[k]; !ok {
				if _, ok := credsByType[k.ptype]; !ok {
					ptypes = append(ptypes, k.ptype)
				}
				credsByType[k.ptype] = append(credsByType[k.ptype], k.cred)
			}
			zones[k] = append(zones[k], ZonePlan{
				Name:         dc.Name,
				UniqueName:   dc.UniqueName,
				Tag:          dc.Tag,
				Domain:       dc,
				DNSProvider:  p,
				SkipPopulate: pf.PopulateOff || !match(pf.PopulateZones, dc, k.cred),
				SkipRecords:  !match(pf.UpdateRecords, dc, k.cred),
			})
		}
		if inPlan {
			zc.SkipDelegation = !match(pf.UpdateDelegations, dc, registrarName(dc))
			plan.Zones = append(plan.Zones, zc)
		}
	}

	// Build the nested structure.
	plan.Providers = make([]ProviderPlan, 0, len(ptypes))
	for _, pt := range ptypes {
		pp := ProviderPlan{ProviderType: pt}
		for _, cred := range credsByType[pt] {
			pp.Creds = append(pp.Creds, CredPlan{CredEntry: cred, Zones: zones[credKey{pt, cred}]})
		}
		plan.Providers = append(plan.Providers, pp)
	}
	return plan
}

// match is f.Match, except that a nil filter selects everything.
func match(f *zonefilter.Filter, dc *models.DomainConfig, provider string) bool {
	return f == nil || f.Match(dc, provider)
}

// registrarName returns the creds.json entry of the zone's REGISTRAR().
func registrarName(dc *models.DomainConfig) string {
	if dc.RegistrarInstance != nil {
		return dc.RegistrarInstance.Name
	}
	return dc.RegistrarName
}

// IsEmpty reports whether the plan has nothing in it.
func (plan Plan) IsEmpty() bool { return len(plan.Zones) == 0 }

// PrintPlan prints the GATHER PHASE of the plan as printer.ItemPlan lines
// (printed only with --full and --debug): provider types, then the
// credentials entries of each, then the zones (by UniqueName) of each
// entry, one per line. A zone whose registrar is not NONE is followed by
// the registrar's credentials entry name in parentheses, and then by the
// phases it skips, if any. Zones with no SERVICE() are listed under
// "(no DNS provider)", with no credentials entry line.
func PrintPlan(plan Plan) {
	o := plan.Out
	for _, pp := range plan.Providers {
		if pp.ProviderType == NoDNSProvider {
			o.Plan("(no DNS provider)\n")
		} else {
			o.Plan("%s\n", pp.ProviderType)
		}
		for _, cp := range pp.Creds {
			if cp.CredEntry != NoDNSProvider {
				o.Plan("  %s\n", cp.CredEntry)
			}
			for _, zp := range cp.Zones {
				var skips []string
				if zp.DNSProvider != nil {
					if zp.SkipPopulate && !plan.PopulateOff {
						skips = append(skips, "populate")
					}
					if zp.SkipRecords {
						skips = append(skips, "records")
					}
				}
				o.Plan("    %s%s%s\n", zoneLabel(zp.UniqueName, zp.Domain.RegistrarInstance), skipLabel(skips), gatherLabel(plan, zp))
			}
		}
	}
}

// PrintZones prints the CHANGE PHASE of the plan as printer.ItemPlan
// lines (printed only with --full and --debug): each zone (by UniqueName)
// in dnsconfig.js order, followed by the credentials entries of its
// SERVICE()s that are in the plan, one per line, in the order the SERVICE()
// calls appear. A zone whose registrar is not NONE is followed by the
// registrar's credentials entry name in parentheses, and then by
// "[skip: delegation]" if --update-delegations skips it.
func PrintZones(plan Plan) {
	o := plan.Out
	for _, zc := range plan.Zones {
		var skips []string
		if zc.SkipDelegation {
			skips = append(skips, "delegation")
		}
		o.Plan("%s%s\n", zoneLabel(zc.UniqueName, zc.Domain.RegistrarInstance), skipLabel(skips))
		for _, p := range zc.DNSProviders {
			o.Plan("  %s\n", p.Name)
		}
	}
}

// gatherLabel returns what Gather learned about a zone, for PrintPlan:
// " [missing]" or " [unknown]", and with --debug " [id=ID ns=NS]" for a
// zone that exists. It returns "" if the plan was not gathered.
func gatherLabel(plan Plan, zp ZonePlan) string {
	if !plan.Gathered || zp.DNSProvider == nil {
		return ""
	}
	switch zp.Existence {
	case ZoneMissing:
		return " [missing]"
	case ZoneExists:
		if plan.Out.Preset() != printer.PresetDebug {
			return ""
		}
		ns := "?"
		if zp.NameserversKnown {
			names := make([]string, len(zp.Nameservers))
			for i, n := range zp.Nameservers {
				names[i] = n.Name
			}
			ns = strings.Join(names, ",")
			if ns == "" {
				ns = "none"
			}
		}
		return fmt.Sprintf(" [id=%s ns=%s]", zp.ZoneID, ns)
	default:
		return " [unknown]"
	}
}

// skipLabel returns " [skip: a, b]", or "" if skips is empty.
func skipLabel(skips []string) string {
	if len(skips) == 0 {
		return ""
	}
	return " [skip: " + strings.Join(skips, ", ") + "]"
}

// zoneLabel returns uniqueName, followed by the registrar's credentials entry
// name in parentheses unless the registrar is nil or NONE.
func zoneLabel(uniqueName string, r *models.RegistrarInstance) string {
	if r != nil && !isNoneRegistrar(r) {
		return uniqueName + " (" + r.Name + ")"
	}
	return uniqueName
}

// isNoneRegistrar reports whether r is the NONE registrar, by type or by the
// conventional "none" credentials entry name.
func isNoneRegistrar(r *models.RegistrarInstance) bool {
	return strings.EqualFold(r.ProviderType, "NONE") || strings.EqualFold(r.Name, "none")
}
