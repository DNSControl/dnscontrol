package route53

import (
	"encoding/xml"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	dnsv2 "codeberg.org/miekg/dns"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	r53 "github.com/aws/aws-sdk-go-v2/service/route53"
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

type capturedChange struct {
	Action        string   `xml:"Action"`
	Type          string   `xml:"ResourceRecordSet>Type"`
	ID            string   `xml:"ResourceRecordSet>SetIdentifier"`
	HealthCheckID string   `xml:"ResourceRecordSet>HealthCheckId"`
	Country       string   `xml:"ResourceRecordSet>GeoLocation>CountryCode"`
	Alias         string   `xml:"ResourceRecordSet>AliasTarget>DNSName"`
	Values        []string `xml:"ResourceRecordSet>ResourceRecords>ResourceRecord>Value"`
}

// newCapturingProvider returns a provider whose change requests are recorded.
func newCapturingProvider(t *testing.T) (*route53Provider, func() [][]capturedChange) {
	t.Helper()
	var bodies [][]byte
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		bodies = append(bodies, body)
		w.Header().Set("Content-Type", "application/xml")
		_, _ = io.WriteString(w, `<ChangeResourceRecordSetsResponse xmlns="https://route53.amazonaws.com/doc/2013-04-01/"><ChangeInfo><Id>/change/123</Id><Status>PENDING</Status><SubmittedAt>2026-11-06T00:00:00Z</SubmittedAt></ChangeInfo></ChangeResourceRecordSetsResponse>`)
	}))
	t.Cleanup(server.Close)
	client := r53.New(r53.Options{
		Region:       "us-east-1",
		Credentials:  aws.NewCredentialsCache(credentials.NewStaticCredentialsProvider("key", "secret", "")),
		BaseEndpoint: aws.String(server.URL),
		HTTPClient:   server.Client(),
	})
	provider := &route53Provider{
		client:        client,
		zonesByDomain: map[string]r53Types.HostedZone{"example.com": {Id: aws.String("zone")}},
	}
	return provider, func() [][]capturedChange {
		var batches [][]capturedChange
		for _, body := range bodies {
			var request struct {
				Changes []capturedChange `xml:"ChangeBatch>Changes>Change"`
			}
			if err := xml.Unmarshal(body, &request); err != nil {
				t.Fatalf("invalid request XML: %v: %s", err, body)
			}
			batches = append(batches, request.Changes)
		}
		return batches
	}
}

func geoSet(id, country string, values ...string) r53Types.ResourceRecordSet {
	set := r53Types.ResourceRecordSet{
		Name:          aws.String("www.example.com."),
		Type:          r53Types.RRTypeA,
		TTL:           aws.Int64(300),
		SetIdentifier: aws.String(id),
		GeoLocation:   &r53Types.GeoLocation{CountryCode: aws.String(country)},
	}
	for _, value := range values {
		set.ResourceRecords = append(set.ResourceRecords, r53Types.ResourceRecord{Value: aws.String(value)})
	}
	return set
}

func existingFromSets(t *testing.T, sets ...r53Types.ResourceRecordSet) models.Records {
	t.Helper()
	dc := models.MustNewDomainConfig("example.com")
	var records models.Records
	for _, set := range sets {
		recs, err := nativeToRecords(dc, set, "example.com")
		if err != nil {
			t.Fatal(err)
		}
		records = append(records, recs...)
	}
	return records
}

func desiredGeo(t *testing.T, id, country, value string) *models.RecordConfig {
	t.Helper()
	dc := models.MustNewDomainConfig("example.com")
	r := dc.MustNewRecordConfig("www", 300, dnsv2.TypeA, value)
	r.Metadata = map[string]string{r53meta.SetIdentifier: id, r53meta.GeoCountry: country}
	return r
}

func aliasGeoSet(id, country, target string) r53Types.ResourceRecordSet {
	return r53Types.ResourceRecordSet{
		Name:          aws.String("www.example.com."),
		Type:          r53Types.RRTypeA,
		SetIdentifier: aws.String(id),
		GeoLocation:   &r53Types.GeoLocation{CountryCode: aws.String(country)},
		AliasTarget:   &r53Types.AliasTarget{DNSName: aws.String(target), HostedZoneId: aws.String("Z1")},
	}
}

func desiredGeoAlias(t *testing.T, id, country, target string) *models.RecordConfig {
	t.Helper()
	dc := models.MustNewDomainConfig("example.com")
	r := dc.MustNewRecordConfig("www", 300, privatetypes.TypeR53ALIAS, "A", target, "false", "Z1")
	r.Metadata = map[string]string{r53meta.SetIdentifier: id, r53meta.GeoCountry: country}
	return r
}

