package privatetypesrdata_test

import (
	"errors"
	"testing"

	"github.com/DNSControl/dnscontrol/v5/pkg/mustbe"
	"github.com/DNSControl/dnscontrol/v5/pkg/nrc"
	privatetypesrdata "github.com/DNSControl/dnscontrol/v5/pkg/privatetypes/rdata"
)

// TestMakeALIASTargetIsFqdnNoDot verifies that the generated Make*() functions
// honor TargetIsFqdnNoDot via the flag alone (they once rewrote origin to ".").
func TestMakeALIASTargetIsFqdnNoDot(t *testing.T) {
	tests := []struct {
		arg  string
		want string
	}{
		{"foo", "foo."},
		{"foo.example.org", "foo.example.org."},
		{"foo.example.org.", "foo.example.org."},
		{"@", "example.com."},
		{".", "."},
	}
	for _, tt := range tests {
		t.Run(tt.arg, func(t *testing.T) {
			rd, err := privatetypesrdata.MakeALIAS("example.com", nil, nrc.Flags{TargetIsFqdnNoDot: true}, tt.arg)
			if err != nil {
				t.Fatal(err)
			}
			if got := rd.(privatetypesrdata.ALIAS).Target; got != tt.want {
				t.Errorf("MakeALIAS(%q) = %q, want %q", tt.arg, got, tt.want)
			}
		})
	}
}

func TestMakeALIASEmptyTarget(t *testing.T) {
	for _, flags := range []nrc.Flags{{}, {TargetIsFqdnNoDot: true}} {
		if _, err := privatetypesrdata.MakeALIAS("example.com", nil, flags, ""); !errors.Is(err, mustbe.ErrEmptyTarget) {
			t.Errorf("MakeALIAS(\"\") with %+v: err = %v, want ErrEmptyTarget", flags, err)
		}
	}
}
