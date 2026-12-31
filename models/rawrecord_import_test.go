package models

import (
	"strings"
	"testing"
)

func TestImportRawRecordsObsoleteMetadata(t *testing.T) {
	tests := []struct {
		name    string
		metas   []map[string]any
		wantErr string
	}{
		{"no metadata", nil, ""},
		{"other metadata", []map[string]any{{"skip_fqdn_check": "true"}}, ""},
		{"obsolete metadata", []map[string]any{{"ignore_name_disable_safety_check": "true"}}, "IGNORE_NAME_DISABLE_SAFETY_CHECK no longer supported"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dc := MustNewDomainConfig("example.com")
			dc.RawRecords = []RawRecordConfig{{Type: "A", Args: []any{"www", "192.0.2.1"}, Metas: tt.metas}}
			config := &DNSConfig{Domains: []*DomainConfig{dc}}
			err := config.ImportRawRecords()
			if tt.wantErr == "" {
				if err != nil {
					t.Errorf("unexpected error: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("got err=%v, want it to contain %q", err, tt.wantErr)
			}
		})
	}
}

func TestImportRawRecordsEnsureAbsent(t *testing.T) {
	dc := MustNewDomainConfig("example.com")
	dc.RawRecords = []RawRecordConfig{
		{Type: "A", Args: []any{"keep", "192.0.2.1"}},
		{Type: "A", Args: []any{"gone", "192.0.2.2"}, EnsureAbsent: true},
		{Type: "LOC", Args: []any{"gone", 42.0, 21.0, 54.0, "N", 71.0, 6.0, 18.0, "W", -24.0, 30.0, 0.0, 0.0}, EnsureAbsent: true}, // Made by a builder.
	}
	config := &DNSConfig{Domains: []*DomainConfig{dc}}
	if err := config.ImportRawRecords(); err != nil {
		t.Fatal(err)
	}
	if got, want := recordKeys(dc.Records), "keep.example.com:A"; got != want {
		t.Errorf("Records = %q, want %q", got, want)
	}
	if got, want := recordKeys(dc.EnsureAbsent), "gone.example.com:A gone.example.com:LOC"; got != want {
		t.Errorf("EnsureAbsent = %q, want %q", got, want)
	}
}

func recordKeys(recs Records) string {
	var keys []string
	for _, rec := range recs {
		key := rec.Key()
		keys = append(keys, key.String())
	}
	return strings.Join(keys, " ")
}

// TestImportRawRecordsBuilderSubdomain checks that builders get the D_EXTEND()
// subdomain in IDNA form, and that their records are annotated with it.
func TestImportRawRecordsBuilderSubdomain(t *testing.T) {
	tests := []struct {
		name      string
		subdomain string // As written in D_EXTEND().
		want      string // What the builder receives and the records carry.
		wantName  string
		wantErr   string
	}{
		{name: "none", subdomain: "", want: "", wantName: "_for-sale"},
		{name: "ASCII", subdomain: "sub", want: "sub", wantName: "_for-sale.sub"},
		{name: "upper case", subdomain: "SUB", want: "sub", wantName: "_for-sale.sub"},
		{name: "Unicode", subdomain: "Bücher", want: "xn--bcher-kva", wantName: "_for-sale.xn--bcher-kva"},
		{name: "invalid IDNA", subdomain: "xn--x", wantErr: `subdomain error at [line:3:1] [FORSALE_BUILDER(`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dc := MustNewDomainConfig("example.com")
			dc.RawRecords = []RawRecordConfig{{
				Type:      "FORSALE_BUILDER",
				Args:      []any{"@", map[string]any{"fval": "EUR999"}},
				SubDomain: tt.subdomain,
				FilePos:   "line:3:1",
			}}
			config := &DNSConfig{Domains: []*DomainConfig{dc}}
			err := config.ImportRawRecords()
			if tt.wantErr != "" {
				if err == nil || !strings.HasPrefix(err.Error(), tt.wantErr) {
					t.Fatalf("got err=%v, want it to start with %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if len(dc.Records) != 1 {
				t.Fatalf("got %d records, want 1", len(dc.Records))
			}
			rec := dc.Records[0]
			if rec.GetLabel() != tt.wantName {
				t.Errorf("label = %q, want %q", rec.GetLabel(), tt.wantName)
			}
			if rec.SubDomain != tt.want {
				t.Errorf("SubDomain = %q, want %q", rec.SubDomain, tt.want)
			}
			if rec.FilePos != "[line:3:1]" {
				t.Errorf("FilePos = %q, want %q", rec.FilePos, "[line:3:1]")
			}
		})
	}
}
