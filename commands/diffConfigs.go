package commands

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/DNSControl/dnscontrol/v5/models"
	"github.com/DNSControl/dnscontrol/v5/pkg/diff2"
	"github.com/DNSControl/dnscontrol/v5/pkg/normalize"
	"github.com/DNSControl/dnscontrol/v5/pkg/printer"
	"github.com/urfave/cli/v3"
)

var _ = cmd(catMain, func() *cli.Command {
	var args DiffConfigsArgs
	return &cli.Command{
		Name:      "diffconfigs",
		Usage:     "compare two dnsconfig.js (or print-ir .json) files and report the changes, without accessing any providers",
		ArgsUsage: "OLDCONFIG NEWCONFIG",
		Action: func(ctx context.Context, c *cli.Command) error {
			// Both files are required, with no defaults: dnsconfig.js
			// may be on either side, and swapping them by accident would
			// turn every create into a delete and vice versa.
			if c.NArg() != 2 {
				_ = cli.ShowSubcommandHelp(c)
				return cli.Exit("diffconfigs requires 2 arguments: OLDCONFIG NEWCONFIG", 1)
			}
			args.OldFile = c.Args().Get(0)
			args.NewFile = c.Args().Get(1)
			return exit(DiffConfigs(args, printer.DefaultPrinter))
		},
		Flags: args.flags(),
	}
}())

// DiffConfigsArgs contains all data/flags needed to run diffconfigs, independently of CLI.
//
// The file names are positional arguments, not flags, so this does not
// embed ExecuteDSLArgs (which would add --config).
type DiffConfigsArgs struct {
	OldFile     string // The "old" configuration (.js or .json).
	NewFile     string // The "new" configuration (.js or .json).
	DevMode     bool
	Variable    []string
	Domains     string
	WarnChanges bool
	Full        bool
}

func (args *DiffConfigsArgs) flags() []cli.Flag {
	var flags []cli.Flag
	flags = append(flags, &cli.BoolFlag{
		Name:        "dev",
		Destination: &args.DevMode,
		Usage:       "Use helpers.js from disk instead of embedded copy",
	})
	flags = append(flags, &cli.StringSliceFlag{
		Name:        "variable",
		Aliases:     []string{"v"},
		Destination: &args.Variable,
		Usage:       "Add variable that is passed to JS",
	})
	flags = append(flags, &cli.StringFlag{
		Name:        "domains",
		Destination: &args.Domains,
		Usage:       `Comma separated list of domain names to include`,
	})
	flags = append(flags, &cli.BoolFlag{
		Name:        "expect-no-changes",
		Destination: &args.WarnChanges,
		Usage:       `set to true for non-zero return code if there are changes`,
	})
	flags = append(flags, &cli.BoolFlag{
		Name:        "full",
		Destination: &args.Full,
		Usage:       `Add headings, notifications of no changes, etc`,
	})
	return flags
}

