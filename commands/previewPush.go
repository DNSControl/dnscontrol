package commands

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/DNSControl/dnscontrol/v5/models"
	"github.com/DNSControl/dnscontrol/v5/pkg/bindserial"
	"github.com/DNSControl/dnscontrol/v5/pkg/credsfile"
	"github.com/DNSControl/dnscontrol/v5/pkg/printer"
	"github.com/DNSControl/dnscontrol/v5/providers/ovh"
	"github.com/urfave/cli/v3"
)

// // CmdZoneCache is a cache of zone lists for providers.  This is used to
// // optimize the "populate" phase of preview/push, so that we don't have to make
// // multiple calls to the provider to get the list of zones.
// type CmdZoneCache struct {
// 	cache map[string]*[]string
// 	sync.Mutex
// }

var _ = cmd(catMain, func() *cli.Command {
	var args PreviewArgs
	return &cli.Command{
		Name:  "newpreview",
		Usage: "read live configuration and identify changes to be made, without applying them",
		Action: func(ctx context.Context, c *cli.Command) error {
			return exit(Preview(args))
		},
		Flags: args.flags(),
	}
}())

// PreviewArgs contains all data/flags needed to run preview, independently of CLI.
type PreviewArgs struct {
	GetDNSConfigArgs
	GetCredentialsArgs
	PlanFilterArgs
	Notify            bool
	WarnChanges       bool
	ConcurMax         int // Maximum number of concurrent connections
	NoPopulate        bool
	PopulateOnPreview bool
	Report            string
	Brief             bool
	Full              bool
	ReportMax         int
}

// ReportItem is a record of corrections for a particular domain/provider/registrar.
// type ReportItem struct {
//	Domain      string `json:"domain"`
//	Corrections int    `json:"corrections"`
//	Provider    string `json:"provider,omitempty"`
//	Registrar   string `json:"registrar,omitempty"`
//}

func (args *PreviewArgs) flags() []cli.Flag {
	flags := args.GetDNSConfigArgs.flags()
	flags = append(flags, args.GetCredentialsArgs.flags()...)
	flags = append(flags, args.PlanFilterArgs.flags()...)
	flags = append(flags, &cli.BoolFlag{
		Name:        "notify",
		Destination: &args.Notify,
		Usage:       `set to true to send notifications to configured destinations`,
	})
	flags = append(flags, &cli.BoolFlag{
		Name:        "expect-no-changes",
		Destination: &args.WarnChanges,
		Usage:       `set to true for non-zero return code if there are changes`,
	})
	flags = append(flags, &cli.IntFlag{
		Name:        "cmax",
		Destination: &args.ConcurMax,
		Value:       100,
		Usage:       `Maximum number of concurrent provider calls (1 runs them one at a time)`,
		Action: func(ctx context.Context, c *cli.Command, v int) error {
			if v < 1 {
				fmt.Printf("%d is not a valid value for --cmax.  Values must be 1 or greater\n", v)
				os.Exit(1)
			}
			return nil
		},
	})
	flags = append(flags, &cli.BoolFlag{
		Name:        "no-populate",
		Destination: &args.NoPopulate,
		Usage:       `Do not auto-create zones at the provider`,
	})
	flags = append(flags, &cli.BoolFlag{
		Name:        "populate-on-preview",
		Destination: &args.PopulateOnPreview,
		Value:       false,
		Usage:       `Auto-create zones on preview`,
	})
	flags = append(flags, &cli.BoolFlag{
		Name:        "brief",
		Destination: &args.Brief,
		Usage:       `Print only what changes: headings and counts only if non-zero`,
	})
	flags = append(flags, &cli.BoolFlag{
		Name:        "full",
		Destination: &args.Full,
		Usage:       `Print all headings and counts, even if zero, and basic operations (the global --debug prints everything)`,
	})
	flags = append(flags, &cli.IntFlag{
		Name:        "reportmax",
		Destination: &args.ReportMax,
		Value:       5,
		Usage:       `Limit the IGNORE/NO_PURGE report to this many lines per zone (--full and --debug show all)`,
	})
	flags = append(flags, &cli.BoolFlag{
		Name:   "disable-list-zones",
		Hidden: true,
		Usage:  `Pretend ListZones() is unimplemented (OVH only)`,
		Action: func(ctx context.Context, c *cli.Command, noListZones bool) error {
			// This was added because the integration test API key donated to
			// the project doesn't have ListZones privs. If other providers
			// this, we should make it a general thing.
			ovh.NoListZone = noListZones
			return nil
		},
	})
	flags = append(flags, &cli.Uint32Flag{
		Name:        "bindserial",
		Destination: &bindserial.ForcedValue,
		Usage:       `Force BIND serial numbers to this value (for reproducibility)`,
	})
	flags = append(flags, &cli.StringFlag{
		Name:        "report",
		Destination: &args.Report,
		Usage:       `Generate a machine-parseable report of corrections.`,
	})
	return flags
}

var _ = cmd(catMain, func() *cli.Command {
	var args PushArgs
	return &cli.Command{
		Name:  "newpush",
		Usage: "identify changes to be made, and perform them",
		Action: func(ctx context.Context, c *cli.Command) error {
			return exit(Push(args))
		},
		Flags: args.flags(),
	}
}())

