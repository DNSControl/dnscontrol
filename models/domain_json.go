package models

import (
	"encoding/json"
	"fmt"
	"strings"
)

// UnmarshalJSON unmarshals a DomainConfig, then rebuilds the name fields of
// its records.
//
// RecordConfig.NameFQDN and .NameFQDNUnicode are not serialized (json:"-"),
// and RecordConfig.UnmarshalJSON can not rebuild them because it does not
// know the domain. Without this, records decoded from an IR file (--ir)
// have an empty FQDN and FQDN-based validation (checkDuplicates and
// friends) reports bogus errors for valid zones. See issue #4854.
func (dc *DomainConfig) UnmarshalJSON(data []byte) error {
	type domainConfigAlias DomainConfig // Avoid infinite recursion.
	if err := json.Unmarshal(data, (*domainConfigAlias)(dc)); err != nil {
		return err
	}

	// The JSON that dnsconfig.js produces (pkg/js) has its records in
	// "rawrecords", not "records", and its name is still raw (it may be
	// mixed case or carry a "!tag") until PopulateNamesFromRaw runs. That
	// case must return here: names built from a raw domain name are wrong.
	if len(dc.Records) == 0 && len(dc.EnsureAbsent) == 0 {
		return nil
	}
	if dc.Name == "" {
		return fmt.Errorf("domain has records but no name")
	}
	if strings.HasSuffix(dc.Name, ".") {
		return fmt.Errorf("domain %q: name must not end with a dot", dc.Name)
	}
	for _, recs := range []Records{dc.Records, dc.EnsureAbsent} {
		for _, rc := range recs {
			if rc == nil {
				continue // Reported later by DNSConfig.PostProcess.
			}
			label := rc.GetLabel()
			if strings.HasSuffix(label, ".") {
				return fmt.Errorf("domain %q: record name %q must not end with a dot", dc.Name, label)
			}
			if err := rc.setLabelNames(dc.Name, label); err != nil {
				return fmt.Errorf("domain %q: record name %q: %w", dc.Name, label, err)
			}
		}
	}
	return nil
}
