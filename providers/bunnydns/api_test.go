package bunnydns

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DNSControl/dnscontrol/v5/models"
)

// newTestServer returns an httptest server that mocks the Bunny compute script API.
func newTestServer(t *testing.T) (*[]addScriptRequest, *[]updateScriptCodeRequest, *[]int64) {
	t.Helper()

	scripts := []script{
		{ID: 1, Name: "dnscontrol-cdn.example.com", ScriptType: scriptTypeDNS},
	}
	codes := map[int64]string{1: "old code"}
	var created []addScriptRequest
	var updated []updateScriptCodeRequest
	var published []int64

	mux := http.NewServeMux()
	mux.HandleFunc("/compute/script", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			_ = json.NewEncoder(w).Encode(listScriptsResponse{Items: scripts, TotalItems: int32(len(scripts))})
		case http.MethodPost:
			var req addScriptRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Errorf("decode addScriptRequest: %v", err)
				return
			}
			created = append(created, req)
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(script{ID: 2, Name: req.Name, ScriptType: req.ScriptType})
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	})
	mux.HandleFunc("/compute/script/1/code", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			_ = json.NewEncoder(w).Encode(scriptCodeResponse{Code: codes[1]})
		case http.MethodPost:
			var req updateScriptCodeRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Errorf("decode updateScriptCodeRequest: %v", err)
				return
			}
			updated = append(updated, req)
			codes[1] = req.Code
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	})
	for _, id := range []int64{1, 2} {
		mux.HandleFunc(fmt.Sprintf("/compute/script/%d/publish", id), func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPost {
				w.WriteHeader(http.StatusMethodNotAllowed)
				return
			}
			// Bunny rejects bodyless POSTs with 415; the publish request must carry a JSON body.
			if ct := r.Header.Get("Content-Type"); ct != "application/json" {
				t.Errorf("publish: expected Content-Type application/json; got=%q", ct)
				w.WriteHeader(http.StatusUnsupportedMediaType)
				return
			}
			var req publishScriptRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Errorf("decode publishScriptRequest: %v", err)
				return
			}
			published = append(published, id)
			w.WriteHeader(http.StatusNoContent)
		})
	}

	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	oldBaseURL := baseURL
	baseURL = server.URL
	t.Cleanup(func() { baseURL = oldBaseURL })

	return &created, &updated, &published
}

func TestDeployScriptUpdateExisting(t *testing.T) {
	_, updated, published := newTestServer(t)
	b := &bunnydnsProvider{apiKey: "test"}

	// The script exists with a different code, so it must be updated and published.
	id, err := b.deployScript("dnscontrol-cdn.example.com", "new code")
	if err != nil {
		t.Fatalf("deployScript returned error: %v", err)
	}
	if id != 1 {
		t.Fatalf("expected script ID 1; got=%d", id)
	}
	if len(*updated) != 1 || (*updated)[0].Code != "new code" {
		t.Fatalf("expected code update to 'new code'; got=%v", *updated)
	}
	if len(*published) != 1 || (*published)[0] != 1 {
		t.Fatalf("expected script 1 to be published; got=%v", *published)
	}

	// Deploying the same code again must not trigger another update or publish.
	id, err = b.deployScript("dnscontrol-cdn.example.com", "new code")
	if err != nil {
		t.Fatalf("deployScript returned error: %v", err)
	}
	if id != 1 {
		t.Fatalf("expected script ID 1; got=%d", id)
	}
	if len(*updated) != 1 {
		t.Fatalf("expected no additional update; got=%d updates", len(*updated))
	}
	if len(*published) != 1 {
		t.Fatalf("expected no additional publish; got=%d publishes", len(*published))
	}
}