// PushArgs contains all data/flags needed to run push, independently of CLI.
type PushArgs struct {
	PreviewArgs
	Interactive bool
}

func (args *PushArgs) flags() []cli.Flag {
	flags := args.PreviewArgs.flags()
	flags = append(flags, &cli.BoolFlag{
		Name:        "i",
		Destination: &args.Interactive,
		Usage:       "Interactive. Confirm or Exclude each correction before they run",
	})
	return flags
}

// Preview implements the preview subcommand.
func Preview(args PreviewArgs) error {
	return run(args, false, false, printer.DefaultPrinter, args.Report)
}

// Push implements the push subcommand.
func Push(args PushArgs) error {
	return run(args.PreviewArgs, true, args.Interactive, printer.DefaultPrinter, args.Report)
}

// run is the main routine common to preview/push.
func run(args PreviewArgs, push bool, interactive bool, out printer.CLI, report string) error {
	// Decide what to print. The global --debug overrides --brief/--full.
	preset, err := printer.ChoosePreset(args.Brief, args.Full, printer.DefaultPrinter.Verbose)
	if err != nil {
		return err
	}
	printer.ApplyPreset(preset, args.ReportMax)
	o := printer.NewOutput(printer.DefaultPrinter.Writer, preset)
	_ = out // Replaced by o; the commented-out code below still refers to it.

	// if obsoleteDiff2FlagUsed {
	// 	printer.Println("WARNING: Please remove obsolete --diff2 flag. This will be an error in v5 or later. See https://github.com/DNSControl/dnscontrol/issues/2262")
	// }

	ps, err := preparePlan(args.GetDNSConfigArgs, args.GetCredentialsArgs, args.PlanFilterArgs, args.NoPopulate, o)
	if ps == nil || err != nil {
		return err
	}
	cfg, providerConfigs, plan := ps.cfg, ps.providerConfigs, ps.plan

	o.DebugOp("Initializing the DNS providers.\n")
	if err := initPlanDrivers(cfg, providerConfigs, plan); err != nil {
		return err
	}
	o.DebugOp("Surveying the zones.\n")
	gatherErr := plan.Gather(GatherOptions{ConcurMax: args.ConcurMax})

	o.Phase("GATHER PHASE:")
	PrintPlan(plan)
	o.Phase("CHANGE PHASE:")
	PrintZones(plan)
	if gatherErr != nil {
		return gatherErr
	}

	// // Group configured providers by provider type and credential entry, then
	// // list the zones that use each combination.
	// providersByType := make(map[string]map[string]map[string]struct{})
	// addProvider := func(providerType, credentialName, zoneName string) {
	// 	if providersByType[providerType] == nil {
	// 		providersByType[providerType] = make(map[string]map[string]struct{})
	// 	}
	// 	if providersByType[providerType][credentialName] == nil {
	// 		providersByType[providerType][credentialName] = make(map[string]struct{})
	// 	}
	// 	providersByType[providerType][credentialName][zoneName] = struct{}{}
	// }
	// for _, zone := range cfg.Domains {
	// 	for _, provider := range zone.DNSProviderInstances {
	// 		if provider != nil {
	// 			addProvider(provider.ProviderType, provider.Name, zone.Name)
	// 		}
	// 	}
	// 	if registrar := zone.RegistrarInstance; registrar != nil {
	// 		addProvider(registrar.ProviderType, registrar.Name, zone.Name)
	// 	}
	// }
	// providerTypes := make([]string, 0, len(providersByType))
	// for providerType := range providersByType {
	// 	providerTypes = append(providerTypes, providerType)
	// }
	// slices.Sort(providerTypes)
	// out.Printf("Configured providers:\n")
	// for _, providerType := range providerTypes {
	// 	out.Printf("%s\n", providerType)
	// 	credentialNames := make([]string, 0, len(providersByType[providerType]))
	// 	for credentialName := range providersByType[providerType] {
	// 		credentialNames = append(credentialNames, credentialName)
	// 	}
	// 	slices.Sort(credentialNames)
	// 	for _, credentialName := range credentialNames {
	// 		zones := make([]string, 0, len(providersByType[providerType][credentialName]))
	// 		for zoneName := range providersByType[providerType][credentialName] {
	// 			zones = append(zones, zoneName)
	// 		}
	// 		slices.Sort(zones)
	// 		out.Printf("  %s: %s\n", credentialName, strings.Join(zones, ", "))
	// 	}
	// }

	// out.PrintfIf(fullMode, "Reading creds: %q\n", args.CredsFile)
	// providerConfigs, err := credsfile.LoadProviderConfigs(args.CredsFile)
	// if err != nil {
	// 	return err
	// }

	// var notify = args.Notify

	// // We want to notify if args.Notify OR notify_on_*
	// if notifications, ok := providerConfigs["notifications"]; ok && notifications != nil {
	// 	if push {
	// 		if notifyOnPush, ok := notifications["notify_on_push"]; ok {
	// 			if b, _ := strconv.ParseBool(notifyOnPush); b {
	// 				notify = true
	// 			}
	// 		}
	// 	} else {
	// 		if notifyOnPreview, ok := notifications["notify_on_preview"]; ok {
	// 			if b, _ := strconv.ParseBool(notifyOnPreview); b {
	// 				notify = true
	// 			}
	// 		}
	// 	}
	// }
	// if notify {
	// 	out.PrintfIf(fullMode, "Notifications are enabled...\n")
	// }

	// out.PrintfIf(fullMode, "Creating an in-memory model of 'desired'...\n")
	// notifier, err := PInitializeProviders(cfg, providerConfigs, notify)
	// if err != nil {
	// 	return err
	// }

	// out.PrintfIf(fullMode, "Normalizing and validating 'desired'..\n")
	// errs := normalize.ValidateAndNormalizeConfig(cfg)
	// if PrintValidationErrors(errs) {
	// 	return errors.New("exiting due to validation errors")
	// }

	// zcache := NewCmdZoneCache()

	// // Loop over all (or some) zones:
	// zonesToProcess := whichZonesToProcess(cfg.Domains, args.Domains)
	// zonesSerial, zonesConcurrent := splitConcurrent(zonesToProcess, args.ConcurMode)
	// zonesConcurrent = optimizeOrder(zonesConcurrent)

	// var totalCorrections int
	// var reportItems []*ReportItem
	// var anyErrors bool
	// var concurrentErrors atomic.Bool

	// // Populate the zones (if desired/needed/able):
	// if !args.NoPopulate {
	// 	out.PrintfIf(fullMode, "PHASE 1: CHECKING for missing zones\n")
	// 	t := throttler.New(args.ConcurMax, len(zonesConcurrent))
	// 	out.Printf("CONCURRENTLY checking for %d zone(s)\n", len(zonesConcurrent))
	// 	for i, zone := range zonesConcurrent {
	// 		out.PrintfIf(fullMode, "Concurrently checking for zone: %q\n", zone.UniqueName)
	// 		go func(zone *models.DomainConfig) {
	// 			start := time.Now()
	// 			err := oneZonePopulate(zone, zcache)
	// 			if err != nil {
	// 				concurrentErrors.Store(true)
	// 			}
	// 			out.Debugf("...DONE: %q (%.1fs)\n", zone.Name, time.Since(start).Seconds())
	// 			t.Done(err)
	// 		}(zone)
	// 		// Delay the last call to t.Throttle() until the serial processing is done.
	// 		if i != ultimate(zonesConcurrent) {
	// 			errorCount := t.Throttle()
	// 			if errorCount > 0 {
	// 				anyErrors = true
	// 			}
	// 		}
	// 	}

	// 	out.PrintfIf(fullMode || len(zonesSerial) != 0, "SERIALLY checking for %d zone(s)\n", len(zonesSerial))
	// 	for _, zone := range zonesSerial {
	// 		out.PrintfIf(fullMode, "Serially checking for zone: %q\n", zone.UniqueName)
	// 		if err := oneZonePopulate(zone, zcache); err != nil {
	// 			anyErrors = true
	// 		}
	// 	}

	// 	if len(zonesConcurrent) > 0 {
	// 		if printer.DefaultPrinter.Verbose {
	// 			out.PrintfIf(true, "Waiting for concurrent checking(s) to complete...\n")
	// 		} else {
	// 			out.PrintfIf(true, "Waiting for concurrent checking(s) to complete...")
	// 		}
	// 		errorCount := t.Throttle()
	// 		if errorCount > 0 {
	// 			anyErrors = true
	// 		}
	// 		out.PrintfIf(true, "DONE\n")
	// 	}

	// 	for _, zone := range zonesToProcess {
	// 		started := false // Do not emit noise when no provider has corrections.
	// 		providersToProcess := whichProvidersToProcess(zone.DNSProviderInstances, args.Providers)
	// 		for _, provider := range zone.DNSProviderInstances {
	// 			corrections := zone.GetPopulateCorrections(provider.Name)
	// 			if len(corrections) == 0 {
	// 				continue // Do not emit noise when zone exists
	// 			}
	// 			if !started {
	// 				out.StartDomain(zone)
	// 				started = true
	// 			}
	// 			skip := skipProvider(provider.Name, providersToProcess)
	// 			out.StartDNSProvider(provider.Name, skip)
	// 			if !skip {
	// 				totalCorrections += len(corrections)
	// 				out.EndProvider2(provider.Name, len(corrections))
	// 				reportItems = append(reportItems, genReportItem(zone.Name, corrections, provider.Name, ""))
	// 				anyErrors = cmp.Or(anyErrors, pprintOrRunCorrections(zone.Name, provider.Name, corrections, out, push || args.PopulateOnPreview, interactive, notifier, report))
	// 			}
	// 		}
	// 	}
	// }

	// out.PrintfIf(fullMode, "PHASE 2: GATHERING data\n")
	// t := throttler.New(args.ConcurMax, len(zonesConcurrent))
	// out.Printf("CONCURRENTLY gathering records of %d zone(s)\n", len(zonesConcurrent))
	// for i, zone := range zonesConcurrent {
	// 	out.PrintfIf(fullMode, "Concurrently gathering: %q\n", zone.UniqueName)
	// 	go func(zone *models.DomainConfig, args PreviewArgs, zcache *CmdZoneCache) {
	// 		start := time.Now()
	// 		err := oneZone(zone, args, push)
	// 		if err != nil {
	// 			concurrentErrors.Store(true)
	// 		}
	// 		out.Debugf("...DONE: %q (%.1fs)\n", zone.Name, time.Since(start).Seconds())
	// 		t.Done(err)
	// 	}(zone, args, zcache)
	// 	// Delay the last call to t.Throttle() until the serial processing is done.
	// 	if i != ultimate(zonesConcurrent) {
	// 		errorCount := t.Throttle()
	// 		if errorCount > 0 {
	// 			anyErrors = true
	// 		}
	// 	}
	// }
	// out.PrintfIf(fullMode || len(zonesSerial) != 0, "SERIALLY gathering records of %d zone(s)\n", len(zonesSerial))
	// for _, zone := range zonesSerial {
	// 	out.PrintfIf(fullMode, "Serially gathering: %q\n", zone.UniqueName)
	// 	if err := oneZone(zone, args, push); err != nil {
	// 		anyErrors = true
	// 	}
	// }

	// if len(zonesConcurrent) > 0 {
	// 	msg := "Waiting for concurrent gathering(s) to complete..."
	// 	if printer.DefaultPrinter.Verbose {
	// 		msg = "Waiting for concurrent gathering(s) to complete...\n"
	// 	}
	// 	out.PrintfIf(true, msg)
	// 	errorCount := t.Throttle()
	// 	if errorCount > 0 {
	// 		anyErrors = true
	// 	}
	// 	out.PrintfIf(true, "DONE\n")
	// }

	// anyErrors = cmp.Or(anyErrors, concurrentErrors.Load())

	// // Now we know what to do, print or do the tasks.
	// out.PrintfIf(fullMode, "PHASE 3: CORRECTIONS\n")
	// for _, zone := range zonesToProcess {
	// 	out.StartDomain(zone)

	// 	// Process DNS provider changes:
	// 	providersToProcess := whichProvidersToProcess(zone.DNSProviderInstances, args.Providers)
	// 	for _, provider := range zone.DNSProviderInstances {
	// 		skip := skipProvider(provider.Name, providersToProcess)
	// 		out.StartDNSProvider(provider.Name, skip)
	// 		if !skip {
	// 			corrections := zone.GetCorrections(provider.Name)
	// 			numActions := zone.GetChangeCount(provider.Name)
	// 			totalCorrections += numActions
	// 			out.EndProvider2(provider.Name, numActions)
	// 			reportItems = append(reportItems, genReportItem(zone.Name, corrections, provider.Name, ""))
	// 			anyErrors = cmp.Or(anyErrors, pprintOrRunCorrections(zone.Name, provider.Name, corrections, out, push, interactive, notifier, report))
	// 		}
	// 	}

	// 	// Process Registrar changes:
	// 	skip := skipProvider(zone.RegistrarInstance.Name, providersToProcess)
	// 	out.StartRegistrar(zone.RegistrarName, !skip)
	// 	if skip {
	// 		corrections := zone.GetCorrections(zone.RegistrarInstance.Name)
	// 		numActions := zone.GetChangeCount(zone.RegistrarInstance.Name)
	// 		out.EndProvider2(zone.RegistrarName, numActions)
	// 		totalCorrections += numActions
	// 		reportItems = append(reportItems, genReportItem(zone.Name, corrections, "", zone.RegistrarName))
	// 		anyErrors = cmp.Or(anyErrors, pprintOrRunCorrections(zone.Name, zone.RegistrarInstance.Name, corrections, out, push, interactive, notifier, report))
	// 	}
	// }

	// if os.Getenv("TEAMCITY_VERSION") != "" {
	// 	fmt.Fprintf(os.Stderr, "##teamcity[buildStatus status='SUCCESS' text='%d corrections']", totalCorrections)
	// }
	// rfc4183.PrintWarning()
	// out.PrintfIf(fullMode, "Inaccurate statistics: %s\n", stats(cfg))
	// notifier.Done()
	// out.Printf("Done. %d corrections.\n", totalCorrections)

	// err = writeReport(report, reportItems)
	// if err != nil {
	// 	return errors.New("could not write report")
	// }
	// if anyErrors {
	// 	return errors.New("completed with errors")
	// }
	// if totalCorrections != 0 && args.WarnChanges {
	// 	return errors.New("there are pending changes")
	// }
	return nil
}

