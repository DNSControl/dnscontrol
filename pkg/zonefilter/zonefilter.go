// Package zonefilter implements the filter lists used by the --zones,
// --providers, --populate-zones, --update-records and --update-delegations
// flags.
//
// A list is "all", "none", or a comma-separated list of items. "all" and
// "none" must be the only item. An empty list means "all". Empty items are
// ignored. An item that starts with "!" excludes; any other item includes.
//
// The items are checked in order and the first one that matches decides.
// If no item matches, the result is "exclude" if the list has any include
// item, and "include" if it has only exclude items. So "foo.com" selects
// only foo.com, and "!foo.com" selects everything except foo.com.
//
// An item is one of:
//
//   - A zone pattern, as accepted by "preview --domains":
//     "example.com", "*.example.com" (example.com and its subdomains),
//     "example.com!tag", "example.com!*" (any tag), "example.com!" (no tag),
//     "*!tag" (any zone with that tag). "*" alone matches every zone,
//     tagged or not. Other than "*" and a leading "*.", a zone pattern must
//     not contain "*". A pattern may be given in Unicode or punycode: it is
//     converted to punycode the same way dnsconfig.js zone names are.
//   - GROUP=value: matches zones in a group (see SET_ZONE_GROUPS()).
//     The value is a group name, a wildcard ("*" matches any run of
//     characters), "all" or "*" (the zone is in at least one group), or
//     "none" (the zone is in no group).
//   - PROVIDER=value: matches a creds.json entry name. The value is a name,
//     a wildcard, or "none". With Services, "none" matches a zone with no
//     SERVICE(); with Registrar, "none" is an error. "all" is an error:
//     use "*".
//
// Keys are uppercase and case-sensitive. Group and provider names are
// case-sensitive.
package zonefilter

import (
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/DNSControl/dnscontrol/v5/models"
)

// Target says what PROVIDER= matches.
type Target int

const (
	// Services means PROVIDER= matches the zone's SERVICE() creds entries.
	Services Target = iota
	// Registrar means PROVIDER= matches the zone's REGISTRAR() creds entry.
	Registrar
)

// Filter is a compiled filter list. The zero value selects nothing; use
// Compile.
type Filter struct {
	all, none   bool
	items       []item
	defaultKeep bool // The result if no item matches.
	hasProvider bool
	warnings    []string
}

type kind int

const (
	kindZone kind = iota
	kindGroup
	kindProvider
)

// zonePattern is a parsed zone pattern such as "*.example.com!tag".
type zonePattern struct {
	name    string // Punycode, lowercase: "*", "*.example.com" or "example.com".
	tag     string // The part after "!": "", "*" or a tag.
	hasBang bool   // The pattern has a "!".
}

type item struct {
	text    string // As given, for messages.
	exclude bool
	kind    kind
	zone    zonePattern // kindZone
	value   string      // kindGroup, kindProvider: name or glob
	any     bool        // GROUP=all, GROUP=*, PROVIDER=*
	none    bool        // GROUP=none, PROVIDER=none
}

// Compile parses a filter list. t says what PROVIDER= items match.
func Compile(list string, t Target) (*Filter, error) {
	list = strings.TrimSpace(list)
	switch {
	case list == "" || strings.EqualFold(list, "all"):
		return &Filter{all: true}, nil
	case strings.EqualFold(list, "none"):
		return &Filter{none: true}, nil
	}

	f := &Filter{defaultKeep: true}
	var unconditional string // The first item that matches everything.
	var unreachable []string
	for s := range strings.SplitSeq(list, ",") {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		it, err := parseItem(s, t)
		if err != nil {
			return nil, err
		}
		if !it.exclude {
			f.defaultKeep = false
		}
		if it.kind == kindProvider {
			f.hasProvider = true
		}
		if unconditional != "" {
			unreachable = append(unreachable, s)
		} else if it.kind == kindZone && it.zone.name == "*" && !it.zone.hasBang {
			unconditional = s
		}
		f.items = append(f.items, it)
	}
	if len(unreachable) != 0 {
		f.warnings = append(f.warnings, fmt.Sprintf("in %q, nothing after %q can match: %s",
			list, unconditional, strings.Join(unreachable, ",")))
	}
	if len(f.items) == 0 {
		f.all = true
	}
	return f, nil
}

