package commands

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/DNSControl/dnscontrol/v5/pkg/printer"
)

func TestDiag(t *testing.T) {
	dir := t.TempDir()
	zones := filepath.Join(dir, "zones")
	if err := os.Mkdir(zones, 0o750); err != nil {
		t.Fatal(err)
	}
	write := func(name, s string) {
		t.Helper()
		if err := os.WriteFile(name, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(dir, "dnsconfig.js"), `
var REG = NewRegistrar("none");
D("exists.com", REG, DnsProvider(NewDnsProvider("bind")));
D("missing.com", REG, DnsProvider(NewDnsProvider("bind")));
D("other.com", REG, DnsProvider(NewDnsProvider("bad")));
D("nosvc.com", REG);
`)
	write(filepath.Join(dir, "creds.json"), `{
  "none": {"TYPE": "NONE"},
  "bind": {"TYPE": "BIND", "directory": "`+zones+`"},
  "bad": {"TYPE": "BIND", "directory": "`+zones+`", "filenameformat": "sub/%c.zone"}
}`)
	write(filepath.Join(zones, "exists.com.zone"), "")

	var buf bytes.Buffer
	args := DiagArgs{ConcurMax: 1,
		JSFile:    filepath.Join(dir, "dnsconfig.js"),
		CredsFile: filepath.Join(dir, "creds.json")}
	err := diag(args, printer.NewOutput(&buf, printer.PresetDefault), &buf)
	if err == nil || err.Error() != "1 credentials entry had errors" {
		t.Errorf("diag() error = %v", err)
	}
	got := buf.String()
	for _, want := range []string{
		"===== bind (BIND): 2 zones\nMethod: ListZones and GetNameservers (the provider does not implement SurveyZones)\n  exists.com: exists, id \"exists.com\", nameservers unknown\n  missing.com: missing\n",
		"===== bad (BIND): 1 zone\nERROR: failed to initialize DNS provider \"bad\"",
		"2 credentials entries surveyed, 1 with errors.\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("output does not contain %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "nosvc.com") {
		t.Errorf("a zone with no SERVICE() should not be surveyed:\n%s", got)
	}
}
