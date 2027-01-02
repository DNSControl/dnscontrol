package commands

import (
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/DNSControl/dnscontrol/v5/models"
	"github.com/DNSControl/dnscontrol/v5/pkg/zonefilter"
	"github.com/urfave/cli/v3"
)

// PlanFilterArgs holds the filter-list flags of newpreview/newpush.
// Each takes a list in the syntax of pkg/zonefilter.
//
// --zones and --providers decide what is in the plan. The phase flags
// (--populate-zones, --update-records, --update-delegations) decide what
// is skipped during each phase; a skipped entry is still in the plan.
type PlanFilterArgs struct {
	Zones             string
	Providers         string
	PopulateZones     string
	UpdateRecords     string
	UpdateDelegations string
}

func (args *PlanFilterArgs) flags() []cli.Flag {
	return []cli.Flag{
		&cli.StringFlag{
			Name:        "zones",
			Aliases:     []string{"domains"},
			Destination: &args.Zones,
			Usage:       `Zones to include in the plan (filter list); default is all`,
		},
		&cli.StringFlag{
			Name:        "providers",
			Destination: &args.Providers,
			Usage:       `DNS providers (creds.json entries) to include (comma separated, wildcards and !exclusions allowed); default is all except those with "_exclude_from_defaults": "true"`,
		},
		&cli.StringFlag{
			Name:        "populate-zones",
			Destination: &args.PopulateZones,
			Usage:       `Zones that may be created at their DNS providers (filter list); default is all`,
		},
		&cli.StringFlag{
			Name:        "update-records",
			Destination: &args.UpdateRecords,
			Usage:       `Zones whose records may be updated (filter list); default is all`,
		},
		&cli.StringFlag{
			Name:        "update-delegations",
			Destination: &args.UpdateDelegations,
			Usage:       `Zones whose delegation (registrar) may be updated (filter list; PROVIDER= matches the registrar); default is all`,
		},
	}
}

// PlanFilters are the compiled filter lists used by GeneratePlan.
// A nil *PlanFilters, or a nil field, selects everything.
type PlanFilters struct {
	Zones     *zonefilter.Filter // Plan membership.
	Providers *zonefilter.Filter // Plan membership, from --providers.

	// PopulateOff means the populate phase does not run (--no-populate);
	// PopulateZones is then ignored.
	PopulateOff       bool
	PopulateZones     *zonefilter.Filter
	UpdateRecords     *zonefilter.Filter
	UpdateDelegations *zonefilter.Filter // Compiled with zonefilter.Registrar.
}

// compilePlanFilters compiles the filter flags. excludedByDefault lists
// the creds.json entries marked "_exclude_from_defaults". populate says
// whether the populate phase runs (false with --no-populate). It
// returns warnings about lists that have items that can never match.
func compilePlanFilters(args PlanFilterArgs, excludedByDefault []string, populate bool) (*PlanFilters, []string, error) {
	var warnings []string
	compile := func(flag, list string, t zonefilter.Target) (*zonefilter.Filter, error) {
		f, err := zonefilter.Compile(list, t)
		if err != nil {
			return nil, fmt.Errorf("--%s: %w", flag, err)
		}
		for _, w := range f.Warnings() {
			warnings = append(warnings, fmt.Sprintf("--%s: %s", flag, w))
		}
		return f, nil
	}

	pf := &PlanFilters{PopulateOff: !populate}
	var err error
	if pf.Zones, err = compile("zones", args.Zones, zonefilter.Services); err != nil {
		return nil, nil, err
	}
	provList, err := providersFilterList(args.Providers, excludedByDefault, pf.Zones.HasProviderItem())
	if err != nil {
		return nil, nil, err
	}
	if pf.Providers, err = compile("providers", provList, zonefilter.Services); err != nil {
		return nil, nil, err
	}
	if pf.PopulateZones, err = compile("populate-zones", args.PopulateZones, zonefilter.Services); err != nil {
		return nil, nil, err
	}
	if pf.UpdateRecords, err = compile("update-records", args.UpdateRecords, zonefilter.Services); err != nil {
		return nil, nil, err
	}
	if pf.UpdateDelegations, err = compile("update-delegations", args.UpdateDelegations, zonefilter.Registrar); err != nil {
		return nil, nil, err
	}
	return pf, warnings, nil
}

