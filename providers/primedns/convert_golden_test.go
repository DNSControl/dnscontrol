package primedns

import (
	"testing"

	"github.com/DNSControl/dnscontrol/v5/models"
	"github.com/DNSControl/dnscontrol/v5/pkg/providergolden"
)

func TestToRecordConfigGolden(t *testing.T) {
	providergolden.CheckToRC(t, "toRecordConfig",
		func(dc *models.DomainConfig, native record) (models.Records, error) {
			rc, err := toRecordConfig(dc, native)
			if err != nil {
				return nil, err
			}
			return models.Records{rc}, nil
		})
}

func TestToRRsetInputGolden(t *testing.T) {
	providergolden.CheckToNative(t, "toRRsetInput",
		func(_ *models.DomainConfig, records models.Records) (rrsetInput, error) {
			return toRRsetInput(records), nil
		})
}