func parseItem(s string, t Target) (item, error) {
	it := item{text: s}
	body := s
	if strings.HasPrefix(body, "!") {
		it.exclude = true
		body = body[1:]
		if body == "" {
			return it, fmt.Errorf("%q: nothing to exclude", s)
		}
	}
	if strings.EqualFold(body, "all") || strings.EqualFold(body, "none") {
		return it, fmt.Errorf("%q: %q must be the only item in the list", s, body)
	}
	if strings.HasPrefix(body, "!") {
		return it, fmt.Errorf("%q: an item may start with only one '!'", s)
	}

	key, value, isKey := strings.Cut(body, "=")
	if !isKey {
		it.kind = kindZone
		if err := checkZonePattern(body); err != nil {
			return it, fmt.Errorf("%q: %w", s, err)
		}
		name, tag, hasBang := strings.Cut(body, "!")
		// Normalize the name (case, punycode) with the same code that sets
		// DomainConfig.Name, so that the two compare exactly.
		dc, err := models.NewDomainConfig(name)
		if err != nil {
			return it, fmt.Errorf("%q: %w", s, err)
		}
		it.zone = zonePattern{name: dc.Name, tag: tag, hasBang: hasBang}
		return it, nil
	}

	if value == "" {
		return it, fmt.Errorf("%q: %s= needs a value", s, key)
	}
	if err := checkValueChars(value); err != nil {
		return it, fmt.Errorf("%q: %w", s, err)
	}
	switch key {
	case "GROUP":
		it.kind = kindGroup
		switch {
		case strings.EqualFold(value, "all") || value == "*":
			it.any = true
		case strings.EqualFold(value, "none"):
			it.none = true
		case !strings.Contains(value, "*"):
			if err := models.ValidateZoneGroupName(value); err != nil {
				return it, fmt.Errorf("%q: %w", s, err)
			}
			it.value = value
		default:
			it.value = value
		}
	case "PROVIDER":
		it.kind = kindProvider
		switch {
		case strings.EqualFold(value, "all"):
			return it, fmt.Errorf("%q: use PROVIDER=* to match all providers", s)
		case strings.EqualFold(value, "none"):
			if t == Registrar {
				return it, fmt.Errorf("%q: every zone has a registrar, so PROVIDER=none is not allowed here", s)
			}
			it.none = true
		case value == "*":
			it.any = true
		default:
			it.value = value
		}
	default:
		if strings.EqualFold(key, "GROUP") || strings.EqualFold(key, "PROVIDER") {
			return it, fmt.Errorf("%q: keys are uppercase: use %s=", s, strings.ToUpper(key))
		}
		return it, fmt.Errorf("%q: unknown key %q (valid keys: GROUP, PROVIDER)", s, key)
	}
	return it, nil
}

// checkZonePattern rejects a trailing dot, and a "*" anywhere but the
// whole name or a leading "*.": such patterns would silently match nothing.
func checkZonePattern(p string) error {
	name, _, _ := strings.Cut(p, "!")
	if strings.HasSuffix(name, ".") {
		return fmt.Errorf("a zone name must not end with a dot")
	}
	if name == "*" {
		return nil
	}
	if strings.Contains(strings.TrimPrefix(name, "*."), "*") {
		return fmt.Errorf(`in a zone name, "*" may only be the whole name or a leading "*."`)
	}
	return nil
}

// checkValueChars rejects characters that can't be in a group or provider
// name that a filter can select.
func checkValueChars(v string) error {
	if strings.ContainsAny(v, "=!") || strings.ContainsFunc(v, unicode.IsSpace) {
		return fmt.Errorf("value %q must not contain '=', '!' or whitespace", v)
	}
	return nil
}

