package models_test

import (
	"math"
	"testing"

	"github.com/DNSControl/dnscontrol/v5/models"
)

// RFC 1876 constants, matching codeberg.org/miekg/dns.
const (
	locEquator       = uint32(1) << 31
	locPrimeMeridian = uint32(1) << 31
	locHours         = uint32(60 * 1000)
	locDegrees       = 60 * locHours
)

func locPacked(degrees, minutes uint32, seconds float64) uint32 {
	return degrees*locDegrees + minutes*locHours + uint32(math.Round(seconds*1000))
}

func TestReverseLatitude(t *testing.T) {
	tests := []struct {
		name             string
		packed           uint32
		hemisphere       string
		degrees, minutes uint8
		seconds          float64
	}{
		{"equator", locEquator, "N", 0, 0, 0},
		{"north", locEquator + locPacked(42, 21, 15.5), "N", 42, 21, 15.5},
		{"south", locEquator - locPacked(33, 52, 0), "S", 33, 52, 0},
		{"just south of the equator", locEquator - 1, "S", 0, 0, 0.001},
		{"south pole", locEquator - 90*locDegrees, "S", 90, 0, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			hemisphere, degrees, minutes, seconds := models.ReverseLatitude(tt.packed)
			if hemisphere != tt.hemisphere || degrees != tt.degrees || minutes != tt.minutes || seconds != tt.seconds {
				t.Errorf("ReverseLatitude(%d) = %s %d %d %v, want %s %d %d %v",
					tt.packed, hemisphere, degrees, minutes, seconds,
					tt.hemisphere, tt.degrees, tt.minutes, tt.seconds)
			}
		})
	}
}

func TestReverseLongitude(t *testing.T) {
	tests := []struct {
		name             string
		packed           uint32
		hemisphere       string
		degrees, minutes uint8
		seconds          float64
	}{
		{"prime meridian", locPrimeMeridian, "E", 0, 0, 0},
		{"east", locPrimeMeridian + locPacked(71, 3, 30), "E", 71, 3, 30},
		{"west", locPrimeMeridian - locPacked(122, 25, 7.25), "W", 122, 25, 7.25},
		{"just west of the meridian", locPrimeMeridian - 1, "W", 0, 0, 0.001},
		{"antimeridian west", locPrimeMeridian - 180*locDegrees, "W", 180, 0, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			hemisphere, degrees, minutes, seconds := models.ReverseLongitude(tt.packed)
			if hemisphere != tt.hemisphere || degrees != tt.degrees || minutes != tt.minutes || seconds != tt.seconds {
				t.Errorf("ReverseLongitude(%d) = %s %d %d %v, want %s %d %d %v",
					tt.packed, hemisphere, degrees, minutes, seconds,
					tt.hemisphere, tt.degrees, tt.minutes, tt.seconds)
			}
		})
	}
}

func TestReverseAltitude(t *testing.T) {
	tests := []struct {
		packed uint32
		meters float64
	}{
		{10000000, 0},
		{10000001, 0.01},
		{9999999, -0.01},
		{10010050, 100.5},
		{0, -100000},
	}
	for _, tt := range tests {
		if got := models.ReverseAltitude(tt.packed); math.Abs(got-tt.meters) > 1e-9 {
			t.Errorf("ReverseAltitude(%d) = %v, want %v", tt.packed, got, tt.meters)
		}
	}
}

func TestReverseENotationInt(t *testing.T) {
	tests := []struct {
		packed uint8
		meters float64
	}{
		{0x00, 0},
		{0x10, 0.01},     // 1 * 10^0 centimeters
		{0x12, 1},        // 1 * 10^2 centimeters
		{0x13, 10},       // 1 * 10^3 centimeters, the RFC default size
		{0x99, 90000000}, // 9 * 10^9 centimeters = 9 * 10^7 meters
		{0x0F, 0},        // a zero mantissa stays zero at any exponent
	}
	for _, tt := range tests {
		if got := models.ReverseENotationInt(tt.packed); got != tt.meters {
			t.Errorf("ReverseENotationInt(%#x) = %v, want %v", tt.packed, got, tt.meters)
		}
	}
}
