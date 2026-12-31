package mustbe_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/DNSControl/dnscontrol/v5/pkg/mustbe"
)

func TestTxts(t *testing.T) {
	tests := []struct {
		name string // description of this test case
		// Named input parameters for target function.
		args []any
		want []string
	}{
		{"simple", []any{"simple"}, []string{"simple"}},
		{"any", []any{1, "foo", 45.2}, []string{"1foo45.2"}},
		{"254", []any{strings.Repeat("a", 254)}, []string{
			strings.Repeat("a", 254),
		}},
		{"255", []any{strings.Repeat("b", 255)}, []string{
			strings.Repeat("b", 255),
		}},
		{"256", []any{strings.Repeat("c", 256)}, []string{
			strings.Repeat("c", 255),
			strings.Repeat("c", 1),
		}},
		{"257", []any{strings.Repeat("d", 257)}, []string{
			strings.Repeat("d", 255),
			strings.Repeat("d", 2),
		}},
		{"513", []any{strings.Repeat("e", 513)}, []string{
			strings.Repeat("e", 255),
			strings.Repeat("e", 255),
			strings.Repeat("e", (513 - 255 - 255)),
		}},
		{"no args", []any{}, []string{""}},
		{"bool", []any{true}, []string{"true"}},
		{"named string type", []any{myString("named")}, []string{"named"}},
		// A single []string is joined, like RecordConfig.SetTargetTXTs.
		{"[]string", []any{[]string{"v=spf1 ip4:192.0.2.0/24", " -all"}}, []string{"v=spf1 ip4:192.0.2.0/24 -all"}},
		{"[]string, empty", []any{[]string{}}, []string{""}},
		{"[]string, recut at 255", []any{[]string{strings.Repeat("g", 200), strings.Repeat("g", 100)}}, []string{
			strings.Repeat("g", 255),
			strings.Repeat("g", 45),
		}},
		{"200 200 200", []any{
			strings.Repeat("f", 200),
			strings.Repeat("f", 200),
			strings.Repeat("f", 200),
		}, []string{
			strings.Repeat("f", 255),
			strings.Repeat("f", 255),
			strings.Repeat("f", (600 - 255 - 255)),
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := mustbe.Txts(tt.args...)
			if !slices.Equal(got, tt.want) {
				t.Errorf("Txts() = %v, want %v", got, tt.want)
			}
		})
	}
}

type myString string

// TestTxtsRejects checks that values Txts cannot convert faithfully panic
// with a *mustbe.ConversionError, instead of putting Go syntax into the
// record.
func TestTxtsRejects(t *testing.T) {
	tests := []struct {
		name string
		args []any
	}{
		{"nil", []any{nil}},
		{"[]any", []any{[]any{"a", "b"}}},
		{"[]byte", []any{[]byte("abc")}},
		{"map", []any{map[string]string{"a": "b"}}},
		{"struct", []any{struct{}{}}},
		{"pointer", []any{new(string)}},
		{"[]string with another arg", []any{[]string{"a"}, "b"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			defer func() {
				r := recover()
				if r == nil {
					t.Fatal("did not panic")
				}
				if _, ok := r.(*mustbe.ConversionError); !ok {
					t.Fatalf("panicked with %T (%v), want *mustbe.ConversionError", r, r)
				}
			}()
			got := mustbe.Txts(tt.args...)
			t.Errorf("Txts() = %q", got)
		})
	}
}
