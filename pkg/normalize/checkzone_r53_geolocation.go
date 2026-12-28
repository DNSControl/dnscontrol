package normalize

import (
	"errors"

	"github.com/DNSControl/dnscontrol/v5/models"
	"github.com/DNSControl/dnscontrol/v5/pkg/r53meta"
)

// r53RoutedRecordTypes lists the DNS record types that Route 53 supports for
// geolocation routing.
var r53RoutedRecordTypes = map[string]bool{
	"A": true, "AAAA": true, "CAA": true, "CNAME": true, "MX": true, "NAPTR": true,
	"PTR": true, "SPF": true, "SRV": true, "TXT": true, "TLSA": true, "SSHFP": true,
	"SVCB": true, "HTTPS": true,
}

func validateR53Geolocation(record *models.RecordConfig) error {
	country := record.Metadata[r53meta.GeoCountry]
	continent := record.Metadata[r53meta.GeoContinent]
	subdivision := record.Metadata[r53meta.GeoSubdivision]
	if continent != "" {
		if country != "" || subdivision != "" {
			return errors.New("r53_geo_continent cannot be combined with country or subdivision")
		}
		if !r53meta.IsContinent(continent) {
			return errors.New("r53_geo_continent must be a supported uppercase continent code")
		}
		return nil
	}
	if country == "" {
		return errors.New("r53_geo_country is required unless r53_geo_continent is set")
	}
	if country == "*" {
		if subdivision != "" {
			return errors.New("the default country cannot have a subdivision")
		}
		return nil
	}
	if !r53meta.IsCountry(country) {
		return errors.New("r53_geo_country must be a Route53-supported uppercase country code")
	}
	if subdivision != "" && (country != "US" || !r53meta.IsUSSubdivision(subdivision)) {
		return errors.New("r53_geo_subdivision must be a supported US subdivision")
	}
	return nil
}

// checkR53GeolocationGroupConsistency checks individual locations, then enforces
// one scope and health check per set and one set per location at each name/type.
func checkR53GeolocationGroupConsistency(records models.Records) (errs []error) {
	type nameTypeKey struct {
		labelFQDN, effectiveType string
	}
	type groupKey struct {
		nameTypeKey
		setID string
	}
	type groupMeta struct {
		scope       string
		healthCheck string
		isAlias     bool
	}
	type scopeKey struct {
		nameTypeKey
		scope string
	}
	type invalidGeoKey struct {
		groupKey
		continent   string
		country     string
		subdivision string
	}

	groups := map[groupKey]groupMeta{}
	scopes := map[scopeKey]string{}
	geoNameTypes := map[nameTypeKey]bool{}
	invalidGeos := map[invalidGeoKey]bool{}

	for _, rc := range records {
		if !r53meta.HasGeolocationKey(rc) {
			continue
		}
		labelFQDN := rc.GetLabelFQDN()
		hasGeo := r53meta.HasGeolocation(rc)
		for _, key := range []string{r53meta.SetIdentifier, r53meta.GeoCountry, r53meta.GeoContinent, r53meta.GeoSubdivision} {
			if key == r53meta.SetIdentifier && hasGeo {
				continue // A missing or empty identifier is reported below.
			}
			if val, present := rc.Metadata[key]; present && val == "" {
				errs = append(errs, recordErrorf(rc, "%s must not be empty on %s %s", key, rc.Type, labelFQDN))
			}
		}
		if !hasGeo {
			continue
		}
		effType := r53meta.EffectiveType(rc)
		if rc.Type == "R53_ALIAS" && effType == "CNAME" && rc.GetLabel() == "@" {
			errs = append(errs, recordErrorf(rc, "cannot create R53_ALIAS of type CNAME at the zone apex %s", labelFQDN))
			continue
		}
		if r53meta.HasWeight(rc) {
			errs = append(errs, recordErrorf(rc, "R53 geolocation record at %s %s cannot combine r53_weight and geolocation metadata", effType, labelFQDN))
			continue
		}

		sid := rc.Metadata[r53meta.SetIdentifier]
		if sid == "" {
			errs = append(errs, recordErrorf(rc, "R53 geolocation record at %s %s requires r53_set_identifier", effType, labelFQDN))
			continue
		}
		if len(sid) > 128 {
			errs = append(errs, recordErrorf(rc, "r53_set_identifier must be 128 bytes or fewer on %s %s", rc.Type, labelFQDN))
		}

		if !r53RoutedRecordTypes[effType] {
			errs = append(errs, recordErrorf(rc, "Route53 geolocation is not supported on type %s at %s", effType, labelFQDN))
			continue
		}

		nt := nameTypeKey{labelFQDN, effType}
		geoNameTypes[nt] = true
		gKey := groupKey{nt, sid}
		if err := validateR53Geolocation(rc); err != nil {
			// Report identical invalid metadata only once per multi-value set.
			key := invalidGeoKey{gKey, rc.Metadata[r53meta.GeoContinent], rc.Metadata[r53meta.GeoCountry], rc.Metadata[r53meta.GeoSubdivision]}
			if !invalidGeos[key] {
				errs = append(errs, recordErrorf(rc, "invalid Route53 geolocation on %s %s: %v", rc.Type, labelFQDN, err))
				invalidGeos[key] = true
			}
			continue
		}

		scope := r53meta.GeolocationScope(rc)
		hc := rc.Metadata[r53meta.HealthCheckID]

		if existing, ok := groups[gKey]; ok {
			if effType != "CNAME" && (existing.isAlias || rc.Type == "R53_ALIAS") {
				errs = append(errs, recordErrorf(rc, "R53 geolocation group %q at %s %s cannot have multiple records when using R53_ALIAS", sid, effType, labelFQDN))
				continue
			}
			if existing.scope != scope {
				errs = append(errs, recordErrorf(rc, "R53 geolocation group %q at %s %s has inconsistent geolocation metadata (%s vs %s)", sid, effType, labelFQDN, existing.scope, scope))
			}
			if existing.healthCheck != hc {
				errs = append(errs, recordErrorf(rc, "R53 geolocation group %q at %s %s has inconsistent health check IDs (%s vs %s)", sid, effType, labelFQDN, existing.healthCheck, hc))
			}
			continue
		}
		groups[gKey] = groupMeta{scope: scope, healthCheck: hc, isAlias: rc.Type == "R53_ALIAS"}

		sKey := scopeKey{nt, scope}
		if existingSID, ok := scopes[sKey]; ok {
			errs = append(errs, recordErrorf(rc, "R53 geolocation groups %q and %q at %s %s share duplicate geolocation %s", existingSID, sid, effType, labelFQDN, scope))
		} else {
			scopes[sKey] = sid
		}
	}

	if len(geoNameTypes) == 0 {
		return errs
	}

	for _, rc := range records {
		if r53meta.HasGeolocationKey(rc) {
			continue
		}
		nt := nameTypeKey{labelFQDN: rc.GetLabelFQDN(), effectiveType: r53meta.EffectiveType(rc)}
		if !geoNameTypes[nt] {
			continue
		}
		delete(geoNameTypes, nt) // Report mixing once per name/type.
		errs = append(errs, recordErrorf(rc, "cannot mix R53 geolocation and non-geolocated records at %s %s", nt.effectiveType, nt.labelFQDN))
	}

	return errs
}