// DiffConfigs implements the diffconfigs subcommand.  It reads two
// configurations and reports the corrections that would be needed to turn
// the zones described by the first (old) into the zones described by the
// second (new). The old configuration plays the role that the provider's
// existing records play in "preview".
func DiffConfigs(args DiffConfigsArgs, out printer.CLI) error {
	printer.SkinnyReport = !args.Full
	fullMode := args.Full

	oldArgs := ExecuteDSLArgs{JSFile: args.OldFile, DevMode: args.DevMode, Variable: args.Variable}
	newArgs := ExecuteDSLArgs{JSFile: args.NewFile, DevMode: args.DevMode, Variable: args.Variable}

	// Check both file names before doing any work.
	oldIsIR, err := isIRFile(oldArgs.JSFile)
	if err != nil {
		return err
	}
	newIsIR, err := isIRFile(newArgs.JSFile)
	if err != nil {
		return err
	}

	out.PrintfIf(fullMode, "Reading old config: %q\n", oldArgs.JSFile)
	oldCfg, err := loadNormalizedConfig(oldArgs, oldIsIR)
	if err != nil {
		return fmt.Errorf("%s: %w", oldArgs.JSFile, err)
	}
	out.PrintfIf(fullMode, "Reading new config: %q\n", newArgs.JSFile)
	newCfg, err := loadNormalizedConfig(newArgs, newIsIR)
	if err != nil {
		return fmt.Errorf("%s: %w", newArgs.JSFile, err)
	}

	oldZones := whichZonesToProcess(oldCfg.Domains, args.Domains)
	newZones := whichZonesToProcess(newCfg.Domains, args.Domains)

	oldByName := map[string]*models.DomainConfig{}
	for _, dc := range oldZones {
		oldByName[dc.GetUniqueName()] = dc
	}
	newByName := map[string]*models.DomainConfig{}
	for _, dc := range newZones {
		newByName[dc.GetUniqueName()] = dc
	}

	// Zones in the old config that the new config omits are not diffed.
	// They are only listed at the end of the run.
	var removed []string
	for _, dc := range oldZones {
		if _, ok := newByName[dc.GetUniqueName()]; !ok {
			removed = append(removed, dc.GetUniqueName())
		}
	}

	var added []string
	var totalCorrections int
	var anyErrors bool
	for _, newDC := range newZones {
		name := newDC.GetUniqueName()
		oldDC, ok := oldByName[name]
		if !ok {
			added = append(added, name)
		}
		out.StartDomain(newDC)

		corrections, count, err := diffOneZone(oldDC, newDC)
		if err != nil {
			out.Errorf("Domain %q: %s\n", name, err)
			anyErrors = true
			continue
		}
		totalCorrections += count
		out.EndProvider2("diffconfigs", count)
		printDiffCorrections(out, corrections)
	}

	if len(removed) != 0 {
		out.Printf("Domains in %s that are omitted from %s (no longer managed; they are not deleted):\n", oldArgs.JSFile, newArgs.JSFile)
		for _, name := range removed {
			out.Printf("    %s\n", name)
		}
	}
	if len(added) != 0 {
		out.Printf("Domains in %s that are not in %s (newly created):\n", newArgs.JSFile, oldArgs.JSFile)
		for _, name := range added {
			out.Printf("    %s\n", name)
		}
	}
	out.Printf("Done. %d corrections.\n", totalCorrections)
	previewFlag := "--config"
	if newIsIR {
		previewFlag = "--ir"
	}
	out.Warnf("This process does not access the API of any providers. If changes were made outside of dnscontrol they will be invisible. Use `preview %s %s` to see those changes.\n", previewFlag, newArgs.JSFile)

	if anyErrors {
		return errors.New("completed with errors")
	}
	if (totalCorrections != 0 || len(removed) != 0 || len(added) != 0) && args.WarnChanges {
		return errors.New("there are pending changes")
	}
	return nil
}

// isIRFile reports whether filename is IR from print-ir (".json") rather
// than javascript (".js"). Any other file name is an error. The test is
// case sensitive.
func isIRFile(filename string) (bool, error) {
	switch {
	case strings.HasSuffix(filename, ".json"):
		return true, nil
	case strings.HasSuffix(filename, ".js"):
		return false, nil
	default:
		return false, fmt.Errorf("%q: file name must end with .js (dnsconfig.js) or .json (output of print-ir)", filename)
	}
}

// loadNormalizedConfig executes a dnsconfig.js file, or reads IR from
// print-ir if isIR is true, and validates/normalizes the result. IR is
// normalized again, just as "preview --ir" does. Credentials are not read
// and no provider is contacted.
func loadNormalizedConfig(args ExecuteDSLArgs, isIR bool) (*models.DNSConfig, error) {
	cfgArgs := GetDNSConfigArgs{ExecuteDSLArgs: args}
	if isIR {
		cfgArgs.JSONFile = args.JSFile
	}
	cfg, err := GetDNSConfig(cfgArgs)
	if err != nil {
		return nil, err
	}
	errs := normalize.ValidateAndNormalizeConfig(cfg)
	if PrintValidationErrors(errs) {
		return nil, errors.New("exiting due to validation errors")
	}
	return cfg, nil
}

