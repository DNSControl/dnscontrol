package models

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	dnsv2 "codeberg.org/miekg/dns"
	"github.com/DNSControl/dnscontrol/v5/pkg/mustbe"
)

func init() {
	RegisterBuilder("SPF_BUILDER", BuilderSPF)
}

// spfDefaultRawLabel is where SPF_BUILDER() stores the unaltered SPF settings
// when flattening is requested, unless option "raw" says otherwise.
const spfDefaultRawLabel = "_rawspf"

// spfOptionNames lists every option SPF_BUILDER accepts, sorted, so that a
// call with more than one bad option always reports the same one.
var spfOptionNames = []string{
	"flatten",
	"keepIgnoredRedirects",
	"label",
	"overflow",
	"overhead1",
	"parts",
	"raw",
	"ttl",
	"txtMaxSize",
}

// spfOpts is the options object of SPF_BUILDER() after validation.
type spfOpts struct {
	label    string
	raw      string
	parts    []string
	flatten  []string
	overflow string

	// ttl is 0 when the option is not set.
	ttl uint32

	// overhead1 and txtMaxSize are 0 when the option is not set.
	overhead1  uint16
	txtMaxSize uint16

	keepIgnoredRedirects bool
}

// BuilderSPF implements SPF_BUILDER(), which generates the TXT record of an
// SPF policy from a list of its parts.
//
// It does not flatten or split the policy. It records what was asked for in
// the TXT record's metadata, and pkg/normalize does the work later (see
// spflib.Process), because flattening needs DNS lookups and the spfcache.json
// file.
//
// If flattening is requested, a second TXT record holds the unaltered policy,
// for reference.
//
// args is [options]. builderOptions() (pkg/js/helpers.js) moves the options
// object into the argument list, so its values arrive as the JSON types
// dnsconfig.js produces: string, bool, float64, []any and map[string]any.
func BuilderSPF(dc *DomainConfig, ttl uint32, args []any, subdomain string) (Records, error) {
	const errPrefix = "SPF_BUILDER: "

	if len(args) != 1 {
		return nil, fmt.Errorf("%sexpected one options object, got %d arguments", errPrefix, len(args))
	}
	rawOpts, ok := args[0].(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%sthe argument must be an options object, got %T", errPrefix, args[0])
	}
	opts, err := spfParseOptions(errPrefix, rawOpts)
	if err != nil {
		return nil, err
	}
	if opts.ttl != 0 {
		ttl = opts.ttl
	}

	// The records to create: label (as written in dnsconfig.js) to metadata.
	type spfRecord struct {
		label string
		meta  map[string]string
	}
	var want []spfRecord

	if len(opts.flatten) > 0 && opts.raw != "" {
		want = append(want, spfRecord{opts.raw, map[string]string{}})
	}

	meta := map[string]string{}
	if len(opts.flatten) > 0 {
		meta["flatten"] = strings.Join(opts.flatten, ",")
	}
	if opts.overflow != "" {
		meta["split"] = opts.overflow
	}
	if opts.overhead1 != 0 {
		meta["overhead1"] = strconv.Itoa(int(opts.overhead1))
	}
	if opts.txtMaxSize != 0 {
		meta["txtMaxSize"] = strconv.Itoa(int(opts.txtMaxSize))
	}
	if opts.keepIgnoredRedirects {
		meta["keepIgnoredRedirects"] = "true"
	}
	want = append(want, spfRecord{opts.label, meta})

	policy := strings.Join(opts.parts, " ")
	records := make(Records, 0, len(want))
	for _, w := range want {
		label, err := dc.LabelFromDnsconfigjs(w.label, subdomain)
		if err != nil {
			return nil, fmt.Errorf("%s%w", errPrefix, err)
		}
		rec, err := dc.NewRecordConfig(label, ttl, dnsv2.TypeTXT, policy)
		if err != nil {
			return nil, fmt.Errorf("%scannot create the TXT record at %q: %w", errPrefix, w.label, err)
		}
		rec.Metadata = w.meta
		// ImportRawRecords does this for TXT(), but not for builders.
		if err := CheckStutter(rec, dc.Name); err != nil {
			return nil, fmt.Errorf("%s%w", errPrefix, err)
		}
		records = append(records, rec)
	}
	return records, nil
}