func TestDeployScriptCreateNew(t *testing.T) {
	created, _, published := newTestServer(t)
	b := &bunnydnsProvider{apiKey: "test"}

	id, err := b.deployScript("dnscontrol-other.example.com", "code")
	if err != nil {
		t.Fatalf("deployScript returned error: %v", err)
	}
	if id != 2 {
		t.Fatalf("expected script ID 2; got=%d", id)
	}
	if len(*created) != 1 {
		t.Fatalf("expected 1 script creation; got=%d", len(*created))
	}
	req := (*created)[0]
	if req.Name != "dnscontrol-other.example.com" || req.Code != "code" || req.ScriptType != scriptTypeDNS {
		t.Fatalf("unexpected create request: %+v", req)
	}
	if len(*published) != 1 || (*published)[0] != 2 {
		t.Fatalf("expected new script 2 to be published; got=%v", *published)
	}
}

// TestCreateCorrectionScript verifies that executing a create correction for
// a BUNNY_DNS_SCRIPT record deploys the script and sends the DNS record with
// the resolved script ID.
func TestCreateCorrectionScript(t *testing.T) {
	scripts := []script{
		{ID: 1, Name: "dnscontrol-cdn.example.com", ScriptType: scriptTypeDNS},
	}
	var createdRecords []record
	var published []int64

	mux := http.NewServeMux()
	mux.HandleFunc("/dnszone/1/records", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPut {
			var rec record
			_ = json.NewDecoder(r.Body).Decode(&rec)
			createdRecords = append(createdRecords, rec)
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(rec)
		}
	})
	mux.HandleFunc("/compute/script", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			_ = json.NewEncoder(w).Encode(listScriptsResponse{Items: scripts, TotalItems: int32(len(scripts))})
		case http.MethodPost:
			var req addScriptRequest
			_ = json.NewDecoder(r.Body).Decode(&req)
			scripts = append(scripts, script{ID: 2, Name: req.Name, ScriptType: req.ScriptType})
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(script{ID: 2, Name: req.Name, ScriptType: req.ScriptType})
		}
	})
	mux.HandleFunc("/compute/script/2/publish", func(w http.ResponseWriter, r *http.Request) {
		published = append(published, 2)
		w.WriteHeader(http.StatusNoContent)
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	oldBaseURL := baseURL
	baseURL = server.URL
	t.Cleanup(func() { baseURL = oldBaseURL })

	b := &bunnydnsProvider{apiKey: "test"}
	dc := models.MustNewDomainConfig("example.com")
	rc := dc.MustNewRecordConfig("other", 300, "BUNNY_DNS_SCRIPT", "code")

	if err := b.mkCreateCorrection(1, rc, "test").F(); err != nil {
		t.Fatal(err)
	}
	if len(createdRecords) != 1 || createdRecords[0].ScriptID != 2 {
		t.Fatalf("expected DNS record created with ScriptID=2; got=%v", createdRecords)
	}
	if len(scripts) != 2 || scripts[1].Name != "dnscontrol-other.example.com" {
		t.Fatalf("expected script dnscontrol-other.example.com created; got=%v", scripts)
	}
	if len(published) != 1 || published[0] != 2 {
		t.Fatalf("expected new script 2 to be published; got=%v", published)
	}
}

// TestEndToEndManagedScript verifies that scripts are only created or updated
// while actually applying corrections (deployment), never while reading records
// or generating corrections.
func TestEndToEndManagedScript(t *testing.T) {
	zoneID := int64(42)
	recordID := int64(7)
	scripts := []script{{ID: 1, Name: "dnscontrol-cdn.example.com", ScriptType: scriptTypeDNS}}
	codes := map[int64]string{1: "code1"}
	var updatedCodes []string
	var createdScripts []addScriptRequest
	var modifiedRecords []record
	var publishedScripts []int64

	mux := http.NewServeMux()
	mux.HandleFunc("/dnszone/resolve", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(resolveZoneResponse{ID: zoneID})
	})
	mux.HandleFunc("/dnszone/42", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(getZoneResponse{
			ID: zoneID, Domain: "example.com", Nameserver1: "ns1.bunny.net", Nameserver2: "ns2.bunny.net",
			Records: []record{
				{ID: recordID, Type: recordTypeScript, Name: "cdn", TTL: 300, LinkName: "1"},
			},
		})
	})
	mux.HandleFunc("/dnszone/42/records/7", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			var rec record
			_ = json.NewDecoder(r.Body).Decode(&rec)
			modifiedRecords = append(modifiedRecords, rec)
			w.WriteHeader(http.StatusNoContent)
		}
	})
	mux.HandleFunc("/compute/script", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			_ = json.NewEncoder(w).Encode(listScriptsResponse{Items: scripts, TotalItems: int32(len(scripts))})
		case http.MethodPost:
			var req addScriptRequest
			_ = json.NewDecoder(r.Body).Decode(&req)
			createdScripts = append(createdScripts, req)
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(script{ID: 2, Name: req.Name, ScriptType: req.ScriptType})
		}
	})
	mux.HandleFunc("/compute/script/1/code", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			_ = json.NewEncoder(w).Encode(scriptCodeResponse{Code: codes[1]})
		case http.MethodPost:
			var req updateScriptCodeRequest
			_ = json.NewDecoder(r.Body).Decode(&req)
			updatedCodes = append(updatedCodes, req.Code)
			codes[1] = req.Code
			w.WriteHeader(http.StatusNoContent)
		}
	})
	mux.HandleFunc("/compute/script/1/publish", func(w http.ResponseWriter, r *http.Request) {
		publishedScripts = append(publishedScripts, 1)
		w.WriteHeader(http.StatusNoContent)
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	oldBaseURL := baseURL
	baseURL = server.URL
	t.Cleanup(func() { baseURL = oldBaseURL })

	b := &bunnydnsProvider{apiKey: "test"}

	// Reading existing records must not create or update scripts.
	dc := models.MustNewDomainConfig("example.com")
	existing, err := b.GetZoneRecords(dc)
	if err != nil {
		t.Fatal(err)
	}
	if len(createdScripts) != 0 || len(updatedCodes) != 0 {
		t.Fatalf("reading records must not create/update scripts; created=%v updated=%v", createdScripts, updatedCodes)
	}
	var scriptRec *models.RecordConfig
	for _, r := range existing {
		if r.Type == "BUNNY_DNS_SCRIPT" {
			scriptRec = r
		}
	}
	if scriptRec == nil {
		t.Fatal("expected existing BUNNY_DNS_SCRIPT record")
	}
	if scriptRec.GetTargetField() != "code1" {
		t.Fatalf("expected target code1; got=%q", scriptRec.GetTargetField())
	}

	// Generating corrections must not create or update scripts either.
	dc.Records = models.Records{
		dc.MustNewRecordConfig("cdn", 300, "BUNNY_DNS_SCRIPT", "code2"),
	}
	corrections, count, err := b.GetZoneRecordsCorrections(dc, existing)
	if err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("expected 1 change; got=%d", count)
	}
	if len(createdScripts) != 0 || len(updatedCodes) != 0 {
		t.Fatalf("generating corrections must not create/update scripts; created=%v updated=%v", createdScripts, updatedCodes)
	}

	// Only executing the corrections (actual deployment) may touch scripts.
	for _, c := range corrections {
		if c.F != nil {
			if err := c.F(); err != nil {
				t.Fatal(err)
			}
		}
	}
	if len(updatedCodes) != 1 || updatedCodes[0] != "code2" {
		t.Fatalf("expected script code updated to code2; got=%v", updatedCodes)
	}
	if len(publishedScripts) != 1 {
		t.Fatalf("expected updated script to be published once; got=%v", publishedScripts)
	}
	if len(modifiedRecords) != 1 || modifiedRecords[0].ScriptID != 1 {
		t.Fatalf("expected DNS record modified with ScriptID=1; got=%v", modifiedRecords)
	}
}

