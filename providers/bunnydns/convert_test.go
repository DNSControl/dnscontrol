package bunnydns

import (
	"strings"
	"testing"

	"github.com/DNSControl/dnscontrol/v5/models"
	"github.com/DNSControl/dnscontrol/v5/pkg/privatetypes"
	privatetypesrdata "github.com/DNSControl/dnscontrol/v5/pkg/privatetypes/rdata"
)

func TestFromRecordConfigPullZone(t *testing.T) {
	dc := models.MustNewDomainConfig("example.com")
	rc := dc.MustNewRecordConfig("cdn", 0, privatetypes.TypeBUNNYDNSPZ, int64(12345))

	rec, err := fromRecordConfig(rc)
	if err != nil {
		t.Fatalf("fromRecordConfig returned error: %v", err)
	}
	if rec.PullZoneID != 12345 {
		t.Fatalf("expected PullZoneId=12345; got=%d", rec.PullZoneID)
	}
}

func TestFromRecordConfigRedirect(t *testing.T) {
	dc := models.MustNewDomainConfig("example.com")
	rc := dc.MustNewRecordConfig("go", 0, privatetypes.TypeBUNNYDNSRDR, "https://example.com")

	rec, err := fromRecordConfig(rc)
	if err != nil {
		t.Fatalf("fromRecordConfig returned error: %v", err)
	}
	if rec.Value != "https://example.com" {
		t.Fatalf("expected redirect value; got=%q", rec.Value)
	}
}

func TestToRecordConfigRedirect(t *testing.T) {
	rec := &record{
		Type:  recordTypeRedirect,
		Name:  "go",
		TTL:   300,
		Value: "https://example.com",
	}

	dc := models.MustNewDomainConfig("example.com")
	rc, err := (&bunnydnsProvider{}).toRecordConfig(dc, rec)
	if err != nil {
		t.Fatalf("toRecordConfig returned error: %v", err)
	}
	if got := rc.AsBUNNYDNSRDR().Target; got != "https://example.com" {
		t.Fatalf("redirect target = %q, want https://example.com", got)
	}
}

func TestToRecordConfigPullZoneLinkName(t *testing.T) {
	rec := &record{
		Type:     recordTypePullZone,
		Name:     "cdn",
		TTL:      300,
		LinkName: "12345",
	}

	dc := models.MustNewDomainConfig("example.com")
	rc, err := (&bunnydnsProvider{}).toRecordConfig(dc, rec)
	if err != nil {
		t.Fatalf("toRecordConfig returned error: %v", err)
	}
	if rc.Type != "BUNNY_DNS_PZ" {
		t.Fatalf("expected type BUNNY_DNS_PZ; got=%s", rc.Type)
	}
	rdata := rc.GetRDATA().(privatetypesrdata.BUNNYDNSPZ)
	if rdata.PullZoneID != 12345 {
		t.Fatalf("expected PullZoneId=12345; got=%d", rdata.PullZoneID)
	}
	if rc.GetLabel() != "cdn" {
		t.Fatalf("expected label cdn; got=%s", rc.GetLabel())
	}
}

func TestToRecordConfigPullZoneMissingID(t *testing.T) {
	rec := &record{
		Type: recordTypePullZone,
		Name: "cdn",
		TTL:  300,
	}

	dc := models.MustNewDomainConfig("example.com")
	_, err := (&bunnydnsProvider{}).toRecordConfig(dc, rec)
	if err == nil {
		t.Fatalf("expected error for missing Pull Zone LinkName")
	}
}

func TestFromRecordConfigScript(t *testing.T) {
	// Scripts are referenced by name and code only; the script ID is resolved
	// during deployment (see recordForDeployment), not during conversion.
	dc := models.MustNewDomainConfig("example.com")
	rc := dc.MustNewRecordConfig("cdn", 300, "BUNNY_DNS_SCRIPT", "export default { async fetch() { return new Response('hello'); } };")

	rec, err := fromRecordConfig(rc)
	if err != nil {
		t.Fatalf("fromRecordConfig returned error: %v", err)
	}
	if rec.ScriptID != 0 {
		t.Fatalf("expected ScriptId=0 (resolved during deployment); got=%d", rec.ScriptID)
	}
	if rec.Value != "" {
		t.Fatalf("expected empty Value; got=%q", rec.Value)
	}
}

