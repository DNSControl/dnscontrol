package mustbe

import (
	"math"
	"regexp"
	"strconv"
)

// durationRe matches the duration strings that TTL() accepts in dnsconfig.js
// (stringToDuration in pkg/js/helpers.js): digits and an optional unit.
var durationRe = regexp.MustCompile(`^(\d+)([smhdwny]?)$`)

// durationUnits gives the length of each unit of a duration string, in
// seconds.
var durationUnits = map[string]uint64{
	"":  1,
	"s": 1,
	"m": 60,
	"h": 60 * 60,
	"d": 24 * 60 * 60,
	"w": 7 * 24 * 60 * 60,
	"n": 30 * 24 * 60 * 60,
	"y": 365 * 24 * 60 * 60,
}

// TTLDuration converts a TTL to seconds. It accepts a number (see Uint32), or
// a string in the form that TTL() accepts, such as "300", "5m" or "1h".
func TTLDuration(a any) uint32 {
	s, ok := a.(string)
	if !ok {
		return Uint32(a)
	}
	m := durationRe.FindStringSubmatch(s)
	if m == nil {
		panic(conversionErrorf("value %q is not a duration, such as \"300\", \"5m\" or \"1h\"", s))
	}
	n, err := strconv.ParseUint(m[1], 10, 32)
	if err != nil || n*durationUnits[m[2]] > math.MaxUint32 {
		panic(conversionErrorf("duration %q overflows uint32", s))
	}
	return uint32(n * durationUnits[m[2]])
}