// TestEndToEndScriptNoChange verifies that a BUNNY_DNS_SCRIPT record whose
// script code matches the zone produces no corrections. normalize stamps
// "orig_custom_type" onto every custom record type; that metadata must not
// make desired and existing records compare unequal.
func TestEndToEndScriptNoChange(t *testing.T) {
	zoneID := int64(42)
	scripts := []script{{ID: 1, Name: "dnscontrol-cdn.example.com", ScriptType: scriptTypeDNS}}
	codes := map[int64]string{1: "code1"}

	mux := http.NewServeMux()
	mux.HandleFunc("/dnszone/resolve", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(resolveZoneResponse{ID: zoneID})
	})
	mux.HandleFunc("/dnszone/42", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(getZoneResponse{
			ID: zoneID, Domain: "example.com", Nameserver1: "ns1.bunny.net", Nameserver2: "ns2.bunny.net",
			Records: []record{
				{ID: 7, Type: recordTypeScript, Name: "cdn", TTL: 300, LinkName: "1"},
			},
		})
	})
	mux.HandleFunc("/compute/script", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(listScriptsResponse{Items: scripts, TotalItems: int32(len(scripts))})
	})
	mux.HandleFunc("/compute/script/1/code", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(scriptCodeResponse{Code: codes[1]})
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	oldBaseURL := baseURL
	baseURL = server.URL
	t.Cleanup(func() { baseURL = oldBaseURL })

	b := &bunnydnsProvider{apiKey: "test"}
	dc := models.MustNewDomainConfig("example.com")
	existing, err := b.GetZoneRecords(dc)
	if err != nil {
		t.Fatal(err)
	}

	// Desired records as they look after normalize: the script record carries
	// the "orig_custom_type" metadata stamped onto custom record types.
	dc.Records = models.Records{
		func() *models.RecordConfig {
			rc := dc.MustNewRecordConfig("cdn", 300, "BUNNY_DNS_SCRIPT", "code1")
			rc.Metadata = map[string]string{"orig_custom_type": "BUNNY_DNS_SCRIPT"}
			return rc
		}(),
	}

	_, count, err := b.GetZoneRecordsCorrections(dc, existing)
	if err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("expected 0 changes for identical script record; got=%d", count)
	}
}

