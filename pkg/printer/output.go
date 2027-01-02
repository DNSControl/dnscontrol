package printer

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/DNSControl/dnscontrol/v5/models"
)

// This file implements the output control of newpreview/newpush: each
// thing they print is an Item, and the preset (--brief, the default,
// --full, or --debug) decides whether, and when, each Item is printed.

// Preset is a choice of what to print.
type Preset int

const (
	// PresetDefault is used when no preset flag is given.
	PresetDefault Preset = iota
	// PresetBrief is --brief: only what changes, and only if non-zero.
	PresetBrief
	// PresetFull is --full: the default plus basic operations, always.
	PresetFull
	// PresetDebug is the global --debug: everything.
	PresetDebug

	numPresets
)

// String returns the flag that selects the preset ("default" for PresetDefault).
func (p Preset) String() string {
	return [...]string{"default", "--brief", "--full", "--debug"}[p]
}

// ChoosePreset returns the preset selected by the --brief, --full and
// (global) --debug flags. --debug overrides the others; --brief and
// --full together are an error.
func ChoosePreset(brief, full, debug bool) (Preset, error) {
	switch {
	case debug:
		return PresetDebug, nil
	case brief && full:
		return PresetDefault, errors.New("--brief and --full can not be used together")
	case brief:
		return PresetBrief, nil
	case full:
		return PresetFull, nil
	}
	return PresetDefault, nil
}

// Item is one kind of thing that newpreview/newpush print.
type Item int

// The Items. Keep in the order of itemTable.
const (
	ItemPhase              Item = iota // Phase title.
	ItemWait                           // Awaiting concurrent items.
	ItemHeadZone                       // Zone heading.
	ItemProviderHead                   // DNS provider heading.
	ItemRegistrarHead                  // Registrar heading.
	ItemNumCorr                        // Number of corrections.
	ItemDiffs                          // Individual record changes.
	ItemTotalCor                       // Total corrections.
	ItemIgnored                        // Ignored/NO_PURGE'd records.
	ItemFileCreationNeeded             // A file/directory does not exist.
	ItemFileCreation                   // A file/directory is being created.
	ItemBasicOps                       // Basic operations ("Reading dnsconfig.js").
	ItemDebugOps                       // Detailed operations.
	ItemInaccurateStats                // The "Inaccurate statistics" line.
	ItemCompleted                      // The "completed with N errors" line.

	numItems
)

// Mode says when an Item is printed.
type Mode int

const (
	// Off means never.
	Off Mode = iota
	// If means only if it is worth printing: the count is non-zero, the
	// zone/provider/registrar has corrections, there are errors. For
	// ItemIgnored it means "at most --reportmax records per zone".
	If
	// Always means always (for an Item with no condition: on).
	Always
)

// ItemInfo describes an Item.
type ItemInfo struct {
	Slug        string
	Description string
	Conditional bool             // The Item has an If mode.
	Modes       [numPresets]Mode // Indexed by Preset.
}

// itemTable describes every Item. Modes are listed in Preset order:
// default, --brief, --full, --debug.
var itemTable = [numItems]ItemInfo{
	ItemPhase:              {"phase", "Phase title", false, [numPresets]Mode{Always, Always, Always, Always}},
	ItemWait:               {"wait", "Awaiting concurrent items", false, [numPresets]Mode{Off, Off, Off, Always}},
	ItemHeadZone:           {"headzone", "Zone heading (If: only if the zone has corrections)", true, [numPresets]Mode{Always, If, Always, Always}},
	ItemProviderHead:       {"providerhead", "DNS provider heading (If: only if it has corrections)", true, [numPresets]Mode{If, If, Always, Always}},
	ItemRegistrarHead:      {"registrarhead", "Registrar heading (If: only if it has corrections)", true, [numPresets]Mode{If, If, Always, Always}},
	ItemNumCorr:            {"numcorr", "Number of corrections (If: only if non-zero)", true, [numPresets]Mode{If, If, Always, Always}},
	ItemDiffs:              {"diffs", "Individual record changes", false, [numPresets]Mode{Always, Always, Always, Always}},
	ItemTotalCor:           {"totalcor", "Total corrections", false, [numPresets]Mode{Always, Off, Always, Always}},
	ItemIgnored:            {"ignored", "Ignored/NO_PURGE'd records (If: at most --reportmax per zone)", true, [numPresets]Mode{If, Off, Always, Always}},
	ItemFileCreationNeeded: {"filecreationneeded", "Warning that a file/directory does not exist", false, [numPresets]Mode{Off, Off, Off, Always}},
	ItemFileCreation:       {"filecreation", "News that a file/directory is being created", false, [numPresets]Mode{Always, Always, Always, Always}},
	ItemBasicOps:           {"basicops", `Basic operations, such as "Reading dnsconfig.js"`, false, [numPresets]Mode{Off, Off, Always, Always}},
	ItemDebugOps:           {"debugops", "Detailed operations", false, [numPresets]Mode{Off, Off, Off, Always}},
	ItemInaccurateStats:    {"inaccuratestats", `The "Inaccurate statistics" line`, false, [numPresets]Mode{Off, Off, Always, Always}},
	ItemCompleted:          {"completed", `The "completed with N errors" line (If: only if there are errors)`, true, [numPresets]Mode{If, If, Always, Always}},
}

