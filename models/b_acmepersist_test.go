package models

import (
	"strings"
	"testing"
)

// The options object arrives from dnsconfig.js as JSON (see b_m365_test.go), so
// numbers are float64.

// The digests of the examples in draft-ietf-acme-dns-persist-04.
const (
	acmePersistTestDigest  = "sha-256/5SQm7n6tPh2-PlLbCKGnViTXX5z19SCN4cPGQHSk-kw"
	acmePersistTestDigest2 = "sha-256/qGV7z_u4K-mcpnqe1n9rforNnuQWLcNZTidyrtOhWac"
)

func TestBuilderACMEPERSIST(t *testing.T) {
	tests := []struct {
		name          string
		zone          string
		subdomain     string
		wantSubDomain string
		args          []any
		want          string
	}{
		{
			// Figure 11.
			name: "issuer and digest",
			zone: "example.com",
			args: []any{"@", map[string]any{
				"issuer":        "authority.example",
				"accountdigest": acmePersistTestDigest,
			}},
			want: `_validation-persist 300 IN TXT "authority.example; accountdigest=` + acmePersistTestDigest + `"`,
		},
		{
			// Figure 15.
			name: "wildcard",
			zone: "example.com",
			args: []any{"@", map[string]any{
				"issuer":        "authority.example",
				"accountdigest": acmePersistTestDigest,
				"wildcard":      true,
			}},
			want: `_validation-persist 300 IN TXT "authority.example; accountdigest=` + acmePersistTestDigest + `; policy=wildcard"`,
		},
		{
			name: "wildcard is false",
			zone: "example.com",
			args: []any{"@", map[string]any{
				"issuer":        "authority.example",
				"accountdigest": acmePersistTestDigest,
				"wildcard":      false,
			}},
			want: `_validation-persist 300 IN TXT "authority.example; accountdigest=` + acmePersistTestDigest + `"`,
		},
		{
			// Figure 16.
			name: "persistUntil as a number",
			zone: "example.com",
			args: []any{"@", map[string]any{
				"issuer":        "authority.example",
				"accountdigest": acmePersistTestDigest,
				"persistUntil":  float64(1924992000),
			}},
			want: `_validation-persist 300 IN TXT "authority.example; accountdigest=` + acmePersistTestDigest + `; persistUntil=1924992000"`,
		},
		{
			name: "persistUntil as a string of digits",
			zone: "example.com",
			args: []any{"@", map[string]any{
				"issuer":        "authority.example",
				"accountdigest": acmePersistTestDigest,
				"persistUntil":  "1924992000",
			}},
			want: `_validation-persist 300 IN TXT "authority.example; accountdigest=` + acmePersistTestDigest + `; persistUntil=1924992000"`,
		},
		{
			// Figure 17.
			name: "wildcard and persistUntil as a date",
			zone: "example.com",
			args: []any{"@", map[string]any{
				"issuer":        "authority.example",
				"accountdigest": acmePersistTestDigest,
				"wildcard":      true,
				"persistUntil":  "2031-01-01T00:00:00Z",
			}},
			want: `_validation-persist 300 IN TXT "authority.example; accountdigest=` + acmePersistTestDigest + `; policy=wildcard; persistUntil=1924992000"`,
		},
		{
			name: "persistUntil with a UTC offset",
			zone: "example.com",
			args: []any{"@", map[string]any{
				"issuer":        "authority.example",
				"accountdigest": acmePersistTestDigest,
				"persistUntil":  "2031-01-01T01:00:00+01:00",
			}},
			want: `_validation-persist 300 IN TXT "authority.example; accountdigest=` + acmePersistTestDigest + `; persistUntil=1924992000"`,
		},
		{
			// What a JavaScript Date becomes in JSON.
			name: "persistUntil with fractional seconds",
			zone: "example.com",
			args: []any{"@", map[string]any{
				"issuer":        "authority.example",
				"accountdigest": acmePersistTestDigest,
				"persistUntil":  "2031-01-01T00:00:00.000Z",
			}},
			want: `_validation-persist 300 IN TXT "authority.example; accountdigest=` + acmePersistTestDigest + `; persistUntil=1924992000"`,
		},
		{
			// An expired record is not an error.
			name: "persistUntil in the past",
			zone: "example.com",
			args: []any{"@", map[string]any{
				"issuer":        "authority.example",
				"accountdigest": acmePersistTestDigest,
				"persistUntil":  float64(1),
			}},
			want: `_validation-persist 300 IN TXT "authority.example; accountdigest=` + acmePersistTestDigest + `; persistUntil=1"`,
		},
		{
			// The CA compares both without case folding.
			name: "issuer and digest are not altered",
			zone: "example.com",
			args: []any{"@", map[string]any{
				"issuer":        "CA-1.Example",
				"accountdigest": acmePersistTestDigest2,
			}},
			want: `_validation-persist 300 IN TXT "CA-1.Example; accountdigest=` + acmePersistTestDigest2 + `"`,
		},
		{
			name: "another hash",
			zone: "example.com",
			args: []any{"@", map[string]any{
				"issuer":        "authority.example",
				"accountdigest": "sha-512/" + strings.Repeat("a", 86),
			}},
			want: `_validation-persist 300 IN TXT "authority.example; accountdigest=sha-512/` + strings.Repeat("a", 86) + `"`,
		},
		{
			name: "below a label",
			zone: "example.com",
			args: []any{"www", map[string]any{
				"issuer":        "authority.example",
				"accountdigest": acmePersistTestDigest,
			}},
			want: `_validation-persist.www 300 IN TXT "authority.example; accountdigest=` + acmePersistTestDigest + `"`,
		},
		{
			name:          "D_EXTEND",
			zone:          "example.com",
			subdomain:     "SUB",
			wantSubDomain: "sub",
			args: []any{"@", map[string]any{
				"issuer":        "authority.example",
				"accountdigest": acmePersistTestDigest,
			}},
			want: `_validation-persist.sub 300 IN TXT "authority.example; accountdigest=` + acmePersistTestDigest + `"`,
		},
		{
			name:          "D_EXTEND, below a label",
			zone:          "example.com",
			subdomain:     "sub",
			wantSubDomain: "sub",
			args: []any{"www", map[string]any{
				"issuer":        "authority.example",
				"accountdigest": acmePersistTestDigest,
			}},
			want: `_validation-persist.www.sub 300 IN TXT "authority.example; accountdigest=` + acmePersistTestDigest + `"`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			records, err := BuilderACMEPERSIST(MustNewDomainConfig(tt.zone), 300, tt.args, tt.subdomain)
			if err != nil {
				t.Fatalf("BuilderACMEPERSIST() error = %v, want none", err)
			}
			if len(records) != 1 {
				t.Fatalf("BuilderACMEPERSIST() created %d records, want 1", len(records))
			}
			if got := records[0].LineString(); got != tt.want {
				t.Errorf("record = %q, want %q", got, tt.want)
			}
			if records[0].SubDomain != tt.wantSubDomain {
				t.Errorf("SubDomain = %q, want %q", records[0].SubDomain, tt.wantSubDomain)
			}
		})
	}
}