func TestToRecordConfigScript(t *testing.T) {
	b := &bunnydnsProvider{
		scripts: map[int64]*script{
			5: {ID: 5, Name: "dnscontrol-cdn.example.com"},
		},
		codes: map[int64]string{
			5: "export default { async fetch() { return new Response('hello'); } };",
		},
	}
	rec := &record{
		Type:     recordTypeScript,
		Name:     "cdn",
		TTL:      300,
		LinkName: "5",
	}

	rc, err := b.toRecordConfig(models.MustNewDomainConfig("example.com"), rec)
	if err != nil {
		t.Fatalf("toRecordConfig returned error: %v", err)
	}
	if rc.Type != "BUNNY_DNS_SCRIPT" {
		t.Fatalf("expected type BUNNY_DNS_SCRIPT; got=%s", rc.Type)
	}
	if rc.GetTargetField() != "export default { async fetch() { return new Response('hello'); } };" {
		t.Fatalf("expected script code as target; got=%s", rc.GetTargetField())
	}
	if rc.GetLabel() != "cdn" {
		t.Fatalf("expected label cdn; got=%s", rc.GetLabel())
	}
}

func TestToRecordConfigScriptByName(t *testing.T) {
	// Fallback: LinkName may be the script name instead of the ID.
	b := &bunnydnsProvider{
		scripts: map[int64]*script{
			5: {ID: 5, Name: "dnscontrol-cdn.example.com"},
		},
		codes: map[int64]string{
			5: "export default { async fetch() { return new Response('hello'); } };",
		},
	}
	rec := &record{
		Type:     recordTypeScript,
		Name:     "cdn",
		TTL:      300,
		LinkName: "dnscontrol-cdn.example.com",
	}

	rc, err := b.toRecordConfig(models.MustNewDomainConfig("example.com"), rec)
	if err != nil {
		t.Fatalf("toRecordConfig returned error: %v", err)
	}
	if rc.Type != "BUNNY_DNS_SCRIPT" {
		t.Fatalf("expected type BUNNY_DNS_SCRIPT; got=%s", rc.Type)
	}
	if rc.GetTargetField() != "export default { async fetch() { return new Response('hello'); } };" {
		t.Fatalf("expected script code as target; got=%s", rc.GetTargetField())
	}
}

func TestToRecordConfigScriptMissingID(t *testing.T) {
	rec := &record{
		Type: recordTypeScript,
		Name: "cdn",
		TTL:  300,
	}

	_, err := (&bunnydnsProvider{}).toRecordConfig(models.MustNewDomainConfig("example.com"), rec)
	if err == nil {
		t.Fatalf("expected error for missing Script LinkName")
	}
}

// TestToRecordConfigScriptUnexpectedName verifies that a script record backed
// by a script DNSControl did not create is reported as an error rather than
// silently repointed to a DNSControl-managed script on the next deploy.
func TestToRecordConfigScriptUnexpectedName(t *testing.T) {
	tests := []struct {
		name       string
		linkName   string
		label      string
		scriptName string
	}{
		{"unmanaged name", "5", "cdn", "someone-elses-script"},
		{"managed name of another label", "5", "cdn", "dnscontrol-www.example.com"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := &bunnydnsProvider{
				scripts: map[int64]*script{
					5: {ID: 5, Name: tt.scriptName},
				},
				codes: map[int64]string{
					5: "export default { async fetch() { return new Response('hello'); } };",
				},
			}
			rec := &record{
				Type:     recordTypeScript,
				Name:     tt.label,
				TTL:      300,
				LinkName: tt.linkName,
			}

			_, err := b.toRecordConfig(models.MustNewDomainConfig("example.com"), rec)
			if err == nil {
				t.Fatalf("expected error for script %q on %q.example.com", tt.scriptName, tt.label)
			}
			for _, want := range []string{tt.scriptName, "dnscontrol-" + tt.label + ".example.com"} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("expected error to mention %q; got=%q", want, err)
				}
			}
		})
	}
}

