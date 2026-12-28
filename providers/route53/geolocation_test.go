package route53

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	dnsv2 "codeberg.org/miekg/dns"
	"github.com/aws/aws-sdk-go-v2/aws"
	r53Types "github.com/aws/aws-sdk-go-v2/service/route53/types"

	"github.com/DNSControl/dnscontrol/v5/models"
	"github.com/DNSControl/dnscontrol/v5/pkg/diff2"
	"github.com/DNSControl/dnscontrol/v5/pkg/privatetypes"
	"github.com/DNSControl/dnscontrol/v5/pkg/r53meta"
)

func testDomain(records ...*models.RecordConfig) *models.DomainConfig {
	dc := models.MustNewDomainConfig("example.com")
	for _, r := range records {
		dc.AddRecordConfig(r)
	}
	return dc
}

func geoRecord(t *testing.T, metadata map[string]string) *models.RecordConfig {
	t.Helper()
	dc := models.MustNewDomainConfig("example.com")
	record := dc.MustNewRecordConfig("www", 300, dnsv2.TypeA, "192.0.2.1")
	if metadata != nil {
		record.Metadata = maps.Clone(metadata)
	}
	return record
}

func auditRoute53(records models.Records) []error {
	return (&route53Provider{}).AuditRecords(records)
}

func TestAuditWeightedRoutingMetadata(t *testing.T) {
	tests := []struct {
		name     string
		metadata map[string]string
		want     string
	}{
		{"geo identifier without weight", map[string]string{r53meta.SetIdentifier: "de", r53meta.GeoCountry: "DE"}, ""},
		{"empty set identifier", map[string]string{r53meta.SetIdentifier: ""}, "r53_set_identifier must not be empty"},
		{"empty weight", map[string]string{r53meta.Weight: ""}, "r53_weight must not be empty"},
		{"empty weight with country", map[string]string{r53meta.SetIdentifier: "id", r53meta.Weight: "", r53meta.GeoCountry: "DE"}, "r53_weight must not be empty"},
		{"weighted identifier too long", map[string]string{r53meta.SetIdentifier: strings.Repeat("a", 129), r53meta.Weight: "50"}, "128 characters"},
		{"weighted identifier at the limit", map[string]string{r53meta.SetIdentifier: strings.Repeat("a", 128), r53meta.Weight: "50"}, ""},
		{"identifier without policy", map[string]string{r53meta.SetIdentifier: "x"}, "requires r53_weight or Route53 geolocation"},
		{"weight without identifier", map[string]string{r53meta.Weight: "50"}, "r53_set_identifier is missing"},
		{"weight not integer", map[string]string{r53meta.SetIdentifier: "w", r53meta.Weight: "abc"}, "not a valid integer"},
		{"weight below zero", map[string]string{r53meta.SetIdentifier: "w", r53meta.Weight: "-1"}, "between 0 and 255"},
		{"weight above 255", map[string]string{r53meta.SetIdentifier: "w", r53meta.Weight: "256"}, "between 0 and 255"},
		{"valid weight 0", map[string]string{r53meta.SetIdentifier: "w", r53meta.Weight: "0"}, ""},
		{"valid weight 255", map[string]string{r53meta.SetIdentifier: "w", r53meta.Weight: "255"}, ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			errs := auditRoute53(models.Records{geoRecord(t, test.metadata)})
			if test.want == "" {
				if len(errs) != 0 {
					t.Fatalf("unexpected errors: %v", errs)
				}
				return
			}
			if len(errs) != 1 || !strings.Contains(errs[0].Error(), test.want) {
				t.Fatalf("errors = %v, want one containing %q", errs, test.want)
			}
		})
	}
}

