package spflib

import (
	"errors"
	"fmt"
	"strings"
)

// SPFRecord stores the parts of an SPF record.
type SPFRecord struct {
	Parts []*SPFPart
}

// Lookups returns the number of DNS lookups required by s.
// NB(tlim): This needs to be in this file or "gopherjs build" fails.
func (s *SPFRecord) Lookups() int {
	count := 0
	for _, p := range s.Parts {
		if p.IsLookup {
			count++
		}
		if p.IncludeRecord != nil {
			count += p.IncludeRecord.Lookups()
		}
	}
	return count
}

// SPFPart stores a part of an SPF record, with attributes.
type SPFPart struct {
	Text          string
	IsLookup      bool
	IsModifier    bool // exp= or an unknown modifier; redirect= is not included
	IncludeRecord *SPFRecord
	IncludeDomain string
}

var qualifiers = map[byte]bool{
	'?': true,
	'~': true,
	'-': true,
	'+': true,
}

// Parse parses a raw SPF record.
func Parse(text string, dnsres Resolver) (*SPFRecord, error) {
	return parse(text, dnsres, nil)
}

func parse(text string, dnsres Resolver, chain []string) (*SPFRecord, error) {
	if !strings.HasPrefix(text, "v=spf1 ") {
		return nil, errors.New("not an SPF record")
	}
	parts := strings.Split(text, " ")
	rec := &SPFRecord{}
	for pi, part := range parts[1:] {
		if part == "" {
			continue
		}
		p := &SPFPart{Text: part}
		if qualifiers[part[0]] {
			part = part[1:]
		}
		lcpart := strings.ToLower(part) // We have seen "Ip4" instead of "ip4".  Let's be gracious and allow it.
		rec.Parts = append(rec.Parts, p)
		if lcpart == "all" {
			// all. nothing else matters.
			break
		} else if strings.HasPrefix(lcpart, "a") || strings.HasPrefix(lcpart, "mx") {
			p.IsLookup = true
		} else if strings.HasPrefix(lcpart, "ip4:") || strings.HasPrefix(lcpart, "ip6:") {
			// ip address, 0 lookups
			continue
		} else if strings.HasPrefix(lcpart, "include:") || strings.HasPrefix(lcpart, "redirect=") {
			// redirect is only partially implemented. redirect is a
			// complex and IMHO ambiguously defined feature.  We only
			// implement the most simple edge case: when it is the last item
			// in the string.  In that situation, it is the equivalent of
			// include:.
			if strings.HasPrefix(lcpart, "redirect=") {
				// pi + 2: because pi starts at 0 when it iterates starting on parts[1],
				// and because len(parts) is one bigger than the highest index.
				if (pi + 2) != len(parts) {
					return nil, fmt.Errorf("%s must be last item", part)
				}
				p.IncludeDomain = part[len("redirect="):]
			} else {
				p.IncludeDomain = part[len("include:"):]
			}
			p.IsLookup = true
			if dnsres != nil {
				if inChain(chain, p.IncludeDomain) {
					return nil, fmt.Errorf("SPF include loop: %s", strings.Join(append(chain, p.IncludeDomain), " -> "))
				}
				subRecord, err := dnsres.GetSPF(p.IncludeDomain)
				if err != nil {
					return nil, err
				}
				p.IncludeRecord, err = parse(subRecord, dnsres, append(chain, p.IncludeDomain))
				if err != nil {
					return nil, fmt.Errorf("in included SPF: %w", err)
				}
			}
		} else if strings.HasPrefix(lcpart, "exists:") || lcpart == "ptr" || strings.HasPrefix(lcpart, "ptr:") {
			p.IsLookup = true
		} else if isModifier(lcpart) {
			// exp= and unknown modifiers (RFC 7208 section 6) need no lookup.
			p.IsModifier = true
		} else {
			return nil, fmt.Errorf("unsupported SPF part %s", part)
		}
	}
	return rec, nil
}

// isModifier reports whether term is a modifier: name "=" value, where name is
// ALPHA *( ALPHA / DIGIT / "-" / "_" / "." ) (RFC 7208 section 4.6.1).
func isModifier(term string) bool {
	name, _, found := strings.Cut(term, "=")
	if !found || name == "" {
		return false
	}
	for i, c := range name {
		isAlpha := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
		if i == 0 && !isAlpha {
			return false
		}
		if !isAlpha && (c < '0' || c > '9') && c != '-' && c != '_' && c != '.' {
			return false
		}
	}
	return true
}

func inChain(chain []string, domain string) bool {
	for _, d := range chain {
		if strings.EqualFold(d, domain) {
			return true
		}
	}
	return false
}