// TestEndToEndScriptDelete verifies that deleting a BUNNY_DNS_SCRIPT record
// also deletes the DNSControl-managed script backing it, while scripts not
// created by DNSControl are left untouched.
func TestEndToEndScriptDelete(t *testing.T) {
	zoneID := int64(42)
	recordID := int64(7)
	scripts := []script{
		{ID: 1, Name: "dnscontrol-cdn.example.com", ScriptType: scriptTypeDNS},
		{ID: 3, Name: "someone-elses-script", ScriptType: scriptTypeDNS},
	}
	codes := map[int64]string{1: "code1"}
	var deletedRecords []int64
	var deletedScripts []int64

	mux := http.NewServeMux()
	mux.HandleFunc("/dnszone/resolve", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(resolveZoneResponse{ID: zoneID})
	})
	mux.HandleFunc("/dnszone/42", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(getZoneResponse{
			ID: zoneID, Domain: "example.com", Nameserver1: "ns1.bunny.net", Nameserver2: "ns2.bunny.net",
			Records: []record{
				{ID: recordID, Type: recordTypeScript, Name: "cdn", TTL: 300, LinkName: "1"},
			},
		})
	})
	mux.HandleFunc("/dnszone/42/records/7", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete {
			deletedRecords = append(deletedRecords, recordID)
			w.WriteHeader(http.StatusNoContent)
		}
	})
	mux.HandleFunc("/compute/script", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(listScriptsResponse{Items: scripts, TotalItems: int32(len(scripts))})
	})
	mux.HandleFunc("/compute/script/1/code", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(scriptCodeResponse{Code: codes[1]})
	})
	mux.HandleFunc("/compute/script/1", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete {
			deletedScripts = append(deletedScripts, 1)
			w.WriteHeader(http.StatusOK)
		}
	})
	mux.HandleFunc("/compute/script/3", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete {
			deletedScripts = append(deletedScripts, 3)
			w.WriteHeader(http.StatusOK)
		}
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	oldBaseURL := baseURL
	baseURL = server.URL
	t.Cleanup(func() { baseURL = oldBaseURL })

	b := &bunnydnsProvider{apiKey: "test"}
	dc := models.MustNewDomainConfig("example.com")
	existing, err := b.GetZoneRecords(dc)
	if err != nil {
		t.Fatal(err)
	}

	// The script record is absent from the desired state, so it must be
	// deleted, along with the managed script but not the foreign one.
	dc.Records = models.Records{}
	corrections, count, err := b.GetZoneRecordsCorrections(dc, existing)
	if err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("expected 1 change; got=%d", count)
	}
	for _, c := range corrections {
		if c.F != nil {
			if err := c.F(); err != nil {
				t.Fatal(err)
			}
		}
	}
	if len(deletedRecords) != 1 || deletedRecords[0] != recordID {
		t.Fatalf("expected DNS record %d deleted; got=%v", recordID, deletedRecords)
	}
	if len(deletedScripts) != 1 || deletedScripts[0] != 1 {
		t.Fatalf("expected only managed script 1 deleted; got=%v", deletedScripts)
	}

	// Deleting again finds no managed script and must not error.
	if err := b.deleteManagedScript("dnscontrol-cdn.example.com"); err != nil {
		t.Fatalf("deleteManagedScript returned error: %v", err)
	}
	if len(deletedScripts) != 1 {
		t.Fatalf("expected no additional script deletion; got=%v", deletedScripts)
	}
}

