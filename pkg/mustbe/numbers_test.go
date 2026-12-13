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
