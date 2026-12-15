package models

import (
	"errors"
	"fmt"
	"maps"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	dnsv2 "codeberg.org/miekg/dns"
	"golang.org/x/net/idna"
)

func init() {
	RegisterBuilder("ACME_PERSIST_BUILDER", BuilderACMEPERSIST)
}

// The ACME "dns-persist-01" challenge: a TXT record at "_validation-persist"
// that stays in place and authorizes one ACME account of one CA to obtain
// certificates for the name.
//
// This follows draft-ietf-acme-dns-persist-04. It is not an RFC yet, and
// earlier revisions used a different record format ("accounturi="), which a
// CA that follows -04 must reject.
// https://datatracker.ietf.org/doc/draft-ietf-acme-dns-persist/
const acmePersistLabel = "_validation-persist"

// acmePersistOptions lists the options, sorted.
var acmePersistOptions = []string{"accountdigest", "issuer", "persistUntil", "wildcard"}

// issuer-domain-name of RFC 8659, Section 4.2:
//
//	issuer-domain-name = label *("." label)
//	label = (ALPHA / DIGIT) *( *("-") (ALPHA / DIGIT))
var acmePersistIssuerRE = regexp.MustCompile(`^[A-Za-z0-9]+(-+[A-Za-z0-9]+)*(\.[A-Za-z0-9]+(-+[A-Za-z0-9]+)*)*$`)

// accountdigest = <hash-alg>/<base64url-digest>: a Hash Name String of
// RFC 6920 and the digest in base64url without padding.
var acmePersistDigestRE = regexp.MustCompile(`^([a-z0-9]+(?:-[a-z0-9]+)*)/([A-Za-z0-9_-]+)$`)

// A SHA-256 digest is 32 octets, which is 43 characters in base64url without
// padding.
const acmePersistSHA256Length = 43

// BuilderACMEPERSIST implements ACME_PERSIST_BUILDER(), which generates the
// "_validation-persist" TXT record of the ACME dns-persist-01 challenge below
// a label.
//
// args is [label, options]. The options object is moved from the metadata list
// into the argument list by builderOptions() (pkg/js/helpers.js), so its
// values arrive as the JSON types dnsconfig.js produces.
//
// One call creates one record, which authorizes one account of one CA. To
// authorize several CAs, or several accounts, call the builder once for each.
func BuilderACMEPERSIST(dc *DomainConfig, ttl uint32, args []any, subdomain string) (Records, error) {
	var label string
	if len(args) > 0 {
		if s, ok := args[0].(string); ok {
			label = strings.TrimSpace(s)
		}
	}
	if label == "" {
		return nil, errors.New(`ACME_PERSIST_BUILDER: the first argument must be the label of the name to validate, for example ACME_PERSIST_BUILDER("@", { issuer: "ca.example", accountdigest: "sha-256/..." })`)
	}
	errPrefix := fmt.Sprintf("ACME_PERSIST_BUILDER(%q): ", label)

	if len(args) != 2 {
		return nil, fmt.Errorf("%sexpected the label and one options object, got %d arguments", errPrefix, len(args))
	}
	rawOpts, ok := args[1].(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%sthe second argument must be an options object, got %s", errPrefix, m365JSONType(args[1]))
	}

	value, err := acmePersistValue(errPrefix, rawOpts)
	if err != nil {
		return nil, err
	}

	// See BuilderM365: the D_EXTEND() subdomain arrives unconverted.
	subdomainASCII := subdomain
	if subdomainASCII != "" {
		subdomainASCII, err = idna.ToASCII(subdomainASCII)
		if err != nil {
			return nil, fmt.Errorf("%sthe D_EXTEND() subdomain %q is not a valid IDNA name: %w", errPrefix, subdomain, err)
		}
		subdomainASCII = strings.ToLower(subdomainASCII)
	}

	name, err := dc.LabelFromDnsconfigjs(label, subdomainASCII)
	if err != nil {
		return nil, fmt.Errorf("%s%w", errPrefix, err)
	}
	// For a wildcard the "*." is removed before the label is prepended, so
	// the record of "*.example.com" is the one of "example.com".
	if name == "*" || strings.HasPrefix(name, "*.") {
		return nil, fmt.Errorf("%sthe record cannot be below a wildcard; to allow wildcard certificates use the name without \"*.\" and set the option \"wildcard\" to true", errPrefix)
	}
	recordName := acmePersistLabel
	if name != "@" {
		recordName = acmePersistLabel + "." + name
	}

	rec, err := dc.NewRecordConfig(recordName, ttl, dnsv2.TypeTXT, value)
	if err != nil {
		return nil, fmt.Errorf("%scannot create the TXT record %q: %w", errPrefix, value, err)
	}
	rec.SubDomain = subdomainASCII
	return Records{rec}, nil
}

