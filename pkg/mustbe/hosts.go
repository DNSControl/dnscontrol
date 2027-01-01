package mustbe

import (
	"errors"
	"fmt"
	"strings"

	"github.com/DNSControl/dnscontrol/v5/pkg/domaintags"
	"github.com/DNSControl/dnscontrol/v5/pkg/nrc"
)

// ErrEmptyTarget is returned by TargetHost when the target is "".
var ErrEmptyTarget = errors.New(`target must not be empty (use "." for a null target)`)

// ErrTargetAtUnknownOrigin is returned by TargetHost when the target is "@"
// but origin is "", so there is no zone name for "@" to stand for.
//
//lint:ignore ST1005 The capitalized message is user-facing wording.
var ErrTargetAtUnknownOrigin = errors.New("Target @ invalid when zone name or origin is unknown") //nolint:staticcheck // See lint:ignore above.

// TargetHost returns a FQDN (or @) suitable as a target for CNAME and other records.
// What is a target?
// * A "target" is a hostname used in fields of a DNS record. For example, in "foo IN MX 10 bar.example.com.", "bar" is the target.
// * A target is stored as a FQDN+"." with all Unicode converted to ASCII (PunyCode).
// * It is never stored as "@" or a shortname.
// * If you require a shortname, use dc.TargetAsShort(target) or dc.TargetAsShortOrAt(target).
//
// * origin must be a FQDN without a trailing dot. Violations cause a panic so that this is caught before code is shipped.
// * origin may be "" when the zone is unknown (e.g. the generated privatetypes Parse() methods). Then "@" is an error (ErrTargetAtUnknownOrigin) and a shortname "foo" becomes "foo..", so such callers should pass only FQDNs.
//
// * Normal operation:
//   - arg may be a string or it will be converted to a string using fmt.Printf("%v").
//   - Unicode is converted to PunyCode.
//   - The result always ends with a "."
//   - The reason for not storing the short or "@" version is that "preview" output becomes ambiguous. Explicit is better than implicit.
//   - Wildcards ("@") are rejected since they are not valid in targets. That's why this is called TargetHost and not Host.
//
// * An empty arg ("") is an error (ErrEmptyTarget). Use "." for a null target.
//
// * Examples: (assume $origin = "domain.com")
//   - `@` -> $origin
//   - `.` -> `.`
//   - `foo.$origin.` -> `foo.$origin.`
//   - `$origin.` -> `$origin.`
//   - `other.com.` -> `other.com.`
//   - `short` -> `short.$origin`
//
// * isEnabled.StrictParamChecking:
//   - The result is rejected if it contains characters that are not valid in a hostname.
func TargetHost(origin string, isEnabled nrc.Flags, arg any) (string, error) {
	name, err := targetHost(origin, isEnabled, arg)
	if err != nil {
		return "", err
	}
	if isEnabled.StrictParamChecking {
		if err := CheckTargetChars(name); err != nil {
			return "", err
		}
	}
	return name, nil
}

// CheckTargetChars returns an error if target contains characters that are
// not valid in a hostname. "/" is permitted in reverse (in-addr.arpa) names
// for RFC 2317 classless delegation.
func CheckTargetChars(target string) error {
	if strings.ContainsAny(target, `'" +,|!£$%&()=?^*ç°§;:<>[]()@`) {
		return fmt.Errorf("target (%v) includes invalid char", target)
	}
	if !strings.HasSuffix(target, ".in-addr.arpa.") && strings.Contains(target, "/") {
		return fmt.Errorf("target (%v) includes invalid char", target)
	}
	return nil
}

func targetHost(origin string, isEnabled nrc.Flags, arg any) (string, error) {
	// Check for programmer error. Origin shouldn't end in ".".
	if strings.HasSuffix(origin, ".") {
		panic(fmt.Sprintf("mustbe.Host must NOT be called with an origin ending with . (origin=%q)", origin))
	}

	var name string
	switch v := arg.(type) {
	case string:
		name = v
	case int:
		name = fmt.Sprintf("%d", arg)
	default:
		name = fmt.Sprintf("%v", arg)
	}

	if isEnabled.EnforceOneDotPolicy && violatesSingleDotPolicy(name) {
		return "", MakeErrorSingleDotViolation(name)
	}

	// An empty target is an error. A null target (Null MX, etc.) is written ".".
	if name == "" {
		return "", ErrEmptyTarget
	}

	// Special symbols:
	if name == "@" {
		if origin == "" {
			return "", ErrTargetAtUnknownOrigin
		}
		return origin + ".", nil
	}

	// Normalize it
	name = domaintags.EfficientToASCII(name)

	if isEnabled.TargetIsFqdnNoDot {
		// The dot is unexpected but we'll allow it.
		if name[len(name)-1] == '.' {
			return name, nil
		}
		// Add the dot.
		return name + ".", nil
	}

	// Is this already a FQDN? Return it.
	if strings.HasSuffix(name, ".") {
		return name, nil
	}

	// This must be a shortname without a dot. Add origin and dot.
	return name + "." + origin + ".", nil
}

// TargetHostSRV is like TargetHost with the exception that "." and "" have special meaning and are left alone.
func TargetHostSRV(origin string, isEnabled nrc.Flags, arg any) (string, error) {

	var name string
	switch v := arg.(type) {
	case string:
		name = v
	case int:
		name = fmt.Sprintf("%d", arg)
	default:
		name = fmt.Sprintf("%v", arg)
	}

	if name == "" || name == "." {
		return name, nil
	}

	if isEnabled.EnforceOneDotPolicy && violatesSingleDotPolicy(name) {
		return "", MakeErrorSingleDotViolation(name)
	}

	return TargetHost(origin, isEnabled, name)
}

func violatesSingleDotPolicy(s string) bool {
	// FQDN+"." passes.
	if strings.HasSuffix(s, ".") {
		return false
	}
	// Any interior dot (with no trailing dot to make it an FQDN) fails.
	return strings.Contains(s, ".")
}

// MakeErrorSingleDotViolation returns an error for a target missing its trailing dot.
func MakeErrorSingleDotViolation(s string) error {
	return fmt.Errorf("target %q must end with a (.) [https://docs.dnscontrol.org/language-reference/why-the-dot]", s)
}
