package commands

import (
	"slices"
	"strings"
	"testing"

	"github.com/DNSControl/dnscontrol/v5/models"
)

func TestProvidersFilterList(t *testing.T) {
	excluded := []string{"slow", "slower"}
	tests := []struct {
		flag             string
		zonesHasProvider bool
		want             string
		wantErr          string
	}{
		{"", false, "!PROVIDER=slow,!PROVIDER=slower", ""},
		{"", true, "", ""},
		{"all", false, "", ""},
		{"ALL", false, "", ""},
		{"bind", false, "PROVIDER=bind", ""},
		{"bind, gandi*,!gandi2,", false, "PROVIDER=bind,PROVIDER=gandi*,!PROVIDER=gandi2", ""},
		{"none", false, "", "--providers=none is not allowed"},
		{"GROUP=x", false, "", "not KEY=value"},
	}
	for _, tt := range tests {
		t.Run(tt.flag, func(t *testing.T) {
			got, err := providersFilterList(tt.flag, excluded, tt.zonesHasProvider)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Errorf("error = %v, want it to contain %q", err, tt.wantErr)
				}
				return
			}
			if err != nil || got != tt.want {
				t.Errorf("providersFilterList(%q) = %q, %v; want %q", tt.flag, got, err, tt.want)
			}
		})
	}
	// With nothing excluded by default, an empty flag is "all".
	if got, _ := providersFilterList("", nil, false); got != "" {
		t.Errorf(`providersFilterList("", nil) = %q, want ""`, got)
	}
}

func TestCompilePlanFiltersErrorsAndWarnings(t *testing.T) {
	for _, tt := range []struct {
		args    PlanFilterArgs
		wantErr string
	}{
		{PlanFilterArgs{Zones: "COLOR=red"}, "--zones:"},
		{PlanFilterArgs{Providers: "none"}, "--providers=none"},
		{PlanFilterArgs{PopulateZones: "a.com,all"}, "--populate-zones:"},
		{PlanFilterArgs{UpdateRecords: "group=x"}, "--update-records:"},
		{PlanFilterArgs{UpdateDelegations: "PROVIDER=none"}, "--update-delegations:"},
	} {
		_, _, err := compilePlanFilters(tt.args, nil, true)
		if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
			t.Errorf("compilePlanFilters(%+v) error = %v, want it to contain %q", tt.args, err, tt.wantErr)
		}
	}

	// PROVIDER=none is fine for the Services filters.
	if _, _, err := compilePlanFilters(PlanFilterArgs{UpdateRecords: "PROVIDER=none"}, nil, true); err != nil {
		t.Errorf("PROVIDER=none in --update-records: %v", err)
	}

	_, warnings, err := compilePlanFilters(PlanFilterArgs{Zones: "*,a.com"}, nil, true)
	if err != nil || len(warnings) != 1 || !strings.HasPrefix(warnings[0], "--zones: ") {
		t.Errorf("warnings = %q, %v; want one --zones warning", warnings, err)
	}
}

func TestExcludedByDefault(t *testing.T) {
	got := excludedByDefault(map[string]map[string]string{
		"b":    {"_exclude_from_defaults": "true"},
		"a":    {"_exclude_from_defaults": "true"},
		"c":    {"_exclude_from_defaults": "false"},
		"bind": {"TYPE": "BIND"},
	})
	if want := []string{"a", "b"}; !slices.Equal(got, want) {
		t.Errorf("excludedByDefault() = %q, want %q", got, want)
	}
}

func TestCheckCredsNames(t *testing.T) {
	warnings := checkCredsNames(map[string]map[string]string{
		"bind":          {},
		"none":          {}, // Auto-added; only an error if used in SERVICE().
		"all":           {},
		"notifications": {},
		"my dns":        {},
		"a*b":           {},
		"CLOUDFLARE":    {},
		"r53_2":         {},
	})
	got := strings.Join(warnings, "\n")
	for _, want := range []string{`"CLOUDFLARE" is all uppercase`, `"a*b" can not be selected`, `"my dns" can not be selected`} {
		if !strings.Contains(got, want) {
			t.Errorf("checkCredsNames() warnings do not mention %s:\n%s", want, got)
		}
	}
	if len(warnings) != 3 {
		t.Errorf("checkCredsNames() = %d warnings, want 3:\n%s", len(warnings), got)
	}
}

func TestCheckServiceNames(t *testing.T) {
	cfg := loadPlanTestConfig(t)
	if err := checkServiceNames(cfg); err != nil {
		t.Errorf("checkServiceNames() = %v, want nil", err)
	}

	dc := models.MustNewDomainConfig("bad.com")
	dc.DNSProviderInstances = []*models.DNSProviderInstance{{Name: "None"}}
	cfg.Domains = append(cfg.Domains, dc)
	if err := checkServiceNames(cfg); err == nil || !strings.Contains(err.Error(), "rename the creds.json entry") {
		t.Errorf("checkServiceNames() = %v, want a rename error", err)
	}
}