// TestToRecordConfigScriptUnexpectedNameIgnored verifies that an IGNORE() rule
// covering the offending record suppresses the naming error: DNSControl will not
// touch an ignored script, so the naming scheme does not apply to it.
func TestToRecordConfigScriptUnexpectedNameIgnored(t *testing.T) {
	tests := []struct {
		name      string
		unmanaged []*models.UnmanagedConfig
		wantErr   bool
	}{
		{"ignored by label and type", []*models.UnmanagedConfig{{LabelPattern: "api", RTypePattern: "BUNNY_DNS_SCRIPT", TargetPattern: "*"}}, false},
		{"ignored by wildcard", []*models.UnmanagedConfig{{LabelPattern: "*", RTypePattern: "*", TargetPattern: "*"}}, false},
		{"ignore for another label", []*models.UnmanagedConfig{{LabelPattern: "other", RTypePattern: "BUNNY_DNS_SCRIPT", TargetPattern: "*"}}, true},
		{"ignore for another type", []*models.UnmanagedConfig{{LabelPattern: "api", RTypePattern: "A", TargetPattern: "*"}}, true},
		// The target of a BUNNY_DNS_SCRIPT record is the script's code, so a
		// target pattern matches against the JavaScript source.
		{"ignored by target matching the code", []*models.UnmanagedConfig{{LabelPattern: "api", RTypePattern: "BUNNY_DNS_SCRIPT", TargetPattern: "export default*"}}, false},
		{"ignore for a target that does not match the code", []*models.UnmanagedConfig{{LabelPattern: "api", RTypePattern: "BUNNY_DNS_SCRIPT", TargetPattern: "no-such-target*"}}, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := &bunnydnsProvider{
				scripts: map[int64]*script{
					5: {ID: 5, Name: "my-own-script"},
				},
				codes: map[int64]string{5: "export default {};"},
			}
			dc := models.MustNewDomainConfig("example.com")
			dc.Unmanaged = tt.unmanaged
			rec := &record{Type: recordTypeScript, Name: "api", TTL: 300, LinkName: "5"}

			rc, err := b.toRecordConfig(dc, rec)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("expected an error for the non-matching IGNORE() rule")
				}
				return
			}
			if err != nil {
				t.Fatalf("toRecordConfig returned error: %v", err)
			}
			if rc.Type != "BUNNY_DNS_SCRIPT" {
				t.Fatalf("expected type BUNNY_DNS_SCRIPT; got=%q", rc.Type)
			}
		})
	}
}

func TestFromRecordConfigGeographicRouting(t *testing.T) {
	dc := models.MustNewDomainConfig("example.com")
	rc := dc.MustNewRecordConfig("www", 300, "A", "1.2.3.4")
	rc.Metadata = map[string]string{
		metaSmartRoutingType:     "geographic",
		metaGeolocationLatitude:  "40.7128",
		metaGeolocationLongitude: "-74.0060",
	}

	rec, err := fromRecordConfig(rc)
	if err != nil {
		t.Fatalf("fromRecordConfig returned error: %v", err)
	}
	if rec.SmartRoutingType != smartRoutingGeographic {
		t.Fatalf("expected SmartRoutingType=%d; got=%d", smartRoutingGeographic, rec.SmartRoutingType)
	}
	if rec.GeolocationLatitude == nil || *rec.GeolocationLatitude != 40.7128 {
		t.Fatalf("expected GeolocationLatitude=40.7128; got=%v", rec.GeolocationLatitude)
	}
	if rec.GeolocationLongitude == nil || *rec.GeolocationLongitude != -74.0060 {
		t.Fatalf("expected GeolocationLongitude=-74.0060; got=%v", rec.GeolocationLongitude)
	}
	if rec.LatencyZone != "" {
		t.Fatalf("expected empty LatencyZone; got=%q", rec.LatencyZone)
	}
}

func TestFromRecordConfigLatencyRouting(t *testing.T) {
	dc := models.MustNewDomainConfig("example.com")
	rc := dc.MustNewRecordConfig("www", 300, "A", "1.2.3.4")
	rc.Metadata = map[string]string{
		metaSmartRoutingType: "latency",
		metaLatencyZone:      "NY",
	}

	rec, err := fromRecordConfig(rc)
	if err != nil {
		t.Fatalf("fromRecordConfig returned error: %v", err)
	}
	if rec.SmartRoutingType != smartRoutingLatency {
		t.Fatalf("expected SmartRoutingType=%d; got=%d", smartRoutingLatency, rec.SmartRoutingType)
	}
	if rec.LatencyZone != "NY" {
		t.Fatalf("expected LatencyZone=NY; got=%q", rec.LatencyZone)
	}
	if rec.GeolocationLatitude != nil || rec.GeolocationLongitude != nil {
		t.Fatalf("expected nil geolocation coords for latency routing")
	}
}

func TestFromRecordConfigInvalidSmartRoutingType(t *testing.T) {
	dc := models.MustNewDomainConfig("example.com")
	rc := dc.MustNewRecordConfig("www", 300, "A", "1.2.3.4")
	rc.Metadata = map[string]string{metaSmartRoutingType: "invalid"}

	_, err := fromRecordConfig(rc)
	if err == nil {
		t.Fatalf("expected error for invalid smart routing type")
	}
}

