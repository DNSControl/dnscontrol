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
	args.OldFile = oldFile
	args.NewFile = newFile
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
	args.NewFile = oldFile
	args.WarnChanges = true
	got, err = run(args)
	if err != nil || !strings.Contains(got, "Done. 0 corrections.") {
		t.Errorf("self-compare: err=%v\n%s", err, got)
	}

	// With changes, --expect-no-changes fails.
	args.NewFile = newFile
	if _, err := run(args); err == nil {
		t.Error("expected an error from --expect-no-changes")
	}

	// Removing a domain (and nothing else) also counts as a change.
	args.OldFile = write("old2.js", header+`D("same.com", REG, DnsProvider(DNS), A("@", "6.6.6.6"));
D("gone.com", REG, DnsProvider(DNS), A("@", "5.5.5.5"));`)
	args.NewFile = write("new2.js", header+`D("same.com", REG, DnsProvider(DNS), A("@", "6.6.6.6"));`)
	if got, err := run(args); err == nil {
		t.Errorf("expected an error from --expect-no-changes when a domain is removed:\n%s", got)
	}
}

func TestDiffConfigsIR(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	// toIR runs print-ir on a .js file and returns the path of the .json.
	toIR := func(jsFile string) string {
		var a PrintIRArgs
		a.JSFile = jsFile
		a.Output = strings.TrimSuffix(jsFile, ".js") + ".json"
		if err := PrintIR(a); err != nil {
			t.Fatalf("print-ir %s: %v", jsFile, err)
		}
		return a.Output
	}
	run := func(oldFile, newFile string) (string, error) {
		var buf bytes.Buffer
		var args DiffConfigsArgs
		args.OldFile = oldFile
		args.NewFile = newFile
		err := DiffConfigs(args, printer.ConsolePrinter{Writer: &buf})
		return buf.String(), err
	}

	const header = `var REG = NewRegistrar("none"); var DNS = NewDnsProvider("bind", "BIND");` + "\n"
	oldJS := write("old.js", header+`
D("example.com", REG, DnsProvider(DNS), A("@", "1.2.3.4"), A("www", "1.2.3.4"), TXT("old", "bye"));
D("example.com!inside", REG, DnsProvider(DNS), A("@", "10.0.0.1"));
D("gone.com", REG, DnsProvider(DNS), A("@", "5.5.5.5"));
`)
	newJS := write("new.js", header+`
D("example.com", REG, DnsProvider(DNS), A("@", "1.2.3.4"), A("www", "9.9.9.9"), CNAME("blog", "www"));
D("example.com!inside", REG, DnsProvider(DNS), A("@", "10.0.0.2"));
D("brandnew.com", REG, DnsProvider(DNS), A("@", "7.7.7.7"));
`)
	oldIR, newIR := toIR(oldJS), toIR(newJS)

	// A config compared with its own IR has no differences.
	for _, pair := range [][2]string{{oldJS, oldIR}, {oldIR, oldJS}, {oldIR, oldIR}} {
		got, err := run(pair[0], pair[1])
		if err != nil || !strings.Contains(got, "Done. 0 corrections.") {
			t.Errorf("%s vs %s: err=%v\n%s", pair[0], pair[1], err, got)
		}
	}

	// Mixing .js and .json gives the same corrections as .js vs .js.
	// Only the file names in the output differ.
	want, err := run(oldJS, newJS)
	if err != nil {
		t.Fatal(err)
	}
	for _, pair := range [][2]string{{oldIR, newJS}, {oldJS, newIR}, {oldIR, newIR}} {
		got, err := run(pair[0], pair[1])
		if err != nil {
			t.Fatalf("%s vs %s: %v", pair[0], pair[1], err)
		}
		got = strings.NewReplacer(oldIR, oldJS, newIR, newJS, "preview --ir", "preview --config").Replace(got)
		if got != want {
			t.Errorf("%s vs %s differs from .js vs .js:\n--- got\n%s\n--- want\n%s", pair[0], pair[1], got, want)
		}
	}

	// Domain headers are populated from IR (DisplayName is not serialized).
	got, _ := run(oldIR, newIR)
	for _, s := range []string{
		"******************** Domain: example.com\n",
		"******************** Domain: example.com!inside\n",
		"MODIFY example.com A (10.0.0.1 ttl=300) -> (10.0.0.2 ttl=300)",
		"Use `preview --ir " + newIR + "` to see those changes.",
	} {
		if !strings.Contains(got, s) {
			t.Errorf("output missing %q:\n%s", s, got)
		}
	}
	got, _ = run(oldIR, newJS)
	if !strings.Contains(got, "Use `preview --config "+newJS+"` to see those changes.") {
		t.Errorf("warning should suggest --config for a .js file:\n%s", got)
	}

	// Other file names are rejected (the test is case sensitive).
	for _, bad := range []string{"dnsconfig.JS", "ir.JSON", "dnsconfig.txt", "dnsconfig"} {
		if _, err := run(bad, newJS); err == nil || !strings.Contains(err.Error(), "must end with .js") {
			t.Errorf("old file %q: expected a file name error, got %v", bad, err)
		}
		if _, err := run(oldJS, bad); err == nil || !strings.Contains(err.Error(), "must end with .js") {
			t.Errorf("new file %q: expected a file name error, got %v", bad, err)
		}
	}
}
