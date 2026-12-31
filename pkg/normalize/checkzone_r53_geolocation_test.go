package normalize

import (
	"fmt"
	"strings"
	"testing"

	dnsv2 "codeberg.org/miekg/dns"
	"github.com/DNSControl/dnscontrol/v5/models"
	"github.com/DNSControl/dnscontrol/v5/pkg/privatetypes"
	"github.com/DNSControl/dnscontrol/v5/pkg/r53meta"
)

type geoMeta map[string]string

func geoCountry(id, country string) geoMeta {
	return geoMeta{r53meta.SetIdentifier: id, r53meta.GeoCountry: country}
}

func TestR53GeolocationAliasAtApex(t *testing.T) {
	for _, typ := range []string{"A", "CNAME"} {
		dc := lineDomain("ROUTE53")
		alias := dc.MustNewRecordConfig("@", 300, privatetypes.TypeR53ALIAS, typ, "cdn.example.com.", "false", "Z1")
		alias.Metadata = geoCountry("de", "DE")
		dc.AddRecordConfig(alias)
		errs := validateDomain(t, dc)
		if typ == "CNAME" {
			if len(errs) != 1 || !strings.Contains(errs[0].Error(), "CNAME at the zone apex") {
				t.Errorf("expected apex CNAME alias error, got %v", errs)
			}
		} else if len(errs) != 0 {
			t.Errorf("unexpected apex A alias errors: %v", errs)
		}
	}
}

func TestR53GeolocationGroups(t *testing.T) {
	dc := models.MustNewDomainConfig("example.com")
	a := func(ip string, meta geoMeta) *models.RecordConfig {
		rc := dc.MustNewRecordConfig("www", 300, dnsv2.TypeA, ip)
		rc.Metadata = meta
		return rc
	}
	alias := func(typ, target, id string) *models.RecordConfig {
		rc := dc.MustNewRecordConfig("www", 300, privatetypes.TypeR53ALIAS, typ, target, "false", "Z1")
		rc.Metadata = geoCountry(id, "DE")
		return rc
	}
	de := a("192.0.2.1", geoCountry("de", "DE"))
	plain := a("192.0.2.2", nil)
	aliasA := alias("A", "lb.example.net.", "de")
	aaaa := dc.MustNewRecordConfig("www", 300, dnsv2.TypeAAAA, "2001:db8::1")
	aaaa.Metadata = geoCountry("de", "DE")
	txt := dc.MustNewRecordConfig("www", 300, dnsv2.TypeTXT, "hello")
	continent := func(id string) geoMeta { return geoMeta{r53meta.SetIdentifier: id, r53meta.GeoContinent: "EU"} }
	state := func(id, code string) geoMeta {
		return geoMeta{r53meta.SetIdentifier: id, r53meta.GeoCountry: "US", r53meta.GeoSubdivision: code, r53meta.HealthCheckID: "hc"}
	}
	const duplicate = "duplicate geolocation"
	const mixed = "cannot mix R53 geolocation"
	for _, tc := range []struct {
		name    string
		records models.Records
		want    string
	}{
		{"multivalue", models.Records{de, a("192.0.2.2", de.Metadata)}, ""},
		{"multivalue with health check", models.Records{a("192.0.2.1", state("ca", "CA")), a("192.0.2.2", state("ca", "CA"))}, ""},
		{"distinct scopes and types", models.Records{de, aaaa, txt, a("192.0.2.2", continent("eu")), a("192.0.2.3", geoCountry("us", "US")),
			a("192.0.2.4", state("ca", "CA")), a("192.0.2.5", state("ny", "NY")), a("192.0.2.6", geoCountry("default", "*"))}, ""},
		{"duplicate continent", models.Records{a("192.0.2.1", continent("one")), a("192.0.2.2", continent("two"))}, duplicate},
		{"duplicate subdivision", models.Records{a("192.0.2.1", state("one", "CA")), a("192.0.2.2", state("two", "CA"))}, duplicate},
		{"duplicate default", models.Records{a("192.0.2.1", geoCountry("one", "*")), a("192.0.2.2", geoCountry("two", "*"))}, duplicate},
		{"plain records reported once", models.Records{plain, de, a("192.0.2.3", nil)}, mixed},
		{"distinct alias types", models.Records{aliasA, alias("AAAA", "lb.example.net.", "de")}, ""},
		{"alias and plain", models.Records{aliasA, plain}, mixed},
		{"alias and A duplicate scope", models.Records{de, alias("A", "lb.example.net.", "other")}, duplicate},
		{"alias and A same identifier", models.Records{de, aliasA}, "R53_ALIAS"},
		{"invalid scope reported once", models.Records{a("192.0.2.1", geoCountry("bad", "ZZ")), a("192.0.2.2", geoCountry("bad", "ZZ"))}, "country code"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			errs := checkR53GeolocationGroupConsistency(tc.records)
			if tc.want == "" && len(errs) == 0 {
				return
			}
			if tc.want == "" || len(errs) != 1 || !strings.Contains(errs[0].Error(), tc.want) {
				t.Fatalf("errors = %v, want %q", errs, tc.want)
			}
		})
	}
}