// TestEndToEndForeignScriptFails verifies that a zone containing a script record
// DNSControl did not create makes reading the zone fail, before any correction
// could repoint the record at a DNSControl-managed script.
func TestEndToEndForeignScriptFails(t *testing.T) {
	zoneID := int64(42)
	scripts := []script{
		{ID: 1, Name: "dnscontrol-cdn.example.com", ScriptType: scriptTypeDNS},
		{ID: 3, Name: "my-own-script", ScriptType: scriptTypeDNS},
	}
	codes := map[int64]string{1: "code1", 3: "code3"}
	var writes []string

	mux := http.NewServeMux()
	mux.HandleFunc("/dnszone/resolve", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(resolveZoneResponse{ID: zoneID})
	})
	mux.HandleFunc("/dnszone/42", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(getZoneResponse{
			ID: zoneID, Domain: "example.com", Nameserver1: "ns1.bunny.net", Nameserver2: "ns2.bunny.net",
			Records: []record{
				{ID: 7, Type: recordTypeScript, Name: "cdn", TTL: 300, LinkName: "1"},
				{ID: 8, Type: recordTypeScript, Name: "api", TTL: 300, LinkName: "3"},
			},
		})
	})
	mux.HandleFunc("/compute/script", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writes = append(writes, r.Method+" /compute/script")
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(script{ID: 2})
			return
		}
		_ = json.NewEncoder(w).Encode(listScriptsResponse{Items: scripts, TotalItems: int32(len(scripts))})
	})
	for _, id := range []int64{1, 3} {
		mux.HandleFunc(fmt.Sprintf("/compute/script/%d/code", id), func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet {
				writes = append(writes, fmt.Sprintf("%s /compute/script/%d/code", r.Method, id))
			}
			_ = json.NewEncoder(w).Encode(scriptCodeResponse{Code: codes[id]})
		})
		mux.HandleFunc(fmt.Sprintf("/compute/script/%d/publish", id), func(w http.ResponseWriter, r *http.Request) {
			writes = append(writes, fmt.Sprintf("%s /compute/script/%d/publish", r.Method, id))
			w.WriteHeader(http.StatusNoContent)
		})
	}
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	oldBaseURL := baseURL
	baseURL = server.URL
	t.Cleanup(func() { baseURL = oldBaseURL })

	b := &bunnydnsProvider{apiKey: "test"}
	_, err := b.GetZoneRecords(models.MustNewDomainConfig("example.com"))
	if err == nil {
		t.Fatal("expected GetZoneRecords to fail for a script DNSControl does not manage")
	}
	for _, want := range []string{"my-own-script", "dnscontrol-api.example.com"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("expected error to mention %q; got=%q", want, err)
		}
	}
	if len(writes) != 0 {
		t.Fatalf("reading records must not write scripts; writes=%v", writes)
	}
}

