package zonefilter

import (
	"strings"
	"testing"

	"github.com/DNSControl/dnscontrol/v5/models"
)

// TestZonePatterns runs the domaintags.PermitList.Permitted test cases.
// The only intended difference is that "*" matches tagged zones too.
func TestZonePatterns(t *testing.T) {
	tests := []struct {
		name   string
		list   string
		zone   string
		expect bool
	}{
		// "all" or empty list
		{"all permits everything", "all", "example.com", true},
		{"all permits everything with tag", "all", "example.com!tag1", true},
		{"ALL any case", "ALL", "example.com", true},
		{"empty string permits everything", "", "example.com", true},
		{"whitespace string permits everything", "  ", "example.com", true},
		{"none permits nothing", "none", "example.com", false},
		{"only commas permits everything", " , ,", "example.com", true},
		// Simple exact matches
		{"exact match", "example.com", "example.com", true},
		{"exact match with tag", "example.com!tag1", "example.com!tag1", true},
		{"exact mismatch domain", "example.com", "google.com", false},
		{"exact mismatch tag", "example.com!tag1", "example.com!tag2", false},
		{"exact mismatch domain with tag", "example.com!tag1", "google.com!tag1", false},
		{"domain with tag not in list without tag", "example.com", "example.com!tag1", false},
		{"domain without tag not in list with tag", "example.com!tag1", "example.com", false},
		{"case-insensitive name", "EXAMPLE.com", "example.com", true},
		// Wildcard domain name
		{"wildcard domain matches", "*!tag1", "example.com!tag1", true},
		{"wildcard domain mismatch tag", "*!tag1", "example.com!tag2", false},
		{"wildcard domain no tag", "*!tag1", "example.com", false},
		{"wildcard domain and tag", "*", "example.com!tag1", true},
		{"wildcard domain and tag no tag", "*", "example.com", true},
		// Changed from PermitList: "*" in a list matches tagged zones too.
		{"star in list matches tagged", "a.com,*", "example.com!tag1", true},
		{"star-bang matches untagged", "*!", "example.com", true},
		{"star-bang skips tagged", "*!", "example.com!tag1", false},
		{"star-bang-star matches tagged", "*!*", "example.com!tag1", true},
		{"star-bang-star skips untagged", "*!*", "example.com", false},
		// Wildcard tag
		{"wildcard tag matches", "example.com!*", "example.com!tag1", true},
		{"wildcard tag matches no tag", "example.com!*", "example.com", false},
		{"wildcard tag mismatch domain", "example.com!*", "google.com!tag1", false},
		// Suffix matching
		{"suffix match base domain", "*.example.com", "example.com", true},
		{"suffix match subdomain", "*.example.com", "foo.example.com", true},
		{"suffix match another subdomain", "*.example.com", "foo.bar.example.com", true},
		{"suffix mismatch different domain", "*.example.com", "google.com", false},
		{"suffix mismatch partial", "*.example.com", "badexample.com", false},
		{"suffix match with tag", "*.example.com!tag1", "foo.example.com!tag1", true},
		{"suffix match base domain with tag", "*.example.com!tag1", "example.com!tag1", true},
		{"suffix mismatch tag", "*.example.com!tag1", "foo.example.com!tag2", false},
		{"suffix mismatch domain with tag", "*.example.com!tag1", "google.com!tag1", false},
		// Multiple items in list
		{"multiple items first match", "google.com,example.com", "google.com", true},
		{"multiple items second match", "google.com,example.com", "example.com", true},
		{"multiple items no match", "google.com,example.com", "other.com", false},
		{"multiple items with tags match", "google.com!tag1,example.com!tag2", "example.com!tag2", true},
		{"multiple items with tags mismatch", "google.com!tag1,example.com!tag2", "example.com!tag1", false},
		{"multiple complex items match", "a.com,*.b.com!tag1,c.com!*", "foo.b.com!tag1", true},
		{"multiple complex items match 2", "a.com,*.b.com!tag1,c.com!*", "c.com!anytag", true},
		{"multiple complex items no match", "a.com,*.b.com!tag1,c.com!*", "foo.b.com!tag2", false},
		// IDN/Unicode cases
		{"IDN exact match punycode", "xn--e1a4c.com", "xn--e1a4c.com", true},
		{"IDN exact match unicode", "д.com", "д.com", true},
		{"IDN mixed match", "xn--d1a.com", "д.com", true},
		{"IDN mixed match reversed", "д.com", "xn--d1a.com", true},
		{"IDN suffix match punycode", "*.xn--e1a4c.com", "sub.xn--e1a4c.com", true},
		{"IDN suffix match unicode", "*.д.com", "sub.д.com", true},
		{"IDN suffix match mixed", "*.xn--d1a.com", "sub.д.com", true},
		{"IDN suffix match mixed reversed", "*.д.com", "sub.xn--d1a.com", true},
		{"IDN suffix match base", "*.д.com", "д.com", true},
		// Edge cases
		{"list with empty items", "one.com,,two.com", "one.com", true},
		{"list with empty items 2", "one.com,,two.com", "two.com", true},
		{"list with empty items no match", "one.com,,two.com", "three.com", false},
		{"no match on list", "nonexistent", "example.com", false},
		{"empty tag vs no tag mismatch", "example.com", "example.com!foo", false},
		{"testMultiFilterTaggedWildcard_0", "example.com!*", "example.com!", false},
		{"testMultiFilterTaggedWildcard_1", "example.com!*", "example.com", false},
		{"testMultiFilterTaggedWildcard_2", "example.com!*", "example.net", false},
		{"testMultiFilterTaggedWildcard_3", "example.com!*", "example.com!george", true},
		{"testMultiFilterTaggedWildcard_4", "example.com!*", "example.com!john", true},
		{"testFilterEmptyTagAndNoTag_0", "example.com!,example.com", "example.com!", true},
		{"testFilterEmptyTagAndNoTag_1", "example.com!,example.com", "example.com", true},
		{"testFilterEmptyTagAndNoTag_2", "example.com!,example.com", "example.net", false},
		{"testFilterEmptyTagAndNoTag_3", "example.com!,example.com", "example.com!tag", false},
		// Exclusion and first-match.
		{"exclude only keeps others", "!example.com", "other.com", true},
		{"exclude only drops match", "!example.com", "example.com", false},
		{"exclude tag", "!*!inside", "example.com!inside", false},
		{"exclude tag keeps untagged", "!*!inside", "example.com", true},
		{"include then exclude: include wins", "example.com,!example.com", "example.com", true},
		{"exclude then include: exclude wins", "!example.com,*.example.com", "example.com", false},
		{"exclude then include suffix", "!example.com,*.example.com", "a.example.com", true},
		{"mixed list, no match, excluded", "!a.com,b.com", "c.com", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f, err := Compile(tt.list, Services)
			if err != nil {
				t.Fatalf("Compile(%q) error: %v", tt.list, err)
			}
			// Build the zone the way dnsconfig.js does, so that its Name
			// and Tag are normalized as they are in real use.
			dc := models.MustNewDomainConfig(tt.zone)
			if got := f.Match(dc, "bind"); got != tt.expect {
				t.Errorf("Compile(%q).match(%q) = %v, want %v", tt.list, tt.zone, got, tt.expect)
			}
		})
	}
}

