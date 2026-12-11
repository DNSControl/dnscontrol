package mustbe

import (
	"fmt"
	"strconv"
)

// Bool converts to a bool.
func Bool(a any) bool {
	switch v := a.(type) {
	case bool:
		return v
	case string:
		if v == "" {
			v = "false"
		}
		b, err := strconv.ParseBool(v)
		if err != nil {
			panic(conversionErrorf("Bool: invalid boolean string: %s", a))
		}
		return b
	}
	panic(conversionErrorf("Bool: unhandled type: %T", a))
}

// BoolString converts to a string that is either `true` or `false`.
func BoolString(a any) string {
	return fmt.Sprintf("%t", Bool(a))
}
