package bind

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	dnsv2 "codeberg.org/miekg/dns"
	"github.com/DNSControl/dnscontrol/v5/models"
	"github.com/DNSControl/dnscontrol/v5/pkg/bindserial"
	"github.com/DNSControl/dnscontrol/v5/pkg/normalize"
	"github.com/DNSControl/dnscontrol/v5/pkg/providers"
)

func makeSOAForTest(t *testing.T, serial uint32) *models.RecordConfig {
	t.Helper()
	dc := &models.DomainConfig{Name: "example.com"}
	rc, err := dc.NewRecordConfig(
		"@", 3600, dnsv2.TypeSOA,
		"ns.example.com.", "hostmaster.example.com.",
		serial, uint32(3600), uint32(600), uint32(604800), uint32(1440),
	)
	if err != nil {
		t.Fatal(err)
	}
	return rc
}

// Test_updateSerialNumber verifies that the new SOA serial is based on the
// serial already published in the existing zone, not on the (default) desired
// SOA. See https://github.com/DNSControl/dnscontrol/issues/4840.
func Test_updateSerialNumber(t *testing.T) {
	day, _ := time.Parse("20060102", "20260901")
	nowFunc = func() time.Time { return day }
	defer func() { nowFunc = time.Now }()

	tests := []struct {
		name       string
		desired    uint32 // serial on the desired SOA (AddSoaIfMissing produces 1)
		existing   uint32 // serial on the existing/on-disk SOA (0 == no SOA on disk)
		forced     uint32
		wantSerial uint32
	}{
		// First push, nothing on disk: use today's default.
		{name: "fresh zone", desired: 1, existing: 0, forced: 0, wantSerial: 2026090100},
		// #4840: same-day re-push must advance past the on-disk serial rather
		// than regenerate YYYYMMDD00 from the default desired serial.
		{name: "same-day increment", desired: 1, existing: 2026090100, forced: 0, wantSerial: 2026090101},
		{name: "same-day increment again", desired: 1, existing: 2026090101, forced: 0, wantSerial: 2026090102},
		// On-disk serial from an earlier day: jump to today's default.
		{name: "advance to today", desired: 1, existing: 2026083100, forced: 0, wantSerial: 2026090100},
		// A forced serial (--bindserial) wins regardless of on-disk value.
		{name: "forced serial", desired: 1, existing: 2026090100, forced: 2026, wantSerial: 2026},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			desiredSOA := makeSOAForTest(t, tc.desired)
			desired := models.Records{desiredSOA}
			var existing models.Records
			if tc.existing != 0 {
				existing = models.Records{makeSOAForTest(t, tc.existing)}
			}

			updateSerialNumber(desired, existing, tc.forced)

			if got := desiredSOA.AsSOA().Serial; got != tc.wantSerial {
				t.Errorf("serial = %d; want %d", got, tc.wantSerial)
			}
		})
	}
}

// Test_forcedSerialInZonefile verifies that --bindserial writes the value
// it is given: SOA serials are unsigned 32-bit numbers (RFC 1035 3.3.13).
func Test_forcedSerialInZonefile(t *testing.T) {
	defer func() { bindserial.ForcedValue = 0 }()

	bindserial.ForcedValue = 65536
	if got := zonefileSerial(t); got != "65536" {
		t.Errorf("--bindserial 65536 wrote serial %s", got)
	}
	bindserial.ForcedValue = 2026121301
	if got := zonefileSerial(t); got != "2026121301" {
		t.Errorf("--bindserial 2026121301 wrote serial %s", got)
	}
}

// zonefileSerial pushes a one-record zone and returns the serial in the
// SOA record of the zonefile that BIND writes.
func zonefileSerial(t *testing.T) string {
	t.Helper()
	directory := t.TempDir()
	p, err := providers.CreateDNSProvider("BIND", map[string]string{"directory": directory}, nil)
	if err != nil {
		t.Fatal(err)
	}
	dc := models.MustNewDomainConfig("example.com")
	dc.RegistrarName = "NONE"
	dc.DNSProviderInstances = []*models.DNSProviderInstance{{Name: "bind", ProviderType: "BIND"}}
	dc.AddRecordConfig(dc.MustNewRecordConfigParse("@", 300, "A", "192.0.2.1"))
	if errs := normalize.ValidateAndNormalizeConfig(&models.DNSConfig{Domains: []*models.DomainConfig{dc}}); len(errs) != 0 {
		t.Fatal(errs)
	}
	corrections, _, err := p.GetZoneRecordsCorrections(dc, nil)
	if err != nil || len(corrections) != 1 {
		t.Fatalf("corrections=%v error=%v", corrections, err)
	}
	if err := corrections[0].F(); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(filepath.Join(directory, "example.com.zone"))
	if err != nil {
		t.Fatal(err)
	}
	for line := range strings.SplitSeq(string(content), "\n") {
		fields := strings.Fields(line)
		for i, f := range fields {
			if f == "SOA" && len(fields) > i+3 {
				return fields[i+3]
			}
		}
	}
	t.Fatalf("no SOA record in zonefile:\n%s", content)
	return ""
}