func TestGeolocationNativeRoundTrip(t *testing.T) {
	dc := models.MustNewDomainConfig("example.com")
	tests := []struct {
		name       string
		identifier string
		geo        r53Types.GeoLocation
		hcID       string
		metadata   map[string]string
	}{
		{name: "country", identifier: "germany", geo: r53Types.GeoLocation{CountryCode: aws.String("DE")}, metadata: map[string]string{r53meta.SetIdentifier: "germany", r53meta.GeoCountry: "DE"}},
		{name: "default", identifier: "default", geo: r53Types.GeoLocation{CountryCode: aws.String("*")}, metadata: map[string]string{r53meta.SetIdentifier: "default", r53meta.GeoCountry: "*"}},
		{name: "continent", identifier: "europe", geo: r53Types.GeoLocation{ContinentCode: aws.String("EU")}, metadata: map[string]string{r53meta.SetIdentifier: "europe", r53meta.GeoContinent: "EU"}},
		{name: "subdivision", identifier: "california", geo: r53Types.GeoLocation{CountryCode: aws.String("US"), SubdivisionCode: aws.String("CA")}, metadata: map[string]string{r53meta.SetIdentifier: "california", r53meta.GeoCountry: "US", r53meta.GeoSubdivision: "CA"}},
		{name: "country with health check", identifier: "germany-hc", geo: r53Types.GeoLocation{CountryCode: aws.String("DE")}, hcID: "hc-abc-123", metadata: map[string]string{r53meta.SetIdentifier: "germany-hc", r53meta.GeoCountry: "DE", r53meta.HealthCheckID: "hc-abc-123"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			set := r53Types.ResourceRecordSet{
				Name:          aws.String("www.example.com."),
				Type:          r53Types.RRTypeA,
				TTL:           aws.Int64(300),
				SetIdentifier: aws.String(test.identifier),
				GeoLocation:   &test.geo,
				ResourceRecords: []r53Types.ResourceRecord{{
					Value: aws.String("192.0.2.1"),
				}},
			}
			if test.hcID != "" {
				set.HealthCheckId = aws.String(test.hcID)
			}
			records, err := nativeToRecords(dc, set, "example.com")
			if err != nil {
				t.Fatal(err)
			}
			if got := records[0].Metadata; !maps.Equal(got, test.metadata) {
				t.Fatalf("metadata = %#v, want %#v", got, test.metadata)
			}
			rrset := &r53Types.ResourceRecordSet{}
			applyR53RoutingFieldsToRRSet(rrset, records[0])
			if rrset.GeoLocation == nil ||
				aws.ToString(rrset.GeoLocation.CountryCode) != aws.ToString(test.geo.CountryCode) ||
				aws.ToString(rrset.GeoLocation.ContinentCode) != aws.ToString(test.geo.ContinentCode) ||
				aws.ToString(rrset.GeoLocation.SubdivisionCode) != aws.ToString(test.geo.SubdivisionCode) {
				t.Fatalf("round trip geolocation = %#v, want %#v", rrset.GeoLocation, test.geo)
			}
			if aws.ToString(rrset.HealthCheckId) != test.hcID {
				t.Fatalf("round trip health check = %q, want %q", aws.ToString(rrset.HealthCheckId), test.hcID)
			}
		})
	}
}

func unsupportedSet(mutate func(*r53Types.ResourceRecordSet)) r53Types.ResourceRecordSet {
	set := r53Types.ResourceRecordSet{
		Name:            aws.String("www.example.com."),
		Type:            r53Types.RRTypeA,
		TTL:             aws.Int64(300),
		SetIdentifier:   aws.String("id"),
		ResourceRecords: []r53Types.ResourceRecord{{Value: aws.String("192.0.2.1")}},
	}
	mutate(&set)
	return set
}

