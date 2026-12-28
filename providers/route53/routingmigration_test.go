package route53

import (
	"encoding/xml"
	"io"
	"net/http"
	"net/http/httptest"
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

type capturedChange struct {
	Action        string   `xml:"Action"`
	Name          string   `xml:"ResourceRecordSet>Name"`
	Type          string   `xml:"ResourceRecordSet>Type"`
	ID            string   `xml:"ResourceRecordSet>SetIdentifier"`
	Weight        string   `xml:"ResourceRecordSet>Weight"`
	Region        string   `xml:"ResourceRecordSet>Region"`
	MultiValue    string   `xml:"ResourceRecordSet>MultiValueAnswer"`
	HealthCheckID string   `xml:"ResourceRecordSet>HealthCheckId"`
	Country       string   `xml:"ResourceRecordSet>GeoLocation>CountryCode"`
	Subdivision   string   `xml:"ResourceRecordSet>GeoLocation>SubdivisionCode"`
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

func geoSet(id, country, value string) r53Types.ResourceRecordSet {
	return r53Types.ResourceRecordSet{
		Name:            aws.String("www.example.com."),
		Type:            r53Types.RRTypeA,
		TTL:             aws.Int64(300),
		SetIdentifier:   aws.String(id),
		GeoLocation:     &r53Types.GeoLocation{CountryCode: aws.String(country)},
		ResourceRecords: []r53Types.ResourceRecord{{Value: aws.String(value)}},
	}
}

func weightedSet(id string, weight int64, value string) r53Types.ResourceRecordSet {
	return r53Types.ResourceRecordSet{
		Name:            aws.String("www.example.com."),
		Type:            r53Types.RRTypeA,
		TTL:             aws.Int64(300),
		SetIdentifier:   aws.String(id),
		Weight:          aws.Int64(weight),
		ResourceRecords: []r53Types.ResourceRecord{{Value: aws.String(value)}},
	}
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

func desiredWeighted(t *testing.T, id, weight, value string) *models.RecordConfig {
	t.Helper()
	dc := models.MustNewDomainConfig("example.com")
	r := dc.MustNewRecordConfig("www", 300, dnsv2.TypeA, value)
	r.Metadata = map[string]string{r53meta.SetIdentifier: id, r53meta.Weight: weight}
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

// multiGeoSet is one Route 53 set holding several values.
func multiGeoSet(id, country string, values ...string) r53Types.ResourceRecordSet {
	set := geoSet(id, country, values[0])
	for _, v := range values[1:] {
		set.ResourceRecords = append(set.ResourceRecords, r53Types.ResourceRecord{Value: aws.String(v)})
	}
	return set
}

func changeSummary(batches [][]capturedChange) []string {
	var out []string
	for _, batch := range batches {
		var parts []string
		for _, c := range batch {
			parts = append(parts, c.Action+" "+c.Type+" "+c.ID+" "+c.Country)
		}
		out = append(out, strings.Join(parts, ","))
	}
	return out
}

func runCorrections(t *testing.T, corrections []*models.Correction) {
	t.Helper()
	for _, c := range corrections {
		if c.F == nil { // IGNORE and NO_PURGE reports
			continue
		}
		if err := c.F(); err != nil {
			t.Fatal(err)
		}
	}
}

func applyChanges(t *testing.T, existing, desired models.Records) [][]capturedChange {
	t.Helper()
	provider, captured := newCapturingProvider(t)
	corrections, _, err := provider.GetZoneRecordsCorrections(testDomain(desired...), existing)
	if err != nil {
		t.Fatal(err)
	}
	runCorrections(t, corrections)
	return captured()
}

func singleBatch(t *testing.T, existing, desired models.Records) []capturedChange {
	t.Helper()
	batches := applyChanges(t, existing, desired)
	if len(batches) != 1 {
		t.Fatalf("expected one batch: %+v", batches)
	}
	return batches[0]
}

func TestGeolocatedCNAMEAndAliasCorrections(t *testing.T) {
	dc := models.MustNewDomainConfig("example.com")
	cname := func(id, country, target, hc string) *models.RecordConfig {
		r := dc.MustNewRecordConfig("www", 300, dnsv2.TypeCNAME, target)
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
	provider, captured := newCapturingProvider(t)
	corrections, _, err := provider.GetZoneRecordsCorrections(testDomain(desired...), nil)
	if err != nil {
		t.Fatal(err)
	}
	runCorrections(t, corrections)
	got := map[string]capturedChange{}
	for _, batch := range captured() {
		for _, c := range batch {
			got[c.ID] = c
		}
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

func TestGeolocationAliasAndPlainRecordSwapAtSameIdentifier(t *testing.T) {
	for _, toAlias := range []bool{false, true} {
		old := aliasGeoSet("de", "DE", "lb.example.net.")
		want := desiredGeo(t, "de", "DE", "192.0.2.1")
		if toAlias {
			old = geoSet("de", "DE", "192.0.2.1")
			want = desiredGeoAlias(t, "de", "DE", "lb.example.net.")
		}
		got := singleBatch(t, existingFromSets(t, old), models.Records{want})
		if len(got) != 2 || got[0].Action != "DELETE" || got[1].Action != "CREATE" || (got[0].Alias != "") == toAlias || (got[1].Alias != "") != toAlias || got[1].ID != "de" || got[1].Country != "DE" {
			t.Fatalf("toAlias=%v: %+v", toAlias, got)
		}
	}
}

func TestGeolocationSwapPlusValueChange(t *testing.T) {
	provider, captured := newCapturingProvider(t)
	existing := existingFromSets(t, geoSet("de", "DE", "192.0.2.1"), geoSet("fr", "FR", "192.0.2.2"), geoSet("it", "IT", "192.0.2.3"))
	desired := models.Records{desiredGeo(t, "de", "FR", "192.0.2.1"), desiredGeo(t, "fr", "DE", "192.0.2.2"), desiredGeo(t, "it", "IT", "192.0.2.9")}
	corrections, _, err := provider.GetZoneRecordsCorrections(testDomain(desired...), existing)
	if err != nil {
		t.Fatal(err)
	}
	runCorrections(t, corrections)
	var swap, other []string
	for _, batch := range captured() {
		var actions []string
		for _, c := range batch {
			actions = append(actions, c.Action+" "+c.ID+" "+c.Country)
		}
		if batch[0].Action == "DELETE" {
			swap = actions
		} else {
			other = append(other, actions...)
		}
	}
	if strings.Join(swap, ",") != "DELETE de DE,DELETE fr FR,CREATE de FR,CREATE fr DE" {
		t.Errorf("swap batch = %v", swap)
	}
	if strings.Join(other, ",") != "UPSERT it IT" {
		t.Errorf("value change = %v, want a separate UPSERT", other)
	}
	for _, c := range corrections {
		if strings.Contains(c.Msg, "\n\n") || strings.HasSuffix(c.Msg, "\n") || strings.TrimSpace(c.Msg) == "" {
			t.Errorf("untidy message: %q", c.Msg)
		}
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

func TestAddingAGeolocationSetIsNotAnAtomicReplacement(t *testing.T) {
	existing := existingFromSets(t, geoSet("de", "DE", "192.0.2.1"))
	desired := models.Records{desiredGeo(t, "de", "DE", "192.0.2.1"), desiredGeo(t, "fr", "FR", "192.0.2.2")}
	changes := singleBatch(t, existing, desired)
	if len(changes) != 1 || changes[0].Action+" "+changes[0].ID+" "+changes[0].Country != "UPSERT fr FR" {
		t.Fatalf("changes = %+v, want exactly UPSERT fr FR", changes)
	}
}

func TestRemovingAGeolocationSetBatchesWithOtherChanges(t *testing.T) {
	existing := existingFromSets(t, geoSet("de", "DE", "192.0.2.1"), geoSet("fr", "FR", "192.0.2.2"))
	desired := models.Records{desiredGeo(t, "de", "DE", "192.0.2.9")}
	changes := singleBatch(t, existing, desired)
	var got []string
	for _, c := range changes {
		got = append(got, c.Action+" "+c.ID+" "+c.Country)
	}
	if len(got) != 2 || ((got[0] != "UPSERT de DE" || got[1] != "DELETE fr FR") && (got[0] != "DELETE fr FR" || got[1] != "UPSERT de DE")) {
		t.Fatalf("changes = %v", got)
	}
}

func TestGeolocationPolicySwitchIsOneAtomicBatch(t *testing.T) {
	plainSet := r53Types.ResourceRecordSet{
		Name:            aws.String("www.example.com."),
		Type:            r53Types.RRTypeA,
		TTL:             aws.Int64(300),
		ResourceRecords: []r53Types.ResourceRecord{{Value: aws.String("192.0.2.1")}},
	}
	tests := []struct {
		name     string
		existing []r53Types.ResourceRecordSet
		desired  models.Records
		want     string
	}{
		{
			name:     "identifier rename",
			existing: []r53Types.ResourceRecordSet{geoSet("zulu", "DE", "192.0.2.1")},
			desired:  models.Records{desiredGeo(t, "alpha", "DE", "192.0.2.1")},
			want:     "DELETE zulu  DE,CREATE alpha  DE",
		}, {
			name:     "simple to geolocation",
			existing: []r53Types.ResourceRecordSet{plainSet},
			desired:  models.Records{desiredGeo(t, "germany", "DE", "192.0.2.1")},
			want:     "DELETE   ,CREATE germany  DE",
		},
		{
			name:     "geolocation to simple",
			existing: []r53Types.ResourceRecordSet{geoSet("germany", "DE", "192.0.2.1")},
			desired:  models.Records{geoRecord(t, nil)},
			want:     "DELETE germany  DE,CREATE   ",
		},
		{
			name:     "weighted to geolocation different ids",
			existing: []r53Types.ResourceRecordSet{weightedSet("web1", 70, "192.0.2.1"), weightedSet("web2", 30, "192.0.2.2")},
			desired:  models.Records{desiredGeo(t, "de", "DE", "192.0.2.1"), desiredGeo(t, "fr", "FR", "192.0.2.2")},
			want:     "DELETE web1 70 ,DELETE web2 30 ,CREATE de  DE,CREATE fr  FR",
		},
		{
			name:     "weighted to geolocation same id",
			existing: []r53Types.ResourceRecordSet{weightedSet("primary", 50, "192.0.2.1")},
			desired:  models.Records{desiredGeo(t, "primary", "DE", "192.0.2.1")},
			want:     "DELETE primary 50 ,CREATE primary  DE",
		},
		{
			name:     "geolocation to weighted different ids",
			existing: []r53Types.ResourceRecordSet{geoSet("de", "DE", "192.0.2.1")},
			desired:  models.Records{desiredWeighted(t, "web1", "70", "192.0.2.1"), desiredWeighted(t, "web2", "30", "192.0.2.2")},
			want:     "DELETE de  DE,CREATE web1 70 ,CREATE web2 30 ",
		},
		{
			name:     "geolocation to weighted same id",
			existing: []r53Types.ResourceRecordSet{geoSet("primary", "DE", "192.0.2.1")},
			desired:  models.Records{desiredWeighted(t, "primary", "50", "192.0.2.1")},
			want:     "DELETE primary  DE,CREATE primary 50 ",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var got []string
			for _, c := range singleBatch(t, existingFromSets(t, test.existing...), test.desired) {

				got = append(got, c.Action+" "+c.ID+" "+c.Weight+" "+c.Country)
			}
			if strings.Join(got, ",") != test.want {
				t.Fatalf("changes = %q, want %q", strings.Join(got, ","), test.want)
			}
		})
	}
}

// TestPureWeightedGroupsAreUntouchedByAtomicMigration ensures weighted-only
// record sets continue to use ordinary UPSERT/DELETE actions.
func TestPureWeightedGroupsAreUntouchedByAtomicMigration(t *testing.T) {
	existing := existingFromSets(t, weightedSet("web1", 70, "192.0.2.1"))
	desired := models.Records{desiredWeighted(t, "web2", "50", "192.0.2.2")}
	changes := singleBatch(t, existing, desired)
	for _, c := range changes {
		if c.Action == "CREATE" {
			t.Fatalf("pure weighted group should use UPSERT/DELETE, not atomic CREATE: %+v", changes)
		}
	}
}

// TestGeolocatedAliasDependencyOrdering verifies that diff2's dependency
// ordering creates the target record before a geolocated R53_ALIAS pointing to it.
func TestGeolocatedAliasDependencyOrdering(t *testing.T) {
	dc := models.MustNewDomainConfig("example.com")
	// Use a target label ("zzz") that sorts alphabetically after "aaa" so only
	// dependency ordering can place target creation ahead of the alias.
	alias := dc.MustNewRecordConfig("aaa", 300, privatetypes.TypeR53ALIAS, "A", "zzz.example.com.", "false", "zone")
	alias.Metadata = map[string]string{r53meta.SetIdentifier: "de", r53meta.GeoCountry: "DE"}
	target := dc.MustNewRecordConfig("zzz", 300, dnsv2.TypeA, "192.0.2.10")

	provider, captured := newCapturingProvider(t)
	corrections, _, err := provider.GetZoneRecordsCorrections(testDomain(alias, target), nil)
	if err != nil {
		t.Fatal(err)
	}
	runCorrections(t, corrections)

	var order []string
	for _, batch := range captured() {
		for _, c := range batch {
			order = append(order, c.Action+" "+c.Name)
		}
	}
	want := []string{"UPSERT zzz.example.com", "UPSERT aaa.example.com"}
	if strings.Join(order, ",") != strings.Join(want, ",") {
		t.Fatalf("order = %v, want %v (target must be created before R53_ALIAS)", order, want)
	}
}

// TestAtomicReplacementsStayInTheirOwnBatches puts ordinary changes and two
// separate atomic groups into one run. Each atomic group must reach AWS as one
// batch, never merged with an ordinary change or with the other group.
func TestAtomicReplacementsStayInTheirOwnBatches(t *testing.T) {
	dc := models.MustNewDomainConfig("example.com")
	txtSet := func(id, country, value string) r53Types.ResourceRecordSet {
		return r53Types.ResourceRecordSet{
			Name:            aws.String("txt.example.com."),
			Type:            r53Types.RRTypeTxt,
			TTL:             aws.Int64(300),
			SetIdentifier:   aws.String(id),
			GeoLocation:     &r53Types.GeoLocation{CountryCode: aws.String(country)},
			ResourceRecords: []r53Types.ResourceRecord{{Value: aws.String(`"` + value + `"`)}},
		}
	}
	txtDesired := func(id, country, value string) *models.RecordConfig {
		r := dc.MustNewRecordConfig("txt", 300, dnsv2.TypeTXT, value)
		r.Metadata = map[string]string{r53meta.SetIdentifier: id, r53meta.GeoCountry: country}
		return r
	}
	other := r53Types.ResourceRecordSet{
		Name:            aws.String("api.example.com."),
		Type:            r53Types.RRTypeA,
		TTL:             aws.Int64(300),
		ResourceRecords: []r53Types.ResourceRecord{{Value: aws.String("192.0.2.50")}},
	}
	apiDesired := dc.MustNewRecordConfig("api", 300, dnsv2.TypeA, "192.0.2.51")

	existing := existingFromSets(t, geoSet("de", "DE", "192.0.2.1"), geoSet("fr", "FR", "192.0.2.2"), txtSet("a", "DE", "one"), txtSet("b", "FR", "two"), other)
	desired := models.Records{
		desiredGeo(t, "de", "FR", "192.0.2.1"), desiredGeo(t, "fr", "DE", "192.0.2.2"), // swap on www A
		txtDesired("a", "FR", "one"), txtDesired("b", "DE", "two"), // swap on txt TXT
		apiDesired, // ordinary change on api A
	}
	provider, captured := newCapturingProvider(t)
	corrections, _, err := provider.GetZoneRecordsCorrections(testDomain(desired...), existing)
	if err != nil {
		t.Fatal(err)
	}
	runCorrections(t, corrections)

	got := changeSummary(captured())
	want := map[string]bool{
		"DELETE A de DE,DELETE A fr FR,CREATE A de FR,CREATE A fr DE":     true,
		"DELETE TXT a DE,DELETE TXT b FR,CREATE TXT a FR,CREATE TXT b DE": true,
		"UPSERT A  ": true,
	}
	if len(got) != len(want) {
		t.Fatalf("got %d batches, want %d: %q", len(got), len(want), got)
	}
	for _, batch := range got {
		if !want[batch] {
			t.Errorf("unexpected batch %q\nall batches: %q", batch, got)
		}
	}
}

// TestReplacingAMultiValueSetDeletesItOnce verifies that a set with several
// values appears as several records in the diff, but AWS receives a single
// DELETE for it.
func TestReplacingAMultiValueSetDeletesItOnce(t *testing.T) {
	existing := existingFromSets(t, multiGeoSet("de", "DE", "192.0.2.1", "192.0.2.2"))
	desired := models.Records{desiredGeo(t, "de", "FR", "192.0.2.1"), desiredGeo(t, "de", "FR", "192.0.2.2")}
	got := singleBatch(t, existing, desired)
	if len(got) != 2 || got[0].Action != "DELETE" || got[1].Action != "CREATE" || len(got[0].Values) != 2 || len(got[1].Values) != 2 {
		t.Fatalf("expected one full DELETE and CREATE: %+v", got)
	}
}

// TestAtomicMigrationAliasDependencyOrdering verifies that R53_ALIAS target
// dependencies are preserved across atomic routing migrations in both directions:
//   - targets created for a migrating alias are applied before the migration,
//     and old targets referenced by the deleted alias are removed after it.
//   - a new R53_ALIAS pointing to a target migrating simple->geo runs after the
//     target's atomic migration batch.
func TestAtomicMigrationAliasDependencyOrdering(t *testing.T) {
	t.Run("unchanged aliases connect two migrations", func(t *testing.T) {
		// Initially c -> z -> b -> a. Migrating a before z would close a loop.
		alias := func(name, target string) r53Types.ResourceRecordSet {
			return r53Types.ResourceRecordSet{
				Name: aws.String(name + ".example.com."), Type: r53Types.RRTypeA,
				AliasTarget: &r53Types.AliasTarget{DNSName: aws.String(target + ".example.com."), HostedZoneId: aws.String("zone")},
			}
		}
		a := r53Types.ResourceRecordSet{
			Name: aws.String("a.example.com."), Type: r53Types.RRTypeA, TTL: aws.Int64(300),
			ResourceRecords: []r53Types.ResourceRecord{{Value: aws.String("192.0.2.1")}},
		}
		b, c := alias("b", "a"), alias("c", "z")
		existing := existingFromSets(t, a, b, c, alias("z", "b"))
		newA := alias("a", "c")
		newA.SetIdentifier = aws.String("fallback")
		newA.GeoLocation = &r53Types.GeoLocation{CountryCode: aws.String("*")}
		newZ := geoSet("fallback", "*", "192.0.2.2")
		newZ.Name = aws.String("z.example.com.")
		desired := existingFromSets(t, newA, b, c, newZ)
		batches := applyChanges(t, existing, desired)
		if len(batches) != 2 {
			t.Fatalf("expected only two migrations, got %+v", batches)
		}
		for i, name := range []string{"z.example.com", "a.example.com"} {
			batch := batches[i]
			if len(batch) != 2 || batch[0].Action != "DELETE" || batch[0].Name != name+"." || batch[1].Action != "CREATE" || batch[1].Name != name {
				t.Fatalf("expected atomic replacement of %s in batch %d, got %+v", name, i, batch)
			}
		}
	})

	t.Run("new intermediate alias uses the updated old target", func(t *testing.T) {
		old := aliasGeoSet("old", "DE", "xxx.example.com.")
		old.Name, old.AliasTarget.HostedZoneId = aws.String("mmm.example.com."), aws.String("zone")
		target := r53Types.ResourceRecordSet{
			Name: aws.String("xxx.example.com."), Type: r53Types.RRTypeA, TTL: aws.Int64(300),
			ResourceRecords: []r53Types.ResourceRecord{{Value: aws.String("192.0.2.1")}},
		}
		dc := testDomain()
		alias := dc.MustNewRecordConfig("mmm", 300, privatetypes.TypeR53ALIAS, "A", "yyy.example.com.", "false", "zone")
		alias.Metadata = map[string]string{r53meta.SetIdentifier: "new", r53meta.GeoCountry: "DE"}
		intermediate := dc.MustNewRecordConfig("yyy", 300, privatetypes.TypeR53ALIAS, "A", "xxx.example.com.", "false", "zone")
		updated := dc.MustNewRecordConfig("xxx", 300, dnsv2.TypeA, "192.0.2.2")
		batches := applyChanges(t, existingFromSets(t, old, target), models.Records{alias, intermediate, updated})
		if len(batches) != 2 || len(batches[0]) != 2 || len(batches[1]) != 2 ||
			batches[0][0].Name != "xxx.example.com" || batches[0][1].Name != "yyy.example.com" ||
			batches[1][0].Action != "DELETE" || batches[1][0].ID != "old" ||
			batches[1][1].Action != "CREATE" || batches[1][1].Alias != "yyy.example.com." {
			t.Fatalf("expected target and intermediate before atomic alias replacement: %+v", batches)
		}
	})

	t.Run("cyclic migration returns no executable corrections", func(t *testing.T) {
		existing := existingFromSets(t, aliasGeoSet("old", "DE", "old.example.net."))
		dc := testDomain(desiredGeoAlias(t, "new", "DE", "loop.example.com."))
		dc.AddRecordConfig(dc.MustNewRecordConfig("loop", 300, privatetypes.TypeR53ALIAS, "A", "www.example.com.", "false", "Z1"))
		provider, _ := newCapturingProvider(t)
		corrections, _, err := provider.GetZoneRecordsCorrections(dc, existing)
		if err == nil || !strings.Contains(err.Error(), "www.example.com") || len(corrections) != 0 {
			t.Fatalf("expected unresolved migration error, got %v and %d corrections", err, len(corrections))
		}
	})

	t.Run("replacing geolocated alias creates new target before migration and deletes old target after", func(t *testing.T) {
		dc := models.MustNewDomainConfig("example.com")
		// Choose labels so alphabetical order ("aaa" < "mmm" < "zzz") is the
		// exact opposite of the required dependency order ("zzz" -> "mmm" -> "aaa").
		existing := existingFromSets(t,
			r53Types.ResourceRecordSet{
				Name:            aws.String("aaa.example.com."),
				Type:            r53Types.RRTypeA,
				TTL:             aws.Int64(300),
				ResourceRecords: []r53Types.ResourceRecord{{Value: aws.String("192.0.2.1")}},
			},
			r53Types.ResourceRecordSet{
				Name:          aws.String("mmm.example.com."),
				Type:          r53Types.RRTypeA,
				SetIdentifier: aws.String("old-id"),
				GeoLocation:   &r53Types.GeoLocation{CountryCode: aws.String("DE")},
				AliasTarget:   &r53Types.AliasTarget{DNSName: aws.String("aaa.example.com."), HostedZoneId: aws.String("zone")},
			},
		)

		newTarget := dc.MustNewRecordConfig("zzz", 300, dnsv2.TypeA, "192.0.2.2")
		newAlias := dc.MustNewRecordConfig("mmm", 300, privatetypes.TypeR53ALIAS, "A", "zzz.example.com.", "false", "zone")
		newAlias.Metadata = map[string]string{r53meta.SetIdentifier: "new-id", r53meta.GeoCountry: "DE"}

		provider, captured := newCapturingProvider(t)
		corrections, _, err := provider.GetZoneRecordsCorrections(testDomain(newTarget, newAlias), existing)
		if err != nil {
			t.Fatal(err)
		}
		runCorrections(t, corrections)

		var flat []string
		for _, batch := range captured() {
			for _, c := range batch {
				flat = append(flat, strings.TrimSpace(c.Action+" "+strings.TrimSuffix(c.Name, ".")+" "+c.ID))
			}
		}
		want := []string{
			"UPSERT zzz.example.com",
			"DELETE mmm.example.com old-id",
			"CREATE mmm.example.com new-id",
			"DELETE aaa.example.com",
		}
		if strings.Join(flat, ",") != strings.Join(want, ",") {
			t.Fatalf("order = %v, want %v", flat, want)
		}

		// Verify the atomic migration batch itself contains DELETE old-id then CREATE new-id.
		batches := captured()
		if len(batches) != 3 {
			t.Fatalf("got %d batches, want 3 (create target, atomic alias migration, delete old target): %+v", len(batches), batches)
		}
		if len(batches[1]) != 2 || batches[1][0].Action != "DELETE" || batches[1][0].ID != "old-id" || batches[1][1].Action != "CREATE" || batches[1][1].ID != "new-id" {
			t.Fatalf("middle batch must be atomic alias replacement, got %+v", batches[1])
		}
	})

	t.Run("migrating target simple to geo runs before creating alias pointing to it", func(t *testing.T) {
		dc := models.MustNewDomainConfig("example.com")
		// Alias "aaa" sorts alphabetically before target "zzz".
		existing := existingFromSets(t, r53Types.ResourceRecordSet{
			Name:            aws.String("zzz.example.com."),
			Type:            r53Types.RRTypeA,
			TTL:             aws.Int64(300),
			ResourceRecords: []r53Types.ResourceRecord{{Value: aws.String("192.0.2.1")}},
		})

		migratedTarget := dc.MustNewRecordConfig("zzz", 300, dnsv2.TypeA, "192.0.2.1")
		migratedTarget.Metadata = map[string]string{r53meta.SetIdentifier: "de", r53meta.GeoCountry: "DE"}
		newAlias := dc.MustNewRecordConfig("aaa", 300, privatetypes.TypeR53ALIAS, "A", "zzz.example.com.", "false", "zone")

		provider, captured := newCapturingProvider(t)
		corrections, _, err := provider.GetZoneRecordsCorrections(testDomain(newAlias, migratedTarget), existing)
		if err != nil {
			t.Fatal(err)
		}
		runCorrections(t, corrections)

		var flat []string
		for _, batch := range captured() {
			for _, c := range batch {
				flat = append(flat, strings.TrimSpace(c.Action+" "+strings.TrimSuffix(c.Name, ".")+" "+c.ID))
			}
		}
		want := []string{
			"DELETE zzz.example.com",
			"CREATE zzz.example.com de",
			"UPSERT aaa.example.com",
		}
		if strings.Join(flat, ",") != strings.Join(want, ",") {
			t.Fatalf("order = %v, want %v", flat, want)
		}
		batches := captured()
		if len(batches) != 2 {
			t.Fatalf("got %d batches, want 2 (atomic target migration, create alias): %+v", len(batches), batches)
		}
	})
}

// TestUnrelatedChangesKeepDiff2OrderDuringMigration verifies that running
// dnssort.SortUsingGraph over collapsed migration steps preserves the relative
// diff2 order of unrelated changes alongside an atomic migration.
func TestUnrelatedChangesKeepDiff2OrderDuringMigration(t *testing.T) {
	dc := models.MustNewDomainConfig("example.com")
	plainSet := func(name, ip string) r53Types.ResourceRecordSet {
		return r53Types.ResourceRecordSet{
			Name:            aws.String(name + ".example.com."),
			Type:            r53Types.RRTypeA,
			TTL:             aws.Int64(300),
			ResourceRecords: []r53Types.ResourceRecord{{Value: aws.String(ip)}},
		}
	}

	existing := existingFromSets(t,
		plainSet("aaa", "192.0.2.1"),
		plainSet("bbb", "192.0.2.2"),
		geoSet("de", "DE", "192.0.2.10"),
		geoSet("fr", "FR", "192.0.2.11"),
		plainSet("xxx", "192.0.2.3"),
		plainSet("zzz", "192.0.2.4"),
	)
	desired := models.Records{
		dc.MustNewRecordConfig("aaa", 300, dnsv2.TypeA, "192.0.2.101"),
		dc.MustNewRecordConfig("bbb", 300, dnsv2.TypeA, "192.0.2.102"),
		desiredGeo(t, "de", "FR", "192.0.2.10"),
		desiredGeo(t, "fr", "DE", "192.0.2.11"),
		dc.MustNewRecordConfig("xxx", 300, dnsv2.TypeA, "192.0.2.103"),
		dc.MustNewRecordConfig("zzz", 300, dnsv2.TypeA, "192.0.2.104"),
	}

	// Capture expected relative order of the unrelated records directly from diff2.
	instructions, _, err := diff2.ByRecordSet(existing, testDomain(desired...), r53ComparableFunc)
	if err != nil {
		t.Fatal(err)
	}
	var wantUnrelated []string
	for _, inst := range instructions {
		if inst.Type == diff2.REPORT || inst.Key.NameFQDN == "www.example.com" {
			continue
		}
		wantUnrelated = append(wantUnrelated, inst.Key.NameFQDN)
	}

	provider, captured := newCapturingProvider(t)
	corrections, _, err := provider.GetZoneRecordsCorrections(testDomain(desired...), existing)
	if err != nil {
		t.Fatal(err)
	}
	runCorrections(t, corrections)

	var gotUnrelated []string
	for _, batch := range captured() {
		for _, chg := range batch {
			name := strings.TrimSuffix(chg.Name, ".")
			if name == "www.example.com" {
				continue
			}
			gotUnrelated = append(gotUnrelated, name)
		}
	}
	if strings.Join(gotUnrelated, ",") != strings.Join(wantUnrelated, ",") {
		t.Fatalf("unrelated change order = %v, want %v", gotUnrelated, wantUnrelated)
	}
}
