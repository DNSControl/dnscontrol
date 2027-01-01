package spflib

import (
	"fmt"
	"strconv"
	"strings"
)

// Result is what Process does to one TXT record.
type Result struct {
	// Flattened is the new text of the record, if it was flattened.
	Flattened string
	// Split holds the records that the SPF record was split into, keyed by
	// FQDN. The key "@" is the original record. It is nil if the record was
	// not split.
	Split map[string][]string
}

// Process flattens and/or splits the SPF record text as directed by a TXT
// record's metadata:
//
//   - flatten: the domains to flatten (see Flatten).
//   - keepIgnoredRedirects: "true" to keep ignored redirect= modifiers.
//   - split: the label pattern of the records to split into (must contain %d).
//   - overhead1: bytes to reserve in the first split record (default 0).
//   - txtMaxSize: the maximum size of each split record (default 255).
//
// labelFQDN is the record's name and zone is the name of its domain. A
// record whose metadata asks for neither flattening nor splitting is left
// alone, and dnsres is not used.
//
// Problems that do not stop processing are returned as warnings. If err is
// not nil the record must be left unchanged.
func Process(text, labelFQDN, zone string, meta map[string]string, dnsres Resolver) (res Result, warnings []error, err error) {
	if meta["flatten"] == "" && meta["split"] == "" {
		return res, nil, nil
	}

	rec, err := Parse(text, dnsres)
	if err != nil {
		return res, nil, err
	}

	if flatten, ok := meta["flatten"]; ok && strings.HasPrefix(text, "v=spf1") {
		var opts []FlattenOption
		if meta["keepIgnoredRedirects"] == "true" {
			opts = append(opts, KeepIgnoredRedirects())
		}
		rec = rec.Flatten(flatten, opts...)
		res.Flattened = rec.TXT()
	}

	split, ok := meta["split"]
	if !ok {
		return res, warnings, nil
	}

	// overhead1: The first segment of the SPF record needs to be shorter
	// than the others due to the overhead of other (non-SPF) txt records.
	// If there are (for example) 50 bytes of txt records also on this
	// domain record, setting overhead1=50 reduces the maxLen by 50. It only
	// affects the first part of the split.
	overhead1 := 0
	if oh, ok := meta["overhead1"]; ok {
		i, err := strconv.Atoi(oh)
		if err != nil {
			warnings = append(warnings, fmt.Errorf("split overhead1 %q is not an int", oh))
		}
		overhead1 = i
	}

	// Default txtMaxSize will not result in multiple TXT strings
	txtMaxSize := 255
	if oh, ok := meta["txtMaxSize"]; ok {
		i, err := strconv.Atoi(oh)
		if err != nil {
			warnings = append(warnings, fmt.Errorf("split txtMaxSize %q is not an int", oh))
		}
		txtMaxSize = i
	}

	if !strings.Contains(split, "%d") {
		warnings = append(warnings, fmt.Errorf("split format `%s` in `%s` is not proper format (missing %%d)", split, labelFQDN))
		return res, warnings, nil
	}
	res.Split = rec.TXTSplit(labelFQDN, split+"."+zone, overhead1, txtMaxSize)
	return res, warnings, nil
}