func TestUnsupportedRoutingPoliciesAreDetected(t *testing.T) {
	dc := models.MustNewDomainConfig("example.com")
	tests := []struct {
		name string
		set  func(*r53Types.ResourceRecordSet)
	}{
		{"multivalue", func(s *r53Types.ResourceRecordSet) { s.MultiValueAnswer = aws.Bool(true) }},
		{"geoproximity", func(s *r53Types.ResourceRecordSet) { s.GeoProximityLocation = &r53Types.GeoProximityLocation{} }},
		{"cidr", func(s *r53Types.ResourceRecordSet) { s.CidrRoutingConfig = &r53Types.CidrRoutingConfig{} }},
		{"latency", func(s *r53Types.ResourceRecordSet) { s.Region = "us-east-1" }},
		{"failover", func(s *r53Types.ResourceRecordSet) { s.Failover = r53Types.ResourceRecordSetFailoverPrimary }},
		// A set identifier is only meaningful together with a supported or recognized routing policy.
		{"unrecognized", func(s *r53Types.ResourceRecordSet) {}},
		// Only US subdivisions can be written (and validated) in a DNSControl config.
		{"subdivision", func(s *r53Types.ResourceRecordSet) {
			s.GeoLocation = &r53Types.GeoLocation{CountryCode: aws.String("UA"), SubdivisionCode: aws.String("43")}
		}},
		// CA is a valid US subdivision, but not under another country.
		{"subdivision", func(s *r53Types.ResourceRecordSet) {
			s.GeoLocation = &r53Types.GeoLocation{CountryCode: aws.String("DE"), SubdivisionCode: aws.String("CA")}
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			existing, err := nativeToRecords(dc, unsupportedSet(test.set), "example.com")
			if err != nil {
				t.Fatal(err)
			}
			if got := existing[0].Metadata[r53UnsupportedPolicy]; got != test.name {
				t.Fatalf("unsupported policy = %q, want %q", got, test.name)
			}
		})
	}
}

func TestRoutingHealthChecks(t *testing.T) {
	set := weightedSet("w", 10, "192.0.2.1")
	set.HealthCheckId = aws.String("hc")
	if m := existingFromSets(t, set)[0].Metadata; m[r53UnsupportedPolicy] != "" || m[r53meta.HealthCheckID] != "hc" || m[r53meta.Weight] != "10" {
		t.Fatalf("unexpected weighted metadata: %v", m)
	}
	// Simple health checks remain unmanaged.
	set.Weight, set.SetIdentifier = nil, nil
	existing := existingFromSets(t, set)
	if existing[0].Metadata[r53meta.HealthCheckID] != "" {
		t.Fatal("unexpected simple health check")
	}
	provider, _ := newCapturingProvider(t)
	if _, count, err := provider.GetZoneRecordsCorrections(testDomain(geoRecord(t, nil)), existing); err != nil || count != 0 {
		t.Fatalf("unchanged simple record: count=%d err=%v", count, err)
	}
}

