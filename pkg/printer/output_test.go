package printer

import (
	"bytes"
	"strings"
	"testing"

	"github.com/DNSControl/dnscontrol/v5/models"
)

// runScenario prints a typical run: a zone with corrections at one of its
// two DNS providers and none at its registrar, then a zone with no
// corrections at all.
func runScenario(o *Output, nErrors int) {
	changed := models.MustNewDomainConfig("example.com")
	unchanged := models.MustNewDomainConfig("example.org")

	o.BasicOp("Reading dnsconfig.js\n")
	o.DebugOp("Gathering example.com at bind\n")
	o.Phase("PHASE 1: GATHERING data")
	o.Wait("concurrent gathering(s)")
	o.Phase("PHASE 2: CORRECTIONS")

	o.ZoneHeading(changed, 2)
	o.ProviderHeading("bind", 2)
	o.NumCorrections("bind", 2)
	o.Correction(0, &models.Correction{Msg: "+ CREATE www.example.com A 192.0.2.1"})
	o.Correction(1, &models.Correction{Msg: "- DELETE old.example.com A 192.0.2.2"})
	o.Report(0, &models.Correction{Msg: "1 records not being deleted because of NO_PURGE:"})
	o.ProviderHeading("gandi", 0)
	o.NumCorrections("gandi", 0)
	o.RegistrarHeading("gandi", 0)
	o.NumCorrections("gandi", 0)

	o.ZoneHeading(unchanged, 0)
	o.ProviderHeading("bind", 0)
	o.NumCorrections("bind", 0)
	o.RegistrarHeading("gandi", 0)
	o.NumCorrections("gandi", 0)

	o.Warnf("something odd\n")
	o.TotalCorrections(2)
	o.InaccurateStats("2 zones")
	o.Completed(nErrors)
}

func TestOutputPresets(t *testing.T) {
	tests := []struct {
		preset Preset
		want   string
	}{
		{PresetBrief, `PHASE 1: GATHERING data
PHASE 2: CORRECTIONS
******************** Domain: example.com
----- DNS Provider: bind...
2 corrections (bind)
#1: + CREATE www.example.com A 192.0.2.1
#2: - DELETE old.example.com A 192.0.2.2
INFO#1: 1 records not being deleted because of NO_PURGE:
WARNING: something odd
`},
		{PresetDefault, `PHASE 1: GATHERING data
PHASE 2: CORRECTIONS
******************** Domain: example.com
----- DNS Provider: bind...
2 corrections (bind)
#1: + CREATE www.example.com A 192.0.2.1
#2: - DELETE old.example.com A 192.0.2.2
INFO#1: 1 records not being deleted because of NO_PURGE:
******************** Domain: example.org
WARNING: something odd
Done. 2 corrections.
`},
		{PresetFull, `Reading dnsconfig.js
PHASE 1: GATHERING data
PHASE 2: CORRECTIONS
******************** Domain: example.com
----- DNS Provider: bind...
2 corrections (bind)
#1: + CREATE www.example.com A 192.0.2.1
#2: - DELETE old.example.com A 192.0.2.2
INFO#1: 1 records not being deleted because of NO_PURGE:
----- DNS Provider: gandi...
0 corrections (gandi)
----- Registrar: gandi...
0 corrections (gandi)
******************** Domain: example.org
----- DNS Provider: bind...
0 corrections (bind)
----- Registrar: gandi...
0 corrections (gandi)
WARNING: something odd
Done. 2 corrections.
Inaccurate statistics: 2 zones
Completed with 0 errors.
`},
		{PresetDebug, `Reading dnsconfig.js
Gathering example.com at bind
PHASE 1: GATHERING data
Waiting for concurrent gathering(s) to complete...
PHASE 2: CORRECTIONS
******************** Domain: example.com
----- DNS Provider: bind...
2 corrections (bind)
#1: + CREATE www.example.com A 192.0.2.1
#2: - DELETE old.example.com A 192.0.2.2
INFO#1: 1 records not being deleted because of NO_PURGE:
----- DNS Provider: gandi...
0 corrections (gandi)
----- Registrar: gandi...
0 corrections (gandi)
******************** Domain: example.org
----- DNS Provider: bind...
0 corrections (bind)
----- Registrar: gandi...
0 corrections (gandi)
WARNING: something odd
Done. 2 corrections.
Inaccurate statistics: 2 zones
Completed with 0 errors.
`},
	}
	for _, tt := range tests {
		t.Run(tt.preset.String(), func(t *testing.T) {
			var buf bytes.Buffer
			runScenario(NewOutput(&buf, tt.preset), 0)
			if got := buf.String(); got != tt.want {
				t.Errorf("output mismatch:\n--- got ---\n%s--- want ---\n%s", got, tt.want)
			}
		})
	}
}

func TestOutputCompletedWithErrors(t *testing.T) {
	for p := range numPresets {
		var buf bytes.Buffer
		NewOutput(&buf, p).Completed(1)
		if got := buf.String(); got != "Completed with 1 error.\n" {
			t.Errorf("%s: Completed(1) printed %q", p, got)
		}
	}
	var buf bytes.Buffer
	NewOutput(&buf, PresetFull).Completed(3)
	if got := buf.String(); got != "Completed with 3 errors.\n" {
		t.Errorf("Completed(3) printed %q", got)
	}
}

