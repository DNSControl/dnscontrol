package huaweicloud

import (
	"testing"

	"github.com/DNSControl/dnscontrol/v5/models"
	"github.com/huaweicloud/huaweicloud-sdk-go-v3/services/dns/v2/model"
)

func TestNativeToRecords(t *testing.T) {
	dc, err := models.NewDomainConfig("example.com")
	if err != nil {
		t.Fatal(err)
	}
	name, rtype, ttl := "www.example.com.", "A", int32(300)
	values := []string{"192.0.2.1", "192.0.2.2"}
	records, err := nativeToRecords(&model.ShowRecordSetByZoneResp{
		Name: &name, Type: &rtype, Ttl: &ttl, Records: &values,
	}, dc)
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 2 {
		t.Fatalf("got %d records, want 2", len(records))
	}
	for i, want := range values {
		if got := records[i].GetRDATA().String(); got != want {
			t.Errorf("record %d target = %q, want %q", i, got, want)
		}
	}
}

func TestConvertHuaweiMetadata(t *testing.T) {
	dc, err := models.NewDomainConfig("example.com")
	if err != nil {
		t.Fatal(err)
	}
	name, rtype, ttl := "www.example.com.", "A", int32(300)
	line, weight, desc := "Dianxin", int32(42), "custom-key"
	values := []string{"192.0.2.1"}

	records, err := nativeToRecords(&model.ShowRecordSetByZoneResp{
		Name:        &name,
		Type:        &rtype,
		Ttl:         &ttl,
		Records:     &values,
		Line:        &line,
		Weight:      &weight,
		Description: &desc,
	}, dc)
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 1 {
		t.Fatalf("got %d records, want 1", len(records))
	}
	if got := records[0].Metadata[metaLine]; got != line {
		t.Errorf("metaLine = %q, want %q", got, line)
	}
	if got := records[0].Metadata[metaWeight]; got != "42" {
		t.Errorf("metaWeight = %q, want %q", got, "42")
	}
	if got := records[0].Metadata[metaKey]; got != desc {
		t.Errorf("metaKey = %q, want %q", got, desc)
	}

	native, err := recordsToNative(records, records[0].Key())
	if err != nil {
		t.Fatal(err)
	}
	if native.Line == nil || *native.Line != line {
		t.Errorf("native.Line = %v, want %q", native.Line, line)
	}
	if native.Weight == nil || *native.Weight != weight {
		t.Errorf("native.Weight = %v, want %d", native.Weight, weight)
	}
	if native.Description == nil || *native.Description != desc {
		t.Errorf("native.Description = %v, want %q", native.Description, desc)
	}
}