// TestUnsupportedRoutingPoliciesAreProtected checks what happens to a set that
// DNSControl does not manage: pure deletion purges it with its original
// ResourceRecordSet, NO_PURGE/IGNORE_NAME leave it untouched, and any desired
// record at the same (name, effectiveType) is refused.
func TestUnsupportedRoutingPoliciesAreProtected(t *testing.T) {
	latency := unsupportedSet(func(s *r53Types.ResourceRecordSet) { s.Region = "us-east-1" })
	alias := aliasGeoSet("west", "DE", "lb.example.net.")
	alias.GeoLocation, alias.Region = nil, "us-west-1"
	multi := unsupportedSet(func(s *r53Types.ResourceRecordSet) { s.MultiValueAnswer = aws.Bool(true) })
	subdivision := geoSet("id", "UA", "192.0.2.1")
	subdivision.GeoLocation.SubdivisionCode = aws.String("43")
	for _, tc := range []struct {
		name, types string
		sets        []r53Types.ResourceRecordSet
	}{
		{"latency", "A", []r53Types.ResourceRecordSet{latency}},
		{"alias", "R53_ALIAS", []r53Types.ResourceRecordSet{alias}},
		{"mixed", "A,R53_ALIAS", []r53Types.ResourceRecordSet{latency, alias}},
		{"multivalue", "A", []r53Types.ResourceRecordSet{multi}},
		{"subdivision", "A", []r53Types.ResourceRecordSet{subdivision}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			existing := existingFromSets(t, tc.sets...)
			provider, captured := newCapturingProvider(t)
			keep, ignore := testDomain(), testDomain()
			keep.KeepUnknown = true
			ignore.Unmanaged = []*models.UnmanagedConfig{{LabelPattern: "www", RTypePattern: tc.types}}
			for _, dc := range []*models.DomainConfig{testDomain(existing...), keep, ignore} {
				corrections, count, err := provider.GetZoneRecordsCorrections(dc, existing)
				if err != nil || count != 0 {
					t.Fatalf("expected no changes, count=%d err=%v", count, err)
				}
				for _, c := range corrections {
					if c.F != nil {
						t.Fatalf("unexpected correction: %s", c.Msg)
					}
				}
			}
			want := fmt.Sprintf(`IGNORE_NAME("www", %q)`, tc.types)
			beside := testDomain(desiredGeo(t, "fr", "FR", "192.0.2.2"))
			beside.Unmanaged = []*models.UnmanagedConfig{{TargetPattern: existing[0].GetTargetField()}}
			for _, dc := range []*models.DomainConfig{
				testDomain(geoRecord(t, nil)), testDomain(desiredGeo(t, "id", "DE", "192.0.2.1")),
				testDomain(desiredWeighted(t, "w1", "50", "192.0.2.2")),
				testDomain(desiredGeoAlias(t, "de", "DE", "lb2.example.net.")), beside,
			} {
				if _, _, err := provider.GetZoneRecordsCorrections(dc, existing); err == nil || !strings.Contains(err.Error(), want) {
					t.Fatalf("expected %s for %s, got %v", want, dc.Records[0].Type, err)
				}
			}
			corrections, count, err := provider.GetZoneRecordsCorrections(testDomain(), existing)
			if err != nil || count != len(tc.sets) {
				t.Fatalf("purge count=%d err=%v", count, err)
			}
			runCorrections(t, corrections)
			batches := captured()
			if len(batches) != 1 || len(batches[0]) != len(tc.sets) {
				t.Fatalf("unexpected purge: %+v", batches)
			}
			for _, c := range batches[0] {
				if c.Action != "DELETE" || c.Name != "www.example.com." || c.Type != "A" {
					t.Fatalf("unexpected deletion: %+v", c)
				}
				if c.ID == "west" {
					if c.Alias != "lb.example.net." || c.Region != "us-west-1" {
						t.Fatalf("lost alias policy: %+v", c)
					}
					continue
				}
				if c.ID != "id" || !slices.Equal(c.Values, []string{"192.0.2.1"}) ||
					(tc.name == "multivalue" && c.MultiValue != "true") ||
					(tc.name == "subdivision" && (c.Country != "UA" || c.Subdivision != "43")) ||
					((tc.name == "latency" || tc.name == "mixed") && c.Region != "us-east-1") {
					t.Fatalf("lost original set: %+v", c)
				}
			}
		})
	}
}

