package models

import (
	"maps"
	"reflect"
	"strings"
	"testing"
)

// The options object arrives from dnsconfig.js as JSON, so the test data uses
// the types json.Unmarshal produces: string, bool, float64, []any and
// map[string]any.

func TestBuilderSPF(t *testing.T) {
	parts := []any{"v=spf1", "ip4:192.0.2.0/24", "-all"}
	const policy = `"v=spf1 ip4:192.0.2.0/24 -all"`

	type wantRec struct {
		line string
		meta map[string]string
	}
	tests := []struct {
		name      string
		subdomain string
		opts      map[string]any
		want      []wantRec
	}{
		{
			name: "parts only",
			opts: map[string]any{"parts": parts},
			want: []wantRec{{"@ 300 IN TXT " + policy, map[string]string{}}},
		},
		{
			name: "label",
			opts: map[string]any{"parts": parts, "label": "mail"},
			want: []wantRec{{"mail 300 IN TXT " + policy, map[string]string{}}},
		},
		{
			name: "empty label is the apex",
			opts: map[string]any{"parts": parts, "label": ""},
			want: []wantRec{{"@ 300 IN TXT " + policy, map[string]string{}}},
		},
		{
			name: "flatten adds the raw record first",
			opts: map[string]any{"parts": parts, "flatten": []any{"a.example.net", "b.example.net"}},
			want: []wantRec{
				{"_rawspf 300 IN TXT " + policy, map[string]string{}},
				{"@ 300 IN TXT " + policy, map[string]string{"flatten": "a.example.net,b.example.net"}},
			},
		},
		{
			name: "custom raw label",
			opts: map[string]any{"parts": parts, "flatten": []any{"a.example.net"}, "raw": "_r"},
			want: []wantRec{
				{"_r 300 IN TXT " + policy, map[string]string{}},
				{"@ 300 IN TXT " + policy, map[string]string{"flatten": "a.example.net"}},
			},
		},
		{
			name: "empty raw turns the raw record off",
			opts: map[string]any{"parts": parts, "flatten": []any{"a.example.net"}, "raw": ""},
			want: []wantRec{{"@ 300 IN TXT " + policy, map[string]string{"flatten": "a.example.net"}}},
		},
		{
			name: "raw without flatten is not created",
			opts: map[string]any{"parts": parts, "raw": "_r"},
			want: []wantRec{{"@ 300 IN TXT " + policy, map[string]string{}}},
		},
		{
			name: "empty flatten list",
			opts: map[string]any{"parts": parts, "flatten": []any{}},
			want: []wantRec{{"@ 300 IN TXT " + policy, map[string]string{}}},
		},
		{
			name: "split options as numbers",
			opts: map[string]any{"parts": parts, "overflow": "_spf%d", "overhead1": 20.0, "txtMaxSize": 450.0, "keepIgnoredRedirects": true},
			want: []wantRec{{"@ 300 IN TXT " + policy, map[string]string{
				"split": "_spf%d", "overhead1": "20", "txtMaxSize": "450", "keepIgnoredRedirects": "true",
			}}},
		},
		{
			name: "split options as strings",
			opts: map[string]any{"parts": parts, "overflow": "_spf%d", "overhead1": "20", "txtMaxSize": "450"},
			want: []wantRec{{"@ 300 IN TXT " + policy, map[string]string{
				"split": "_spf%d", "overhead1": "20", "txtMaxSize": "450",
			}}},
		},
		{
			name: "zero and false options are not set",
			opts: map[string]any{"parts": parts, "overflow": "", "overhead1": 0.0, "txtMaxSize": "0", "keepIgnoredRedirects": false},
			want: []wantRec{{"@ 300 IN TXT " + policy, map[string]string{}}},
		},
		{
			name: "null options are not set",
			opts: map[string]any{"parts": parts, "label": nil, "raw": nil, "ttl": nil, "flatten": []any{"a.example.net"}},
			want: []wantRec{
				{"_rawspf 300 IN TXT " + policy, map[string]string{}},
				{"@ 300 IN TXT " + policy, map[string]string{"flatten": "a.example.net"}},
			},
		},
		{
			name: "ttl in seconds applies to both records",
			opts: map[string]any{"parts": parts, "ttl": 600.0, "flatten": []any{"a.example.net"}},
			want: []wantRec{
				{"_rawspf 600 IN TXT " + policy, map[string]string{}},
				{"@ 600 IN TXT " + policy, map[string]string{"flatten": "a.example.net"}},
			},
		},
		{
			name: "ttl as a duration",
			opts: map[string]any{"parts": parts, "ttl": "2h"},
			want: []wantRec{{"@ 7200 IN TXT " + policy, map[string]string{}}},
		},
		{
			// ImportRawRecords passes the subdomain in IDNA form, and sets
			// .SubDomain on the records itself.
			name:      "D_EXTEND subdomain",
			subdomain: "sub",
			opts:      map[string]any{"parts": parts, "label": "mail", "flatten": []any{"a.example.net"}},
			want: []wantRec{
				{"_rawspf.sub 300 IN TXT " + policy, map[string]string{}},
				{"mail.sub 300 IN TXT " + policy, map[string]string{"flatten": "a.example.net"}},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			records, err := BuilderSPF(MustNewDomainConfig("example.com"), 300, []any{tt.opts}, tt.subdomain)
			if err != nil {
				t.Fatalf("BuilderSPF() error = %v, want none", err)
			}
			if len(records) != len(tt.want) {
				t.Fatalf("BuilderSPF() made %d records, want %d: %v", len(records), len(tt.want), records)
			}
			for i, rec := range records {
				if got := rec.LineString(); got != tt.want[i].line {
					t.Errorf("record %d = %q, want %q", i, got, tt.want[i].line)
				}
				if !maps.Equal(rec.Metadata, tt.want[i].meta) {
					t.Errorf("record %d metadata = %v, want %v", i, rec.Metadata, tt.want[i].meta)
				}
			}
		})
	}
}

