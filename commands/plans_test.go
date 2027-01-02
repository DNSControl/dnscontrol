package commands

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"strings"
	"testing"

	"github.com/DNSControl/dnscontrol/v5/models"
	"github.com/DNSControl/dnscontrol/v5/pkg/js"
	"github.com/DNSControl/dnscontrol/v5/pkg/printer"
)

//go:embed testdata/plans/dnsconfig.js
var planTestDNSConfig []byte

//go:embed testdata/plans/creds.json
var planTestCreds []byte

// loadPlanTestConfig builds a DNSConfig from the embedded test files the
// same way run() does: execute the JS, preload providers, then fill in the
// provider types from creds.json.
func loadPlanTestConfig(t *testing.T) *models.DNSConfig {
	t.Helper()
	cfg, _ := loadPlanTestConfigAndCreds(t)
	return cfg
}

// loadPlanTestConfigAndCreds is loadPlanTestConfig, and also returns the
// parsed creds.json.
func loadPlanTestConfigAndCreds(t *testing.T) (*models.DNSConfig, map[string]map[string]string) {
	t.Helper()
	cfg, err := js.ExecuteJavascriptString(planTestDNSConfig, false, nil)
	if err != nil {
		t.Fatalf("executing dnsconfig.js: %v", err)
	}
	cfg, err = preloadProviders(cfg)
	if err != nil {
		t.Fatalf("preloadProviders: %v", err)
	}
	var creds map[string]map[string]string
	if err := json.Unmarshal(planTestCreds, &creds); err != nil {
		t.Fatalf("parsing creds.json: %v", err)
	}
	if _, err := populateProviderTypes(cfg, creds); err != nil {
		t.Fatalf("populateProviderTypes: %v", err)
	}
	return cfg, creds
}

// planText returns what PrintPlan prints with --full.
func planText(plan Plan) string {
	var buf bytes.Buffer
	plan.Out = printer.NewOutput(&buf, printer.PresetFull)
	PrintPlan(plan)
	return buf.String()
}

// zonesText returns what PrintZones prints with --full.
func zonesText(plan Plan) string {
	var buf bytes.Buffer
	plan.Out = printer.NewOutput(&buf, printer.PresetFull)
	PrintZones(plan)
	return buf.String()
}

// TestPrintPlanPresets checks that the plan is printed only with --full
// and --debug, and labelled with --debug.
func TestPrintPlanPresets(t *testing.T) {
	plan := GeneratePlan(loadPlanTestConfig(t), nil, nil)
	for _, p := range []printer.Preset{printer.PresetBrief, printer.PresetDefault} {
		var buf bytes.Buffer
		plan.Out = printer.NewOutput(&buf, p)
		PrintPlan(plan)
		PrintZones(plan)
		if buf.Len() != 0 {
			t.Errorf("%s: printed the plan:\n%s", p, buf.String())
		}
	}
	var buf bytes.Buffer
	plan.Out = printer.NewOutput(&buf, printer.PresetDebug)
	PrintZones(plan)
	if got := buf.String(); !strings.HasPrefix(got, "[plan]               other.org (gandi)\n[plan]                 gandi2\n") {
		t.Errorf("--debug: got:\n%s", got)
	}
}

func TestGeneratePlanOut(t *testing.T) {
	var buf bytes.Buffer
	o := printer.NewOutput(&buf, printer.PresetFull)
	plan := GeneratePlan(loadPlanTestConfig(t), nil, o)
	if plan.Out != o {
		t.Fatalf("plan.Out = %p, want %p", plan.Out, o)
	}
	PrintZones(plan)
	if !strings.HasPrefix(buf.String(), "other.org (gandi)\n") {
		t.Errorf("PrintZones did not print to plan.Out:\n%s", buf.String())
	}
}

func TestPrintPlan(t *testing.T) {
	plan := GeneratePlan(loadPlanTestConfig(t), nil, nil)

	want := `GANDI_V5
  gandi2
    other.org (gandi)
  gandi
    other.org (gandi)
    example.com
BIND
  bind
    example.com
    example.com!inside
  slow
    slow.org
(no DNS provider)
    parked.net (gandi)
`
	if got := planText(plan); got != want {
		t.Errorf("PrintPlan() mismatch:\n--- got ---\n%s--- want ---\n%s", got, want)
	}
}

