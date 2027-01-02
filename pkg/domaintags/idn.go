package domaintags

import (
	"strings"

	"golang.org/x/net/idna"
)

// mapLabel maps a label that contains non-ASCII characters as UTS #46
// does (the mapping RFC 5895 suggests for IDNA2008): lowercase, fullwidth
// to normal width, Unicode normalization (NFC), and so on, then converts it
// to punycode. StrictDomainName(false) allows "_" and "*".
var mapLabel = idna.New(idna.MapForLookup(), idna.StrictDomainName(false))

// ToASCIILower converts a domain name or label to its IDNA (punycode) form,
// in lowercase.
//
// Case (and the rest of the input mapping) must be handled before the
// conversion: idna.ToASCII does no mapping, so "Д.com" and "д.com" would
// become different names ("xn--g0a.com" and "xn--d1a.com"), and lowercasing
// the result afterwards only fixes ASCII letters.
//
// A label with non-ASCII characters is mapped the UTS #46 way (see
// mapLabel), which also validates it. A label that is all ASCII is only
// lowercased, because the UTS #46 checks would reject labels that DNS
// allows, such as "-foo" and "ab--cd".
func ToASCIILower(name string) (string, error) {
	if isASCII(name) {
		return idna.ToASCII(strings.ToLower(name))
	}
	labels := strings.Split(name, ".")
	for i, label := range labels {
		var err error
		if isASCII(label) {
			labels[i], err = idna.ToASCII(strings.ToLower(label))
		} else {
			labels[i], err = mapLabel.ToASCII(label)
		}
		if err != nil {
			return "", err
		}
	}
	return strings.Join(labels, "."), nil
}

func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return false
		}
	}
	return true
}

// EfficientToASCII converts a domain name to its ASCII representation using
// IDNA, on error returns the original name, and avoids allocating new memory
// when possible. The final string is lowercased.
func EfficientToASCII(name string) string {
	nameIDN, err := ToASCIILower(name)
	if err != nil {
		return name // Fallback to raw name on error.
	}

	// Avoid pointless duplication.
	if nameIDN == name {
		return name
	}
	return nameIDN
}