func TestBuilderSPFErrors(t *testing.T) {
	parts := []any{"v=spf1", "-all"}
	tests := []struct {
		name    string
		args    []any
		wantErr string
	}{
		{"no arguments", []any{}, "expected one options object"},
		{"two arguments", []any{"@", map[string]any{"parts": parts}}, "expected one options object"},
		{"not an object", []any{"v=spf1 -all"}, "must be an options object, got string"},
		{"no parts", []any{map[string]any{"label": "@"}}, `option "parts" is required`},
		{"one part", []any{map[string]any{"parts": []any{"v=spf1"}}}, "at least 2 items"},
		{"parts not a list", []any{map[string]any{"parts": "v=spf1 -all"}}, `option "parts": value v=spf1 -all is type string, expected a list of strings`},
		{"part not a string", []any{map[string]any{"parts": []any{"v=spf1", 1.0}}}, `option "parts": item 2 is 1, type float64, expected a string`},
		{"unknown option", []any{map[string]any{"parts": parts, "split": "_spf%d"}}, `unknown option "split"`},
		{"flatten not a list", []any{map[string]any{"parts": parts, "flatten": "a.example.net"}}, `option "flatten": value a.example.net is type string, expected a list of strings`},
		{"overflow without %d", []any{map[string]any{"parts": parts, "overflow": "_spf"}}, "must contain %d"},
		{"label not a string", []any{map[string]any{"parts": parts, "label": 1.0}}, `option "label": value 1 is type float64, expected a string`},
		{"bad size string", []any{map[string]any{"parts": parts, "txtMaxSize": "big"}}, `option "txtMaxSize": value big is not a number`},
		{"negative size", []any{map[string]any{"parts": parts, "overhead1": -1.0}}, `option "overhead1": value -1 overflows uint16`},
		{"bad ttl string", []any{map[string]any{"parts": parts, "ttl": "5 minutes"}}, `option "ttl": value "5 minutes" is not a duration`},
		{"ttl too big", []any{map[string]any{"parts": parts, "ttl": "200y"}}, `option "ttl": duration "200y" overflows uint32`},
		{"keepIgnoredRedirects not a bool", []any{map[string]any{"parts": parts, "keepIgnoredRedirects": "maybe"}}, `option "keepIgnoredRedirects": Bool: invalid boolean string: maybe`},
		{"label repeats the domain", []any{map[string]any{"parts": parts, "label": "www.example.com"}}, "repeats the domain"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := BuilderSPF(MustNewDomainConfig("example.com"), 300, tt.args, "")
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("BuilderSPF() error = %v, want one containing %q", err, tt.wantErr)
			}
		})
	}
}

// One options object may be shared between several D() blocks ("define once,
// use many" in the docs), so the builder must not change it.
func TestBuilderSPFSharedOptions(t *testing.T) {
	newOpts := func() map[string]any {
		return map[string]any{"parts": []any{"v=spf1", "-all"}, "flatten": []any{"a.example.net"}}
	}
	opts := newOpts()

	for _, zone := range []string{"first.com", "second.com"} {
		records, err := BuilderSPF(MustNewDomainConfig(zone), 300, []any{opts}, "")
		if err != nil {
			t.Fatalf("BuilderSPF(%q) error = %v, want none", zone, err)
		}
		for _, rec := range records {
			if !strings.HasSuffix(rec.GetLabelFQDN(), zone) {
				t.Errorf("%s: record %q is not in the zone", zone, rec.GetLabelFQDN())
			}
		}
	}
	if want := newOpts(); !reflect.DeepEqual(opts, want) {
		t.Errorf("options object = %v, want it unchanged: %v", opts, want)
	}
}