func TestGeneratePlanZoneDetails(t *testing.T) {
	plan := GeneratePlan(loadPlanTestConfig(t), nil, nil)

	find := func(ptype, cred, unique string) *ZonePlan {
		for _, pp := range plan.Providers {
			if pp.ProviderType != ptype {
				continue
			}
			for _, cp := range pp.Creds {
				if cp.CredEntry != cred {
					continue
				}
				for i := range cp.Zones {
					if cp.Zones[i].UniqueName == unique {
						return &cp.Zones[i]
					}
				}
			}
		}
		t.Fatalf("zone %q not found under %s/%s", unique, ptype, cred)
		return nil
	}

	// Registrar-only entries ("none") do not get a ProviderPlan.
	for _, pp := range plan.Providers {
		if pp.ProviderType == "NONE" {
			t.Errorf("NONE is only used by REGISTRAR() and should not be in the plan")
		}
	}

	// DNSProvider is the SERVICE() instance for the entry.
	zp := find("GANDI_V5", "gandi", "other.org")
	if zp.DNSProvider == nil || zp.DNSProvider.Name != "gandi" {
		t.Errorf("gandi/other.org: DNSProvider not set correctly, got %+v", zp.DNSProvider)
	}

	// Split horizon: Name and Tag are split out of UniqueName.
	zp = find("BIND", "bind", "example.com!inside")
	if zp.Name != "example.com" || zp.Tag != "inside" {
		t.Errorf("bind/example.com!inside: got Name=%q Tag=%q", zp.Name, zp.Tag)
	}
	if zp.Domain == nil || zp.Domain.UniqueName != "example.com!inside" {
		t.Errorf("bind/example.com!inside: Domain not set correctly")
	}

	// A zone with no SERVICE() has one entry with no DNS provider.
	zp = find(NoDNSProvider, NoDNSProvider, "parked.net")
	if zp.DNSProvider != nil {
		t.Errorf("parked.net: DNSProvider = %+v, want nil", zp.DNSProvider)
	}

	// Nothing is skipped without filters.
	for _, pp := range plan.Providers {
		for _, cp := range pp.Creds {
			for _, zp := range cp.Zones {
				if zp.SkipPopulate || zp.SkipRecords {
					t.Errorf("%s/%s: skipped without filters", cp.CredEntry, zp.UniqueName)
				}
			}
		}
	}
}

func TestPrintZones(t *testing.T) {
	plan := GeneratePlan(loadPlanTestConfig(t), nil, nil)

	// Zones in dnsconfig.js order; SERVICE()s in the order they are called.
	want := `other.org (gandi)
  gandi2
  gandi
example.com
  bind
  gandi
example.com!inside
  bind
parked.net (gandi)
slow.org
  slow
`
	if got := zonesText(plan); got != want {
		t.Errorf("PrintZones() mismatch:\n--- got ---\n%s--- want ---\n%s", got, want)
	}
}

// planSummary renders a plan compactly: the GATHER PHASE as
// "cred:zone[skips]" and the CHANGE PHASE as "zone[skips]". A zone with no
// SERVICE() is "-:zone".
func planSummary(plan Plan) (pairs, zones string) {
	var ps, zs []string
	for _, pp := range plan.Providers {
		for _, cp := range pp.Creds {
			cred := cp.CredEntry
			if cred == NoDNSProvider {
				cred = "-"
			}
			for _, zp := range cp.Zones {
				s := cred + ":" + zp.UniqueName
				if zp.SkipPopulate {
					s += "/P"
				}
				if zp.SkipRecords {
					s += "/R"
				}
				ps = append(ps, s)
			}
		}
	}
	for _, zc := range plan.Zones {
		s := zc.UniqueName
		if zc.SkipDelegation {
			s += "/D"
		}
		zs = append(zs, s)
	}
	return strings.Join(ps, " "), strings.Join(zs, " ")
}

