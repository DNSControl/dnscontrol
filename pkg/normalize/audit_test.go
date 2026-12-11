package normalize

import (
	"errors"
	"testing"

	"github.com/DNSControl/dnscontrol/v5/models"
	"github.com/DNSControl/dnscontrol/v5/pkg/providers"
	"github.com/DNSControl/dnscontrol/v5/pkg/rejectif"
)

// rejectifAuditor rejects TXT records that contain a backtick, the way a
// real provider does: with a rejectif.Auditor.
type rejectifAuditor struct{ validationProvider }

func (*rejectifAuditor) AuditRecords(records models.Records) []error {
	a := rejectif.Auditor{}
	a.Add("TXT", rejectif.TxtHasBackticks)
	return a.Audit(records)
}

// plainAuditor rejects everything without saying which record is at fault.
type plainAuditor struct{ validationProvider }

func (*plainAuditor) AuditRecords(models.Records) []error {
	return []error{errors.New("zone rejected")}
}

func init() {
	providers.Register[*rejectifAuditor]("AUDIT_REJECTIF", providers.Definition{FriendlyName: "Rejectif auditor", SupportedTypes: []string{"*"}})
	providers.Register[*plainAuditor]("AUDIT_PLAIN", providers.Definition{FriendlyName: "Plain auditor", SupportedTypes: []string{"*"}})
}

func auditDomain(providerType string) (dc *models.DomainConfig, bad *models.RecordConfig) {
	dc = models.MustNewDomainConfig("example.com")
	dc.DNSProviderInstances = []*models.DNSProviderInstance{{Name: "p", ProviderType: providerType}}
	good := dc.MustNewRecordConfig("good", 300, "TXT", "fine")
	good.FilePos = "dnsconfig.js:3:5"
	bad = dc.MustNewRecordConfig("bad", 300, "TXT", "has a ` backtick")
	bad.FilePos = "dnsconfig.js:4:5"
	dc.AddRecordConfig(good)
	dc.AddRecordConfig(bad)
	return dc, bad
}

// A provider's rejection names the record and where it was defined.
func TestAuditRecordsIdentifiesRecord(t *testing.T) {
	dc, bad := auditDomain("AUDIT_REJECTIF")

	errs := auditRecords(dc)
	if len(errs) != 1 {
		t.Fatalf("got %d errors, want 1: %v", len(errs), errs)
	}
	want := "dnsconfig.js:4:5: AUDIT_REJECTIF rejects domain example.com: TXT bad.example.com: txtstring contains backtick"
	if got := errs[0].Error(); got != want {
		t.Errorf("Error() = %q\n           want %q", got, want)
	}
	var ve *ValidationError
	if !errors.As(errs[0], &ve) || ve.Rec != bad {
		t.Errorf("got %#v, want a ValidationError for the rejected record", errs[0])
	}
	if IsWarning(errs[0]) {
		t.Errorf("a provider's rejection must be fatal")
	}
}

// An auditor that does not say which record it rejects is reported as before.
func TestAuditRecordsWithoutRecord(t *testing.T) {
	dc, _ := auditDomain("AUDIT_PLAIN")

	errs := auditRecords(dc)
	if len(errs) != 1 {
		t.Fatalf("got %d errors, want 1: %v", len(errs), errs)
	}
	if got, want := errs[0].Error(), "AUDIT_PLAIN rejects domain example.com: zone rejected"; got != want {
		t.Errorf("Error() = %q, want %q", got, want)
	}
}