func TestFromRecordConfigInvalidLatitude(t *testing.T) {
	dc := models.MustNewDomainConfig("example.com")
	rc := dc.MustNewRecordConfig("www", 300, "A", "1.2.3.4")
	rc.Metadata = map[string]string{
		metaSmartRoutingType:    "geographic",
		metaGeolocationLatitude: "not-a-number",
	}

	_, err := fromRecordConfig(rc)
	if err == nil {
		t.Fatalf("expected error for invalid latitude")
	}
}

func TestFromRecordConfigSmartRoutingOnlyOnAAndAAAA(t *testing.T) {
	dc := models.MustNewDomainConfig("example.com")
	rc := dc.MustNewRecordConfig("www", 300, "CNAME", "target.example.com.")
	rc.Metadata = map[string]string{
		metaSmartRoutingType: "latency",
		metaLatencyZone:      "NY",
	}

	rec, err := fromRecordConfig(rc)
	if err != nil {
		t.Fatalf("fromRecordConfig returned error: %v", err)
	}
	if rec.SmartRoutingType != smartRoutingNone {
		t.Fatalf("expected SmartRoutingType=0 for non-A/AAAA; got=%d", rec.SmartRoutingType)
	}
	if rec.LatencyZone != "" {
		t.Fatalf("expected empty LatencyZone for non-A/AAAA; got=%q", rec.LatencyZone)
	}
}

func TestToRecordConfigGeographicRouting(t *testing.T) {
	lat := 40.7128
	lon := -74.0060
	rec := &record{
		Type:                 recordTypeA,
		Name:                 "www",
		Value:                "1.2.3.4",
		TTL:                  300,
		SmartRoutingType:     smartRoutingGeographic,
		GeolocationLatitude:  &lat,
		GeolocationLongitude: &lon,
	}

	rc, err := (&bunnydnsProvider{}).toRecordConfig(models.MustNewDomainConfig("example.com"), rec)
	if err != nil {
		t.Fatalf("toRecordConfig returned error: %v", err)
	}
	if rc.Metadata[metaSmartRoutingType] != "geographic" {
		t.Fatalf("expected metadata %s=geographic; got=%q", metaSmartRoutingType, rc.Metadata[metaSmartRoutingType])
	}
	if rc.Metadata[metaGeolocationLatitude] != "40.7128" {
		t.Fatalf("expected metadata %s=40.7128; got=%q", metaGeolocationLatitude, rc.Metadata[metaGeolocationLatitude])
	}
	if rc.Metadata[metaGeolocationLongitude] != "-74.006" {
		t.Fatalf("expected metadata %s=-74.006; got=%q", metaGeolocationLongitude, rc.Metadata[metaGeolocationLongitude])
	}
	if _, ok := rc.Metadata[metaLatencyZone]; ok {
		t.Fatalf("expected no %s metadata for geographic routing", metaLatencyZone)
	}
}

func TestToRecordConfigLatencyRouting(t *testing.T) {
	rec := &record{
		Type:             recordTypeAAAA,
		Name:             "www",
		Value:            "::1",
		TTL:              300,
		SmartRoutingType: smartRoutingLatency,
		LatencyZone:      "NY",
	}

	rc, err := (&bunnydnsProvider{}).toRecordConfig(models.MustNewDomainConfig("example.com"), rec)
	if err != nil {
		t.Fatalf("toRecordConfig returned error: %v", err)
	}
	if rc.Metadata[metaSmartRoutingType] != "latency" {
		t.Fatalf("expected metadata %s=latency; got=%q", metaSmartRoutingType, rc.Metadata[metaSmartRoutingType])
	}
	if rc.Metadata[metaLatencyZone] != "NY" {
		t.Fatalf("expected metadata %s=NY; got=%q", metaLatencyZone, rc.Metadata[metaLatencyZone])
	}
	if _, ok := rc.Metadata[metaGeolocationLatitude]; ok {
		t.Fatalf("expected no %s metadata for latency routing", metaGeolocationLatitude)
	}
}

