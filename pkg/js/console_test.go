package js

import (
	"bytes"
	"testing"
)

// TestConsole checks that console exists and prints like otto's did.
func TestConsole(t *testing.T) {
	var buf bytes.Buffer
	old := consoleOut
	consoleOut = &buf
	defer func() { consoleOut = old }()

	script := `
console.log("a", 1, true);
console.info("info");
console.debug("debug");
console.warn("warn");
console.error("error", undefined, null);
console.dir({});
console.time("x");
console.timeEnd("x");
console.trace();
console.assert(false);
D("foo.com", "reg");
`
	if _, err := ExecuteJavascriptString([]byte(script), true, nil); err != nil {
		t.Fatal(err)
	}
	want := "a 1 true\ninfo\ndebug\nwarn\nerror undefined null\n"
	if got := buf.String(); got != want {
		t.Errorf("console output = %q, want %q", got, want)
	}
}

// TestCLIDefaults checks that CLI_DEFAULTS sets globals that are not
// already set, and leaves the ones that are (from -v) alone.
func TestCLIDefaults(t *testing.T) {
	script := `
CLI_DEFAULTS({ "dom": "default.com", "other": "other.com" });
D(dom, "reg");
D(other, "reg");
`
	conf, err := ExecuteJavascriptString([]byte(script), true, map[string]string{"dom": "fromcli.com"})
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, dc := range conf.Domains {
		names = append(names, dc.Name)
	}
	if len(names) != 2 || names[0] != "fromcli.com" || names[1] != "other.com" {
		t.Errorf("domains = %v, want [fromcli.com other.com]", names)
	}
}