func TestGroupsAndProviders(t *testing.T) {
	type zone struct {
		name     string
		groups   []string
		provider string
	}
	primaryEU := zone{"a.com", []string{"primary", "eu-west"}, "bind"}
	secondary := zone{"b.com", []string{"secondary"}, "gandi"}
	ungrouped := zone{"c.com", nil, "gandi2"}
	noService := zone{"d.com", nil, ""}

	tests := []struct {
		list string
		zone zone
		want bool
	}{
		{"GROUP=primary", primaryEU, true},
		{"GROUP=primary", secondary, false},
		{"GROUP=Primary", primaryEU, false}, // case-sensitive
		{"GROUP=eu-*", primaryEU, true},
		{"GROUP=*west", primaryEU, true},
		{"GROUP=*", primaryEU, true},
		{"GROUP=*", ungrouped, false},
		{"GROUP=all", secondary, true},
		{"GROUP=ALL", secondary, true},
		{"GROUP=all", ungrouped, false},
		{"GROUP=none", ungrouped, true},
		{"GROUP=none", primaryEU, false},
		{"!GROUP=secondary", secondary, false},
		{"!GROUP=secondary", primaryEU, true},
		{"b.com,GROUP=primary", secondary, true},
		{"b.com,GROUP=primary", primaryEU, true},
		{"b.com,GROUP=primary", ungrouped, false},

		{"PROVIDER=bind", primaryEU, true},
		{"PROVIDER=bind", secondary, false},
		{"PROVIDER=gandi*", secondary, true},
		{"PROVIDER=gandi*", ungrouped, true},
		{"PROVIDER=*2", ungrouped, true},
		{"PROVIDER=*", primaryEU, true},
		{"PROVIDER=*", noService, false},
		{"PROVIDER=none", noService, true},
		{"PROVIDER=none", primaryEU, false},
		{"!PROVIDER=gandi", secondary, false},
		{"!PROVIDER=gandi", ungrouped, true},
		{"!PROVIDER=gandi", noService, true},
		{"a.com,PROVIDER=gandi", secondary, true}, // "or" across kinds
		{"a.com,PROVIDER=gandi", primaryEU, true},
		{"a.com,PROVIDER=gandi", ungrouped, false},
		{"!GROUP=primary,PROVIDER=bind", primaryEU, false}, // first match wins
		{"PROVIDER=bind,!GROUP=primary", primaryEU, true},
	}
	for _, tt := range tests {
		t.Run(tt.list+"/"+tt.zone.name, func(t *testing.T) {
			f, err := Compile(tt.list, Services)
			if err != nil {
				t.Fatalf("Compile(%q) error: %v", tt.list, err)
			}
			dc := models.MustNewDomainConfig(tt.zone.name)
			dc.ZoneGroups = tt.zone.groups
			if got := f.Match(dc, tt.zone.provider); got != tt.want {
				t.Errorf("Compile(%q).Match(%s %q, %q) = %v, want %v",
					tt.list, tt.zone.name, tt.zone.groups, tt.zone.provider, got, tt.want)
			}
		})
	}
}