// // stats returns a JSON string with memory usage statistics.
// // These stats are unofficial and subject to change without notice.
// // "benchmark1" is misleading because it includes all memory overhead.
// func stats(cfg *models.DNSConfig) string {

// 	// https://www.datadoghq.com/blog/go-memory-metrics/
// 	// [T]he following expression accurately reflects the value the runtime attempts to maintain as the limit:
// 	// runtime.MemStats.Sys − runtime.MemStats.HeapReleased
// 	runtime.GC()
// 	var m runtime.MemStats
// 	runtime.ReadMemStats(&m)
// 	memoryInUse := m.Sys - m.HeapReleased

// 	numRecords := countRecords(cfg)
// 	memPerRecord := int64(float64(memoryInUse) / float64(max(1, numRecords)))
// 	memPerRecordStr := humanize.IBytes(uint64(memPerRecord)) + " bytes"

// 	statsInfo := struct {
// 		MemoryInUse    uint64 `json:"memory_in_use"`
// 		MemoryInUseStr string `json:"memory_in_use_str"`
// 		NumRecords     int    `json:"num_records"`
// 		NumZones       int    `json:"num_zones"`
// 		RCSize         int    `json:"rc_size"`
// 		Benchmark1     int64  `json:"benchmark1"`
// 		Benchmark1Str  string `json:"benchmark1str"`
// 	}{
// 		MemoryInUse:    memoryInUse,
// 		MemoryInUseStr: humanize.Bytes(memoryInUse),
// 		NumRecords:     numRecords,
// 		NumZones:       len(cfg.Domains),
// 		RCSize:         int(unsafe.Sizeof((models.RecordConfig{}))),
// 		Benchmark1:     memPerRecord,
// 		Benchmark1Str:  memPerRecordStr,
// 	}