// TestRoutingPolicyMigrationRejectsProtectedRecords verifies that an atomic
// replacement refuses to run when NO_PURGE or an IGNORE rule protects any
// record in the group.
func TestRoutingPolicyMigrationRejectsProtectedRecords(t *testing.T) {
	dc := models.MustNewDomainConfig("example.com")
	plain := r53Types.ResourceRecordSet{
		Name:            aws.String("www.example.com."),
		Type:            r53Types.RRTypeA,
		TTL:             aws.Int64(300),
		ResourceRecords: []r53Types.ResourceRecord{{Value: aws.String("192.0.2.1")}},
	}
	alias := r53Types.ResourceRecordSet{
		Name:        aws.String("www.example.com."),
		Type:        r53Types.RRTypeA,
		AliasTarget: &r53Types.AliasTarget{DNSName: aws.String("lb.example.net."), HostedZoneId: aws.String("Z1")},
	}
	desiredPlain := dc.MustNewRecordConfig("www", 300, dnsv2.TypeA, "192.0.2.2")
	desiredPlain.Metadata = map[string]string{r53meta.SetIdentifier: "id", r53meta.GeoCountry: "DE"}

	desiredAlias := dc.MustNewRecordConfig("www", 300, privatetypes.TypeR53ALIAS, "A", "lb2.example.net.", "false", "Z1")
	desiredAlias.Metadata = map[string]string{r53meta.SetIdentifier: "de", r53meta.GeoCountry: "DE"}

	noPurgeDC := testDomain(desiredPlain)
	noPurgeDC.KeepUnknown = true

	ignoreTargetDC := testDomain(desiredPlain)
	ignoreTargetDC.Unmanaged = []*models.UnmanagedConfig{{TargetPattern: "192.0.2.1"}}

	ignoreAliasDC := testDomain(desiredAlias)
	ignoreAliasDC.UnmanagedUnsafe = true
	ignoreAliasDC.Unmanaged = []*models.UnmanagedConfig{{LabelPattern: "*", RTypePattern: "R53_ALIAS", TargetPattern: "*"}}

	multiPlain := r53Types.ResourceRecordSet{
		Name: aws.String("www.example.com."),
		Type: r53Types.RRTypeA,
		TTL:  aws.Int64(300),
		ResourceRecords: []r53Types.ResourceRecord{
			{Value: aws.String("192.0.2.1")},
			{Value: aws.String("192.0.2.2")},
		},
	}
	multiPlainIgnoreTargetDC := testDomain(desiredGeo(t, "de", "DE", "192.0.2.1"))
	multiPlainIgnoreTargetDC.Unmanaged = []*models.UnmanagedConfig{{TargetPattern: "192.0.2.2"}}

	multiGeo := multiGeoSet("de", "DE", "192.0.2.1", "192.0.2.2")
	multiGeoToSimpleIgnoreTargetDC := testDomain(geoRecord(t, nil))
	multiGeoToSimpleIgnoreTargetDC.Unmanaged = []*models.UnmanagedConfig{{TargetPattern: "192.0.2.2"}}

	provider := &route53Provider{zonesByDomain: map[string]r53Types.HostedZone{"example.com": {Id: aws.String("zone")}}}
	for _, test := range []struct {
		name     string
		existing r53Types.ResourceRecordSet
		dc       *models.DomainConfig
		want     string
	}{
		{"NO_PURGE", plain, noPurgeDC, "NO_PURGE"},
		{"IGNORE by target", plain, ignoreTargetDC, "protected by IGNORE"},
		// IGNORE matches the record type as written in the config (R53_ALIAS), not
		// the type the alias is served as (A); the check must follow the former.
		{"IGNORE of R53_ALIAS", alias, ignoreAliasDC, "protected by IGNORE"},
		{"multi-value simple to geo with IGNORE_TARGET", multiPlain, multiPlainIgnoreTargetDC, "protected by IGNORE"},
		{"multi-value geo to simple with IGNORE_TARGET", multiGeo, multiGeoToSimpleIgnoreTargetDC, "protected by IGNORE"},
	} {
		t.Run(test.name, func(t *testing.T) {
			existing, err := nativeToRecords(dc, test.existing, "example.com")
			if err != nil {
				t.Fatal(err)
			}
			if _, _, err := provider.GetZoneRecordsCorrections(test.dc, existing); err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("migration must refuse to delete a protected record, got %v", err)
			}
		})
	}
}

func TestUnsupportedPolicyHintIncludesSupportedSiblings(t *testing.T) {
	alias := aliasGeoSet("unsupported", "UA", "lb.example.net.")
	alias.GeoLocation.SubdivisionCode = aws.String("43")
	existing := existingFromSets(t, geoSet("de", "DE", "192.0.2.1"), alias)
	provider, _ := newCapturingProvider(t)
	_, _, err := provider.GetZoneRecordsCorrections(testDomain(geoRecord(t, nil)), existing)
	if err == nil || !strings.Contains(err.Error(), `IGNORE_NAME("www", "A,R53_ALIAS")`) {
		t.Fatalf("expected an ignore rule protecting both sets, got %v", err)
	}
}