func TestToRecordConfigNoSmartRouting(t *testing.T) {
	rec := &record{
		Type:  recordTypeA,
		Name:  "www",
		Value: "1.2.3.4",
		TTL:   300,
	}

	rc, err := (&bunnydnsProvider{}).toRecordConfig(models.MustNewDomainConfig("example.com"), rec)
	if err != nil {
		t.Fatalf("toRecordConfig returned error: %v", err)
	}
	if len(rc.Metadata) != 0 {
		t.Fatalf("expected no metadata for record without smart routing; got=%v", rc.Metadata)
	}
}

func TestParseSmartRoutingType(t *testing.T) {
	tests := []struct {
		input string
		want  smartRoutingType
		err   bool
	}{
		{"", smartRoutingNone, false},
		{"none", smartRoutingNone, false},
		{"latency", smartRoutingLatency, false},
		{"LATENCY", smartRoutingLatency, false},
		{"geographic", smartRoutingGeographic, false},
		{"geo", smartRoutingGeographic, false},
		{"GEO", smartRoutingGeographic, false},
		{"invalid", smartRoutingNone, true},
	}
	for _, tt := range tests {
		got, err := parseSmartRoutingType(tt.input)
		if tt.err {
			if err == nil {
				t.Errorf("parseSmartRoutingType(%q) expected error; got nil", tt.input)
			}
			continue
		}
		if err != nil {
			t.Errorf("parseSmartRoutingType(%q) unexpected error: %v", tt.input, err)
			continue
		}
		if got != tt.want {
			t.Errorf("parseSmartRoutingType(%q) expected %d; got %d", tt.input, tt.want, got)
		}
	}
}

func TestFromRecordConfigMonitorPing(t *testing.T) {
	dc := models.MustNewDomainConfig("example.com")
	rc := dc.MustNewRecordConfig("www", 300, "A", "1.2.3.4")
	rc.Metadata = map[string]string{metaMonitorType: "ping"}

	rec, err := fromRecordConfig(rc)
	if err != nil {
		t.Fatalf("fromRecordConfig returned error: %v", err)
	}
	if rec.MonitorType != monitorPing {
		t.Fatalf("expected MonitorType=%d; got=%d", monitorPing, rec.MonitorType)
	}
}

func TestFromRecordConfigMonitorHTTP(t *testing.T) {
	dc := models.MustNewDomainConfig("example.com")
	rc := dc.MustNewRecordConfig("www", 300, "AAAA", "::1")
	rc.Metadata = map[string]string{metaMonitorType: "http"}

	rec, err := fromRecordConfig(rc)
	if err != nil {
		t.Fatalf("fromRecordConfig returned error: %v", err)
	}
	if rec.MonitorType != monitorHTTP {
		t.Fatalf("expected MonitorType=%d; got=%d", monitorHTTP, rec.MonitorType)
	}
}

func TestFromRecordConfigMonitorCNAME(t *testing.T) {
	dc := models.MustNewDomainConfig("example.com")
	rc := dc.MustNewRecordConfig("www", 300, "CNAME", "target.example.com.")
	rc.Metadata = map[string]string{metaMonitorType: "ping"}

	rec, err := fromRecordConfig(rc)
	if err != nil {
		t.Fatalf("fromRecordConfig returned error: %v", err)
	}
	if rec.MonitorType != monitorPing {
		t.Fatalf("expected MonitorType=%d; got=%d", monitorPing, rec.MonitorType)
	}
}

func TestFromRecordConfigMonitorOnlyOnSupportedTypes(t *testing.T) {
	dc := models.MustNewDomainConfig("example.com")
	rc := dc.MustNewRecordConfig("www", 300, "TXT", "text")
	rc.Metadata = map[string]string{metaMonitorType: "ping"}

	rec, err := fromRecordConfig(rc)
	if err != nil {
		t.Fatalf("fromRecordConfig returned error: %v", err)
	}
	if rec.MonitorType != monitorNone {
		t.Fatalf("expected MonitorType=0 for TXT; got=%d", rec.MonitorType)
	}
}

func TestFromRecordConfigInvalidMonitorType(t *testing.T) {
	dc := models.MustNewDomainConfig("example.com")
	rc := dc.MustNewRecordConfig("www", 300, "A", "1.2.3.4")
	rc.Metadata = map[string]string{metaMonitorType: "invalid"}

	_, err := fromRecordConfig(rc)
	if err == nil {
		t.Fatalf("expected error for invalid monitor type")
	}
}