// 	jsonBytes, err := json.Marshal(statsInfo)
// 	if err != nil {
// 		return fmt.Sprintf("error marshaling stats: %v", err)
// 	}
// 	return string(jsonBytes)
// }

// func countRecords(cfg *models.DNSConfig) int {
// 	total := 0
// 	for _, domain := range cfg.Domains {
// 		total += len(domain.Records)
// 	}
// 	return total
// }

// // whichZonesToProcess takes a list of DomainConfigs and a filter string and
// // returns a list of DomainConfigs whose Domain.UniqueName matched the
// // filter. The filter string is a comma-separated list of domain names. If the
// // filter string is empty or "all", all domains are returned.
// func whichZonesToProcess(domains []*models.DomainConfig, filter string) []*models.DomainConfig {
// 	fh := domaintags.CompilePermitList(filter)

// 	var picked []*models.DomainConfig
// 	for _, domain := range domains {
// 		if fh.Permitted(domain.GetUniqueName()) {
// 			picked = append(picked, domain)
// 		}
// 	}
// 	return picked
// }

// // splitConcurrent takes a list of DomainConfigs and returns two lists. The
// // first list is the items that do NOT support concurrency.  The second is list
// // the items that DO support concurrency.
// func splitConcurrent(domains []*models.DomainConfig, filter string) (serial []*models.DomainConfig, concurrent []*models.DomainConfig) {
// 	if filter == "none" {
// 		return domains, nil
// 	}
// 	if filter == "all" {
// 		return nil, domains
// 	}
// 	for _, dc := range domains {
// 		if allConcur(dc) {
// 			concurrent = append(concurrent, dc)
// 		} else {
// 			serial = append(serial, dc)
// 		}
// 	}
// 	return
// }