// diffOneZone returns the corrections that turn oldDC into newDC, and the
// number of actual changes among them. oldDC is nil if the zone is new.
func diffOneZone(oldDC, newDC *models.DomainConfig) ([]*models.Correction, int, error) {
	var corrections []*models.Correction
	count := 0

	var existing models.Records
	if oldDC != nil {
		existing = oldDC.Records
		for _, m := range settingsChanges(oldDC, newDC) {
			corrections = append(corrections, &models.Correction{Msg: m, F: noop})
			count++
		}
	}

	// The diff may modify the records it is given, so work on a copy.
	dc, err := newDC.Copy()
	if err != nil {
		return nil, 0, err
	}
	changes, actualChangeCount, err := diff2.ByRecord(existing, dc, nil)
	if err != nil {
		return nil, 0, err
	}
	for i := range changes {
		c := &changes[i]
		if c.Type == diff2.REPORT {
			corrections = append(corrections, c.CreateMessage())
		} else {
			corrections = append(corrections, c.CreateCorrection(noop))
		}
	}
	return corrections, count + actualChangeCount, nil
}

// settingsChanges describes the changes to a zone that are not DNS records:
// its registrar, DNS providers, NAMESERVER()s and AUTODNSSEC setting.
func settingsChanges(oldDC, newDC *models.DomainConfig) []string {
	var msgs []string

	if oldDC.RegistrarName != newDC.RegistrarName {
		msgs = append(msgs, fmt.Sprintf("REGISTRAR: %q -> %q", oldDC.RegistrarName, newDC.RegistrarName))
	}

	oldProv := providerSummary(oldDC)
	newProv := providerSummary(newDC)
	for _, name := range slices.Sorted(maps.Keys(newProv)) {
		if o, ok := oldProv[name]; !ok {
			msgs = append(msgs, fmt.Sprintf("DNS PROVIDER ADDED: %s", newProv[name]))
		} else if o != newProv[name] {
			msgs = append(msgs, fmt.Sprintf("DNS PROVIDER CHANGED: %s -> %s", o, newProv[name]))
		}
	}
	for _, name := range slices.Sorted(maps.Keys(oldProv)) {
		if _, ok := newProv[name]; !ok {
			msgs = append(msgs, fmt.Sprintf("DNS PROVIDER REMOVED: %s", oldProv[name]))
		}
	}

	oldNS, newNS := nameserverList(oldDC), nameserverList(newDC)
	if oldNS != newNS {
		msgs = append(msgs, fmt.Sprintf("NAMESERVERS: [%s] -> [%s]", oldNS, newNS))
	}

	if oldDC.AutoDNSSEC != newDC.AutoDNSSEC {
		msgs = append(msgs, fmt.Sprintf("AUTODNSSEC: %q -> %q", oldDC.AutoDNSSEC, newDC.AutoDNSSEC))
	}

	return msgs
}

// providerSummary maps each DNS provider of a zone to a description that
// includes the number of nameservers it is asked to contribute.
func providerSummary(dc *models.DomainConfig) map[string]string {
	m := map[string]string{}
	for name, n := range dc.DNSProviderNames {
		m[name] = fmt.Sprintf("%s (nameservers: %d)", name, n)
	}
	return m
}

// nameserverList returns the zone's NAMESERVER()s as a sorted, comma-separated list.
func nameserverList(dc *models.DomainConfig) string {
	names := make([]string, 0, len(dc.Nameservers))
	for _, ns := range dc.Nameservers {
		names = append(names, ns.Name)
	}
	slices.Sort(names)
	return strings.Join(names, ", ")
}

// printDiffCorrections prints the corrections in the same format as preview.
func printDiffCorrections(out printer.CLI, corrections []*models.Correction) {
	cc, cn := 0, 0
	for _, correction := range corrections {
		if correction.F == nil {
			out.PrintReport(cn, correction)
			cn++
		} else {
			out.PrintCorrection(cc, correction)
			cc++
		}
	}
}

// noop marks a correction as an action (rather than an informational
// message). diffconfigs never runs it.
func noop() error { return nil }
