package mustbe

import (
	"bytes"
	"fmt"
	"reflect"
	"strings"
)

// Txts converts args to the strings of a TXT record, in DNSControl's
// canonical form (see models.TXTSegmented): the text is joined and cut into
// strings of 255 octets, the limit of a DNS character-string.
//
// args is either one []string, whose strings are joined (like
// RecordConfig.SetTargetTXTs), or any number of strings, numbers and bools,
// which are formatted and joined.
//
// Any other value panics with a *ConversionError. Formatting it with %v would
// silently put Go syntax, such as brackets, into the record.
func Txts(args ...any) []string {
	if len(args) == 1 {
		if strs, ok := args[0].([]string); ok {
			return splitChunks(strings.Join(strs, ""), 255)
		}
	}

	var sb bytes.Buffer
	for _, a := range args {
		if !isScalar(a) {
			panic(conversionErrorf("Txts: value %v is type %T; want a string, number or bool, or a single []string", a, a))
		}
		// %v, not %s: %s formats a number as "%!s(int=1)".
		fmt.Fprintf(&sb, "%v", a)
	}
	return splitChunks(sb.String(), 255)
}

// isScalar reports whether a is a string, number or bool, including named
// types of them.
func isScalar(a any) bool {
	if a == nil {
		return false
	}
	switch reflect.TypeOf(a).Kind() {
	case reflect.String, reflect.Bool,
		reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
		reflect.Float32, reflect.Float64:
		return true
	}
	return false
}

func splitChunks(buf string, lim int) []string {
	if len(buf) == 0 {
		return []string{""}
	}
	if len(buf) <= lim {
		return []string{buf}
	}

	var chunk string
	chunks := make([]string, 0, len(buf)/lim+1)
	for len(buf) >= lim {
		chunk, buf = buf[:lim], buf[lim:]
		chunks = append(chunks, chunk)
	}
	if len(buf) > 0 {
		chunks = append(chunks, buf)
	}
	return chunks
}
