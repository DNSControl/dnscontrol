package noderings

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/DNSControl/dnscontrol/v5/models"
)

// managedTypes are the record types DNSControl manages at NodeRings. Other
// types the API returns (CERT, HINFO) are left alone.
var managedTypes = map[string]bool{
	"A": true, "AAAA": true, "ALIAS": true, "CAA": true, "CNAME": true, "DNAME": true,
	"DS": true, "HTTPS": true, "LOC": true, "MX": true, "NAPTR": true, "NS": true,
	"OPENPGPKEY": true, "PTR": true, "RP": true, "SMIMEA": true, "SRV": true, "SSHFP": true, "SVCB": true, "TLSA": true,
	"TXT": true,
}

// skipRRset reports whether a record set from the API is invisible to DNSControl:
// the records NodeRings manages itself (SOA, apex NS, apex DS) and types
// DNSControl does not manage here.
func skipRRset(set rrset) bool {
	if set.System {
		return true
	}
	t := strings.ToUpper(set.Type)
	if !managedTypes[t] {
		return true
	}
	return t == "NS" && isApex(set.Name)
}

func isApex(name string) bool {
	n := strings.TrimSpace(name)
	return n == "" || n == "@"
}

// labelFromAPI turns an API name ("@", "www", or an absolute "www.example.com.")
// into a DNSControl label.
func labelFromAPI(dc *models.DomainConfig, name string) string {
	n := strings.ToLower(strings.TrimSpace(name))
	switch {
	case isApex(n):
		return "@"
	case strings.HasSuffix(n, "."):
		return dc.LabelFromFQDNWithDot(n)
	case n == dc.Name || strings.HasSuffix(n, "."+dc.Name):
		return dc.LabelFromFQDNNoDot(n)
	}
	return dc.LabelFromShort(n)
}

// toRC converts one API record set to RecordConfigs, one per value.
func toRC(dc *models.DomainConfig, set rrset) (models.Records, error) {
	label := labelFromAPI(dc, set.Name)
	rtype := strings.ToUpper(set.Type)
	out := make(models.Records, 0, len(set.RData))
	for _, value := range set.RData {
		rc, err := dc.NewRecordConfigParse(label, uint32(set.TTL), rtype, strings.TrimSpace(value))
		if err != nil {
			return nil, fmt.Errorf("NodeRings: could not read the %s record %q at %q: %w", rtype, value, set.Name, err)
		}
		rc.Original = set
		out = append(out, rc)
	}
	return out, nil
}

// toNative builds the API record set for the desired records of one name and type.
func toNative(rcs models.Records) rrset {
	set := rrset{
		Name: rcs[0].GetLabel(), // "@" for the apex
		Type: rcs[0].Type,
		TTL:  flexInt(rcs[0].TTL),
	}
	for _, rc := range rcs {
		set.RData = append(set.RData, normalizeRData(rc.Type, rc.GetRDATA().String()))
	}
	return set
}

// svcParamQuoted matches key="value" service parameters of HTTPS and SVCB records.
var svcParamQuoted = regexp.MustCompile(`([A-Za-z][A-Za-z0-9-]*)="([A-Za-z0-9,.:_-]+)"`)

// normalizeRData rewrites a few values into the spelling the NodeRings API
// accepts. The API answers 503 for the quoted and zero-padded forms below.
//   - HTTPS and SVCB: plain parameter values must not be quoted (port=80, not
//     port="80"). Values with other characters, such as ech, keep their quotes.
//   - LOC: degrees, minutes and seconds must not have leading zeros ("6", not "06"),
//     seconds have three decimals, and altitude, size and precisions have two
//     and an "m" ("30.00m", not "30m").
func normalizeRData(rtype, rdata string) string {
	switch rtype {
	case "HTTPS", "SVCB":
		return svcParamQuoted.ReplaceAllString(rdata, "$1=$2")
	case "LOC":
		fields := strings.Fields(rdata)
		if len(fields) != 12 {
			return rdata
		}
		for _, i := range []int{0, 1, 4, 5} {
			fields[i] = trimLeadingZeros(fields[i])
		}
		for _, i := range []int{2, 6} {
			fields[i] = fixedDecimals(fields[i], 3, "")
		}
		for i := 8; i <= 11; i++ {
			fields[i] = fixedDecimals(fields[i], 2, "m")
		}
		return strings.Join(fields, " ")
	}
	return rdata
}

// fixedDecimals writes a number with a fixed count of decimals and a unit suffix.
func fixedDecimals(s string, decimals int, unit string) string {
	f, err := strconv.ParseFloat(strings.TrimSuffix(s, "m"), 64)
	if err != nil {
		return s
	}
	return strconv.FormatFloat(f, 'f', decimals, 64) + unit
}

func trimLeadingZeros(s string) string {
	for len(s) > 1 && s[0] == '0' && s[1] != '.' {
		s = s[1:]
	}
	return s
}