// spfParseOptions validates the options object and fills in the defaults.
// rawOpts is only read, never written: one object may be shared between
// several D() blocks.
func spfParseOptions(errPrefix string, rawOpts map[string]any) (spfOpts, error) {
	opts := spfOpts{
		label: "@",
		raw:   spfDefaultRawLabel,
	}

	// Go randomizes map order. Sorting makes a call with more than one bad
	// option always report the same one, which keeps the error stable from
	// run to run (and testable).
	names := slices.Sorted(maps.Keys(rawOpts))
	for _, name := range names {
		if !slices.Contains(spfOptionNames, name) {
			return opts, fmt.Errorf("%sunknown option %q; valid options are %s", errPrefix, name, strings.Join(spfOptionNames, ", "))
		}
	}

	for _, name := range names {
		value := rawOpts[name]
		if value == nil {
			// The JavaScript SPF_BUILDER() treated null as "not set".
			continue
		}
		var err error
		switch name {
		case "label":
			opts.label, err = spfOption(errPrefix, name, value, mustbe.String)
			if err == nil && opts.label == "" {
				opts.label = "@"
			}
		case "raw":
			// "" is allowed: it turns the raw record off.
			opts.raw, err = spfOption(errPrefix, name, value, mustbe.String)
		case "overflow":
			opts.overflow, err = spfOption(errPrefix, name, value, mustbe.String)
			if err == nil && opts.overflow != "" && !strings.Contains(opts.overflow, "%d") {
				err = fmt.Errorf(`%soption %q must contain %%d, which is replaced by 1, 2, 3, ..., for example "_spf%%d"`, errPrefix, name)
			}

		case "parts":
			opts.parts, err = spfOption(errPrefix, name, value, mustbe.RawStrings)
			if err == nil && len(opts.parts) < 2 {
				err = fmt.Errorf(`%soption %q must have at least 2 items, for example ["v=spf1", "-all"]`, errPrefix, name)
			}
		case "flatten":
			opts.flatten, err = spfOption(errPrefix, name, value, mustbe.RawStrings)

		case "ttl":
			opts.ttl, err = spfOption(errPrefix, name, value, mustbe.TTLDuration)
		case "overhead1":
			// Documented as numbers, but always shown as strings, so both
			// are accepted.
			opts.overhead1, err = spfOption(errPrefix, name, value, mustbe.Uint16)
		case "txtMaxSize":
			opts.txtMaxSize, err = spfOption(errPrefix, name, value, mustbe.Uint16)

		case "keepIgnoredRedirects":
			opts.keepIgnoredRedirects, err = spfOption(errPrefix, name, value, mustbe.Bool)
		}
		if err != nil {
			return opts, err
		}
	}

	if opts.parts == nil {
		return opts, fmt.Errorf(`%soption "parts" is required, for example parts: ["v=spf1", "-all"]`, errPrefix)
	}

	return opts, nil
}

// spfOption converts the value of one option with a mustbe.* function. Those
// panic with a *mustbe.ConversionError on a value they cannot convert; this
// returns it as an error that names the option. Any other panic is a bug, and
// is left for runBuilder to report.
//
// This is a stopgap: see "Convert dnsconfig.js values without panics" in
// REFACTORING_PROJECTS.md.
func spfOption[T any](errPrefix, name string, value any, convert func(any) T) (v T, err error) {
	defer func() {
		if r := recover(); r != nil {
			ce, ok := r.(*mustbe.ConversionError)
			if !ok {
				panic(r)
			}
			err = fmt.Errorf("%soption %q: %w", errPrefix, name, ce)
		}
	}()
	return convert(value), nil
}