// Info returns the description of it.
func (it Item) Info() ItemInfo { return itemTable[it] }

// Mode returns when p prints it.
func (p Preset) Mode(it Item) Mode { return itemTable[it].Modes[p] }

// PresetTableMarkdown returns the table of Items and their modes in each
// preset, for the documentation (see build/generate).
func PresetTableMarkdown() string {
	var b strings.Builder
	b.WriteString("| Item | Description | `--brief` | default | `--full` | `--debug` |\n")
	b.WriteString("|---|---|---|---|---|---|\n")
	for it := range numItems {
		info := itemTable[it]
		fmt.Fprintf(&b, "| `%s` | %s |", info.Slug, info.Description)
		for _, p := range []Preset{PresetBrief, PresetDefault, PresetFull, PresetDebug} {
			fmt.Fprintf(&b, " %s |", modeLabel(info, p.Mode(it)))
		}
		b.WriteString("\n")
	}
	return b.String()
}

func modeLabel(info ItemInfo, m Mode) string {
	switch {
	case m == Off:
		return ""
	case m == If:
		return "if"
	case info.Conditional:
		return "always"
	}
	return "on"
}

// ApplyPreset configures the code outside this printer that produces
// output controlled by p: the ignored/NO_PURGE report built by pkg/diff2
// (reportMax is --reportmax), and the file messages of providers (see
// FileCreation). Call it once, before any provider runs.
func ApplyPreset(p Preset, reportMax int) {
	MaxReport = reportMax
	ReportIgnored = p.Mode(ItemIgnored) != Off
	SkinnyReport = p.Mode(ItemIgnored) != Always
	showFileCreation = p.Mode(ItemFileCreation) != Off
	showFileCreationNeeded = p.Mode(ItemFileCreationNeeded) != Off
}

// ReportIgnored is false to leave out the report of ignored/NO_PURGE'd
// records (pkg/diff2). The old preview/push leave it true.
var ReportIgnored = true

// The old preview/push print both file messages; ApplyPreset changes this.
var (
	showFileCreation       = true
	showFileCreationNeeded = true
)

// FileCreation prints news that a file or directory is being created
// (ItemFileCreation). It is for providers, such as BIND, that write files.
func FileCreation(format string, args ...any) {
	if showFileCreation {
		DefaultPrinter.Printf(format, args...)
	}
}

// FileCreationNeeded prints a warning that a file or directory does not
// exist and will be created (ItemFileCreationNeeded).
func FileCreationNeeded(format string, args ...any) {
	if showFileCreationNeeded {
		DefaultPrinter.Printf(format, args...)
	}
}

// Output is the printer of newpreview/newpush. Each method prints one
// Item, if the preset says so. Printf, Warnf and Errorf always print.
type Output struct {
	w      io.Writer
	preset Preset
}

// NewOutput returns an Output that writes to w what p selects.
func NewOutput(w io.Writer, p Preset) *Output {
	return &Output{w: w, preset: p}
}

// Preset returns the preset o prints.
func (o *Output) Preset() Preset { return o.preset }