func TestToRecordConfigMonitorPing(t *testing.T) {
	rec := &record{
		Type:        recordTypeA,
		Name:        "www",
		Value:       "1.2.3.4",
		TTL:         300,
		MonitorType: monitorPing,
	}

	rc, err := (&bunnydnsProvider{}).toRecordConfig(models.MustNewDomainConfig("example.com"), rec)
	if err != nil {
		t.Fatalf("toRecordConfig returned error: %v", err)
	}
	if rc.Metadata[metaMonitorType] != "ping" {
		t.Fatalf("expected metadata %s=ping; got=%q", metaMonitorType, rc.Metadata[metaMonitorType])
	}
}

func TestToRecordConfigMonitorHTTP(t *testing.T) {
	rec := &record{
		Type:        recordTypeAAAA,
		Name:        "www",
		Value:       "::1",
		TTL:         300,
		MonitorType: monitorHTTP,
	}

	rc, err := (&bunnydnsProvider{}).toRecordConfig(models.MustNewDomainConfig("example.com"), rec)
	if err != nil {
		t.Fatalf("toRecordConfig returned error: %v", err)
	}
	if rc.Metadata[metaMonitorType] != "http" {
		t.Fatalf("expected metadata %s=http; got=%q", metaMonitorType, rc.Metadata[metaMonitorType])
	}
}

func TestToRecordConfigMonitorCNAME(t *testing.T) {
	rec := &record{
		Type:        recordTypeCNAME,
		Name:        "www",
		Value:       "target",
		TTL:         300,
		MonitorType: monitorPing,
	}

	rc, err := (&bunnydnsProvider{}).toRecordConfig(models.MustNewDomainConfig("example.com"), rec)
	if err != nil {
		t.Fatalf("toRecordConfig returned error: %v", err)
	}
	if rc.Metadata[metaMonitorType] != "ping" {
		t.Fatalf("expected metadata %s=ping; got=%q", metaMonitorType, rc.Metadata[metaMonitorType])
	}
}

func TestToRecordConfigNoMonitor(t *testing.T) {
	rec := &record{
		Type:  recordTypeA,
		Name:  "www",
		Value: "1.2.3.4",
		TTL:   300,
	}

	rc, err := (&bunnydnsProvider{}).toRecordConfig(models.MustNewDomainConfig("example.com"), rec)
	if err != nil {
		t.Fatalf("toRecordConfig returned error: %v", err)
	}
	if _, ok := rc.Metadata[metaMonitorType]; ok {
		t.Fatalf("expected no %s metadata for record without monitoring", metaMonitorType)
	}
}

func TestParseMonitorType(t *testing.T) {
	tests := []struct {
		input string
		want  monitorType
		err   bool
	}{
		{"", monitorNone, false},
		{"none", monitorNone, false},
		{"ping", monitorPing, false},
		{"PING", monitorPing, false},
		{"http", monitorHTTP, false},
		{"HTTP", monitorHTTP, false},
		{"monitor", monitorCustom, false},
		{"invalid", monitorNone, true},
	}
	for _, tt := range tests {
		got, err := parseMonitorType(tt.input)
		if tt.err {
			if err == nil {
				t.Errorf("parseMonitorType(%q) expected error; got nil", tt.input)
			}
			continue
		}
		if err != nil {
			t.Errorf("parseMonitorType(%q) unexpected error: %v", tt.input, err)
			continue
		}
		if got != tt.want {
			t.Errorf("parseMonitorType(%q) expected %d; got %d", tt.input, tt.want, got)
		}
	}
}

func TestRemoveApexNS(t *testing.T) {
	zone := &zone{Domain: "example.com", Nameserver1: "kiki.bunny.net", Nameserver2: "coco.bunny.net"}

	dc := models.MustNewDomainConfig("example.com")
	dc.Records = models.Records{
		dc.MustNewRecordConfig("@", 300, "NS", "kiki.bunny.net."),
		dc.MustNewRecordConfig("@", 300, "NS", "coco.bunny.net."),
		dc.MustNewRecordConfig("@", 300, "NS", "ns1.example.net."),
		dc.MustNewRecordConfig("sub", 300, "NS", "ns1.example.net."),
		dc.MustNewRecordConfig("@", 300, "A", "192.0.2.1"),
	}

	removeApexNS(dc, zone)

	if len(dc.Records) != 2 {
		t.Fatalf("expected 2 records to remain; got=%d", len(dc.Records))
	}
	for _, rc := range dc.Records {
		if rc.Type == "NS" && rc.GetLabel() == "@" {
			t.Fatalf("expected apex NS records to be removed; got=%s", rc.AsNS().Ns)
		}
	}
}