// providersFilterList translates the --providers flag into a filter list:
// "a,!b" becomes "PROVIDER=a,!PROVIDER=b" and "all" becomes "" (all).
// An empty flag excludes the creds.json entries marked
// "_exclude_from_defaults", unless zonesHasProvider (the --zones list
// names providers itself, which is how such an entry is selected).
func providersFilterList(flag string, excludedByDefault []string, zonesHasProvider bool) (string, error) {
	flag = strings.TrimSpace(flag)
	switch {
	case strings.EqualFold(flag, "all"):
		return "", nil
	case strings.EqualFold(flag, "none"):
		return "", fmt.Errorf("--providers=none is not allowed; to select zones with no SERVICE(), use --zones=PROVIDER=none")
	case flag == "":
		if zonesHasProvider {
			return "", nil
		}
		items := make([]string, 0, len(excludedByDefault))
		for _, name := range excludedByDefault {
			items = append(items, "!PROVIDER="+name)
		}
		return strings.Join(items, ","), nil
	}

	var items []string
	for s := range strings.SplitSeq(flag, ",") {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		if strings.Contains(s, "=") {
			return "", fmt.Errorf("--providers: %q: use provider names, not KEY=value (those go in --zones)", s)
		}
		if name, ok := strings.CutPrefix(s, "!"); ok {
			items = append(items, "!PROVIDER="+name)
		} else {
			items = append(items, "PROVIDER="+s)
		}
	}
	return strings.Join(items, ","), nil
}

// excludedByDefault returns the creds.json entries marked
// "_exclude_from_defaults": "true", sorted.
func excludedByDefault(providerConfigs map[string]map[string]string) []string {
	var names []string
	for name, vals := range providerConfigs {
		if vals["_exclude_from_defaults"] == "true" {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names
}

// checkCredsNames returns warnings about creds.json entry names that a
// filter list can't select exactly, or that look like provider types.
// "all" and "none" are only a problem when used, see checkServiceNames.
func checkCredsNames(providerConfigs map[string]map[string]string) []string {
	names := make([]string, 0, len(providerConfigs))
	for name := range providerConfigs {
		names = append(names, name)
	}
	slices.Sort(names)

	var warnings []string
	for _, name := range names {
		if name == "notifications" {
			continue // Not a provider.
		}
		if strings.EqualFold(name, "all") || strings.EqualFold(name, "none") {
			continue
		}
		if p := zonefilter.ProviderNameProblem(name); p != "" {
			warnings = append(warnings, fmt.Sprintf("creds.json entry %q can not be selected exactly with --providers or PROVIDER=: %s", name, p))
		}
		if name == strings.ToUpper(name) && strings.ContainsFunc(name, unicode.IsLetter) {
			warnings = append(warnings, fmt.Sprintf("creds.json entry %q is all uppercase; uppercase names are for provider types (TYPE), please rename it", name))
		}
	}
	return warnings
}

// checkServiceNames returns an error if a SERVICE() uses a creds.json
// entry named "all" or "none", which filter lists reserve.
func checkServiceNames(cfg *models.DNSConfig) error {
	for _, dc := range cfg.Domains {
		for _, p := range dc.DNSProviderInstancesInOrder() {
			if strings.EqualFold(p.Name, "all") || strings.EqualFold(p.Name, "none") {
				return fmt.Errorf("zone %s: SERVICE(%q): %q is a reserved word in filter lists; please rename the creds.json entry", dc.UniqueName, p.Name, p.Name)
			}
		}
	}
	return nil
}
