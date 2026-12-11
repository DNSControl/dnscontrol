package rejectif

import (
	"errors"
	"testing"

	dnsv2 "codeberg.org/miekg/dns"
	"github.com/DNSControl/dnscontrol/v5/models"
)

func TestAuditorNoChecks(t *testing.T) {
	dc := models.MustNewDomainConfig("example.com")
	txt := dc.MustNewRecordConfig("@", 300, dnsv2.TypeTXT, "hello")

	var aud Auditor
	if errs := aud.Audit(models.Records{txt}); errs != nil {
		t.Errorf("Audit with no registered checks = %v, want nil", errs)
	}
}

func TestAuditorTypeSpecificCheck(t *testing.T) {
	dc := models.MustNewDomainConfig("example.com")
	txt := dc.MustNewRecordConfig("@", 300, dnsv2.TypeTXT, "hello")
	fail := func(*models.RecordConfig) error { return errors.New("rejected") }

	var aud Auditor
	aud.Add("TXT", fail)

	if errs := aud.Audit(models.Records{txt}); len(errs) != 1 {
		t.Errorf("Audit(TXT) = %v, want exactly 1 error", errs)
	}

	// A non-matching record type must not trigger the check.
	other := dc.MustNewRecordConfig("www", 300, dnsv2.TypeA, "192.0.2.1")
	if errs := aud.Audit(models.Records{other}); errs != nil {
		t.Errorf("Audit(A) = %v, want nil", errs)
	}
}

func TestAuditorMirrorsTXTChecksOntoSPF(t *testing.T) {
	dc := models.MustNewDomainConfig("example.com")
	spf := dc.MustNewRecordConfigParse("@", 300, dnsv2.TypeSPF, `"v=spf1 -all"`)
	fail := func(*models.RecordConfig) error { return errors.New("rejected") }

	var aud Auditor
	aud.Add("TXT", fail)

	if errs := aud.Audit(models.Records{spf}); len(errs) != 1 {
		t.Errorf("Audit(SPF) = %v, want exactly 1 error (TXT checks must apply to SPF)", errs)
	}
}

func TestAuditorWildcardCheck(t *testing.T) {
	dc := models.MustNewDomainConfig("example.com")
	txt := dc.MustNewRecordConfig("@", 300, dnsv2.TypeTXT, "hello")
	a := dc.MustNewRecordConfig("www", 300, dnsv2.TypeA, "192.0.2.1")
	fail := func(*models.RecordConfig) error { return errors.New("rejected") }

	var aud Auditor
	aud.Add("*", fail)

	if errs := aud.Audit(models.Records{txt, a}); len(errs) != 2 {
		t.Errorf("Audit(TXT, A) = %v, want exactly 2 errors", errs)
	}
}

func TestAuditorGathersAllErrors(t *testing.T) {
	dc := models.MustNewDomainConfig("example.com")
	txt1 := dc.MustNewRecordConfig("one", 300, dnsv2.TypeTXT, "hello")
	txt2 := dc.MustNewRecordConfig("two", 300, dnsv2.TypeTXT, "world")
	fail := func(*models.RecordConfig) error { return errors.New("rejected") }
	otherFail := func(*models.RecordConfig) error { return errors.New("also rejected") }

	var aud Auditor
	aud.Add("TXT", fail)
	aud.Add("TXT", otherFail)

	// Each record accumulates the errors of every check registered for its type.
	if errs := aud.Audit(models.Records{txt1, txt2}); len(errs) != 4 {
		t.Errorf("Audit = %v, want exactly 4 errors", errs)
	}
}

func TestAuditorPassingChecks(t *testing.T) {
	dc := models.MustNewDomainConfig("example.com")
	txt := dc.MustNewRecordConfig("@", 300, dnsv2.TypeTXT, "hello")
	a := dc.MustNewRecordConfig("www", 300, dnsv2.TypeA, "192.0.2.1")
	pass := func(*models.RecordConfig) error { return nil }

	var aud Auditor
	aud.Add("TXT", pass)
	aud.Add("*", pass)

	if errs := aud.Audit(models.Records{txt, a}); errs != nil {
		t.Errorf("Audit = %v, want nil", errs)
	}
}

// Each error says which record failed, and still matches the check's error.
func TestAuditErrorIdentifiesRecord(t *testing.T) {
	dc := models.MustNewDomainConfig("example.com")
	good := dc.MustNewRecordConfig("good", 300, dnsv2.TypeTXT, "hello")
	bad := dc.MustNewRecordConfig("bad", 300, dnsv2.TypeTXT, "hello")
	errRejected := errors.New("rejected")

	var aud Auditor
	aud.Add("TXT", func(rc *models.RecordConfig) error {
		if rc == bad {
			return errRejected
		}
		return nil
	})

	errs := aud.Audit(models.Records{good, bad})
	if len(errs) != 1 {
		t.Fatalf("Audit = %v, want exactly 1 error", errs)
	}
	var ae *AuditError
	if !errors.As(errs[0], &ae) || ae.Rec != bad {
		t.Fatalf("Audit error = %#v, want an *AuditError for the bad record", errs[0])
	}
	if !errors.Is(errs[0], errRejected) {
		t.Errorf("errors.Is does not see the check's error through AuditError")
	}
	if got, want := errs[0].Error(), "TXT bad.example.com: rejected"; got != want {
		t.Errorf("Error() = %q, want %q", got, want)
	}
}
