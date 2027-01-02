package main

import "github.com/DNSControl/dnscontrol/v5/pkg/printer"

// generateOutputPresetsTable writes the table of what each output preset
// of newpreview/newpush prints into its documentation page.
func generateOutputPresetsTable() error {
	replaceInlineContent(
		"documentation/commands/newpreview-output.md",
		"<!-- output-presets-start -->",
		"<!-- output-presets-end -->",
		printer.PresetTableMarkdown(),
	)
	return nil
}
