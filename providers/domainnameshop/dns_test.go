package domainnameshop

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/DNSControl/dnscontrol/v5/models"
)

func TestFixTTL(t *testing.T) {
	for i, test := range []struct {
		given, expected uint32
	}{
		{1, minAllowedTTL},
		{multiplierTTL*5 - 1, multiplierTTL * 4},
		{maxAllowedTTL + 1, maxAllowedTTL},
		{0, 60},
		{59, 60},
		{60, 60},
		{61, 60},
		{119, 60},
		{120, 120},
		{121, 120},
	} {
		found := fixTTL(test.given)
		if found != test.expected {
			t.Errorf("Test %d: Expected %d, but was %d", i, test.expected, found)
		}
	}
}

func TestToRecordConfig(t *testing.T) {
	dc, err := models.NewDomainConfig("example.com")
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name       string
		record     domainNameShopRecord
		wantTarget string
	}{
		{"MX", domainNameShopRecord{Host: "@", Type: "MX", Data: "mail.example.net.", TTL: 300, ActualPriority: 10}, "10 mail.example.net."},
		{"SRV", domainNameShopRecord{Host: "_sip._tcp", Type: "SRV", Data: "sip.example.net.", TTL: 300, ActualPriority: 1, ActualWeight: 2, ActualPort: 5060}, "1 2 5060 sip.example.net."},
		{"CAA", domainNameShopRecord{Host: "@", Type: "CAA", Data: "letsencrypt.org", TTL: 300, CAATag: "0", CAAFlag: 1}, `1 issue "letsencrypt.org"`},
		{"TXT", domainNameShopRecord{Host: "@", Type: "TXT", Data: "raw text", TTL: 300}, `"raw text"`},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			record := tc.record
			rc, err := toRecordConfig(dc, &record)
			if err != nil {
				t.Fatal(err)
			}
			if got := rc.GetRDATA().String(); got != tc.wantTarget {
				t.Errorf("target = %q, want %q", got, tc.wantTarget)
			}
			if rc.Original != &record {
				t.Error("original provider record was not retained")
			}
		})
	}
}

// TestLongTTL checks that TTLs the API accepts but that don't fit in 16 bits
// (it allows up to 604800) survive being read and written.
func TestLongTTL(t *testing.T) {
	var body []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost:
			body, _ = io.ReadAll(r.Body)
			w.WriteHeader(http.StatusCreated)
		case r.URL.Path == "/domains":
			_, _ = io.WriteString(w, `[{"id":1,"domain":"example.com","nameservers":["ns1.hyp.net"]}]`)
		case r.URL.Path == "/domains/1/dns":
			_, _ = io.WriteString(w, `[{"id":10,"host":"www","ttl":86400,"type":"A","data":"192.0.2.1"}]`)
		default:
			_, _ = io.WriteString(w, `[]`)
		}
	}))
	defer srv.Close()
	oldURI := rootAPIURI
	rootAPIURI = srv.URL
	defer func() { rootAPIURI = oldURI }()

	api := &domainNameShopProvider{Token: "t", Secret: "s"}

	t.Run("read", func(t *testing.T) {
		dc, err := models.NewDomainConfig("example.com")
		if err != nil {
			t.Fatal(err)
		}
		records, err := api.GetZoneRecords(dc)
		if err != nil {
			t.Fatalf("GetZoneRecords: %v", err)
		}
		if got := records[0].TTL; got != 86400 {
			t.Errorf("TTL read = %d, want 86400", got)
		}
	})

	t.Run("write", func(t *testing.T) {
		dc, err := models.NewDomainConfig("example.com")
		if err != nil {
			t.Fatal(err)
		}
		dc.Records = models.Records{dc.MustNewRecordConfig("www", 86400, "A", "192.0.2.1")}
		corrections, _, err := api.GetZoneRecordsCorrections(dc, nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range corrections {
			if err := c.F(); err != nil {
				t.Fatal(err)
			}
		}
		var sent struct {
			TTL uint32 `json:"ttl"`
		}
		if err := json.Unmarshal(body, &sent); err != nil {
			t.Fatal(err)
		}
		if sent.TTL != 86400 {
			t.Errorf("TTL sent = %d, want 86400", sent.TTL)
		}
	})
}
