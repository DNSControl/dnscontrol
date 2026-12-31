package timeweb

import (
	"testing"

	"github.com/DNSControl/dnscontrol/v5/models"
	"github.com/DNSControl/dnscontrol/v5/pkg/providergolden"
)

func TestToRecordConfigGolden(t *testing.T) {
	providergolden.CheckToRC(t, "toRecordConfig",
		func(dc *models.DomainConfig, native listedRecord) (models.Records, error) {
			rc, err := toRecordConfig(dc, native.Record, native.Subdomain)
			return models.Records{rc}, err
		})
}

func TestToRequestGolden(t *testing.T) {
	providergolden.CheckToNative(t, "toRequest",
		func(_ *models.DomainConfig, records models.Records) (placedRequest, error) {
			req, sub, err := toRequest(records[0])
			return placedRequest{Request: req, Subdomain: sub}, err
		})
}
