package rejectif

import (
	"strings"
	"testing"

	dnsv2 "codeberg.org/miekg/dns"
	"github.com/DNSControl/dnscontrol/v5/models"
)

func TestTxtValidators(t *testing.T) {
	dc := models.MustNewDomainConfig("example.com")

	newTXT := func(content string) *models.RecordConfig {
		return dc.MustNewRecordConfig("@", 300, dnsv2.TypeTXT, content)
	}

	tests := []struct {
		name    string
		check   func(*models.RecordConfig) error
		content string
		wantErr bool
	}{
		{name: "TxtHasBackslash: clean", check: TxtHasBackslash, content: "plain text", wantErr: false},
		{name: "TxtHasBackslash: one backslash", check: TxtHasBackslash, content: `a\b`, wantErr: true},
		{name: "TxtHasBackslash: two backslashes", check: TxtHasBackslash, content: `a\\b`, wantErr: true},
		{name: "TxtHasUnpairedBackslash: single", check: TxtHasUnpairedBackslash, content: `a\b`, wantErr: true},
		{name: "TxtHasUnpairedBackslash: paired", check: TxtHasUnpairedBackslash, content: `a\\b`, wantErr: false},
		{name: "TxtHasUnpairedBackslash: odd run", check: TxtHasUnpairedBackslash, content: `a\\\b`, wantErr: true},
		{name: "TxtHasUnpairedBackslash: even run", check: TxtHasUnpairedBackslash, content: `a\\\\b`, wantErr: false},
		{name: "TxtHasUnpairedBackslash: adjacent runs", check: TxtHasUnpairedBackslash, content: `a\\b\c\\d`, wantErr: true},
		{name: "TxtHasBackticks: clean", check: TxtHasBackticks, content: "plain text", wantErr: false},
		{name: "TxtHasBackticks: backtick", check: TxtHasBackticks, content: "a`b", wantErr: true},
		{name: "TxtHasDoubleQuotes: clean", check: TxtHasDoubleQuotes, content: "plain text", wantErr: false},
		{name: "TxtHasDoubleQuotes: doublequote", check: TxtHasDoubleQuotes, content: `a"b`, wantErr: true},
		{name: "TxtHasUnpairedDoubleQuotes: paired", check: TxtHasUnpairedDoubleQuotes, content: `a"quoted"b`, wantErr: false},
		{name: "TxtHasUnpairedDoubleQuotes: unpaired", check: TxtHasUnpairedDoubleQuotes, content: `a"quotedb`, wantErr: true},
		{name: "TxtHasSemicolon: clean", check: TxtHasSemicolon, content: "plain text", wantErr: false},
		{name: "TxtHasSemicolon: semicolon", check: TxtHasSemicolon, content: "a;b", wantErr: true},
		{name: "TxtHasSingleQuotes: clean", check: TxtHasSingleQuotes, content: "plain text", wantErr: false},
		{name: "TxtHasSingleQuotes: singlequote", check: TxtHasSingleQuotes, content: "a'b", wantErr: true},
		{name: "TxtHasTrailingSpace: no trailing space", check: TxtHasTrailingSpace, content: "plain text", wantErr: false},
		{name: "TxtHasTrailingSpace: trailing space", check: TxtHasTrailingSpace, content: "trailing ", wantErr: true},
		{name: "TxtHasTrailingSpace: empty", check: TxtHasTrailingSpace, content: "", wantErr: false},
		{name: "TxtStartsOrEndsWithSpaces: clean", check: TxtStartsOrEndsWithSpaces, content: "plain text", wantErr: false},
		{name: "TxtStartsOrEndsWithSpaces: leading space", check: TxtStartsOrEndsWithSpaces, content: " leading", wantErr: true},
		{name: "TxtStartsOrEndsWithSpaces: trailing space", check: TxtStartsOrEndsWithSpaces, content: "trailing ", wantErr: true},
		{name: "TxtStartsOrEndsWithSpaces: empty", check: TxtStartsOrEndsWithSpaces, content: "", wantErr: false},
		{name: "TxtIsEmpty: non-empty", check: TxtIsEmpty, content: "x", wantErr: false},
		{name: "TxtIsEmpty: empty", check: TxtIsEmpty, content: "", wantErr: true},
		{name: "TxtLongerThan: exactly at limit", check: TxtLongerThan(10), content: "0123456789", wantErr: false},
		{name: "TxtLongerThan: one over limit", check: TxtLongerThan(10), content: "01234567890", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.check(newTXT(tt.content)); (err != nil) != tt.wantErr {
				t.Errorf("%s: error = %v, wantErr %v", tt.name, err, tt.wantErr)
			}
		})
	}
}

// TestTxtJoinedPayload checks that the validators see the full payload of
// records whose TXT string is stored as multiple 255-octet segments.
func TestTxtJoinedPayload(t *testing.T) {
	dc := models.MustNewDomainConfig("example.com")

	// 300 octets: stored as two segments, rejoined by GetTargetTXTJoined().
	long := strings.Repeat("a", 300)
	rc := dc.MustNewRecordConfig("@", 300, dnsv2.TypeTXT, long)
	if rc.GetTargetTXTSegmentCount() != 2 {
		t.Fatalf("expected 2 TXT segments, got %d", rc.GetTargetTXTSegmentCount())
	}
	if err := TxtLongerThan(255)(rc); err == nil {
		t.Error("TxtLongerThan(255) should reject a 300-octet payload")
	}

	// A trailing space that lands in a second segment must still be detected.
	rc = dc.MustNewRecordConfig("@", 300, dnsv2.TypeTXT, strings.Repeat("a", 255)+" ")
	if err := TxtHasTrailingSpace(rc); err == nil {
		t.Error("TxtHasTrailingSpace should reject a trailing space in the second segment")
	}
	if err := TxtStartsOrEndsWithSpaces(rc); err == nil {
		t.Error("TxtStartsOrEndsWithSpaces should reject a trailing space in the second segment")
	}
}
