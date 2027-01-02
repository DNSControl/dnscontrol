package models

import (
	"fmt"
	"slices"
	"strings"

	dnsv2 "codeberg.org/miekg/dns"
	dnsutilv2 "codeberg.org/miekg/dns/dnsutil"
	"github.com/DNSControl/dnscontrol/v5/pkg/domaintags"
	"github.com/DNSControl/dnscontrol/v5/pkg/mustbe"
	nrc "github.com/DNSControl/dnscontrol/v5/pkg/nrc"
	"github.com/DNSControl/dnscontrol/v5/pkg/privatetypes"
	"github.com/DNSControl/dnscontrol/v5/pkg/ptrmagic"
	"golang.org/x/net/idna"
)

// NewRecordConfig constructs a models.NewRecord().
//
// It may seem odd that this is a method of DomainConfig but it makes sense if
// you consider that a RecordConfig lives in the context of its DomainConfig.
// For example, the need to shorten a FQDN requires knowing the domain's name,
// which is stored in a DomainConfig.
// Behavior can be modified by sending an optional nrc.Flag struct as the last arg.
func (dc *DomainConfig) NewRecordConfig(name string, ttl uint32, typeAny any, args ...any) (*RecordConfig, error) {
	mustbe.ValidArgs(args)
	typeNum, err := anyToTypeNum(typeAny)
	if err != nil {
		return nil, err
	}

	// if last arg is type nrc.Flags, assign it to isEnabled then remove it from the args array.
	var isEnabled nrc.Flags
	if len(args) > 0 {
		if f, ok := args[len(args)-1].(nrc.Flags); ok {
			isEnabled = f
			args = slices.Delete(args, len(args)-1, len(args))
		}
	}

	// SrvWeirdSplit
	if isEnabled.SrvWeirdSplit && len(args) == 2 {
		isEnabled.SrvWeirdSplit = false
		return dc.NewRecordConfigParse(name, ttl, typeNum, fmt.Sprintf("%d %s", args[0], args[1].(string)), isEnabled)
	}
	// TargetIsFqdnNoDot
	// Passed to downstream functions.

	// TxtDontParse
	if isEnabled.TxtDontParse {
		panic("NewRecordConfig() incompatible with TxtDontParse")
	}

	f, ok := privatetypes.TypeToMakeRDATA[typeNum]
	if !ok {
		return nil, fmt.Errorf("NewRecordConfig: failed TypeToMakeRDATA[%d] == nil", typeNum)
	}
	rd, err := f(dc.Name, nil, isEnabled, args...)
	if err != nil {
		return nil, fmt.Errorf("NewRecordConfig: Failed to create RDATA for type %d: %w", typeNum, err)
	}

	return newRecordConfigHelper(dc.Name, name, ttl, typeNum, rd, nil)
}

// NewRecordConfigParse is like NewRecordConfig but the fields of the record
// come from parsing data which is assumed to be in RFC1038 Zonefile format.
// Behavior can be modified by sending an optional nrc.Flag struct.
func (dc *DomainConfig) NewRecordConfigParse(name string, ttl uint32, typeAny any, data string, rcflag ...nrc.Flags) (*RecordConfig, error) {
	typeNum, err := anyToTypeNum(typeAny)
	if err != nil {
		return nil, err
	}

	var isEnabled nrc.Flags
	switch len(rcflag) {
	case 0:
	case 1:
		isEnabled = rcflag[0]
	default:
		panic(fmt.Sprintf("NewRecordConfigParse() called with multiple flags: %v", rcflag))
	}

	// SrvWeirdSplit
	if isEnabled.SrvWeirdSplit {
		panic("NewRecordConfigParse() incompatible with SrvWeirdSplit")
	}

	// TargetIsFqdnNoDot
	origin := dc.Name
	if isEnabled.TargetIsFqdnNoDot {
		origin = ""
	}

	// TxtDontParse
	if isEnabled.TxtDontParse && typeNum == dnsv2.TypeTXT {
		isEnabled.TxtDontParse = false
		return dc.NewRecordConfig(name, ttl, typeNum, data, isEnabled)
	}

	rd, err := myNewData(typeNum, data, origin)
	if err != nil {
		return nil, err
	}
	return newRecordConfigHelper(dc.Name, name, ttl, typeNum, rd, nil)
}

