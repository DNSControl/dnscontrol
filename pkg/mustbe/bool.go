package mustbe

import (
	"fmt"
	"strconv"
)

// Bool converts to a bool. It accepts a bool, the int 1 or 0, or any string
// that strconv.ParseBool accepts. Anything else, including an empty string,
// panics with a *ConversionError.
func Bool(a any) bool {
	switch v := a.(type) {
	case bool:
		return v
	case int:
		switch v {
		case 1:
			return true
		case 0:
			return false
		}
		panic(conversionErrorf("Bool: invalid boolean int: %d", v))
	case string:
		b, err := strconv.ParseBool(v)
		if err != nil {
			panic(conversionErrorf("Bool: invalid boolean string: %s", v))
		}
		return b
	}
	panic(conversionErrorf("Bool: unhandled type: %T", a))
}

// BoolString converts to a string that is either `true` or `false`.
func BoolString(a any) string {
	return fmt.Sprintf("%t", Bool(a))
}
