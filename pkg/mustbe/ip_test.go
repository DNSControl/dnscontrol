package mustbe_test

import (
	"net"
	"net/netip"
	"testing"

	"github.com/DNSControl/dnscontrol/v5/pkg/mustbe"
)

func TestIPv4_RoundTrip(t *testing.T) {
	tests := []struct {
		name string // description of this test case
		// Named input parameters for target function.
		a any
	}{
		{"a", "1.2.3.4"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Convert
			original := tt.a
			originalStr := tt.a.(string)
			first, _ := mustbe.IPv4(original)
			firstStr := first.String()
			if firstStr != originalStr {
				t.Errorf("IPv4(%v) = %v, want %v", original, originalStr, firstStr)
			}
			// Round Trip
			second, _ := mustbe.IPv4(firstStr)
			secondStr := second.String()
			if secondStr != originalStr {
				t.Errorf("IPv4(%v) = %v, want %v", original, originalStr, secondStr)
			}
		})
	}
}

func TestIPv4_Parse(t *testing.T) {
	tests := []struct {
		name string // description of this test case
		// Named input parameters for target function.
		a    any
		want netip.Addr
	}{
		{"a", "1.2.3.4", netip.MustParseAddr("1.2.3.4")},
		{"b", float64((2 << 24) + (3 << 16) + (4 << 8) + 5), netip.MustParseAddr("2.3.4.5")},
		{"c", netip.MustParseAddr("3.4.5.6"), netip.MustParseAddr("3.4.5.6")},
		// Regression test for https://github.com/DNSControl/dnscontrol/issues/4825:
		// addresses with a first octet >= 128 produce a number greater than
		// math.MaxInt32, which used to overflow when converted via int32.
		{"d", float64((135 << 24) + (181 << 16) + (247 << 8) + 240), netip.MustParseAddr("135.181.247.240")},
		{"e", float64((255 << 24) + (255 << 16) + (255 << 8) + 255), netip.MustParseAddr("255.255.255.255")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, _ := mustbe.IPv4(tt.a)
			if tt.want != got {
				t.Errorf("IPv4() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestIPv6(t *testing.T) {
	tests := []struct {
		name        string // description of this test case
		a           any
		shouldError bool
	}{
		{"b", "45::1", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Convert
			original := tt.a
			originalStr := tt.a.(string)
			first, _ := mustbe.IPv6(original)
			firstStr := first.String()
			if firstStr != originalStr {
				t.Errorf("IPv6(%v) = %v, want %v", original, originalStr, firstStr)
			}
			// Round Trip
			second, _ := mustbe.IPv6(firstStr)
			secondStr := second.String()
			if secondStr != originalStr {
				t.Errorf("IPv6(%v) = %v, want %v", original, originalStr, secondStr)
			}
		})
	}
}

func TestIPv4_Accepts(t *testing.T) {
	t.Parallel()
	want := netip.MustParseAddr("192.0.2.1")
	for name, in := range map[string]any{
		"net.IP 4-byte":  net.IPv4(192, 0, 2, 1).To4(),
		"net.IP 16-byte": net.IPv4(192, 0, 2, 1),
	} {
		t.Run(name, func(t *testing.T) {
			got, err := mustbe.IPv4(in)
			if err != nil {
				t.Fatalf("IPv4(%v) error: %v", in, err)
			}
			if got != want {
				t.Errorf("IPv4(%v) = %v, want %v", in, got, want)
			}
		})
	}
}

func TestIPv4_Rejects(t *testing.T) {
	t.Parallel()
	for name, in := range map[string]any{
		"garbage string": "not-an-ip",
		"IPv6 string":    "2001:db8::1",
		"IPv6 netip":     netip.MustParseAddr("2001:db8::1"),
		"IPv6 net.IP":    net.ParseIP("2001:db8::1"),
		"short net.IP":   net.IP{1, 2, 3},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := mustbe.IPv4(in); err == nil {
				t.Errorf("IPv4(%v) returned no error", in)
			}
		})
	}
}

func TestIPv6_Accepts(t *testing.T) {
	t.Parallel()
	want := netip.MustParseAddr("2001:db8::1")
	for name, in := range map[string]any{
		"string": "2001:db8::1",
		"netip":  want,
		"net.IP": net.ParseIP("2001:db8::1"),
	} {
		t.Run(name, func(t *testing.T) {
			got, err := mustbe.IPv6(in)
			if err != nil {
				t.Fatalf("IPv6(%v) error: %v", in, err)
			}
			if got != want {
				t.Errorf("IPv6(%v) = %v, want %v", in, got, want)
			}
		})
	}
}

func TestIPv6_Rejects(t *testing.T) {
	t.Parallel()
	for name, in := range map[string]any{
		"garbage string": "not-an-ip",
		"IPv4 string":    "192.0.2.1",
		"IPv4 netip":     netip.MustParseAddr("192.0.2.1"),
		"short net.IP":   net.IP{1, 2, 3},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := mustbe.IPv6(in); err == nil {
				t.Errorf("IPv6(%v) returned no error", in)
			}
		})
	}
}