func applyChanges(t *testing.T, existing models.Records, dc *models.DomainConfig) [][]capturedChange {
	t.Helper()
	provider, captured := newCapturingProvider(t)
	corrections, _, err := provider.GetZoneRecordsCorrections(dc, existing)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range corrections {
		if c.F == nil { // IGNORE and NO_PURGE reports
			continue
		}
		if err := c.F(); err != nil {
			t.Fatal(err)
		}
	}
	return captured()
}

func singleBatch(t *testing.T, existing models.Records, dc *models.DomainConfig) []capturedChange {
	t.Helper()
	batches := applyChanges(t, existing, dc)
	if len(batches) != 1 {
		t.Fatalf("expected one batch: %+v", batches)
	}
	return batches[0]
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

func TestGeolocationLocationOnlyUpdate(t *testing.T) {
	existing := existingFromSets(t, geoSet("web", "DE", "192.0.2.1"))
	desired := desiredGeo(t, "web", "FR", "192.0.2.1")
	changes := singleBatch(t, existing, testDomain(desired))
	if len(changes) != 1 || changes[0].Action != "UPSERT" || changes[0].ID != "web" || changes[0].Country != "FR" {
		t.Fatalf("expected one UPSERT for the new location, got %+v", changes)
	}
}

func TestGeolocationIgnoreExplicitTypes(t *testing.T) {
	alias := aliasGeoSet("de", "DE", "de.example.com.")
	alias.Type = r53Types.RRTypeCname
	cname := geoSet("default", "*", "fallback.example.net.")
	cname.Type = r53Types.RRTypeCname
	for _, tc := range []struct {
		types   string
		deletes int
	}{{"CNAME", 1}, {"R53_ALIAS,CNAME", 0}} {
		dc := testDomain()
		dc.Unmanaged = []*models.UnmanagedConfig{{LabelPattern: "www", RTypePattern: tc.types}}
		batches := applyChanges(t, existingFromSets(t, alias, cname), dc)
		if len(batches) != tc.deletes || (tc.deletes == 1 && (len(batches[0]) != 1 || batches[0][0].Action != "DELETE" || batches[0][0].ID != "de")) {
			t.Fatalf("IGNORE_NAME(www, %s): unexpected changes %+v", tc.types, batches)
		}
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
			if err := applyR53RoutingFieldsToRRSet(rrset, records); err != nil {
				t.Fatal(err)
			}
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

func TestIgnoredValueInGeoSet(t *testing.T) {
	existing := existingFromSets(t, geoSet("de", "DE", "192.0.2.1", "192.0.2.2"))
	dc := testDomain(desiredGeo(t, "de", "DE", "192.0.2.3"))
	dc.Unmanaged = []*models.UnmanagedConfig{{TargetPattern: "192.0.2.1"}}
	changes := singleBatch(t, existing, dc)
	if len(changes) != 1 {
		t.Fatalf("expected one change, got %v", changes)
	}
	got := changes[0]
	if got.Action != "UPSERT" || len(got.Values) != 2 || !slices.Contains(got.Values, "192.0.2.1") || !slices.Contains(got.Values, "192.0.2.3") {
		t.Fatalf("expected preserved and new values, got %+v", got)
	}
}

func TestGeolocationConflictingSetValues(t *testing.T) {
	// A single AWS record set cannot encode two locations, even when the
	// values come from different sources during reconciliation.
	provider, _ := newCapturingProvider(t)
	existing := existingFromSets(t, geoSet("web", "DE", "192.0.2.1"))
	dc := testDomain(desiredGeo(t, "web", "FR", "192.0.2.2"))
	dc.Unmanaged = []*models.UnmanagedConfig{{TargetPattern: "192.0.2.1"}}
	corrections, _, err := provider.GetZoneRecordsCorrections(dc, existing)
	if err == nil || !strings.Contains(err.Error(), "web") || len(corrections) != 0 {
		t.Fatalf("expected a conflict for web, got %v and %d corrections", err, len(corrections))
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

func TestGeolocatedCNAMEAndAliasCorrections(t *testing.T) {
	dc := models.MustNewDomainConfig("example.com")
	cname := func(id, country, target, hc string) *models.RecordConfig {
		r := dc.MustNewRecordConfig("cdn", 300, dnsv2.TypeCNAME, target)
		r.Metadata = map[string]string{r53meta.SetIdentifier: id, r53meta.GeoCountry: country}
		if hc != "" {
			r.Metadata[r53meta.HealthCheckID] = hc
		}
		return r
	}
	alias := desiredGeoAlias(t, "default", "*", "lb.example.net.")
	desired := models.Records{
		cname("de", "DE", "de.example.net.", "hc-de"),
		cname("fr", "FR", "fr.example.net.", ""),
		alias,
	}
	if errs := auditRoute53(desired); len(errs) != 0 {
		t.Fatalf("audit: %v", errs)
	}
	got := map[string]capturedChange{}
	for _, c := range singleBatch(t, nil, testDomain(desired...)) {
		got[c.ID] = c
	}
	if c := got["de"]; c.Type != "CNAME" || c.Country != "DE" || c.HealthCheckID != "hc-de" || len(c.Values) != 1 || c.Values[0] != "de.example.net." {
		t.Errorf("de CNAME: %+v", c)
	}
	if c := got["fr"]; c.Type != "CNAME" || c.Country != "FR" || c.HealthCheckID != "" {
		t.Errorf("fr CNAME: %+v", c)
	}
	if c := got["default"]; c.Type != "A" || c.Country != "*" || c.Alias != "lb.example.net." {
		t.Errorf("default alias: %+v", c)
	}
	// RecordConfig.Key() groups an alias by its effective type and set identifier.
	if key := alias.Key().Type; key != "R53_ALIAS_A!default" {
		t.Errorf("alias record set key = %q, want R53_ALIAS_A!default", key)
	}
}

func TestUnchangedGeolocatedRecordsProduceNoCorrections(t *testing.T) {
	geoHCSet := geoSet("de", "DE", "192.0.2.1")
	geoHCSet.HealthCheckId = aws.String("hc-1")

	tests := []struct {
		name     string
		existing []r53Types.ResourceRecordSet
		desired  func() models.Records
	}{
		{"plain", []r53Types.ResourceRecordSet{geoSet("de", "DE", "192.0.2.1")}, func() models.Records { return models.Records{desiredGeo(t, "de", "DE", "192.0.2.1")} }},
		{"alias", []r53Types.ResourceRecordSet{aliasGeoSet("de", "DE", "lb.example.net.")}, func() models.Records { return models.Records{desiredGeoAlias(t, "de", "DE", "lb.example.net.")} }},
		{"plain with health check", []r53Types.ResourceRecordSet{geoHCSet}, func() models.Records {
			r := desiredGeo(t, "de", "DE", "192.0.2.1")
			r.Metadata[r53meta.HealthCheckID] = "hc-1"
			return models.Records{r}
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			provider, _ := newCapturingProvider(t)
			corrections, count, err := provider.GetZoneRecordsCorrections(testDomain(test.desired()...), existingFromSets(t, test.existing...))
			if err != nil || count != 0 || len(corrections) != 0 {
				t.Fatalf("unchanged zone must be a no-op: corrections=%d count=%d err=%v", len(corrections), count, err)
			}
		})
	}
}

func TestAddingAGeolocationSetOnlyUpsertsNewLocation(t *testing.T) {
	existing := existingFromSets(t, geoSet("de", "DE", "192.0.2.1"))
	desired := models.Records{desiredGeo(t, "de", "DE", "192.0.2.1"), desiredGeo(t, "fr", "FR", "192.0.2.2")}
	changes := singleBatch(t, existing, testDomain(desired...))
	if len(changes) != 1 || changes[0].Action+" "+changes[0].ID+" "+changes[0].Country != "UPSERT fr FR" {
		t.Fatalf("changes = %+v, want exactly UPSERT fr FR", changes)
	}
}

func TestRemovingAGeolocationSetBatchesWithOtherChanges(t *testing.T) {
	existing := existingFromSets(t, geoSet("de", "DE", "192.0.2.1"), geoSet("fr", "FR", "192.0.2.2"))
	desired := models.Records{desiredGeo(t, "de", "DE", "192.0.2.9")}
	changes := singleBatch(t, existing, testDomain(desired...))
	var got []string
	for _, c := range changes {
		got = append(got, c.Action+" "+c.ID+" "+c.Country)
	}
	if len(got) != 2 || ((got[0] != "UPSERT de DE" || got[1] != "DELETE fr FR") && (got[0] != "DELETE fr FR" || got[1] != "UPSERT de DE")) {
		t.Fatalf("changes = %v", got)
	}
}