// // allConcur returns true if its registrar and all DNS providers support
// // concurrency.  Otherwise false is returned.
// func allConcur(dc *models.DomainConfig) bool {
// 	if !providerCanConcur(dc.RegistrarInstance.ProviderType) {
// 		// fmt.Printf("WHY? %q: %+v\n", dc.Name, dc.RegistrarInstance)
// 		return false
// 	}
// 	for _, p := range dc.DNSProviderInstances {
// 		if !providerCanConcur(p.ProviderType) {
// 			// fmt.Printf("WHY? %q: %+v\n", dc.Name, p)
// 			return false
// 		}
// 	}
// 	return true
// }

// func providerCanConcur(name string) bool {
// 	def, ok := providers.GetDefinition(name)
// 	return ok && def.CanConcur.HasFeature
// }

// // optimizeOrder returns a list of DomainConfigs so that they gather fastest.
// //
// // The current algorithm is based on the heuistic that larger zones (zones with
// // the most records) need the most time to be processed.  Therefore, the largest
// // zones are moved to the front of the list.
// // This isn't perfect but it is good enough.
// func optimizeOrder(zones []*models.DomainConfig) []*models.DomainConfig {
// 	slices.SortFunc(zones, func(a, b *models.DomainConfig) int {
// 		return len(b.Records) - len(a.Records) // Biggest to smallest.
// 	})

// 	// // For benchmarking. Randomize the list. If you aren't better
// 	// // than random, you might as well not play.
// 	// rand.Shuffle(len(zones), func(i, j int) {
// 	// 	zones[i], zones[j] = zones[j], zones[i]
// 	// })

// 	return zones
// }

// func oneZonePopulate(zone *models.DomainConfig, zc *CmdZoneCache) error {
// 	var errs []error
// 	// Loop over all the providers configured for that zone:
// 	for _, provider := range zone.DNSProviderInstances {
// 		populateCorrections, err := generatePopulateCorrections(provider, zone, zc)
// 		if err != nil {
// 			errs = append(errs, err)
// 		}
// 		zone.StorePopulateCorrections(provider.Name, populateCorrections)
// 	}
// 	return errors.Join(errs...)
// }

// func oneZone(zone *models.DomainConfig, args PreviewArgs, push bool) error {
// 	var errs []error
// 	// Fix the parent zone's delegation: (if able/needed)
// 	var delegationCorrections []*models.Correction
// 	var dcCount int
// 	var err error
// 	if existing, pending := splitPendingCreation(zone, push, args.PopulateOnPreview); len(pending) != 0 {
// 		// Some providers can't report the nameservers of a zone that does not
// 		// exist yet (GetNameservers fails), so the delegation can't be
// 		// determined until the zone is created on push.
// 		delegationCorrections, err = generatePendingDelegationCorrections(zone, existing, pending)
// 	} else {
// 		delegationCorrections, dcCount, err = generateDelegationCorrections(zone, zone.DNSProviderInstances, zone.RegistrarInstance)
// 	}
// 	if err != nil {
// 		errs = append(errs, err)
// 	}