func TestCompileErrors(t *testing.T) {
	tests := []struct {
		list    string
		target  Target
		wantErr string
	}{
		{"a.com,all", Services, "must be the only item"},
		{"none,a.com", Services, "must be the only item"},
		{"!all", Services, "must be the only item"},
		{"!", Services, "nothing to exclude"},
		{"!!a.com", Services, "only one '!'"},
		{"example.com.", Services, "must not end with a dot"},
		{"*.example.com.!tag", Services, "must not end with a dot"},
		{"foo*.com", Services, `"*" may only be`},
		{"a.*.com", Services, `"*" may only be`},
		{"GROUP=", Services, "needs a value"},
		{"PROVIDER=", Services, "needs a value"},
		{"group=x", Services, "keys are uppercase"},
		{"Provider=x", Services, "keys are uppercase"},
		{"COLOR=red", Services, "unknown key"},
		{"GROUP=a=b", Services, "must not contain"},
		{"GROUP=!a", Services, "must not contain"},
		{"PROVIDER=a b", Services, "must not contain"},
		{"PROVIDER=all", Services, "use PROVIDER=*"},
		{"PROVIDER=none", Registrar, "not allowed here"},
	}
	for _, tt := range tests {
		t.Run(tt.list, func(t *testing.T) {
			_, err := Compile(tt.list, tt.target)
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("Compile(%q) error = %v, want it to contain %q", tt.list, err, tt.wantErr)
			}
		})
	}
	// PROVIDER=none is fine for Services.
	if _, err := Compile("PROVIDER=none", Services); err != nil {
		t.Errorf("Compile(PROVIDER=none, Services) error: %v", err)
	}
}

func TestWarningsAndFlags(t *testing.T) {
	f, _ := Compile("a.com,*,b.com,!c.com", Services)
	if w := f.Warnings(); len(w) != 1 || !strings.Contains(w[0], "b.com,!c.com") {
		t.Errorf("Warnings() = %q, want one warning naming b.com,!c.com", w)
	}
	f, _ = Compile("*!tag,a.com", Services) // "*!tag" is not unconditional
	if w := f.Warnings(); len(w) != 0 {
		t.Errorf("Warnings() = %q, want none", w)
	}

	f, _ = Compile("a.com,!PROVIDER=slow", Services)
	if !f.HasProviderItem() {
		t.Error("HasProviderItem() = false, want true")
	}
	f, _ = Compile("a.com,GROUP=x", Services)
	if f.HasProviderItem() {
		t.Error("HasProviderItem() = true, want false")
	}

	f, _ = Compile("", Services)
	if !f.IsAll() || f.IsNone() {
		t.Error(`Compile("") should be all`)
	}
	f, _ = Compile("None", Services)
	if f.IsAll() || !f.IsNone() {
		t.Error(`Compile("None") should be none`)
	}
}

func TestGlob(t *testing.T) {
	tests := []struct {
		pattern, s string
		want       bool
	}{
		{"abc", "abc", true},
		{"abc", "abcd", false},
		{"*", "", true},
		{"*", "x", true},
		{"a*", "a", true},
		{"a*", "abc", true},
		{"a*", "ba", false},
		{"*c", "abc", true},
		{"a*c", "ac", true},
		{"a*c", "abbc", true},
		{"a*c", "abcb", false},
		{"a*b*c", "abc", true},
		{"a*b*c", "aXbYc", true},
		{"a*b*c", "acb", false},
		{"ab*ba", "aba", false}, // prefix and suffix must not overlap
		{"**", "x", true},
	}
	for _, tt := range tests {
		if got := glob(tt.pattern, tt.s); got != tt.want {
			t.Errorf("glob(%q, %q) = %v, want %v", tt.pattern, tt.s, got, tt.want)
		}
	}
}

func TestProviderNameProblem(t *testing.T) {
	for _, ok := range []string{"bind", "gandi_v5", "my-dns.2"} {
		if p := ProviderNameProblem(ok); p != "" {
			t.Errorf("ProviderNameProblem(%q) = %q, want none", ok, p)
		}
	}
	for _, bad := range []string{"", "all", "NONE", "a,b", "a=b", "a*", "!a", "a b"} {
		if p := ProviderNameProblem(bad); p == "" {
			t.Errorf("ProviderNameProblem(%q) = none, want a problem", bad)
		}
	}
}
