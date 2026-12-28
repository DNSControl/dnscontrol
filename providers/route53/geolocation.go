package route53

import (
	"github.com/aws/aws-sdk-go-v2/aws"
	r53Types "github.com/aws/aws-sdk-go-v2/service/route53/types"

	"github.com/DNSControl/dnscontrol/v5/models"
	"github.com/DNSControl/dnscontrol/v5/pkg/r53meta"
)

const r53UnsupportedPolicy = "r53_unsupported_policy"

// r53RecordIdentity returns the Route 53 set identifier used to distinguish
// routed record sets sharing the same label and type.
func r53RecordIdentity(rc *models.RecordConfig) string {
	return rc.Metadata[r53meta.SetIdentifier]
}

func r53GeoLocation(record *models.RecordConfig) *r53Types.GeoLocation {
	if !r53meta.HasGeolocation(record) {
		return nil
	}
	geo := &r53Types.GeoLocation{}
	if value := record.Metadata[r53meta.GeoCountry]; value != "" {
		geo.CountryCode = aws.String(value)
	}
	if value := record.Metadata[r53meta.GeoContinent]; value != "" {
		geo.ContinentCode = aws.String(value)
	}
	if value := record.Metadata[r53meta.GeoSubdivision]; value != "" {
		geo.SubdivisionCode = aws.String(value)
	}
	return geo
}

// r53UnsupportedPolicies lists the routing features of set that DNSControl
// cannot manage. Omitted sets are still subject to normal purge rules.
func r53UnsupportedPolicies(set r53Types.ResourceRecordSet) []string {
	var unsupported []string
	add := func(condition bool, name string) {
		if condition {
			unsupported = append(unsupported, name)
		}
	}
	add(aws.ToBool(set.MultiValueAnswer), "multivalue")
	add(set.GeoProximityLocation != nil, "geoproximity")
	add(set.CidrRoutingConfig != nil, "cidr")
	add(set.Region != "", "latency")
	add(set.Failover != "", "failover")
	// A set identifier is only meaningful with a supported or recognized routing policy.
	add(set.SetIdentifier != nil && set.GeoLocation == nil && set.Weight == nil && len(unsupported) == 0, "unrecognized")
	// Only US subdivisions can be expressed (and validated) in a DNSControl config.
	if geo := set.GeoLocation; geo != nil && aws.ToString(geo.SubdivisionCode) != "" {
		add(aws.ToString(geo.CountryCode) != "US" || !r53meta.IsUSSubdivision(aws.ToString(geo.SubdivisionCode)), "subdivision")
	}
	return unsupported
}