// TestEndToEndForeignScriptIgnored verifies that an IGNORE() rule covering the
// foreign script record lets the zone be read: DNSControl will not touch that
// script, so it must not fail the whole zone either.
func TestEndToEndForeignScriptIgnored(t *testing.T) {
	zoneID := int64(42)
	scripts := []script{
		{ID: 1, Name: "dnscontrol-cdn.example.com", ScriptType: scriptTypeDNS},
		{ID: 3, Name: "my-own-script", ScriptType: scriptTypeDNS},
	}
	codes := map[int64]string{1: "code1", 3: "code3"}
	var writes []string

	mux := http.NewServeMux()
	mux.HandleFunc("/dnszone/resolve", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(resolveZoneResponse{ID: zoneID})
	})
	mux.HandleFunc("/dnszone/42", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(getZoneResponse{
			ID: zoneID, Domain: "example.com", Nameserver1: "ns1.bunny.net", Nameserver2: "ns2.bunny.net",
			Records: []record{
				{ID: 7, Type: recordTypeScript, Name: "cdn", TTL: 300, LinkName: "1"},
				{ID: 8, Type: recordTypeScript, Name: "api", TTL: 300, LinkName: "3"},
			},
		})
	})
	mux.HandleFunc("/compute/script", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writes = append(writes, r.Method+" /compute/script")
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(script{ID: 2})
			return
		}
		_ = json.NewEncoder(w).Encode(listScriptsResponse{Items: scripts, TotalItems: int32(len(scripts))})
	})
	for _, id := range []int64{1, 3} {
		mux.HandleFunc(fmt.Sprintf("/compute/script/%d/code", id), func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet {
				writes = append(writes, fmt.Sprintf("%s /compute/script/%d/code", r.Method, id))
			}
			_ = json.NewEncoder(w).Encode(scriptCodeResponse{Code: codes[id]})
		})
		mux.HandleFunc(fmt.Sprintf("/compute/script/%d/publish", id), func(w http.ResponseWriter, r *http.Request) {
			writes = append(writes, fmt.Sprintf("%s /compute/script/%d/publish", r.Method, id))
			w.WriteHeader(http.StatusNoContent)
		})
	}
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	oldBaseURL := baseURL
	baseURL = server.URL
	t.Cleanup(func() { baseURL = oldBaseURL })

	dc := models.MustNewDomainConfig("example.com")
	dc.Unmanaged = []*models.UnmanagedConfig{{
		LabelPattern:  "api",
		RTypePattern:  "BUNNY_DNS_SCRIPT",
		TargetPattern: "*",
	}}

	b := &bunnydnsProvider{apiKey: "test"}
	recs, err := b.GetZoneRecords(dc)
	if err != nil {
		t.Fatalf("GetZoneRecords returned error for an ignored foreign script: %v", err)
	}
	if len(recs) != 2 {
		t.Fatalf("expected 2 records; got=%d", len(recs))
	}
	for _, rc := range recs {
		if rc.GetLabel() == "api" && rc.GetTargetField() != "code3" {
			t.Fatalf("expected the ignored script record to keep its code; got=%q", rc.GetTargetField())
		}
	}
	if len(writes) != 0 {
		t.Fatalf("reading records must not write scripts; writes=%v", writes)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestModifyRecordSmartRoutingType(t *testing.T) {
	originalClient := http.DefaultClient
	t.Cleanup(func() { http.DefaultClient = originalClient })

	tests := []struct {
		name   string
		typeID recordType
		route  smartRoutingType
		want   string
	}{
		{"disable A", recordTypeA, smartRoutingNone, "0"},
		{"disable AAAA", recordTypeAAAA, smartRoutingNone, "0"},
		{"latency A", recordTypeA, smartRoutingLatency, "1"},
		{"other record type", recordTypeCNAME, smartRoutingNone, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var body []byte
			http.DefaultClient = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				var err error
				body, err = io.ReadAll(req.Body)
				if err != nil {
					return nil, err
				}
				return &http.Response{StatusCode: http.StatusNoContent, Body: http.NoBody}, nil
			})}
			if err := (&bunnydnsProvider{}).modifyRecord(1, 2, &record{Type: tt.typeID, SmartRoutingType: tt.route}); err != nil {
				t.Fatal(err)
			}
			var fields map[string]json.RawMessage
			if err := json.Unmarshal(body, &fields); err != nil {
				t.Fatal(err)
			}
			if got := string(fields["SmartRoutingType"]); got != tt.want {
				t.Errorf("SmartRoutingType in %s = %q, want %q", body, got, tt.want)
			}
		})
	}
}

