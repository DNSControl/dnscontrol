package noderings

import (
	"testing"

	"github.com/DNSControl/dnscontrol/v5/models"
	"github.com/DNSControl/dnscontrol/v5/pkg/providergolden"
)

func TestToRCGolden(t *testing.T) {
	providergolden.CheckToRC(t, "toRC",
		func(dc *models.DomainConfig, native rrset) (models.Records, error) {
			return toRC(dc, native)
		})
}

func TestToNativeGolden(t *testing.T) {
	providergolden.CheckToNative(t, "toNative",
		func(_ *models.DomainConfig, records models.Records) (rrset, error) {
			return toNative(records), nil
		})
}
