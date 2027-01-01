package spflib

import (
	"reflect"
	"strings"
	"testing"
)

func TestProcess(t *testing.T) {
	dnsres := fakeResolver{
		"_spf.example.net": "v=spf1 ip4:192.0.2.0/24 ip4:198.51.100.0/24 ip4:203.0.113.0/24 ~all",
	}
	const text = "v=spf1 include:_spf.example.net -all"
	const flat = "v=spf1 ip4:192.0.2.0/24 ip4:198.51.100.0/24 ip4:203.0.113.0/24 -all"

	tests := []struct {
		name         string
		text         string
		meta         map[string]string
		wantFlat     string
		wantSplit    map[string][]string
		wantWarnings int
		wantErr      bool
	}{
		{
			name: "no metadata",
			text: text,
			meta: map[string]string{},
		},
		{
			name:     "flatten",
			text:     text,
			meta:     map[string]string{"flatten": "_spf.example.net"},
			wantFlat: flat,
		},
		{
			name: "flatten non-spf text",
			text: "hello world",
			meta: map[string]string{"flatten": "_spf.example.net"},
			// Parse rejects it.
			wantErr: true,
		},
		{
			name:     "flatten and split",
			text:     text,
			meta:     map[string]string{"flatten": "_spf.example.net", "split": "_spf%d", "txtMaxSize": "60"},
			wantFlat: flat,
			wantSplit: map[string][]string{
				"@":                 {"v=spf1 ip4:192.0.2.0/24 include:_spf1.example.com -all"},
				"_spf1.example.com": {"v=spf1 ip4:198.51.100.0/24 ip4:203.0.113.0/24 -all"},
			},
		},
		{
			name:         "split pattern without %d",
			text:         text,
			meta:         map[string]string{"flatten": "_spf.example.net", "split": "_spf"},
			wantFlat:     flat,
			wantWarnings: 1,
		},
		{
			name: "split with bad sizes",
			text: text,
			meta: map[string]string{"split": "_spf%d", "overhead1": "x", "txtMaxSize": "y"},
			// Both values fall back to 0 after the warning, so nothing fits
			// and the record is left whole.
			wantSplit:    map[string][]string{"@": {text}},
			wantWarnings: 2,
		},
		{
			name:    "unresolvable include",
			text:    "v=spf1 include:missing.example.net -all",
			meta:    map[string]string{"flatten": "missing.example.net"},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res, warnings, err := Process(tt.text, "example.com", "example.com", tt.meta, dnsres)
			if (err != nil) != tt.wantErr {
				t.Fatalf("Process() err = %v, wantErr %v", err, tt.wantErr)
			}
			if len(warnings) != tt.wantWarnings {
				t.Errorf("Process() returned %d warnings, want %d: %v", len(warnings), tt.wantWarnings, warnings)
			}
			if res.Flattened != tt.wantFlat {
				t.Errorf("Process() Flattened = %q, want %q", res.Flattened, tt.wantFlat)
			}
			if !reflect.DeepEqual(res.Split, tt.wantSplit) {
				t.Errorf("Process() Split = %v, want %v", res.Split, tt.wantSplit)
			}
		})
	}
}

// A record that asks for neither flattening nor splitting never uses the resolver.
func TestProcessNoWorkDoesNotResolve(t *testing.T) {
	for _, meta := range []map[string]string{nil, {"flatten": ""}, {"split": ""}} {
		res, warnings, err := Process("v=spf1 include:x.example.net -all", "example.com", "example.com", meta, nil)
		if err != nil || len(warnings) != 0 || res.Flattened != "" || res.Split != nil {
			t.Errorf("meta=%v: Process() = %+v, %v, %v", meta, res, warnings, err)
		}
	}
}

func TestProcessWarningsNameTheRecord(t *testing.T) {
	_, warnings, _ := Process("v=spf1 -all", "www.example.com", "example.com", map[string]string{"split": "_spf"}, fakeResolver{})
	if len(warnings) != 1 || !strings.Contains(warnings[0].Error(), "www.example.com") {
		t.Errorf("warnings = %v", warnings)
	}
}
