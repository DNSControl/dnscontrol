package mustbe

import "testing"

// Uint32

func TestUint32FromUint(t *testing.T) {
	if got := Uint32(uint(8888)); got != 8888 {
		t.Fatalf("Uint32(uint(8888)) = %d, want 8888", got)
	}
}

func TestUint32FromInt(t *testing.T) {
	if got := Uint32(int(7777)); got != 7777 {
		t.Fatalf("Uint32(int(7777)) = %d, want 7777", got)
	}
}

func TestUint32RejectsNegative(t *testing.T) {
	defer func() {
		if r := recover(); r == nil {
			t.Errorf("expected function to panic")
		}
	}()

	Uint32(int(-1))
}

// Uint16

func TestUint16FromInt16(t *testing.T) {
	for _, v := range []int16{0, 443, 32767} {
		if got := Uint16(v); got != uint16(v) {
			t.Errorf("Uint16(int16(%d)) = %d, want %d", v, got, v)
		}
	}
}

func TestUint16RejectsNegativeInt16(t *testing.T) {
	if _, ok := recovered(func() { Uint16(int16(-1)) }).(*ConversionError); !ok {
		t.Error("Uint16(int16(-1)) did not panic with a *ConversionError")
	}
}

// Int64

func TestInt64FromFloat64(t *testing.T) {
	if got := Int64(float64(12345)); got != 12345 {
		t.Fatalf("Int64(12345) = %d, want 12345", got)
	}
}

func TestInt64RejectsFractionalFloat64(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("Int64(123.5) did not panic")
		}
	}()
	Int64(123.5)
}

// requireConversionPanic fails the test unless fn panics with a
// *ConversionError. The message is not part of the contract.
func requireConversionPanic(t *testing.T, fn func()) {
	t.Helper()
	r := recovered(fn)
	if r == nil {
		t.Fatal("did not panic")
	}
	if _, ok := r.(*ConversionError); !ok {
		t.Fatalf("panicked with %T (%v), want *ConversionError", r, r)
	}
}

func TestUint8(t *testing.T) {
	t.Parallel()
	good := []struct {
		name string
		in   any
		want uint8
	}{
		{"uint8", uint8(200), 200},
		{"uint16", uint16(255), 255},
		{"int16", int16(7), 7},
		{"uint32", uint32(0), 0},
		{"uint", uint(42), 42},
		{"int", int(255), 255},
		{"float64", float64(128), 128},
		{"string", "99", 99},
	}
	for _, tt := range good {
		t.Run(tt.name, func(t *testing.T) {
			if got := Uint8(tt.in); got != tt.want {
				t.Errorf("Uint8(%#v) = %d, want %d", tt.in, got, tt.want)
			}
		})
	}
	bad := []struct {
		name string
		in   any
	}{
		{"uint16 overflow", uint16(256)},
		{"int16 negative", int16(-1)},
		{"int16 overflow", int16(256)},
		{"uint32 overflow", uint32(256)},
		{"uint overflow", uint(256)},
		{"int negative", int(-1)},
		{"int overflow", int(256)},
		{"float64 negative", float64(-1)},
		{"float64 overflow", float64(256)},
		{"string overflow", "256"},
		{"string not a number", "abc"},
		{"unsupported type", []int{1}},
	}
	for _, tt := range bad {
		t.Run(tt.name, func(t *testing.T) {
			requireConversionPanic(t, func() { Uint8(tt.in) })
		})
	}
}

func TestUint16(t *testing.T) {
	t.Parallel()
	good := []struct {
		name string
		in   any
		want uint16
	}{
		{"uint8", uint8(255), 255},
		{"uint16", uint16(65535), 65535},
		{"uint", uint(65535), 65535},
		{"uint32", uint32(1), 1},
		{"uint64", uint64(65535), 65535},
		{"int", int(0), 0},
		{"int64", int64(443), 443},
		{"float64", float64(8080), 8080},
		{"string", "65535", 65535},
	}
	for _, tt := range good {
		t.Run(tt.name, func(t *testing.T) {
			if got := Uint16(tt.in); got != tt.want {
				t.Errorf("Uint16(%#v) = %d, want %d", tt.in, got, tt.want)
			}
		})
	}
	bad := []struct {
		name string
		in   any
	}{
		{"int16 negative", int16(-1)},
		{"uint overflow", uint(65536)},
		{"uint32 overflow", uint32(65536)},
		{"uint64 overflow", uint64(65536)},
		{"int negative", int(-1)},
		{"int overflow", int(65536)},
		{"int64 negative", int64(-1)},
		{"int64 overflow", int64(65536)},
		{"float64 negative", float64(-1)},
		{"float64 overflow", float64(65536)},
		{"string overflow", "65536"},
		{"string not a number", "abc"},
		{"unsupported type", []int{1}},
	}
	for _, tt := range bad {
		t.Run(tt.name, func(t *testing.T) {
			requireConversionPanic(t, func() { Uint16(tt.in) })
		})
	}
}