func TestGeneratePlanFilters(t *testing.T) {
	const allPairs = "gandi2:other.org gandi:other.org gandi:example.com bind:example.com bind:example.com!inside -:parked.net"
	const allZones = "other.org example.com example.com!inside parked.net"
	tests := []struct {
		name      string
		args      PlanFilterArgs
		populate  bool // false means --no-populate
		wantPairs string
		wantZones string
	}{
		{
			name:      "default excludes _exclude_from_defaults",
			populate:  true,
			wantPairs: allPairs,
			wantZones: allZones,
		},
		{
			name:      "--providers all includes slow",
			args:      PlanFilterArgs{Providers: "all"},
			populate:  true,
			wantPairs: "gandi2:other.org gandi:other.org gandi:example.com bind:example.com bind:example.com!inside slow:slow.org -:parked.net",
			wantZones: allZones + " slow.org",
		},
		{
			name:      "PROVIDER= in --zones cancels the default exclusions",
			args:      PlanFilterArgs{Zones: "PROVIDER=slow"},
			populate:  true,
			wantPairs: "slow:slow.org",
			wantZones: "slow.org",
		},
		{
			name:      "--providers wildcard",
			args:      PlanFilterArgs{Providers: "gandi*"},
			populate:  true,
			wantPairs: "gandi2:other.org gandi:other.org gandi:example.com",
			wantZones: "other.org example.com",
		},
		{
			name:      "--providers exclusion keeps the default exclusions off",
			args:      PlanFilterArgs{Providers: "!gandi2"},
			populate:  true,
			wantPairs: "gandi:other.org gandi:example.com bind:example.com bind:example.com!inside slow:slow.org -:parked.net",
			wantZones: "other.org example.com example.com!inside parked.net slow.org",
		},
		{
			name:      "--zones and --providers combine with and",
			args:      PlanFilterArgs{Zones: "example.com", Providers: "bind"},
			populate:  true,
			wantPairs: "bind:example.com",
			wantZones: "example.com",
		},
		{
			name:      "--zones GROUP=",
			args:      PlanFilterArgs{Zones: "GROUP=eu"},
			populate:  true,
			wantPairs: "bind:example.com gandi:example.com",
			wantZones: "example.com",
		},
		{
			name:      "--zones GROUP=none",
			args:      PlanFilterArgs{Zones: "GROUP=none"},
			populate:  true,
			wantPairs: "bind:example.com!inside -:parked.net",
			wantZones: "example.com!inside parked.net",
		},
		{
			name:      "--zones PROVIDER=none",
			args:      PlanFilterArgs{Zones: "PROVIDER=none"},
			populate:  true,
			wantPairs: "-:parked.net",
			wantZones: "parked.net",
		},
		{
			name:      "--zones tag exclusion",
			args:      PlanFilterArgs{Zones: "!*!inside"},
			populate:  true,
			wantPairs: "gandi2:other.org gandi:other.org gandi:example.com bind:example.com -:parked.net",
			wantZones: "other.org example.com parked.net",
		},
		{
			name:      "--update-records skips per provider",
			args:      PlanFilterArgs{Zones: "GROUP=primary", UpdateRecords: "!PROVIDER=gandi"},
			populate:  true,
			wantPairs: "gandi2:other.org gandi:other.org/R gandi:example.com/R bind:example.com",
			wantZones: "other.org example.com",
		},
		{
			name:      "--populate-zones",
			args:      PlanFilterArgs{Zones: "GROUP=primary", PopulateZones: "example.com"},
			populate:  true,
			wantPairs: "gandi2:other.org/P gandi:other.org/P gandi:example.com bind:example.com",
			wantZones: "other.org example.com",
		},
		{
			name:      "--no-populate skips populate everywhere",
			args:      PlanFilterArgs{Zones: "GROUP=primary"},
			populate:  false,
			wantPairs: "gandi2:other.org/P gandi:other.org/P gandi:example.com/P bind:example.com/P",
			wantZones: "other.org example.com",
		},
		{
			name:      "--update-delegations matches the registrar",
			args:      PlanFilterArgs{UpdateDelegations: "!PROVIDER=gandi"},
			populate:  true,
			wantPairs: allPairs,
			wantZones: "other.org/D example.com example.com!inside parked.net/D",
		},
		{
			name:      "--zones none",
			args:      PlanFilterArgs{Zones: "none"},
			populate:  true,
			wantPairs: "",
			wantZones: "",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, creds := loadPlanTestConfigAndCreds(t)
			pf, _, err := compilePlanFilters(tt.args, excludedByDefault(creds), tt.populate)
			if err != nil {
				t.Fatalf("compilePlanFilters: %v", err)
			}
			plan := GeneratePlan(cfg, pf, nil)
			gotPairs, gotZones := planSummary(plan)
			if gotPairs != tt.wantPairs {
				t.Errorf("pairs:\n got  %s\n want %s", gotPairs, tt.wantPairs)
			}
			if gotZones != tt.wantZones {
				t.Errorf("zones:\n got  %s\n want %s", gotZones, tt.wantZones)
			}
			if plan.IsEmpty() != (tt.wantZones == "") {
				t.Errorf("IsEmpty() = %v", plan.IsEmpty())
			}
		})
	}
}

func TestPrintPlanSkips(t *testing.T) {
	cfg, creds := loadPlanTestConfigAndCreds(t)
	args := PlanFilterArgs{Zones: "other.org,parked.net", UpdateRecords: "!PROVIDER=gandi2", UpdateDelegations: "none"}

	// With --no-populate, populate skips are not shown.
	pf, _, err := compilePlanFilters(args, excludedByDefault(creds), false)
	if err != nil {
		t.Fatal(err)
	}
	plan := GeneratePlan(cfg, pf, nil)
	wantPlan := `GANDI_V5
  gandi2
    other.org (gandi) [skip: records]
  gandi
    other.org (gandi)
(no DNS provider)
    parked.net (gandi)
`
	if got := planText(plan); got != wantPlan {
		t.Errorf("PrintPlan() mismatch:\n--- got ---\n%s--- want ---\n%s", got, wantPlan)
	}
	wantZones := `other.org (gandi) [skip: delegation]
  gandi2
  gandi
parked.net (gandi) [skip: delegation]
`
	if got := zonesText(plan); got != wantZones {
		t.Errorf("PrintZones() mismatch:\n--- got ---\n%s--- want ---\n%s", got, wantZones)
	}

	// With populate on, they are.
	args.PopulateZones = "!other.org"
	pf, _, err = compilePlanFilters(args, excludedByDefault(creds), true)
	if err != nil {
		t.Fatal(err)
	}
	got := planText(GeneratePlan(cfg, pf, nil))
	if !strings.Contains(got, "other.org (gandi) [skip: populate, records]\n") {
		t.Errorf("PrintPlan() does not show the populate skip:\n%s", got)
	}
}
