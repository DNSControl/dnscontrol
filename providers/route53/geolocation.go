package route53

import (
	"github.com/aws/aws-sdk-go-v2/aws"
	r53Types "github.com/aws/aws-sdk-go-v2/service/route53/types"

	"github.com/DNSControl/dnscontrol/v5/models"
	"github.com/DNSControl/dnscontrol/v5/pkg/r53meta"
)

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
