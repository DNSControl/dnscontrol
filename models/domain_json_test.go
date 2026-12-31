package models

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestDomainConfigUnmarshalJSONRebuildsNames(t *testing.T) {
	const data = `{
  "name": "example.com",
  "records": [
    {"type": "A", "name": "@", "rdata": "1.2.3.4"},
    {"type": "A", "name": "www", "rdata": "1.2.3.4"},
    {"type": "A", "name": "xn--bcher-kva", "rdata": "1.2.3.4"}
  ],
  "recordsabsent": [
    {"type": "A", "name": "old", "rdata": "5.6.7.8"}
  ]
}`
	dc := &DomainConfig{}
	if err := json.Unmarshal([]byte(data), dc); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}

	type names struct{ name, nameUnicode, fqdn, fqdnUnicode string }
	got := func(rc *RecordConfig) names {
		return names{rc.Name, rc.NameUnicode, rc.NameFQDN, rc.NameFQDNUnicode}
	}
	wantRecords := []names{
		{"@", "@", "example.com", "example.com"},
		{"www", "www", "www.example.com", "www.example.com"},
		{"xn--bcher-kva", "bücher", "xn--bcher-kva.example.com", "bücher.example.com"},
	}
	if len(dc.Records) != len(wantRecords) {
		t.Fatalf("got %d records, want %d", len(dc.Records), len(wantRecords))
	}
	for i, want := range wantRecords {
		if g := got(dc.Records[i]); g != want {
			t.Errorf("Records[%d] = %+v, want %+v", i, g, want)
		}
	}
	if len(dc.EnsureAbsent) != 1 {
		t.Fatalf("got %d absent records, want 1", len(dc.EnsureAbsent))
	}
	if g, want := got(dc.EnsureAbsent[0]), (names{"old", "old", "old.example.com", "old.example.com"}); g != want {
		t.Errorf("EnsureAbsent[0] = %+v, want %+v", g, want)
	}
}

func TestDomainConfigUnmarshalJSONErrors(t *testing.T) {
	tests := []struct {
		name, data, wantErr string
	}{
		{"no name", `{"records": [{"type": "A", "name": "www", "rdata": "1.2.3.4"}]}`, "no name"},
		{"dotted domain", `{"name": "example.com.", "records": [{"type": "A", "name": "www", "rdata": "1.2.3.4"}]}`, "must not end with a dot"},
		{"dotted label", `{"name": "example.com", "records": [{"type": "A", "name": "www.example.com.", "rdata": "1.2.3.4"}]}`, "must not end with a dot"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := json.Unmarshal([]byte(tt.data), &DomainConfig{})
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("err = %v, want it to contain %q", err, tt.wantErr)
			}
		})
	}
}

func TestDomainConfigUnmarshalJSONNoRecords(t *testing.T) {
	// dnsconfig.js output: records arrive via rawrecords, and the name is
	// still raw (may carry a !tag). Nothing to rebuild; must not error.
	dc := &DomainConfig{}
	if err := json.Unmarshal([]byte(`{"name": "Example.com!inside", "records": [], "rawrecords": []}`), dc); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if dc.Name != "Example.com!inside" {
		t.Errorf("Name = %q, want it unchanged", dc.Name)
	}
}