// 	// Loop over the (selected) providers configured for that zone:
// 	providersToProcess := whichProvidersToProcess(zone.DNSProviderInstances, args.Providers)
// 	for _, provider := range providersToProcess {
// 		// If Phase 1 found the zone missing and queued a creation correction
// 		// that this run will not execute, fetching records for the not-yet-
// 		// created zone would fail with a raw provider error and a non-zero
// 		// exit. Report that the zone will be created on push instead.
// 		if reportZonePendingCreation(zone, provider.Name, push, args.PopulateOnPreview) {
// 			zone.StoreCorrections(provider.Name, []*models.Correction{{
// 				Msg: fmt.Sprintf("Zone %q does not yet exist at provider %q. It will be created when you run `dnscontrol push`.", zone.Name, provider.Name),
// 			}})
// 			continue
// 		}

// 		// Update the zone's records at the provider:
// 		zoneCor, rep, actualChangeCount, err := generateZoneCorrections(zone, provider)
// 		zone.StoreCorrections(provider.Name, rep)
// 		zone.StoreCorrections(provider.Name, zoneCor)
// 		zone.IncrementChangeCount(provider.Name, actualChangeCount)
// 		if err != nil {
// 			errs = append(errs, err)
// 		}
// 	}

// 	// Do the delegation corrections after the zones are updated.
// 	zone.StoreCorrections(zone.RegistrarInstance.Name, delegationCorrections)
// 	zone.IncrementChangeCount(zone.RegistrarInstance.Name, dcCount)
// 	return errors.Join(errs...)
// }

// func whichProvidersToProcess(providers []*models.DNSProviderInstance, filter string) []*models.DNSProviderInstance {
// 	if filter == "all" { // all
// 		return providers
// 	}

// 	permitList := strings.Split(filter, ",")
// 	var picked []*models.DNSProviderInstance

// 	// Just the default providers:
// 	if filter == "" {
// 		for _, provider := range providers {
// 			if provider.IsDefault {
// 				picked = append(picked, provider)
// 			}
// 		}
// 		return picked
// 	}

// 	// Just the exact matches:
// 	for _, provider := range providers {
// 		for _, filterItem := range permitList {
// 			if provider.Name == filterItem {
// 				picked = append(picked, provider)
// 			}
// 		}
// 	}
// 	return picked
// }

// func skipProvider(name string, providers []*models.DNSProviderInstance) bool {
// 	return !slices.ContainsFunc(providers, func(p *models.DNSProviderInstance) bool {
// 		return p.Name == name
// 	})
// }

// // ansiEscapeRe matches terminal ANSI styling escape sequences.
// var ansiEscapeRe = regexp.MustCompile(`\x1b\[[0-9;]*[a-zA-Z]`)

// func parseCorrectionMsg(s string) []string {
// 	// Remove the terminal styled formatting.
// 	s = ansiEscapeRe.ReplaceAllString(s, "")
// 	// Create a slice(array) of correction/actions/changes from Msg
// 	corrections := strings.Split(s, "\n")
// 	// Clean up the slice, precaution remove any empty entries.
// 	clean := make([]string, 0, len(corrections))
// 	for _, l := range corrections {
// 		l = strings.TrimSpace(l)
// 		if l != "" {
// 			clean = append(clean, l)
// 		}
// 	}
// 	return clean
// }

// func genReportItem(zoneName string, corrections []*models.Correction, providerName string, registrarName string) *ReportItem {
// 	correctionDetails := make([]string, 0)
// 	for _, cor := range corrections {
// 		if cor.F != nil {
// 			// `corrections` is a list that contains "informational" messages
// 			// (where `.F = nil`) and "actions" to be taken (where `.F != nil`).
// 			// When `.F = nil`, the contents of `.Msg` can either be a concatenation of all
// 			// actions(all changes done in a single API call) or a single
// 			// action(one API call per change), depending on the provider's implementation.
// 			//
// 			// We are parsing `cor.Msg` to remove terminal styled formatting and create
// 			// a comprehensive list of actions (changes), as well as get an accurate
// 			// number of corrections (`len(correctionDetails)`).

// 			correctionDetails = append(correctionDetails, parseCorrectionMsg(cor.Msg)...)
// 		}
// 	}

// 	r := ReportItem{
// 		Domain:            zoneName,
// 		Corrections:       len(correctionDetails),
// 		CorrectionDetails: correctionDetails,
// 	}
// 	if providerName != "" {
// 		r.Provider = providerName
// 	}
// 	if registrarName != "" {
// 		r.Registrar = registrarName
// 	}
// 	return &r
// }

// func pprintOrRunCorrections(zoneName string, providerName string, corrections []*models.Correction, out printer.CLI, push bool, interactive bool, notifier notifications.Notifier, report string) bool {
// 	if len(corrections) == 0 {
// 		return false
// 	}
// 	var anyErrors bool
// 	cc := 0
// 	cn := 0
// 	for _, correction := range corrections {
// 		// Print what we're about to do.
// 		if correction.F == nil {
// 			out.PrintReport(cn, correction)
// 			cn++
// 		} else {
// 			out.PrintCorrection(cc, correction)
// 			cc++
// 		}

// 		// If interactive, ask "are you sure?" and skip if not.
// 		if push && interactive && !out.PromptToRun() {
// 			continue
// 		}