// acmePersistValue validates the options object and returns the content of the
// TXT record, which has the issue-value syntax of RFC 8659, Section 4.2.
func acmePersistValue(errPrefix string, rawOpts map[string]any) (string, error) {
	for _, name := range slices.Sorted(maps.Keys(rawOpts)) {
		if name == "accounturi" {
			return "", fmt.Errorf("%sthe option \"accounturi\" is from an earlier draft of dns-persist-01; CAs now reject such records. Use \"accountdigest\", which your ACME client reports", errPrefix)
		}
		if !slices.Contains(acmePersistOptions, name) {
			return "", fmt.Errorf("%sunknown option %q; valid options are %s", errPrefix, name, strings.Join(acmePersistOptions, ", "))
		}
	}

	// The CA compares the issuer and the digest exactly, without case
	// folding, so both are published as written.
	issuer, err := acmePersistString(errPrefix, rawOpts, "issuer")
	if err != nil {
		return "", err
	}
	if !acmePersistIssuerRE.MatchString(issuer) {
		return "", fmt.Errorf("%soption \"issuer\" must be the issuer domain name of the CA, for example \"letsencrypt.org\", without a trailing dot: %q", errPrefix, issuer)
	}

	digest, err := acmePersistString(errPrefix, rawOpts, "accountdigest")
	if err != nil {
		return "", err
	}
	m := acmePersistDigestRE.FindStringSubmatch(digest)
	if m == nil {
		return "", fmt.Errorf("%soption \"accountdigest\" must be a hash name, a slash and the digest in base64url without padding, for example \"sha-256/5SQm7n6tPh2-PlLbCKGnViTXX5z19SCN4cPGQHSk-kw\": %q", errPrefix, digest)
	}
	if m[1] == "sha-256" && len(m[2]) != acmePersistSHA256Length {
		return "", fmt.Errorf("%soption \"accountdigest\" has a sha-256 digest of %d characters; it must be %d: %q", errPrefix, len(m[2]), acmePersistSHA256Length, digest)
	}

	parts := []string{issuer, "accountdigest=" + digest}

	if raw, ok := rawOpts["wildcard"]; ok {
		wildcard, ok := raw.(bool)
		if !ok {
			return "", fmt.Errorf("%soption \"wildcard\" must be true or false, got %s", errPrefix, m365JSONType(raw))
		}
		if wildcard {
			parts = append(parts, "policy=wildcard")
		}
	}

	if raw, ok := rawOpts["persistUntil"]; ok {
		until, err := acmePersistUntil(errPrefix, raw)
		if err != nil {
			return "", err
		}
		parts = append(parts, "persistUntil="+strconv.FormatInt(until, 10))
	}

	return strings.Join(parts, "; "), nil
}

// acmePersistString reads a required option that is a string.
func acmePersistString(errPrefix string, rawOpts map[string]any, name string) (string, error) {
	raw, ok := rawOpts[name]
	if !ok {
		return "", fmt.Errorf("%sthe option %q is required", errPrefix, name)
	}
	s, ok := raw.(string)
	if !ok {
		return "", fmt.Errorf("%soption %q must be a string, got %s", errPrefix, name, m365JSONType(raw))
	}
	if s == "" {
		return "", fmt.Errorf("%soption %q must not be empty", errPrefix, name)
	}
	return s, nil
}

// acmePersistUntil reads the "persistUntil" option and returns it as a UNIX
// timestamp, which is what the record carries. It is either that timestamp, as
// a number or a string of digits, or a date and time in RFC 3339 format. A
// JavaScript Date arrives as the latter.
//
// A time in the past is not an error: the record is then merely expired, and
// refusing it would make a configuration that was valid yesterday fail today.
func acmePersistUntil(errPrefix string, raw any) (int64, error) {
	const hint = `a UNIX timestamp such as 1924992000, or a date and time such as "2031-01-01T00:00:00Z"`
	switch v := raw.(type) {
	case float64:
		// Above 2^53 a JavaScript number no longer holds every integer.
		if v < 0 || v != math.Trunc(v) || v > 1<<53 {
			return 0, fmt.Errorf("%soption \"persistUntil\" must be %s: %v", errPrefix, hint, v)
		}
		return int64(v), nil
	case string:
		s := strings.TrimSpace(v)
		if s != "" && strings.Trim(s, "0123456789") == "" {
			n, err := strconv.ParseInt(s, 10, 64)
			if err != nil {
				return 0, fmt.Errorf("%soption \"persistUntil\" is too large: %q", errPrefix, v)
			}
			return n, nil
		}
		t, err := time.Parse(time.RFC3339, s)
		if err != nil {
			return 0, fmt.Errorf("%soption \"persistUntil\" must be %s: %q", errPrefix, hint, v)
		}
		if t.Unix() < 0 {
			return 0, fmt.Errorf("%soption \"persistUntil\" must not be before 1970: %q", errPrefix, v)
		}
		return t.Unix(), nil
	}
	return 0, fmt.Errorf("%soption \"persistUntil\" must be %s, got %s", errPrefix, hint, m365JSONType(raw))
}
