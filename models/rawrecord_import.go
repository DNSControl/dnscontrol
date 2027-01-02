package models

import (
	"fmt"

	dnsutilv2 "codeberg.org/miekg/dns/dnsutil"

	"github.com/DNSControl/dnscontrol/v5/pkg/domaintags"
	"github.com/DNSControl/dnscontrol/v5/pkg/txtutil"
)

// ImportRawRecords iterates over the dc.RawRecords from each domain,
// converting each to a RecordConfig and deleting the raw version (to save
// memory). This is how records get from dnsconfig.js to dc.Records, or to
// dc.EnsureAbsent if they are tagged with ENSURE_ABSENT_REC().
func (config *DNSConfig) ImportRawRecords() error {
	// subdomainToASCII converts a D_EXTEND() subdomain to its IDNA (punycode)
	// form. IDNA conversion is comparatively expensive and every record in a
	// D_EXTEND block shares the same subdomain value, so the results are
	// memoized (keyed by the raw subdomain) across the whole import.
	subdomainCache := map[string]string{}
	subdomainToASCII := func(s string) (string, error) {
		if s == "" {
			return "", nil
		}
		if a, ok := subdomainCache[s]; ok {
			return a, nil
		}
		a, err := domaintags.ToASCIILower(s)
		if err != nil {
			return "", err
		}
		subdomainCache[s] = a
		return a, nil
	}

	for _, dc := range config.Domains {
		for _, rawRec := range dc.RawRecords {
			filePos := FixPosition(rawRec.FilePos)
			typeName := rawRec.Type

			// A record without an explicit TTL gets the default.
			ttl := rawRec.TTL
			if ttl == 0 {
				ttl = DefaultTTL
			}

			// NB(tlim): We check if something is a builder first because LOC could be a builder or a dnsrdatav2.
			if IsBuilder(typeName) {
				// Builders get the D_EXTEND() subdomain in IDNA form, as
				// non-builder records do.
				subdomain, err := subdomainToASCII(rawRec.SubDomain)
				if err != nil {
					return fmt.Errorf("subdomain error at %s [%s(%s)]: %w", filePos, typeName, txtutil.ZoneifyManyAny(rawRec.Args), err)
				}
				records, err := dc.runBuilder(typeName, ttl, rawRec.Args, subdomain)
				if err != nil {
					return err
				}
				// Annotate the .FilePos and .SubDomain on all generated records.
				// Types that D_EXTEND() does not relabel get no .SubDomain, as
				// in the non-builder path below.
				for _, record := range records {
					record.FilePos = filePos
					if !subdomainExcludedTypes[record.Type] {
						record.SubDomain = subdomain
					}
				}
				// Generation complete!  Append the results.
				dc.addImportedRecords(rawRec, records...)
			} else {
				typeNum, err := dnsutilv2.StringToType(typeName)
				if err != nil {
					return fmt.Errorf("unknown record type at %s [%s(%s)]: %w", filePos, typeName, txtutil.ZoneifyManyAny(rawRec.Args), err)
				}

				// Apply D_EXTEND() subdomain label rewriting (in Go, on
				// post-IDNA strings). Excluded types keep their label as-is.
				// The subdomain is converted to IDNA (punycode) once and reused
				// for the label, the target origin, and rec.SubDomain.
				subdomain := rawRec.SubDomain
				if subdomainExcludedTypes[typeName] {
					subdomain = ""
				} else {
					subdomain, err = subdomainToASCII(subdomain)
					if err != nil {
						return fmt.Errorf("subdomain error at %s [%s(%s)]: %w", filePos, typeName, txtutil.ZoneifyManyAny(rawRec.Args), err)
					}
				}
				mm, err := mergeMetas(rawRec.Metas)
				if err != nil {
					return fmt.Errorf("metadata error at %s [%s(%s)]: %w", filePos, typeName, txtutil.ZoneifyManyAny(rawRec.Args), err)
				}

				// The args come from dnsconfig.js, so they are user input and
				// must not panic dnscontrol.  Guard the label before using it.
				if len(rawRec.Args) == 0 {
					return fmt.Errorf("missing label (first arg) at %s [%s()]", filePos, typeName)
				}
				label, ok := rawRec.Args[0].(string)
				if !ok {
					return fmt.Errorf("label (first arg) at %s [%s(%s)] must be a string, got %T", filePos, typeName, txtutil.ZoneifyManyAny(rawRec.Args), rawRec.Args[0])
				}

				rec, err := dc.newRecordConfigFromDnsconfigjs(label, ttl, typeNum, rawRec.Args[1:], mm, subdomain)
				if err != nil {
					return fmt.Errorf("ImportRawRecords error at %s [%s(%s)]: %w", filePos, typeName, txtutil.ZoneifyManyAny(rawRec.Args), err)
				}
				rec.FilePos = filePos
				rec.SubDomain = subdomain
				if rec.Metadata, err = mergeMetas(rawRec.Metas); err != nil {
					return fmt.Errorf("metadata error at %s [%s(%s)]: %w", filePos, typeName, txtutil.ZoneifyManyAny(rawRec.Args), err)
				}
				if _, ok := rec.Metadata["ignore_name_disable_safety_check"]; ok {
					return fmt.Errorf("metadata error at %s [%s(%s)]: IGNORE_NAME_DISABLE_SAFETY_CHECK no longer supported. Please use DISABLE_IGNORE_SAFETY_CHECK for the entire domain", filePos, typeName, txtutil.ZoneifyManyAny(rawRec.Args))
				}

				// The stutter check catches labels that mistakenly include the
				// zone name. It is skipped when the record opts out via
				// skip_fqdn_check. In reverse zones, full reverse names (e.g.
				// from REV()) have already been made relative by
				// LabelFromDnsconfigjs, so they do not trigger it.
				if err := CheckStutter(rec, dc.Name); err != nil {
					return err
				}

				// Conversion complete!  Append it.
				dc.addImportedRecords(rawRec, rec)
			}

			// We're never going to see this rawRec again. Free its Args.
			clear(rawRec.Args)
			rawRec.Args = nil
		}

		// We're never going to see these RawRecords again. Let them go.
		dc.RawRecords = nil
	}

	return nil
}

// addImportedRecords appends the records generated from rawRec to the list they
// belong to. Records tagged with ENSURE_ABSENT_REC() must not be in dc.Records,
// because everything in that list is created at the provider.
func (dc *DomainConfig) addImportedRecords(rawRec RawRecordConfig, recs ...*RecordConfig) {
	if rawRec.EnsureAbsent {
		dc.EnsureAbsent = append(dc.EnsureAbsent, recs...)
		return
	}
	dc.Records = append(dc.Records, recs...)
}