// Exercise the full pipeline, including provider auditing. Each violation must
// be reported once, against the offending record rather than the first in a set.
func TestR53GeolocationValidation(t *testing.T) {
	const (
		country   = r53meta.GeoCountry
		continent = r53meta.GeoContinent
		id        = r53meta.SetIdentifier
	)
	de := geoCountry("de", "DE")
	hc := func(value string) geoMeta { return geoMeta{id: "de", country: "DE", r53meta.HealthCheckID: value} }
	for _, tc := range []struct {
		name    string
		records []geoMeta
		want    string
	}{
		{"missing identifier", []geoMeta{{country: "DE"}}, "requires r53_set_identifier"},
		{"empty identifier", []geoMeta{geoCountry("", "DE")}, "requires r53_set_identifier"},
		{"empty country", []geoMeta{{country: ""}}, "r53_geo_country must not be empty"},
		{"empty country with identifier", []geoMeta{geoCountry("de", "")}, "r53_geo_country must not be empty"},
		{"invalid country", []geoMeta{geoCountry("bad", "ZZ")}, "country code"},
		{"128 bytes", []geoMeta{geoCountry(strings.Repeat("ä", 64), "DE")}, ""},
		{"129 bytes", []geoMeta{geoCountry(strings.Repeat("ä", 64)+"a", "DE")}, "128 bytes"},
		{"weight and location", []geoMeta{{id: "eu", continent: "EU", r53meta.Weight: "50"}}, "cannot combine r53_weight and geolocation metadata"},
		{"inconsistent scope", []geoMeta{de, geoCountry("de", "FR")}, "inconsistent geolocation metadata"},
		{"inconsistent health checks", []geoMeta{hc("one"), hc("two")}, "inconsistent health check IDs"},
		{"duplicate country", []geoMeta{de, geoCountry("other", "DE")}, "duplicate geolocation"},
		{"mixed weighted", []geoMeta{de, {id: "weighted", r53meta.Weight: "50"}}, "cannot mix R53 geolocation"},
	} {
		for _, provider := range []string{"ROUTE53", "-"} {
			t.Run(tc.name+"/"+provider, func(t *testing.T) {
				dc := lineDomain(provider)
				for i, meta := range tc.records {
					rc := dc.MustNewRecordConfig("www", 300, dnsv2.TypeA, fmt.Sprintf("192.0.2.%d", i+1))
					rc.Metadata = meta
					rc.FilePos = fmt.Sprintf("dnsconfig.js:%d:5", i+1)
					dc.AddRecordConfig(rc)
				}
				errs := validateDomain(t, dc)
				if tc.want == "" && len(errs) == 0 {
					return
				}
				pos := dc.Records[len(dc.Records)-1].FilePos + ": "
				if tc.want == "" || len(errs) != 1 || IsWarning(errs[0]) || !strings.HasPrefix(errs[0].Error(), pos) || !strings.Contains(errs[0].Error(), tc.want) {
					t.Fatalf("errors = %v, want %q at %s", errs, tc.want, pos)
				}
			})
		}
	}
}