// newZoneTestServer returns an httptest server that mocks the Bunny DNS zone API for the zone
// example.com with ID 42. Resolving any other domain answers with resolveStatus.
// The returned map counts the requests per method and path.
func newZoneTestServer(t *testing.T, resolveStatus int) map[string]int {
	t.Helper()

	requests := map[string]int{}
	count := func(r *http.Request) { requests[r.Method+" "+r.URL.Path]++ }

	mux := http.NewServeMux()
	mux.HandleFunc("/dnszone/resolve", func(w http.ResponseWriter, r *http.Request) {
		count(r)
		if r.URL.Query().Get("domain") != "example.com" {
			w.WriteHeader(resolveStatus)
			return
		}
		_ = json.NewEncoder(w).Encode(resolveZoneResponse{ID: 42})
	})
	mux.HandleFunc("/dnszone/42", func(w http.ResponseWriter, r *http.Request) {
		count(r)
		_ = json.NewEncoder(w).Encode(getZoneResponse{
			ID: 42, Domain: "example.com", Nameserver1: "kiki.bunny.net", Nameserver2: "coco.bunny.net", HasDNSSEC: true,
			Records: []record{
				{ID: 7, Type: recordTypeA, Name: "www", Value: "192.0.2.1", TTL: 300},
			},
		})
	})
	mux.HandleFunc("/dnszone", func(w http.ResponseWriter, r *http.Request) {
		count(r)
		if r.Method != http.MethodPost {
			// A scoped API key limited to selected zones may not list all zones.
			w.WriteHeader(http.StatusForbidden)
			return
		}
		var req map[string]string
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("decode create zone request: %v", err)
			return
		}
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(zone{ID: 43, Domain: req["domain"], Nameserver1: "kiki.bunny.net", Nameserver2: "coco.bunny.net"})
	})

	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	oldBaseURL := baseURL
	baseURL = server.URL
	t.Cleanup(func() { baseURL = oldBaseURL })

	return requests
}

func TestFindZoneByDomain(t *testing.T) {
	requests := newZoneTestServer(t, http.StatusNotFound)
	b := &bunnydnsProvider{apiKey: "test"}

	for range 2 {
		zone, err := b.findZoneByDomain("example.com")
		if err != nil {
			t.Fatalf("findZoneByDomain returned error: %v", err)
		}
		if zone.ID != 42 || !zone.HasDNSSEC {
			t.Fatalf("expected zone 42 with DNSSEC enabled; got=%+v", zone)
		}
		if got := strings.Join(zone.Nameservers(), ","); got != "kiki.bunny.net,coco.bunny.net" {
			t.Fatalf("unexpected nameservers: %s", got)
		}
	}

	// The second lookup is served from the cache, and all zones are never listed.
	want := map[string]int{"GET /dnszone/resolve": 1, "GET /dnszone/42": 1}
	if fmt.Sprint(requests) != fmt.Sprint(want) {
		t.Fatalf("expected requests %v; got=%v", want, requests)
	}
}