// 		// If it is an action (not an informational message), notify and execute.
// 		if correction.F != nil {
// 			var err error
// 			if push {
// 				err = correction.F()
// 				out.EndCorrection(err)
// 				if err != nil {
// 					anyErrors = true
// 				}
// 			}
// 			notifyErr := notifier.Notify(zoneName, providerName, correction.Msg, err, !push)
// 			if notifyErr != nil {
// 				out.Warnf("Error sending notification: %s\n", notifyErr)
// 			}
// 		}
// 	}

// 	_ = report // File name to write report to. (obsolete)
// 	return anyErrors
// }

// func writeReport(report string, reportItems []*ReportItem) error {
// 	// No filename? No report.
// 	if report == "" {
// 		return nil
// 	}

// 	f, err := os.OpenFile(report, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
// 	if err != nil {
// 		return err
// 	}
// 	defer f.Close()

// 	// Disabling HTML encoding
// 	enc := json.NewEncoder(f)
// 	enc.SetIndent("", "  ")
// 	enc.SetEscapeHTML(false)

// 	if err := enc.Encode(reportItems); err != nil {
// 		return err
// 	}
// 	return nil
// }

// // zoneWillBeCreated reports whether Phase 1 found the zone missing at the named
// // provider and queued a creation correction for it. Such corrections carry a
// // non-nil F that runs EnsureZoneExists, and only execute during push.
// func zoneWillBeCreated(zone *models.DomainConfig, providerName string) bool {
// 	for _, c := range zone.GetPopulateCorrections(providerName) {
// 		if c.F != nil {
// 			return true
// 		}
// 	}
// 	return false
// }

// // reportZonePendingCreation reports whether oneZone should emit an
// // informational "will be created on push" correction instead of fetching
// // records. That applies only when the zone is queued for creation and this run
// // does not actually create it: push runs the creation, and so does preview with
// // --populate-on-preview, in which case the real record diff should be shown.
// func reportZonePendingCreation(zone *models.DomainConfig, providerName string, push, populateOnPreview bool) bool {
// 	if push || populateOnPreview {
// 		return false
// 	}
// 	return zoneWillBeCreated(zone, providerName)
// }

// // splitPendingCreation partitions the zone's DNS providers into those where
// // the zone exists and those where this run will report it as pending creation
// // (see reportZonePendingCreation).
// func splitPendingCreation(zone *models.DomainConfig, push, populateOnPreview bool) (existing, pending []*models.DNSProviderInstance) {
// 	for _, provider := range zone.DNSProviderInstances {
// 		if reportZonePendingCreation(zone, provider.Name, push, populateOnPreview) {
// 			pending = append(pending, provider)
// 		} else {
// 			existing = append(existing, provider)
// 		}
// 	}
// 	return existing, pending
// }

// func generatePopulateCorrections(provider *models.DNSProviderInstance, dc *models.DomainConfig, zcache *CmdZoneCache) ([]*models.Correction, error) {
// 	lister, ok := provider.Driver.(providers.ZoneLister)
// 	if !ok {
// 		return nil, nil // We can't generate a list. No corrections are possible.
// 	}

// 	z, err := zcache.zoneList(provider.Name, lister)
// 	if err != nil {
// 		errMsg := fmt.Sprintf("zoneList failed for %q: %s", provider.Name, err)
// 		return []*models.Correction{{Msg: errMsg}}, errors.New(errMsg)
// 	}
// 	zones := *z

// 	// TODO(tlim): This conversion shouldn't be needed.  The provider should return the zone names in ACE format.
// 	// "aceZoneName := dc.Name" should be sufficient.
// 	aceZoneName, _ := idna.ToASCII(dc.Name)
// 	if slices.Contains(zones, aceZoneName) {
// 		return nil, nil // zone exists. Nothing to do.
// 	}

// 	creator, ok := provider.Driver.(providers.ZoneCreator)
// 	if !ok {
// 		errMsg := fmt.Sprintf("Zone %q does not exist. Can not create because %q does not implement ZoneCreator", aceZoneName, provider.Name)
// 		return []*models.Correction{{Msg: errMsg}}, errors.New(errMsg)
// 	}

// 	return []*models.Correction{{
// 		Msg: fmt.Sprintf("Ensuring zone %q exists in %q", aceZoneName, provider.Name),
// 		F:   func() error { return creator.EnsureZoneExists(dc) },
// 	}}, nil
// }

// func generateZoneCorrections(zone *models.DomainConfig, provider *models.DNSProviderInstance) ([]*models.Correction, []*models.Correction, int, error) {
// 	reports, zoneCorrections, actualChangeCount, err := zonerecs.CorrectZoneRecords(provider.Driver, zone)
// 	if err != nil {
// 		return []*models.Correction{{Msg: fmt.Sprintf("Domain %q provider %s Error: %s", zone.Name, provider.Name, err)}}, nil, 0, err
// 	}
// 	return zoneCorrections, reports, actualChangeCount, nil
// }

// // determineNameservers sets the zone's nameservers from the given providers and
// // adds the corresponding NS records to the zone.
// func determineNameservers(zone *models.DomainConfig, providers []*models.DNSProviderInstance) ([]*models.Correction, error) {
// 	nsList, err := nameservers.DetermineNameserversForProviders(zone, providers, true)
// 	if err != nil {
// 		return msg(fmt.Sprintf("DetermineNS: zone %q; Error: %s", zone.Name, err)), err
// 	}
// 	zone.Nameservers = nsList
// 	nameservers.AddNSRecords(zone)
// 	return nil, nil
// }

