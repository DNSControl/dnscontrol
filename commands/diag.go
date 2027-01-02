package commands

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/DNSControl/dnscontrol/v5/models"
	"github.com/DNSControl/dnscontrol/v5/pkg/printer"
	"github.com/DNSControl/dnscontrol/v5/pkg/providers"
	"github.com/urfave/cli/v3"
)

var _ = cmd(catDebug, func() *cli.Command {
	var args DiagArgs
	return &cli.Command{
		Name:  "diag",
		Usage: "[EXPERIMENTAL] Diagnose access to each DNS provider: survey its zones, one credentials entry at a time",
		Action: func(ctx context.Context, c *cli.Command) error {
			return exit(Diag(args))
		},
		Flags: args.flags(),
	}
}())

// DiagArgs are the flags of the diag command.
type DiagArgs struct {
	GetDNSConfigArgs
	GetCredentialsArgs
	PlanFilterArgs
	ConcurMax int
}

func (args *DiagArgs) flags() []cli.Flag {
	flags := args.GetDNSConfigArgs.flags()
	flags = append(flags, args.GetCredentialsArgs.flags()...)
	flags = append(flags, args.PlanFilterArgs.flags()...)
	flags = append(flags, &cli.IntFlag{
		Name:        "cmax",
		Destination: &args.ConcurMax,
		Value:       100,
		Usage:       `Maximum number of concurrent provider calls (1 runs them one at a time)`,
	})
	return flags
}

// Diag sets up the plan as newpreview does (the steps that do not call a
// provider's API), then, for each credentials entry in turn, creates its
// drivers and surveys its zones (see Plan.Gather), and reports what it
// found.
func Diag(args DiagArgs) error {
	preset, err := printer.ChoosePreset(false, false, printer.DefaultPrinter.Verbose)
	if err != nil {
		return err
	}
	printer.ApplyPreset(preset, 0)
	o := printer.NewOutput(printer.DefaultPrinter.Writer, preset)
	return diag(args, o, printer.DefaultPrinter.Writer)
}

// diag is Diag, printing its report to w.
func diag(args DiagArgs, o *printer.Output, w io.Writer) error {
	ps, err := preparePlan(args.GetDNSConfigArgs, args.GetCredentialsArgs, args.PlanFilterArgs, false, o)
	if ps == nil || err != nil {
		return err
	}
	nCreds, nFailed := 0, 0
	for _, pp := range ps.plan.Providers {
		if pp.ProviderType == NoDNSProvider {
			continue
		}
		for _, cp := range pp.Creds {
			nCreds++
			if !diagCred(ps, pp.ProviderType, cp, args.ConcurMax, o, w) {
				nFailed++
			}
		}
	}
	fmt.Fprintf(w, "\n%d credentials entr%s surveyed, %d with errors.\n", nCreds, pluralY(nCreds), nFailed)
	if nFailed != 0 {
		return fmt.Errorf("%d credentials entr%s had errors", nFailed, pluralY(nFailed))
	}
	return nil
}

// diagCred surveys the zones of one credentials entry and reports on
// them. It returns false if there were errors.
func diagCred(ps *planSetup, providerType string, cp CredPlan, concurMax int, o *printer.Output, w io.Writer) bool {
	fmt.Fprintf(w, "\n===== %s (%s): %d zone%s\n", cp.CredEntry, providerType, len(cp.Zones), plural(len(cp.Zones)))
	// A plan of just this entry. Zones is the whole plan's, which Gather
	// uses to decide whose nameservers are needed.
	sub := Plan{
		Providers: []ProviderPlan{{ProviderType: providerType, Creds: []CredPlan{cp}}},
		Zones:     ps.plan.Zones,
		Out:       o,
	}
	if err := initPlanDrivers(ps.cfg, ps.providerConfigs, sub); err != nil {
		o.Errorf("%s\n", err)
		return false
	}
	fmt.Fprintf(w, "Method: %s\n", surveyMethod(cp))
	err := sub.Gather(GatherOptions{ConcurMax: concurMax})
	for _, zp := range sub.Providers[0].Creds[0].Zones {
		fmt.Fprintf(w, "  %s: %s\n", zp.UniqueName, describeSurvey(zp))
	}
	return err == nil
}

// surveyMethod says how Gather surveys the zones of a credentials entry.
func surveyMethod(cp CredPlan) string {
	if len(cp.Zones) == 0 || cp.Zones[0].DNSProvider == nil {
		return "none"
	}
	switch cp.Zones[0].DNSProvider.Driver.(type) {
	case providers.ZoneSurveyor:
		return "SurveyZones"
	case providers.ZoneLister:
		return "ListZones and GetNameservers (the provider does not implement SurveyZones)"
	default:
		return "GetNameservers only; whether zones exist is unknown (the provider implements neither SurveyZones nor ListZones)"
	}
}

// describeSurvey describes what Gather learned about a zone.
func describeSurvey(zp ZonePlan) string {
	var b strings.Builder
	b.WriteString(zp.Existence.String())
	if zp.Existence == ZoneExists {
		fmt.Fprintf(&b, ", id %q", zp.ZoneID)
	}
	if zp.Existence == ZoneMissing {
		return b.String()
	}
	switch {
	case !zp.NameserversKnown:
		b.WriteString(", nameservers unknown")
	case len(zp.Nameservers) == 0:
		b.WriteString(", no nameservers")
	default:
		b.WriteString(", nameservers ")
		for i, ns := range zp.Nameservers {
			if i > 0 {
				b.WriteString(", ")
			}
			b.WriteString(ns.Name)
			if a, ok := zp.NameserverAddrs[ns.Name]; ok {
				b.WriteString(" (" + describeAddrs(a) + ")")
			}
		}
	}
	return b.String()
}

func describeAddrs(a models.NameserverAddrs) string {
	var s []string
	for _, ip := range a.IPv4 {
		s = append(s, ip.String())
	}
	for _, ip := range a.IPv6 {
		s = append(s, ip.String())
	}
	if len(s) == 0 {
		return "no addresses"
	}
	return strings.Join(s, " ")
}

// pluralY returns "y" if n is 1, else "ies".
func pluralY(n int) string {
	if n == 1 {
		return "y"
	}
	return "ies"
}
