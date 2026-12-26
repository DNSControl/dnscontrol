package commands

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/DNSControl/dnscontrol/v5/pkg/printer"
)

func TestDiffConfigs(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	const header = `var REG = NewRegistrar("none"); var DNS = NewDnsProvider("bind", "BIND");` + "\n"
	oldFile := write("old.js", header+`
D("example.com", REG, DnsProvider(DNS), A("@", "1.2.3.4"), A("www", "1.2.3.4"), TXT("old", "bye"));
D("gone.com", REG, DnsProvider(DNS), A("@", "5.5.5.5"));
D("same.com", REG, DnsProvider(DNS), A("@", "6.6.6.6"));
`)
	newFile := write("new.js", header+`
D("example.com", REG, DnsProvider(DNS), A("@", "1.2.3.4"), A("www", "9.9.9.9"), CNAME("blog", "www"));
D("same.com", REG, DnsProvider(DNS), A("@", "6.6.6.6"));
D("brandnew.com", REG, DnsProvider(DNS), A("@", "7.7.7.7"));
`)

	run := func(args DiffConfigsArgs) (string, error) {
		var buf bytes.Buffer
		out := printer.ConsolePrinter{Writer: &buf}
		err := DiffConfigs(args, out)
		return buf.String(), err
	}

	var args DiffConfigsArgs
	args.JSFile = oldFile
	args.NewJSFile = newFile
	got, err := run(args)
	if err != nil {
		t.Fatalf("unexpected error: %v\n%s", err, got)
	}
	for _, want := range []string{
		"MODIFY www.example.com A",
		"DELETE old.example.com TXT",
		"CREATE blog.example.com CNAME",
		"******************** Domain: brandnew.com",
		"CREATE brandnew.com A 7.7.7.7",
		"that are omitted from " + newFile + " (no longer managed; they are not deleted):\n    gone.com\n",
		"that are not in " + oldFile + " (newly created):\n    brandnew.com\n",
		"Done. 4 corrections.\nWARNING: This process does not access the API of any providers. If changes were made outside of dnscontrol they will be invisible. Use `preview --config " + newFile + "` to see those changes.\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("output missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "Domain: gone.com") || strings.Contains(got, "5.5.5.5") {
		t.Errorf("omitted domain gone.com should not be in the preview output:\n%s", got)
	}
	if !strings.HasSuffix(got, "to see those changes.\n") {
		t.Errorf("the warning should be the last line of output:\n%s", got)
	}
	// The removed/added lists come after all the per-domain output.
	if strings.Index(got, "omitted from") < strings.LastIndex(got, "********************") {
		t.Errorf("domain lists should be at the end of the run:\n%s", got)
	}

	// Comparing a file with itself finds nothing; --expect-no-changes passes.
	args.NewJSFile = oldFile
	args.WarnChanges = true
	got, err = run(args)
	if err != nil || !strings.Contains(got, "Done. 0 corrections.") {
		t.Errorf("self-compare: err=%v\n%s", err, got)
	}

	// With changes, --expect-no-changes fails.
	args.NewJSFile = newFile
	if _, err := run(args); err == nil {
		t.Error("expected an error from --expect-no-changes")
	}

	// Removing a domain (and nothing else) also counts as a change.
	args.JSFile = write("old2.js", header+`D("same.com", REG, DnsProvider(DNS), A("@", "6.6.6.6"));
D("gone.com", REG, DnsProvider(DNS), A("@", "5.5.5.5"));`)
	args.NewJSFile = write("new2.js", header+`D("same.com", REG, DnsProvider(DNS), A("@", "6.6.6.6"));`)
	if got, err := run(args); err == nil {
		t.Errorf("expected an error from --expect-no-changes when a domain is removed:\n%s", got)
	}
}
