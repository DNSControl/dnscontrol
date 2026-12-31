package normalize

import (
	"cmp"
	"maps"
	"slices"
	"strings"

	dnsv2 "codeberg.org/miekg/dns"
	"github.com/DNSControl/dnscontrol/v5/models"
	"github.com/DNSControl/dnscontrol/v5/pkg/nameutil"
	"github.com/DNSControl/dnscontrol/v5/pkg/spflib"
)

func sortedKeys[K cmp.Ordered, V any](m map[K]V) []K {
	keys := make([]K, len(m))
	i := 0
	for k := range m {
		keys[i] = k
		i++
	}
	slices.Sort(keys)
	return keys
}

// newSPFCache returns the resolver used to flatten SPF records. Tests replace it
// so that they do not use the network.
var newSPFCache = func() (spflib.CachingResolver, error) {
	return spflib.NewCache("spfcache.json")
}

// flattenSPFs flattens and splits the TXT records whose metadata asks for it
// (see spflib.Process).
func flattenSPFs(cfg *models.DNSConfig) []error {
	var cache spflib.CachingResolver
	var errs []error
	var err error
	for _, domain := range cfg.Domains {
		for _, txt := range domain.Records.GetByType("TXT") {
			if txt.Metadata["flatten"] == "" && txt.Metadata["split"] == "" {
				continue
			}
			if cache == nil {
				cache, err = newSPFCache()
				if err != nil {
					return []error{err}
				}
			}

			res, warnings, err := spflib.Process(txt.GetTargetTXTJoined(), txt.GetLabelFQDN(), domain.Name, txt.Metadata, cache)
			for _, w := range warnings {
				errs = append(errs, warningf("%w", w))
			}
			if err != nil {
				errs = append(errs, err)
				continue
			}

			if res.Flattened != "" {
				if err := txt.SetTargetTXT(res.Flattened); err != nil {
					errs = append(errs, err)
					continue
				}
			}
			for _, name := range sortedKeys(res.Split) {
				txts := res.Split[name] // name is "@" or an FQDN.
				if name == "@" {
					if err := txt.SetTargetTXTs(txts); err != nil {
						errs = append(errs, err)
					}
				} else {
					// txts is the record's text, already cut into strings of
					// at most 255 bytes. NewRecordConfig takes the text whole
					// and cuts it the same way.
					rec, err := domain.NewRecordConfig(nameutil.ToShort(name, domain.Name), txt.TTL, dnsv2.TypeTXT, strings.Join(txts, ""))
					if err != nil {
						errs = append(errs, err)
						continue
					}
					// The split records carry the metadata and origin of the
					// record they were split from.
					rec.Metadata = maps.Clone(txt.Metadata)
					rec.FilePos = txt.FilePos
					rec.SubDomain = txt.SubDomain
					domain.Records = append(domain.Records, rec)
				}
			}
		}
	}
	if cache == nil {
		return errs
	}
	// check if cache is stale
	for _, e := range cache.ResolveErrors() {
		errs = append(errs, warningf("problem resolving SPF record: %w", e))
	}
	if len(cache.ResolveErrors()) == 0 {
		changed := cache.ChangedRecords()
		if len(changed) > 0 {
			if err := cache.Save("spfcache.updated.json"); err != nil {
				errs = append(errs, err)
			} else if cache.IsCachePreserved() {
				// Only warn if we loaded an existing cache file. The file is still created, which helps people enable this feature.
				errs = append(errs, warningf("%d spf record lookups are out of date with cache (%s).\nWrote changes to spfcache.updated.json. Please rename and commit:\n    $ mv spfcache.updated.json spfcache.json\n    $ git commit -m 'Update spfcache.json' spfcache.json", len(changed), strings.Join(changed, ",")))
			}
		}
	}
	return errs
}