func TestUint32(t *testing.T) {
	t.Parallel()
	good := []struct {
		name string
		in   any
		want uint32
	}{
		{"uint8", uint8(255), 255},
		{"uint16", uint16(65535), 65535},
		{"int16", int16(300), 300},
		{"uint32", uint32(4294967295), 4294967295},
		{"uint", uint(4294967295), 4294967295},
		{"int", int(4294967295), 4294967295},
		{"float64", float64(4294967295), 4294967295},
		{"string", "4294967295", 4294967295},
	}
	for _, tt := range good {
		t.Run(tt.name, func(t *testing.T) {
			if got := Uint32(tt.in); got != tt.want {
				t.Errorf("Uint32(%#v) = %d, want %d", tt.in, got, tt.want)
			}
		})
	}
	bad := []struct {
		name string
		in   any
	}{
		{"int16 negative", int16(-1)},
		{"uint overflow", uint(4294967296)},
		{"int overflow", int(4294967296)},
		{"float64 negative", float64(-1)},
		{"float64 overflow", float64(4294967296)},
		{"string overflow", "4294967296"},
		{"string not a number", "abc"},
		{"unsupported type", []int{1}},
	}
	for _, tt := range bad {
		t.Run(tt.name, func(t *testing.T) {
			requireConversionPanic(t, func() { Uint32(tt.in) })
		})
	}
}

func TestUint64(t *testing.T) {
	t.Parallel()
	if got := Uint64(uint64(18446744073709551615)); got != 18446744073709551615 {
		t.Errorf("Uint64(max uint64) = %d", got)
	}
	if got := Uint64("18446744073709551615"); got != 18446744073709551615 {
		t.Errorf(`Uint64("max uint64") = %d`, got)
	}
	for name, in := range map[string]any{
		"string overflow":     "18446744073709551616",
		"string negative":     "-1",
		"string not a number": "abc",
		"unsupported type":    int(1),
	} {
		t.Run(name, func(t *testing.T) {
			requireConversionPanic(t, func() { Uint64(in) })
		})
	}
}

func TestInt64(t *testing.T) {
	t.Parallel()
	good := []struct {
		name string
		in   any
		want int64
	}{
		{"int64", int64(-5), -5},
		{"uint16", uint16(65535), 65535},
		{"float64", float64(-12), -12},
		{"string", "-9223372036854775808", -9223372036854775808},
	}
	for _, tt := range good {
		t.Run(tt.name, func(t *testing.T) {
			if got := Int64(tt.in); got != tt.want {
				t.Errorf("Int64(%#v) = %d, want %d", tt.in, got, tt.want)
			}
		})
	}
	bad := []struct {
		name string
		in   any
	}{
		{"float64 fractional", float64(1.5)},
		{"float64 overflow", float64(9223372036854775807)}, // rounds up to 2^63
		{"string overflow", "9223372036854775808"},
		{"string not a number", "abc"},
		{"unsupported type", int(1)},
	}
	for _, tt := range bad {
		t.Run(tt.name, func(t *testing.T) {
			requireConversionPanic(t, func() { Int64(tt.in) })
		})
	}
}

func TestFloat32(t *testing.T) {
	t.Parallel()
	good := []struct {
		name string
		in   any
		want float32
	}{
		{"float32", float32(1.5), 1.5},
		{"float64", float64(-2.25), -2.25},
		{"string", "3.5", 3.5},
	}
	for _, tt := range good {
		t.Run(tt.name, func(t *testing.T) {
			if got := Float32(tt.in); got != tt.want {
				t.Errorf("Float32(%#v) = %v, want %v", tt.in, got, tt.want)
			}
		})
	}
	bad := []struct {
		name string
		in   any
	}{
		{"float64 overflow", float64(1e39)},
		{"float64 negative overflow", float64(-1e39)},
		{"string overflow", "1e39"},
		{"string not a number", "abc"},
		{"unsupported type", int(1)},
	}
	for _, tt := range bad {
		t.Run(tt.name, func(t *testing.T) {
			requireConversionPanic(t, func() { Float32(tt.in) })
		})
	}
}

func TestFloat64(t *testing.T) {
	t.Parallel()
	good := []struct {
		name string
		in   any
		want float64
	}{
		{"float64", float64(1.25), 1.25},
		{"float32", float32(0.5), 0.5},
		{"int", int(-3), -3},
	}
	for _, tt := range good {
		t.Run(tt.name, func(t *testing.T) {
			if got := Float64(tt.in); got != tt.want {
				t.Errorf("Float64(%#v) = %v, want %v", tt.in, got, tt.want)
			}
		})
	}
	for name, in := range map[string]any{
		"string":           "1.5",
		"unsupported type": int64(1),
	} {
		t.Run(name, func(t *testing.T) {
			requireConversionPanic(t, func() { Float64(in) })
		})
	}
}
