package mustbe

import (
	"fmt"
	"strings"
)

// RawString converts a to a string as-is.
func RawString(a any) string {
	switch v := a.(type) {
	case string:
		return v
	}
	return fmt.Sprintf("%s", a)

}

// ToUpperRawString upcases a field so that comparisons do not need to be case-aware.
func ToUpperRawString(a any) string {
	switch v := a.(type) {
	case string:
		return strings.ToUpper(v)
	}
	return strings.ToUpper(fmt.Sprintf("%s", a))
}

// ToLowerRawString downcases a field so that comparisons do not need to be case-aware.
func ToLowerRawString(a any) string {
	switch v := a.(type) {
	case string:
		return strings.ToLower(v)
	}
	return strings.ToLower(fmt.Sprintf("%s", a))
}

// String returns a, which must be a string. Unlike RawString, it does not
// format other types: a number where a name was expected is an error, not
// "%!s(float64=5)".
func String(a any) string {
	s, ok := a.(string)
	if !ok {
		panic(conversionErrorf("value %v is type %T, expected a string", a, a))
	}
	return s
}

// RawStrings converts a list of strings. a must be a []string, or a []any
// (as decoded from JSON) whose items are all strings.
func RawStrings(a any) []string {
	switch v := a.(type) {
	case []string:
		return v
	case []any:
		strs := make([]string, 0, len(v))
		for i, item := range v {
			s, ok := item.(string)
			if !ok {
				panic(conversionErrorf("item %d is %v, type %T, expected a string", i+1, item, item))
			}
			strs = append(strs, s)
		}
		return strs
	}
	panic(conversionErrorf("value %v is type %T, expected a list of strings", a, a))
}
