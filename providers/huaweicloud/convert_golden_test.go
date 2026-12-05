package huaweicloud

import (
	"testing"

	"github.com/DNSControl/dnscontrol/v5/models"
	"github.com/DNSControl/dnscontrol/v5/pkg/providergolden"
	"github.com/huaweicloud/huaweicloud-sdk-go-v3/services/dns/v2/model"
)

func TestNativeToRecordsGolden(t *testing.T) {
	providergolden.CheckToRC(t, "nativeToRecords",
		func(dc *models.DomainConfig, native model.ShowRecordSetByZoneResp) (models.Records, error) {
			return nativeToRecords(&native, dc)
		})
}

func TestRecordsToNativeGolden(t *testing.T) {
	providergolden.CheckToNative(t, "recordsToNative",
		func(_ *models.DomainConfig, records models.Records) (*model.ShowRecordSetByZoneResp, error) {
			return recordsToNative(records, records[0].Key())
		})
}