// show reports whether to print it, given the count its If mode tests.
func (o *Output) show(it Item, n int) bool {
	switch o.preset.Mode(it) {
	case Always:
		return true
	case If:
		return n != 0
	}
	return false
}

func (o *Output) printf(format string, args ...any) {
	fmt.Fprintf(o.w, format, args...)
}

// Printf always prints. Use it only for output that is not an Item.
func (o *Output) Printf(format string, args ...any) { o.printf(format, args...) }

// Warnf always prints a warning.
func (o *Output) Warnf(format string, args ...any) { o.printf("WARNING: "+format, args...) }

// Errorf always prints an error.
func (o *Output) Errorf(format string, args ...any) { o.printf("ERROR: "+format, args...) }

// Phase prints a phase title (ItemPhase).
func (o *Output) Phase(title string) {
	if o.show(ItemPhase, 1) {
		o.printf("%s\n", title)
	}
}

// Wait prints that we are waiting for concurrent work (ItemWait).
func (o *Output) Wait(what string) {
	if o.show(ItemWait, 1) {
		o.printf("Waiting for %s to complete...\n", what)
	}
}

// ZoneHeading prints the heading of a zone that has nCorrections
// corrections (ItemHeadZone).
func (o *Output) ZoneHeading(dc *models.DomainConfig, nCorrections int) {
	if o.show(ItemHeadZone, nCorrections) {
		o.printf("******************** Domain: %s\n", dc.DisplayName)
	}
}

// ProviderHeading prints the heading of a DNS provider that has
// nCorrections corrections (ItemProviderHead).
func (o *Output) ProviderHeading(name string, nCorrections int) {
	if o.show(ItemProviderHead, nCorrections) {
		o.printf("----- DNS Provider: %s...\n", name)
	}
}

// RegistrarHeading prints the heading of a registrar that has
// nCorrections corrections (ItemRegistrarHead).
func (o *Output) RegistrarHeading(name string, nCorrections int) {
	if o.show(ItemRegistrarHead, nCorrections) {
		o.printf("----- Registrar: %s...\n", name)
	}
}

// NumCorrections prints the number of corrections of a provider or
// registrar (ItemNumCorr).
func (o *Output) NumCorrections(name string, n int) {
	if o.show(ItemNumCorr, n) {
		o.printf("%d correction%s (%s)\n", n, plural(n), name)
	}
}

// Correction prints the i'th (from 0) correction (ItemDiffs).
func (o *Output) Correction(i int, c *models.Correction) {
	if o.show(ItemDiffs, 1) {
		o.printf("#%d: %s\n", i+1, c.Msg)
	}
}

// Report prints the i'th (from 0) informational message, a correction
// with no action (diff2.REPORT). It always prints: such messages include
// warnings. The report of ignored records among them is controlled by
// ApplyPreset.
func (o *Output) Report(i int, c *models.Correction) {
	o.printf("INFO#%d: %s\n", i+1, c.Msg)
}

// TotalCorrections prints the total number of corrections (ItemTotalCor).
func (o *Output) TotalCorrections(n int) {
	if o.show(ItemTotalCor, 1) {
		o.printf("Done. %d correction%s.\n", n, plural(n))
	}
}

// BasicOp prints a basic operation, such as "Reading dnsconfig.js"
// (ItemBasicOps).
func (o *Output) BasicOp(format string, args ...any) {
	if o.show(ItemBasicOps, 1) {
		o.printf(format, args...)
	}
}

// DebugOp prints a detailed operation (ItemDebugOps).
func (o *Output) DebugOp(format string, args ...any) {
	if o.show(ItemDebugOps, 1) {
		o.printf(format, args...)
	}
}

// InaccurateStats prints the "Inaccurate statistics" line (ItemInaccurateStats).
func (o *Output) InaccurateStats(stats string) {
	if o.show(ItemInaccurateStats, 1) {
		o.printf("Inaccurate statistics: %s\n", stats)
	}
}

// Completed prints the "completed with N errors" line (ItemCompleted).
func (o *Output) Completed(nErrors int) {
	if o.show(ItemCompleted, nErrors) {
		o.printf("Completed with %d error%s.\n", nErrors, plural(nErrors))
	}
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}