// // generatePendingDelegationCorrections is used instead of
// // generateDelegationCorrections when the zone is pending creation at one or
// // more providers. Nameservers are gathered only from the providers where the
// // zone exists (so their record diffs still include the NS records) and the
// // registrar is not checked, since the full nameserver list is not yet known.
// func generatePendingDelegationCorrections(zone *models.DomainConfig, existing, pending []*models.DNSProviderInstance) ([]*models.Correction, error) {
// 	if corrections, err := determineNameservers(zone, existing); err != nil {
// 		return corrections, err
// 	}

// 	names := make([]string, len(pending))
// 	for i, provider := range pending {
// 		names[i] = provider.Name
// 	}
// 	return msg(fmt.Sprintf("Skipping registrar %q: The delegation of %q can not be checked until the zone is created at %s. It will be checked when you run `dnscontrol push`.",
// 		zone.RegistrarName,
// 		zone.Name,
// 		strings.Join(names, ", "),
// 	)), nil
// }

// func generateDelegationCorrections(zone *models.DomainConfig, providers []*models.DNSProviderInstance, _ *models.RegistrarInstance) ([]*models.Correction, int, error) {
// 	// fmt.Printf("DEBUG: generateDelegationCorrections start zone=%q nsList = %v\n", zone.Name, zone.Nameservers)
// 	if corrections, err := determineNameservers(zone, providers); err != nil {
// 		return corrections, 0, err
// 	}

// 	if len(zone.Nameservers) == 0 && zone.Metadata["no_ns"] != "true" {
// 		return []*models.Correction{{Msg: fmt.Sprintf("Skipping registrar %q: No nameservers declared for domain %q. Add {no_ns: 'true'} to force",
// 			zone.RegistrarName,
// 			zone.Name,
// 		)}}, 0, nil
// 	}

// 	corrections, err := zone.RegistrarInstance.Driver.GetRegistrarCorrections(zone)
// 	if err != nil {
// 		return msg(fmt.Sprintf("zone %q; Rprovider %q; Error: %s", zone.Name, zone.RegistrarInstance.Name, err)), 0, err
// 	}
// 	return corrections, len(corrections), nil
// }

// func msg(s string) []*models.Correction {
// 	return []*models.Correction{{Msg: s}}
// }

// // PInitializeProviders uses the same provider setup as InitializeProviders.
// func PInitializeProviders(cfg *models.DNSConfig, providerConfigs map[string]map[string]string, notifyFlag bool) (notifications.Notifier, error) {
// 	return InitializeProviders(cfg, providerConfigs, notifyFlag)
// }

// planSetup is what preparePlan read and decided.
type planSetup struct {
	cfg             *models.DNSConfig
	providerConfigs map[string]map[string]string
	plan            Plan
}

// preparePlan reads dnsconfig.js and creds.json, checks them, and
// generates the plan: the steps that do not call a provider's API. It
// returns nil (and no error) if there is nothing to do, having said why.
func preparePlan(cfgArgs GetDNSConfigArgs, credArgs GetCredentialsArgs, pfArgs PlanFilterArgs, noPopulate bool, o *printer.Output) (*planSetup, error) {
	o.BasicOp("Reading dnsconfig.js or equiv.\n")
	cfg, err := GetDNSConfig(cfgArgs)
	if err != nil {
		return nil, err
	}

	o.BasicOp("Reading creds: %q\n", credArgs.CredsFile)
	providerConfigs, err := credsfile.LoadProviderConfigs(credArgs.CredsFile)
	if err != nil {
		return nil, err
	}
	// Replace "-" provider types with the TYPE from creds.json.
	msgs, err := populateProviderTypes(cfg, providerConfigs)
	if len(msgs) != 0 {
		o.Printf("%s\n", strings.Join(msgs, "\n"))
	}
	if err != nil {
		return nil, err
	}

	// Decide what is in the plan, and what each phase skips.
	for _, w := range checkCredsNames(providerConfigs) {
		o.Warnf("%s\n", w)
	}
	if err := checkServiceNames(cfg); err != nil {
		return nil, err
	}
	if noPopulate && pfArgs.PopulateZones != "" {
		return nil, errors.New("--no-populate and --populate-zones can not be used together; use --populate-zones=none")
	}
	// The populate phase runs in both preview and push unless --no-populate.
	// push creates missing zones; preview creates them only with
	// --populate-on-preview, and otherwise announces they would be created.
	filters, warnings, err := compilePlanFilters(pfArgs, excludedByDefault(providerConfigs), !noPopulate)
	if err != nil {
		return nil, err
	}
	for _, w := range warnings {
		o.Warnf("%s\n", w)
	}
	o.DebugOp("Generating the plan.\n")
	plan := GeneratePlan(cfg, filters, o)
	if len(cfg.Domains) == 0 {
		o.Printf("INFO: dnsconfig.js defines no zones. Nothing to do.\n")
		return nil, nil
	}
	if plan.IsEmpty() {
		o.Printf("INFO: the filters (--zones, --providers) exclude every zone. Nothing to do.\n")
		return nil, nil
	}

	return &planSetup{cfg: cfg, providerConfigs: providerConfigs, plan: plan}, nil
}
