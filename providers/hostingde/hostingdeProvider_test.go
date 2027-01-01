package hostingde

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/DNSControl/dnscontrol/v5/models"
)

// default_ns names must end with a dot. Both GetNameservers and zone creation
// need them without it.
func TestInitializeDefaultNS(t *testing.T) {
	hp := &hostingdeProvider{}
	meta := json.RawMessage(`{"default_ns":["ns1.example.com.","ns2.example.com."]}`)
	if err := hp.Initialize(map[string]string{"authToken": "test-token"}, meta, nil); err != nil {
		t.Fatal(err)
	}

	want := []string{"ns1.example.com", "ns2.example.com"}
	if !slices.Equal(hp.nameservers, want) {
		t.Errorf("nameservers = %v, want %v", hp.nameservers, want)
	}
	if _, err := hp.GetNameservers("example.com"); err != nil {
		t.Errorf("GetNameservers: %v", err)
	}

	for _, meta := range []string{`{"default_ns":["ns1.example.com"]}`, `{"default_ns":[""]}`, `{"default_ns":["."]}`} {
		if err := hp.Initialize(map[string]string{"authToken": "test-token"}, json.RawMessage(meta), nil); err == nil {
			t.Errorf("Initialize(%s): want an error", meta)
		}
	}
}

// A zone without an SOA record in dnsconfig.js must not have its contact
// address rewritten, so the placeholder has to carry an empty mailbox.
func TestPlaceholderSOAHasNoMailbox(t *testing.T) {
	dc := models.MustNewDomainConfig("example.com")

	rc, err := placeholderSOA(dc)
	if err != nil {
		t.Fatal(err)
	}

	if got := rc.AsSOA().Mbox; got != "" {
		t.Errorf("placeholder mailbox = %q, want empty; a non-empty one is turned into %s@example.com", got, got)
	}
}

func TestSoaMailToEmail(t *testing.T) {
	tests := []struct {
		name string
		mbox string
		want string
	}{
		{"0", "", ""},
		{"1", "hostmaster", "hostmaster@example.com"},
		{"2", "hostmaster.example.com.", "hostmaster@example.com"},
		// The host may be outside the zone.
		{"3", "eee.cloudflare.com.", "eee@cloudflare.com"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := soaMailToEmail(tt.mbox, "example.com"); got != tt.want {
				t.Errorf("soaMailToEmail(%v) = %v, want %v", tt.mbox, got, tt.want)
			}
		})
	}
}