func TestGetZoneRecordsReusesZoneLookup(t *testing.T) {
	requests := newZoneTestServer(t, http.StatusNotFound)
	b := &bunnydnsProvider{apiKey: "test"}
	dc := models.MustNewDomainConfig("example.com")

	if _, err := b.GetNameservers("example.com"); err != nil {
		t.Fatalf("GetNameservers returned error: %v", err)
	}

	// The first read uses the records that came with the zone lookup.
	recs, err := b.GetZoneRecords(dc)
	if err != nil {
		t.Fatalf("GetZoneRecords returned error: %v", err)
	}
	if len(recs) != 1 || recs[0].GetLabel() != "www" {
		t.Fatalf("expected the www record; got=%v", recs)
	}
	if requests["GET /dnszone/42"] != 1 {
		t.Fatalf("expected 1 zone request after the first read; got=%d", requests["GET /dnszone/42"])
	}

	// Later reads must fetch the records again, as they may have been changed in between.
	if _, err := b.GetZoneRecords(dc); err != nil {
		t.Fatalf("GetZoneRecords returned error: %v", err)
	}
	if requests["GET /dnszone/42"] != 2 {
		t.Fatalf("expected 2 zone requests after the second read; got=%d", requests["GET /dnszone/42"])
	}
	if requests["GET /dnszone/resolve"] != 1 {
		t.Fatalf("expected the zone to be resolved once; got=%d", requests["GET /dnszone/resolve"])
	}
}

func TestFindZoneByDomainNotFound(t *testing.T) {
	newZoneTestServer(t, http.StatusNotFound)
	b := &bunnydnsProvider{apiKey: "test"}

	_, err := b.findZoneByDomain("missing.example")
	if !errors.Is(err, errZoneNotFound) {
		t.Fatalf("expected errZoneNotFound; got=%v", err)
	}
	if want := `"missing.example" is not a zone in this BUNNY_DNS account`; err.Error() != want {
		t.Fatalf("expected error %q; got=%q", want, err.Error())
	}
}

func TestFindZoneByDomainForbidden(t *testing.T) {
	requests := newZoneTestServer(t, http.StatusForbidden)
	b := &bunnydnsProvider{apiKey: "test"}

	_, err := b.findZoneByDomain("other.example")
	if err == nil || errors.Is(err, errZoneNotFound) {
		t.Fatalf("expected an access error; got=%v", err)
	}
	for _, want := range []string{`"other.example"`, "DnsZone.Read", "DnsZone.Update"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("expected error to mention %s; got=%q", want, err.Error())
		}
	}

	// A zone the key has no access to must not be mistaken for a missing zone and created.
	if err := b.EnsureZoneExists(models.MustNewDomainConfig("other.example")); err == nil {
		t.Fatal("expected EnsureZoneExists to return the access error")
	}
	if requests["POST /dnszone"] != 0 {
		t.Fatalf("expected no zone to be created; got=%d create requests", requests["POST /dnszone"])
	}
}

func TestEnsureZoneExists(t *testing.T) {
	requests := newZoneTestServer(t, http.StatusNotFound)
	b := &bunnydnsProvider{apiKey: "test"}

	if err := b.EnsureZoneExists(models.MustNewDomainConfig("example.com")); err != nil {
		t.Fatalf("EnsureZoneExists returned error for an existing zone: %v", err)
	}
	if requests["POST /dnszone"] != 0 {
		t.Fatalf("expected an existing zone not to be created; got=%d create requests", requests["POST /dnszone"])
	}

	if err := b.EnsureZoneExists(models.MustNewDomainConfig("missing.example")); err != nil {
		t.Fatalf("EnsureZoneExists returned error for a missing zone: %v", err)
	}
	if requests["POST /dnszone"] != 1 {
		t.Fatalf("expected the missing zone to be created; got=%d create requests", requests["POST /dnszone"])
	}

	// The created zone is cached, so it is not resolved again.
	zone, err := b.findZoneByDomain("missing.example")
	if err != nil {
		t.Fatalf("findZoneByDomain returned error for the created zone: %v", err)
	}
	if zone.ID != 43 {
		t.Fatalf("expected the created zone 43; got=%d", zone.ID)
	}
	if requests["GET /dnszone/resolve"] != 2 {
		t.Fatalf("expected 2 resolve requests; got=%d", requests["GET /dnszone/resolve"])
	}
}