func TestUnsupportedWildcardHint(t *testing.T) {
	set := unsupportedSet(func(s *r53Types.ResourceRecordSet) { s.Region = "us-east-1" })
	set.Name = aws.String("*.example.com.")
	provider, _ := newCapturingProvider(t)
	dc := testDomain()
	dc.AddRecordConfig(dc.MustNewRecordConfig("*", 300, dnsv2.TypeA, "192.0.2.2"))
	_, _, err := provider.GetZoneRecordsCorrections(dc, existingFromSets(t, set))
	if err == nil || !strings.Contains(err.Error(), `IGNORE_NAME("\\*", "A")`) {
		t.Fatalf("expected a literal wildcard in the ignore rule, got %v", err)
	}
}

func TestPreservedGeoSets(t *testing.T) {
	for _, keep := range []bool{false, true} {
		for _, country := range []string{"DE", "FR"} {
			provider, captured := newCapturingProvider(t)
			existing := existingFromSets(t, geoSet("de", "DE", "192.0.2.1"))
			dc := testDomain(desiredGeo(t, "new", country, "192.0.2.2"))
			dc.KeepUnknown = keep
			if !keep {
				dc.Unmanaged = []*models.UnmanagedConfig{{TargetPattern: "192.0.2.1"}}
			}
			corrections, _, err := provider.GetZoneRecordsCorrections(dc, existing)
			if country == "DE" {
				if err == nil || len(corrections) != 0 {
					t.Errorf("NO_PURGE=%v: expected protected location conflict", keep)
				}
				continue
			}
			if err != nil {
				t.Errorf("NO_PURGE=%v: independent location rejected: %v", keep, err)
				continue
			}
			runCorrections(t, corrections)
			if got := changeSummary(captured()); len(got) != 1 || got[0] != "UPSERT A new FR" {
				t.Errorf("NO_PURGE=%v: expected only FR upsert, got %v", keep, got)
			}
		}
	}
}

func TestIgnoredValueInGeoSet(t *testing.T) {
	provider, captured := newCapturingProvider(t)
	existing := existingFromSets(t, multiGeoSet("de", "DE", "192.0.2.1", "192.0.2.2"))
	dc := testDomain(desiredGeo(t, "de", "DE", "192.0.2.3"))
	dc.Unmanaged = []*models.UnmanagedConfig{{TargetPattern: "192.0.2.1"}}
	corrections, _, err := provider.GetZoneRecordsCorrections(dc, existing)
	if err != nil {
		t.Fatal(err)
	}
	runCorrections(t, corrections)
	got := captured()[0][0]
	if got.Action != "UPSERT" || len(got.Values) != 2 || !slices.Contains(got.Values, "192.0.2.1") || !slices.Contains(got.Values, "192.0.2.3") {
		t.Fatalf("expected preserved and new values, got %+v", got)
	}
}

func TestIgnoredAliasTargetConflict(t *testing.T) {
	provider, _ := newCapturingProvider(t)
	existing := existingFromSets(t, aliasGeoSet("de", "DE", "old.example.net."))
	dc := testDomain(desiredGeoAlias(t, "de", "DE", "new.example.net."))
	dc.Unmanaged = []*models.UnmanagedConfig{{TargetPattern: "old.example.net."}}
	if _, _, err := provider.GetZoneRecordsCorrections(dc, existing); err == nil || !strings.Contains(err.Error(), "www.example.com") {
		t.Fatalf("expected alias conflict at www.example.com, got %v", err)
	}
}

