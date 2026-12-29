// Package r53meta provides shared Amazon Route 53 routing-policy metadata keys,
// record helpers, and AWS geolocation location allowlists.
package r53meta

import (
	"strings"

	"github.com/DNSControl/dnscontrol/v5/models"
)

// Route 53 routing-policy metadata keys stored on RecordConfig.Metadata.
const (
	SetIdentifier  = "r53_set_identifier"
	Weight         = "r53_weight"
	HealthCheckID  = "r53_health_check_id"
	GeoCountry     = "r53_geo_country"
	GeoContinent   = "r53_geo_continent"
	GeoSubdivision = "r53_geo_subdivision"
)

var continents = map[string]bool{
	"AF": true, "AN": true, "AS": true, "EU": true, "NA": true, "OC": true, "SA": true,
}

// Route 53's geolocation countries are not the same as the set accepted by
// language.ParseRegion. Keep this list aligned with AWS's published locations.
// https://docs.aws.amazon.com/Route53/latest/APIReference/API_ListGeoLocations.html
var countries = func() map[string]bool {
	m := map[string]bool{}
	for country := range strings.FieldsSeq(`
		AO BF BI BJ BW CD CF CG CI CM CV DJ DZ EG ER ET GA GH GM GN GQ GW KE KM LR LS LY MA MG ML MR MU MW MZ NA NE NG RE RW SC SD SH SL SN SO SS ST SZ TD TG TN TZ UG YT ZA ZM ZW
		AQ GS TF
		AE AF AM AZ BD BH BN BT CC CN GE HK ID IL IN IO IQ IR JO JP KG KH KP KR KW KZ LA LB LK MM MN MO MV MY NP OM PH PK PS QA SA SG SY TH TJ TM TW UZ VN YE
		AD AL AT AX BA BE BG BY CH CY CZ DE DK EE ES FI FO FR GB GG GI GR HR HU IE IM IS IT JE LI LT LU LV MC MD ME MK MT NL NO PL PT RO RS RU SE SI SJ SK SM TR UA VA XK
		AG AI AW BB BL BM BQ BS BZ CA CR CU CW DM DO GD GL GP GT HN HT JM KN KY LC MF MQ MS MX NI PA PM PR SV SX TC TT US VC VG VI
		AS AU CK FJ FM GU KI MH MP NC NF NR NU NZ PF PG PN PW SB TK TL TO TV UM VU WF WS
		AR BO BR CL CO EC FK GF GY PE PY SR UY VE
	`) {
		m[country] = true
	}
	return m
}()

var usSubdivisions = map[string]bool{
	"AL": true, "AK": true, "AZ": true, "AR": true, "CA": true, "CO": true,
	"CT": true, "DE": true, "DC": true, "FL": true, "GA": true, "HI": true,
	"ID": true, "IL": true, "IN": true, "IA": true, "KS": true, "KY": true,
	"LA": true, "ME": true, "MD": true, "MA": true, "MI": true, "MN": true,
	"MS": true, "MO": true, "MT": true, "NE": true, "NV": true, "NH": true,
	"NJ": true, "NM": true, "NY": true, "NC": true, "ND": true, "OH": true,
	"OK": true, "OR": true, "PA": true, "RI": true, "SC": true, "SD": true,
	"TN": true, "TX": true, "UT": true, "VT": true, "VA": true, "WA": true,
	"WV": true, "WI": true, "WY": true,
}

// HasGeolocation reports whether rc has any non-empty Route 53 geolocation metadata.
func HasGeolocation(rc *models.RecordConfig) bool {
	return rc.Metadata[GeoCountry] != "" ||
		rc.Metadata[GeoContinent] != "" ||
		rc.Metadata[GeoSubdivision] != ""
}

// HasGeolocationKey reports whether rc.Metadata contains any Route 53
// geolocation key, even if its value is empty.
func HasGeolocationKey(rc *models.RecordConfig) bool {
	for _, key := range []string{GeoCountry, GeoContinent, GeoSubdivision} {
		if _, present := rc.Metadata[key]; present {
			return true
		}
	}
	return false
}

// HasWeight reports whether rc has a non-empty Route 53 weight value.
func HasWeight(rc *models.RecordConfig) bool {
	return rc.Metadata[Weight] != ""
}

// EffectiveType returns the underlying DNS record type for Route 53
// routing: for R53_ALIAS records with RDATA it returns AliasType, otherwise rc.Type.
func EffectiveType(rc *models.RecordConfig) string {
	if rc.Type == "R53_ALIAS" && rc.GetRDATA() != nil {
		return rc.AsR53ALIAS().AliasType
	}
	return rc.Type
}

// GeolocationScope returns a canonical string identifying rc's Route 53
// geolocation scope ("continent:...", "subdivision:...", "default",
// "country:...", or "").
func GeolocationScope(rc *models.RecordConfig) string {
	if continent := rc.Metadata[GeoContinent]; continent != "" {
		return "continent:" + continent
	}
	if subdivision := rc.Metadata[GeoSubdivision]; subdivision != "" {
		return "subdivision:" + rc.Metadata[GeoCountry] + "-" + subdivision
	}
	if country := rc.Metadata[GeoCountry]; country != "" {
		if country == "*" {
			return "default"
		}
		return "country:" + country
	}
	return ""
}

// IsContinent reports whether code is a Route 53-supported uppercase continent code.
func IsContinent(code string) bool {
	return continents[code]
}

// IsCountry reports whether code is a Route 53-supported uppercase country code.
func IsCountry(code string) bool {
	return countries[code]
}

// IsUSSubdivision reports whether code is a Route 53-supported US state or DC subdivision code.
func IsUSSubdivision(code string) bool {
	return usSubdivisions[code]
}