func myNewData(typeNum uint16, contents string, origin string) (dnsv2.RDATA, error) {
	switch typeNum {

	case dnsv2.TypeTXT:
		// NewData expects quotes around TXT contents.
		if len(contents) > 0 && (contents[0] != '"' && contents[len(contents)-1] != '"') {
			contents = `"` + contents + `"`
		}

	}

	rd2, err := dnsv2.NewData(typeNum, contents, origin+".")
	if err != nil {
		return nil, fmt.Errorf("NewData(%d, %q, %q) failed: %w", typeNum, contents, origin+".", err)
	}
	// We do not need to call normalizeRDATA here because every caller to
	// myNewData eventually passes the result to SetRDATA (directly, or via
	// newRecordConfigHelper), which calls normalizeRDATA.
	return rd2, nil
}

// NewRecordConfigForRRv2toRC is like NewRecordConfig but takes an RDATA. It
// should only be used by RRv2toRC. It is not intended for general use.
func (dc *DomainConfig) NewRecordConfigForRRv2toRC(name string, ttl uint32, typeNum uint16, rd dnsv2.RDATA) (*RecordConfig, error) {
	return newRecordConfigHelper(dc.Name, name, ttl, typeNum, rd, nil)
}

// newRecordConfigFromDnsconfigjs is only for use by models.ImportRawRecords().
//
// This is similar to NewRecordConfig plus:
// * Processes name with the "dot rules" of dnsconfig.js.
// * Processes metadata.
// * Handles the D_EXTEND() "subdomain" concept on both the name and any targets.
//
// subdomain is the D_EXTEND() subdomain this record was declared under ("" if
// none). Relative targets (CNAME/MX/NS/SRV/ALIAS) are canonicalized relative to
// subdomain.zone, while the label is already relative to the zone, so the label
// machinery still uses dc.Name.
func (dc *DomainConfig) newRecordConfigFromDnsconfigjs(name string, ttl uint32, typeNum uint16, args []any, metadata map[string]string, subdomain string) (rc *RecordConfig, err error) {

	targetOrigin := dc.Name
	if subdomain != "" {
		targetOrigin = subdomain + "." + dc.Name
	}

	label, err := dc.LabelFromDnsconfigjs(name, subdomain)
	if err != nil {
		return nil, err
	}
	if typeNum == dnsv2.TypePTR {
		// PTR magic: In a reverse zone, a label that is an IP address is
		// replaced by its reversed form, relative to the zone.
		label, err = ptrmagic.Label(label, dc.Name)
		if err != nil {
			return nil, err
		}
	}

	maker, found := privatetypes.TypeToMakeRDATA[typeNum]
	if !found {
		return nil, fmt.Errorf("dnsconfigjs: no maker registered for type %s", dnsutilv2.TypeToString(typeNum))
	}

	// The args come from dnsconfig.js, so they are user input and must not
	// panic dnscontrol.  The mustbe.* helpers that the maker calls panic
	// on values they cannot convert; a malformed record must be reported
	// as an error instead of crashing dnscontrol with a panic.  Any other
	// panic is a bug in the maker; it is also reported as an error, with
	// its stack trace.
	defer func() {
		if r := recover(); r != nil {
			rc, err = nil, fmt.Errorf("dnsconfigjs: failed to create RDATA for type %s: %w", dnsutilv2.TypeToString(typeNum), recoveredError(r))
		}
	}()

	rd, err := maker(targetOrigin, metadata, nrc.Flags{EnforceOneDotPolicy: true, StrictParamChecking: true}, args...)
	if err != nil {
		return nil, fmt.Errorf("dnsconfigjs: failed to create RDATA for type %s: %w", dnsutilv2.TypeToString(typeNum), err)
	}

	return newRecordConfigHelper(dc.Name, label, ttl, typeNum, rd, metadata)
}