func TestR53GeolocationProviderConflicts(t *testing.T) {
	dc := lineDomain("ROUTE53")
	emptyWeight := dc.MustNewRecordConfig("www", 300, dnsv2.TypeA, "192.0.2.1")
	emptyWeight.Metadata[r53meta.Weight] = ""
	alias := func(target string) *models.RecordConfig {
		return dc.MustNewRecordConfig("www", 300, privatetypes.TypeR53ALIAS, "A", target, "false", "Z1")
	}
	cname := func(target string) *models.RecordConfig {
		return dc.MustNewRecordConfig("www", 300, dnsv2.TypeCNAME, target)
	}
	for _, tc := range []struct {
		name    string
		records models.Records
		want    string
	}{
		{"empty weight", models.Records{emptyWeight}, "r53_weight must not be empty"},
		{"alias", models.Records{alias("one.example.net."), alias("two.example.net.")}, "R53_ALIAS"},
		{"CNAME", models.Records{cname("one.example.net."), cname("two.example.net.")}, "multiple CNAMEs"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			zone := lineDomain("ROUTE53")
			for _, rc := range tc.records {
				rc.Metadata[r53meta.SetIdentifier] = "de"
				rc.Metadata[r53meta.GeoCountry] = "DE"
				zone.AddRecordConfig(rc)
			}
			if errs := validateDomain(t, zone); len(errs) != 1 || IsWarning(errs[0]) || !strings.Contains(errs[0].Error(), tc.want) {
				t.Fatalf("errors = %v, want %q", errs, tc.want)
			}
		})
	}
}

func TestInvalidR53Geolocation(t *testing.T) {
	const (
		country     = r53meta.GeoCountry
		continent   = r53meta.GeoContinent
		subdivision = r53meta.GeoSubdivision
	)
	for _, tc := range []struct {
		name string
		meta geoMeta
		want string
	}{
		{"unknown continent", geoMeta{continent: "XX"}, "continent code"},
		{"unknown country", geoMeta{country: "ZZ"}, "country code"},
		{"UK is not ISO", geoMeta{country: "UK"}, "country code"},
		{"lowercase country", geoMeta{country: "de"}, "country code"},
		{"unknown US subdivision", geoMeta{country: "US", subdivision: "ZZ"}, "US subdivision"},
		{"Canadian province is not supported", geoMeta{country: "US", subdivision: "ON"}, "US subdivision"},
		{"subdivision of another country", geoMeta{country: "DE", subdivision: "CA"}, "US subdivision"},
		{"subdivision of the default", geoMeta{country: "*", subdivision: "CA"}, "default country"},
		{"continent with country", geoMeta{continent: "EU", country: "DE"}, "cannot be combined"},
		{"continent with subdivision", geoMeta{continent: "EU", subdivision: "CA"}, "cannot be combined"},
		{"subdivision without country", geoMeta{subdivision: "CA"}, "r53_geo_country is required"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.meta[r53meta.SetIdentifier] = "x"
			dc := models.MustNewDomainConfig("example.com")
			rc := dc.MustNewRecordConfig("www", 300, dnsv2.TypeA, "192.0.2.1")
			rc.Metadata = tc.meta
			rc.FilePos = "dnsconfig.js:12:4"
			errs := checkR53GeolocationGroupConsistency(models.Records{rc})
			if len(errs) != 1 || !strings.HasPrefix(errs[0].Error(), rc.FilePos+": ") || !strings.Contains(errs[0].Error(), tc.want) {
				t.Fatalf("errors = %v, want %q with file position", errs, tc.want)
			}
		})
	}
}

func TestEmptyR53Geolocation(t *testing.T) {
	dc := models.MustNewDomainConfig("example.com")
	rc := dc.MustNewRecordConfig("www", 300, dnsv2.TypeA, "192.0.2.1")
	rc.Metadata = geoCountry("", "")
	rc.FilePos = "dnsconfig.js:15:2"
	errs := checkR53GeolocationGroupConsistency(models.Records{rc})
	if len(errs) != 2 {
		t.Fatalf("want two errors, got %v", errs)
	}
	for _, key := range []string{r53meta.SetIdentifier, r53meta.GeoCountry} {
		if !strings.Contains(fmt.Sprint(errs), rc.FilePos+": "+key+" must not be empty") {
			t.Errorf("missing error for %s: %v", key, errs)
		}
	}
}