func TestBuilderACMEPERSISTErrors(t *testing.T) {
	// opts returns valid options with one of them replaced, or removed if
	// the value is nil.
	opts := func(name string, value any) map[string]any {
		o := map[string]any{
			"issuer":        "authority.example",
			"accountdigest": acmePersistTestDigest,
		}
		if value == nil {
			delete(o, name)
		} else {
			o[name] = value
		}
		return o
	}

	tests := []struct {
		name    string
		args    []any
		wantErr string
	}{
		{
			name:    "no label",
			args:    []any{},
			wantErr: "the first argument must be the label",
		},
		{
			name:    "options object instead of the label",
			args:    []any{opts("", nil)},
			wantErr: "the first argument must be the label",
		},
		{
			name:    "no options",
			args:    []any{"@"},
			wantErr: "got 1 arguments",
		},
		{
			name:    "options are not an object",
			args:    []any{"@", "authority.example"},
			wantErr: "the second argument must be an options object, got string",
		},
		{
			name:    "too many arguments",
			args:    []any{"@", opts("", nil), map[string]any{}},
			wantErr: "got 3 arguments",
		},
		{
			name:    "unknown option",
			args:    []any{"@", opts("policy", "wildcard")},
			wantErr: `unknown option "policy"`,
		},
		{
			name:    "accounturi of the earlier drafts",
			args:    []any{"@", opts("accounturi", "https://ca.example/acct/123")},
			wantErr: `"accounturi" is from an earlier draft`,
		},
		{
			name:    "no issuer",
			args:    []any{"@", opts("issuer", nil)},
			wantErr: `the option "issuer" is required`,
		},
		{
			name:    "empty issuer",
			args:    []any{"@", opts("issuer", "")},
			wantErr: `option "issuer" must not be empty`,
		},
		{
			name:    "issuer is a number",
			args:    []any{"@", opts("issuer", float64(1))},
			wantErr: `option "issuer" must be a string, got number`,
		},
		{
			name:    "issuer with a trailing dot",
			args:    []any{"@", opts("issuer", "authority.example.")},
			wantErr: `option "issuer" must be the issuer domain name`,
		},
		{
			name:    "issuer is a URL",
			args:    []any{"@", opts("issuer", "https://authority.example")},
			wantErr: `option "issuer" must be the issuer domain name`,
		},
		{
			name:    "issuer with a parameter",
			args:    []any{"@", opts("issuer", "authority.example; policy=wildcard")},
			wantErr: `option "issuer" must be the issuer domain name`,
		},
		{
			name:    "no digest",
			args:    []any{"@", opts("accountdigest", nil)},
			wantErr: `the option "accountdigest" is required`,
		},
		{
			name:    "digest without a hash name",
			args:    []any{"@", opts("accountdigest", "5SQm7n6tPh2-PlLbCKGnViTXX5z19SCN4cPGQHSk-kw")},
			wantErr: `option "accountdigest" must be a hash name, a slash and the digest`,
		},
		{
			name:    "digest with padding",
			args:    []any{"@", opts("accountdigest", acmePersistTestDigest+"=")},
			wantErr: `option "accountdigest" must be a hash name, a slash and the digest`,
		},
		{
			name:    "digest in base64 instead of base64url",
			args:    []any{"@", opts("accountdigest", "sha-256/5SQm7n6tPh2+PlLbCKGnViTXX5z19SCN4cPGQHSk/kw")},
			wantErr: `option "accountdigest" must be a hash name, a slash and the digest`,
		},
		{
			name:    "hash name in upper case",
			args:    []any{"@", opts("accountdigest", "SHA-256/5SQm7n6tPh2-PlLbCKGnViTXX5z19SCN4cPGQHSk-kw")},
			wantErr: `option "accountdigest" must be a hash name, a slash and the digest`,
		},
		{
			name:    "truncated sha-256 digest",
			args:    []any{"@", opts("accountdigest", "sha-256/5SQm7n6tPh2-PlLbCKGnViTXX5z19SCN4cPGQHSk-k")},
			wantErr: "has a sha-256 digest of 42 characters; it must be 43",
		},
		{
			name:    "wildcard is a string",
			args:    []any{"@", opts("wildcard", "true")},
			wantErr: `option "wildcard" must be true or false, got string`,
		},
		{
			name:    "persistUntil is not a time",
			args:    []any{"@", opts("persistUntil", "next year")},
			wantErr: `option "persistUntil" must be a UNIX timestamp`,
		},
		{
			name:    "persistUntil is a date without a time",
			args:    []any{"@", opts("persistUntil", "2031-01-01")},
			wantErr: `option "persistUntil" must be a UNIX timestamp`,
		},
		{
			name:    "persistUntil is negative",
			args:    []any{"@", opts("persistUntil", float64(-1))},
			wantErr: `option "persistUntil" must be a UNIX timestamp`,
		},
		{
			name:    "persistUntil has a fraction",
			args:    []any{"@", opts("persistUntil", 1924992000.5)},
			wantErr: `option "persistUntil" must be a UNIX timestamp`,
		},
		{
			name:    "persistUntil is too large",
			args:    []any{"@", opts("persistUntil", "9223372036854775808")},
			wantErr: `option "persistUntil" is too large`,
		},
		{
			name:    "persistUntil before 1970",
			args:    []any{"@", opts("persistUntil", "1969-12-31T23:59:59Z")},
			wantErr: `option "persistUntil" must not be before 1970`,
		},
		{
			name:    "persistUntil is a boolean",
			args:    []any{"@", opts("persistUntil", true)},
			wantErr: "got boolean",
		},
		{
			name:    "wildcard label",
			args:    []any{"*", opts("", nil)},
			wantErr: `set the option "wildcard" to true`,
		},
		{
			name:    "below a wildcard label",
			args:    []any{"*.www", opts("", nil)},
			wantErr: `set the option "wildcard" to true`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			records, err := BuilderACMEPERSIST(MustNewDomainConfig("example.com"), 300, tt.args, "")
			if err == nil {
				t.Fatalf("BuilderACMEPERSIST() = %d records, want an error containing %q", len(records), tt.wantErr)
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("BuilderACMEPERSIST() error = %q, want it to contain %q", err, tt.wantErr)
			}
		})
	}
}