func TestChoosePreset(t *testing.T) {
	tests := []struct {
		brief, full, debug bool
		want               Preset
		wantErr            bool
	}{
		{false, false, false, PresetDefault, false},
		{true, false, false, PresetBrief, false},
		{false, true, false, PresetFull, false},
		{false, false, true, PresetDebug, false},
		{true, false, true, PresetDebug, false}, // --debug overrides.
		{false, true, true, PresetDebug, false},
		{true, true, true, PresetDebug, false},
		{true, true, false, PresetDefault, true},
	}
	for _, tt := range tests {
		got, err := ChoosePreset(tt.brief, tt.full, tt.debug)
		if (err != nil) != tt.wantErr || (!tt.wantErr && got != tt.want) {
			t.Errorf("ChoosePreset(brief=%v, full=%v, debug=%v) = %v, %v; want %v (error %v)",
				tt.brief, tt.full, tt.debug, got, err, tt.want, tt.wantErr)
		}
	}
}

func TestItemTable(t *testing.T) {
	seen := map[string]bool{}
	for it := range numItems {
		info := it.Info()
		if info.Slug == "" || info.Description == "" {
			t.Errorf("item %d has no slug or description", it)
		}
		if seen[info.Slug] {
			t.Errorf("slug %q is used twice", info.Slug)
		}
		seen[info.Slug] = true
		for p := range numPresets {
			m := p.Mode(it)
			if m == If && !info.Conditional {
				t.Errorf("%s: %s is If, but the item has no condition", info.Slug, p)
			}
			// --brief prints only If, --full and --debug only Always.
			if p == PresetBrief && m == Always && info.Conditional {
				t.Errorf("%s: --brief should use If, not Always", info.Slug)
			}
			if (p == PresetFull || p == PresetDebug) && m == If {
				t.Errorf("%s: %s should use Always, not If", info.Slug, p)
			}
		}
		if PresetDebug.Mode(it) != Always {
			t.Errorf("%s: --debug should print everything", info.Slug)
		}
	}
}

func TestPresetTableMarkdown(t *testing.T) {
	md := PresetTableMarkdown()
	for _, want := range []string{
		"| `phase` | Phase title | on | on | on | on |\n",
		"| `headzone` | Zone heading (If: only if the zone has corrections) | if | always | always | always |\n",
		"| `wait` | Awaiting concurrent items |  |  |  | on |\n",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("PresetTableMarkdown() does not contain %q:\n%s", want, md)
		}
	}
	if n := strings.Count(md, "\n"); n != int(numItems)+2 {
		t.Errorf("PresetTableMarkdown() has %d lines, want %d", n, numItems+2)
	}
}

// saveGlobals saves the package settings ApplyPreset changes and restores
// them when the test ends.
func saveGlobals(t *testing.T) {
	t.Helper()
	maxReport, reportIgnored, skinny := MaxReport, ReportIgnored, SkinnyReport
	creation, needed := showFileCreation, showFileCreationNeeded
	w := DefaultPrinter.Writer
	t.Cleanup(func() {
		MaxReport, ReportIgnored, SkinnyReport = maxReport, reportIgnored, skinny
		showFileCreation, showFileCreationNeeded = creation, needed
		DefaultPrinter.Writer = w
	})
}

func TestApplyPreset(t *testing.T) {
	saveGlobals(t)
	tests := []struct {
		preset                  Preset
		reportIgnored, skinny   bool
		creation, creationNeeds bool
	}{
		{PresetBrief, false, true, true, false},
		{PresetDefault, true, true, true, false},
		{PresetFull, true, false, true, false},
		{PresetDebug, true, false, true, true},
	}
	for _, tt := range tests {
		ApplyPreset(tt.preset, 7)
		if MaxReport != 7 || ReportIgnored != tt.reportIgnored || SkinnyReport != tt.skinny ||
			showFileCreation != tt.creation || showFileCreationNeeded != tt.creationNeeds {
			t.Errorf("%s: MaxReport=%d ReportIgnored=%v SkinnyReport=%v showFileCreation=%v showFileCreationNeeded=%v",
				tt.preset, MaxReport, ReportIgnored, SkinnyReport, showFileCreation, showFileCreationNeeded)
		}
	}
}

func TestFileCreationMessages(t *testing.T) {
	saveGlobals(t)
	var buf bytes.Buffer
	DefaultPrinter.Writer = &buf

	// Before ApplyPreset (the old preview/push), both are printed.
	showFileCreation, showFileCreationNeeded = true, true
	FileCreationNeeded("needed\n")
	FileCreation("created\n")
	if got := buf.String(); got != "needed\ncreated\n" {
		t.Errorf("before ApplyPreset: got %q", got)
	}

	buf.Reset()
	ApplyPreset(PresetDefault, 5)
	FileCreationNeeded("needed\n")
	FileCreation("created\n")
	if got := buf.String(); got != "created\n" {
		t.Errorf("default preset: got %q", got)
	}
}