func TestRoutingPolicyMigrationRejectsOversizedBatch(t *testing.T) {
	dc := models.MustNewDomainConfig("example.com")
	set := r53Types.ResourceRecordSet{Name: aws.String("www.example.com."), Type: r53Types.RRTypeTxt, TTL: aws.Int64(300)}
	chunk := `"` + strings.Repeat("a", 250) + `"`
	// Each TXT value has 8 quoted 250-char strings (~2020 chars).
	// 9 records deleted + 9 created > 32,000 Value characters.
	for i := range 9 {
		val := strings.Repeat(chunk+" ", 7) + fmt.Sprintf(`"%s%d"`, strings.Repeat("b", 240), i)
		set.ResourceRecords = append(set.ResourceRecords, r53Types.ResourceRecord{Value: aws.String(val)})
	}
	existing, err := nativeToRecords(dc, set, "example.com")
	if err != nil {
		t.Fatal(err)
	}
	var desired models.Records
	countries := []string{"DE", "FR", "US", "GB", "CA", "AU", "JP", "BR", "IN"}
	for i, record := range existing {
		recCopy, err := record.Copy()
		if err != nil {
			t.Fatal(err)
		}
		recCopy.Metadata = map[string]string{r53meta.SetIdentifier: fmt.Sprintf("id-%d", i), r53meta.GeoCountry: countries[i]}
		desired = append(desired, recCopy)
	}
	if errs := auditRoute53(desired); len(errs) != 0 {
		t.Fatalf("invalid desired records: %v", errs)
	}
	provider := &route53Provider{zonesByDomain: map[string]r53Types.HostedZone{"example.com": {Id: aws.String("zone")}}}
	if _, _, err := provider.GetZoneRecordsCorrections(testDomain(desired...), existing); err == nil || !strings.Contains(err.Error(), "batch limits") {
		t.Fatalf("oversized atomic migration must fail before producing corrections, got %v", err)
	}
}

func TestGeolocationMultipleValuesRoundTripAndDiff(t *testing.T) {
	dc := models.MustNewDomainConfig("example.com")
	set := r53Types.ResourceRecordSet{
		Name:          aws.String("www.example.com."),
		Type:          r53Types.RRTypeA,
		TTL:           aws.Int64(300),
		SetIdentifier: aws.String("ie"),
		GeoLocation:   &r53Types.GeoLocation{CountryCode: aws.String("IE")},
		HealthCheckId: aws.String("hc-1"),
		ResourceRecords: []r53Types.ResourceRecord{
			{Value: aws.String("192.0.2.1")},
			{Value: aws.String("192.0.2.2")},
		},
	}
	existing, err := nativeToRecords(dc, set, "example.com")
	if err != nil {
		t.Fatal(err)
	}
	desired, err := nativeToRecords(dc, set, "example.com")
	if err != nil {
		t.Fatal(err)
	}
	if errs := auditRoute53(desired); len(errs) != 0 {
		t.Fatalf("valid multi-value record set: %v", errs)
	}
	desiredDC := testDomain(desired...)
	changes, count, err := diff2.ByRecordSet(existing, desiredDC, r53ComparableFunc)
	if err != nil || count != 0 || len(changes) != 0 {
		t.Fatalf("unchanged set: changes=%v count=%d err=%v", changes, count, err)
	}

	// Changing a value updates the set and retains both values.
	updatedRec := dc.MustNewRecordConfig("www", 300, dnsv2.TypeA, "192.0.2.3")
	updatedRec.Metadata = maps.Clone(desired[1].Metadata)
	desiredDC.Records[1] = updatedRec
	changes, _, err = diff2.ByRecordSet(existing, desiredDC, r53ComparableFunc)
	if err != nil || len(changes) != 1 || len(changes[0].New) != 2 {
		t.Fatalf("updated set must retain both values: changes=%v err=%v", changes, err)
	}

	// Changing only r53_health_check_id is detected by r53ComparableFunc.
	hcChanged, err := nativeToRecords(dc, set, "example.com")
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range hcChanged {
		r.Metadata[r53meta.HealthCheckID] = "hc-2"
	}
	changes, count, err = diff2.ByRecordSet(existing, testDomain(hcChanged...), r53ComparableFunc)
	if err != nil || count != 2 || len(changes) != 1 {
		t.Fatalf("health check change must produce 1 record-set change for 2 records: changes=%v count=%d err=%v", changes, count, err)
	}
}