func TestCheckR53GeolocationGroupConsistency_allowed_effective_types(t *testing.T) {
	dc := models.MustNewDomainConfig("example.com")
	allowed := []struct {
		name string
		rec  *models.RecordConfig
	}{
		{"A", dc.MustNewRecordConfig("www", 300, dnsv2.TypeA, "192.0.2.1")},
		{"AAAA", dc.MustNewRecordConfig("www", 300, dnsv2.TypeAAAA, "2001:db8::1")},
		{"CAA", dc.MustNewRecordConfig("www", 300, dnsv2.TypeCAA, uint8(0), "issue", "letsencrypt.org")},
		{"CNAME", dc.MustNewRecordConfig("www", 300, dnsv2.TypeCNAME, "target.example.net.")},
		{"MX", dc.MustNewRecordConfig("www", 300, dnsv2.TypeMX, uint16(10), "mail.example.net.")},
		{"NAPTR", dc.MustNewRecordConfigParse("www", 300, dnsv2.TypeNAPTR, `100 10 "u" "E2U+sip" "!^.*$!sip:info@example.com!" .`)},
		{"PTR", dc.MustNewRecordConfig("www", 300, dnsv2.TypePTR, "host.example.net.")},
		{"SRV", dc.MustNewRecordConfig("_sip._tcp", 300, dnsv2.TypeSRV, uint16(10), uint16(5), uint16(5060), "sip.example.net.")},
		{"TXT", dc.MustNewRecordConfig("www", 300, dnsv2.TypeTXT, "hello")},
		{"TLSA", dc.MustNewRecordConfigParse("_443._tcp", 300, dnsv2.TypeTLSA, "3 1 1 0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef")},
		{"SSHFP", dc.MustNewRecordConfigParse("www", 300, dnsv2.TypeSSHFP, "1 1 0123456789abcdef0123456789abcdef01234567")},
		{"SVCB", dc.MustNewRecordConfigParse("www", 300, dnsv2.TypeSVCB, `1 svc.example.net. alpn="h2"`)},
		{"HTTPS", dc.MustNewRecordConfigParse("www", 300, dnsv2.TypeHTTPS, `1 svc.example.net. alpn="h2"`)},
		{"R53_ALIAS_A", dc.MustNewRecordConfig("www", 300, privatetypes.TypeR53ALIAS, "A", "lb.example.net.", "false", "Z1")},
		{"R53_ALIAS_CNAME", dc.MustNewRecordConfig("www", 300, privatetypes.TypeR53ALIAS, "CNAME", "lb.example.net.", "false", "Z1")},
	}
	for _, tc := range allowed {
		t.Run(tc.name, func(t *testing.T) {
			tc.rec.Metadata = map[string]string{r53meta.SetIdentifier: "allowed", r53meta.GeoCountry: "DE"}
			if errs := checkR53GeolocationGroupConsistency(models.Records{tc.rec}); len(errs) != 0 {
				t.Fatalf("supported %s geolocation errors = %v", tc.name, errs)
			}
		})
	}
	// SPF is in the allowlist even though DNSControl normally maps it to TXT.
	if !r53RoutedRecordTypes["SPF"] {
		t.Error("SPF must be in r53RoutedRecordTypes")
	}

	rejected := []struct {
		name string
		rec  *models.RecordConfig
	}{
		{"nil alias", &models.RecordConfig{Type: "R53_ALIAS"}},
		{"NS", dc.MustNewRecordConfig("sub", 300, dnsv2.TypeNS, "ns1.example.net.")},
		{"SOA", dc.MustNewRecordConfigParse("@", 300, dnsv2.TypeSOA, "ns1.example.net. hostmaster.example.net. 1 7200 900 1209600 86400")},
		{"DS", dc.MustNewRecordConfigParse("sub", 300, dnsv2.TypeDS, "12345 13 2 0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef")},
	}
	for _, tc := range rejected {
		t.Run(tc.name+" rejected", func(t *testing.T) {
			tc.rec.FilePos = "dnsconfig.js:99:1"
			tc.rec.Metadata = map[string]string{r53meta.SetIdentifier: "unsupported", r53meta.GeoCountry: "DE"}
			errs := checkR53GeolocationGroupConsistency(models.Records{tc.rec})
			if len(errs) != 1 || !strings.Contains(errs[0].Error(), "not supported") {
				t.Fatalf("unsupported %s geolocation errors = %v", tc.name, errs)
			}
			if !strings.HasPrefix(errs[0].Error(), "dnsconfig.js:99:1: ") {
				t.Errorf("error %q missing FilePos prefix", errs[0].Error())
			}
		})
	}
}