// newRecordConfigHelper is a helper.  if rd != nil, args is ignored.
// All valid RecordConfig structs come through this function. Everything else is questionable.
func newRecordConfigHelper(origin, name string, ttl uint32, typeNum uint16, rd dnsv2.RDATA, metadata map[string]string) (*RecordConfig, error) {

	rc := &RecordConfig{
		Type:     dnsutilv2.TypeToString(typeNum),
		TypeNum:  typeNum,
		TTL:      ttl,
		Metadata: metadata,
	}
	if err := rc.setLabelNames(origin, name); err != nil {
		return nil, err
	}
	if rc.Metadata == nil {
		rc.Metadata = map[string]string{}
	}
	rc.SetRDATA(rd)
	return rc, nil
}

// setLabelNames sets .Name, .NameUnicode, .NameFQDN and .NameFQDNUnicode from a
// label (relative to origin) and origin. The label may be ASCII or Unicode;
// "" and "@" mean the apex.
func (rc *RecordConfig) setLabelNames(origin, name string) error {
	if name == "" {
		name = "@"
	}
	origin = strings.ToLower(origin)

	nameASCII, err := makeLabelName(name)
	if err != nil {
		return err
	}
	nameUnicode, err := makeLabelNameUnicode(nameASCII)
	if err != nil {
		return err
	}
	nameFQDNASCII := makeLabelNameFQDN(origin, nameASCII)
	nameFQDNUnicode, err := makeNameFQDNUnicode(nameFQDNASCII)
	if err != nil {
		return err
	}

	rc.Name = nameASCII
	rc.NameUnicode = nameUnicode
	rc.NameFQDN = nameFQDNASCII
	rc.NameFQDNUnicode = nameFQDNUnicode
	return nil
}

func anyToTypeNum(a any) (uint16, error) {
	switch v := a.(type) {
	case uint16:
		return v, nil
	case int:
		return uint16(v), nil
	case string:
		typeNum, err := dnsutilv2.StringToType(v)
		if err == nil {
			return typeNum, nil
		}
		return 0, fmt.Errorf("anyToTypeNum(%q) failed: %w", v, err)
	}
	return 0, fmt.Errorf("anyToTypeNum called with unknown type: %T", a)
}

func makeLabelName(name string) (string, error) {
	nameASCII, err := domaintags.ToASCIILower(name)
	if err != nil {
		return "", err
	}

	// Avoid pointless duplication.
	if nameASCII == name {
		return name, nil
	}

	return nameASCII, err
}

func makeLabelNameUnicode(name string) (string, error) {
	nameUnicode, err := idna.ToUnicode(name)
	if err != nil {
		return "", err
	}
	// Avoid pointless duplication.
	if name == nameUnicode {
		return name, nil
	}
	return nameUnicode, nil
}

func makeLabelNameFQDN(origin, nameASCII string) string {
	if nameASCII == "@" {
		return origin
	}
	if strings.HasSuffix(nameASCII, ".") { // only needed by TestWriteZoneFileEach() and may be removed when that's gone. Otherwise this would be a failed assertion.
		return nameASCII[:len(nameASCII)-1]
	}
	return nameASCII + "." + origin
}

func makeNameFQDNUnicode(nameFQDN string) (string, error) {
	nameFQDNUnicode, err := idna.ToUnicode(nameFQDN)
	if err != nil {
		return "", err
	}
	// Avoid pointless duplication.
	if nameFQDNUnicode == nameFQDN {
		return nameFQDN, nil
	}
	return nameFQDNUnicode, nil
}