// ProviderNameProblem returns why a creds.json entry name can't be
// selected exactly by PROVIDER=, or "" if it can.
func ProviderNameProblem(name string) string {
	switch {
	case name == "":
		return "it is empty"
	case strings.EqualFold(name, "all") || strings.EqualFold(name, "none"):
		return fmt.Sprintf("%q is a reserved word", name)
	case strings.ContainsAny(name, ",=*!") || strings.ContainsFunc(name, unicode.IsSpace):
		return "it contains a comma, '=', '*', '!' or whitespace"
	}
	return ""
}

// Warnings returns problems found by Compile that are not errors, such as
// items that can never match.
func (f *Filter) Warnings() []string { return f.warnings }

// HasProviderItem reports whether the list has a PROVIDER= item.
func (f *Filter) HasProviderItem() bool { return f.hasProvider }

// IsAll reports whether the filter selects everything ("all" or empty).
func (f *Filter) IsAll() bool { return f.all }

// IsNone reports whether the filter is "none".
func (f *Filter) IsNone() bool { return f.none }

// Match reports whether the filter selects the pair (zone, provider).
// provider is a creds.json entry name: a SERVICE() entry for a Services
// filter, the REGISTRAR() entry for a Registrar filter. With Services, ""
// means the zone has no SERVICE().
func (f *Filter) Match(dc *models.DomainConfig, provider string) bool {
	return f.match(dc.Name, dc.Tag, dc.ZoneGroups, provider)
}

// match is Match with the zone's fields passed individually: name is the
// zone name in punycode (DomainConfig.Name) and tag its split horizon tag
// (DomainConfig.Tag, "" if untagged).
func (f *Filter) match(name, tag string, groups []string, provider string) bool {
	if f.all {
		return true
	}
	if f.none {
		return false
	}
	for _, it := range f.items {
		var m bool
		switch it.kind {
		case kindZone:
			m = it.zone.match(name, tag)
		case kindGroup:
			switch {
			case it.any:
				m = len(groups) != 0
			case it.none:
				m = len(groups) == 0
			default:
				m = slices.ContainsFunc(groups, func(g string) bool { return glob(it.value, g) })
			}
		case kindProvider:
			switch {
			case it.any:
				m = provider != ""
			case it.none:
				m = provider == ""
			default:
				m = provider != "" && glob(it.value, provider)
			}
		}
		if m {
			return !it.exclude
		}
	}
	return f.defaultKeep
}

// match reports whether the pattern matches the zone with this name
// (punycode, lowercase) and tag. It is the per-item logic of
// domaintags.PermitList.Permitted (in the old preview/push), except that "*" with no "!" matches
// tagged zones too.
func (p zonePattern) match(name, tag string) bool {
	switch {
	case !p.hasBang:
		// "*" matches every zone. Any other name without "!" matches
		// only untagged zones.
		if p.name == "*" {
			return true
		}
		if tag != "" {
			return false
		}
	case p.tag == "*":
		// "name!*" matches only zones with a non-empty tag.
		if tag == "" {
			return false
		}
	case p.tag == "":
		// "name!" matches only untagged zones.
		if tag != "" {
			return false
		}
	default:
		if tag != p.tag {
			return false
		}
	}

	// The tag matches; now the name.
	if p.name == "*" {
		return true
	}
	if suffix, ok := strings.CutPrefix(p.name, "*."); ok {
		return name == suffix || strings.HasSuffix(name, "."+suffix)
	}
	return name == p.name
}

// glob reports whether s matches pattern, where "*" matches any run of
// characters (including none) and every other character matches itself.
func glob(pattern, s string) bool {
	parts := strings.Split(pattern, "*")
	if len(parts) == 1 {
		return pattern == s
	}
	last := parts[len(parts)-1]
	if len(s) < len(parts[0])+len(last) || !strings.HasPrefix(s, parts[0]) || !strings.HasSuffix(s, last) {
		return false
	}
	s = s[len(parts[0]) : len(s)-len(last)]
	for _, p := range parts[1 : len(parts)-1] {
		i := strings.Index(s, p)
		if i < 0 {
			return false
		}
		s = s[i+len(p):]
	}
	return true
}
