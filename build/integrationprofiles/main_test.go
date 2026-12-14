package main

import (
	"strings"
	"testing"

	"github.com/DNSControl/dnscontrol/v5/pkg/providers"
)

func TestNewProfileIncludesHiddenButNotInternal(t *testing.T) {
	def := &providers.Definition{TypeName: "EXAMPLE", CredFields: []providers.CredsField{
		{Key: "_authMethod", Internal: true},
		{Key: "apiToken", HideFromInit: true},
	}}
	got := newProfile(def)
	if got["apiToken"] != "$EXAMPLE_API_TOKEN" || got["domain"] != "$EXAMPLE_DOMAIN" {
		t.Fatalf("profile = %v", got)
	}
	if _, found := got["_authMethod"]; found {
		t.Fatal("internal selector appeared in the profile")
	}
}

func TestValidateProfilesUsesCredFields(t *testing.T) {
	profiles := map[string]map[string]string{
		"AXFRDDNS": {
			"TYPE": "AXFRDDNS", "domain": "$AXFRDDNS_DOMAIN",
			"master": "$AXFRDDNS_MASTER", // Hidden from init, but a real credential key.
		},
	}
	if err := validateProfiles(profiles); err != nil {
		t.Fatal(err)
	}
	profiles["AXFRDDNS"]["unknown"] = "$AXFRDDNS_UNKNOWN"
	if err := validateProfiles(profiles); err == nil || !strings.Contains(err.Error(), "absent from AXFRDDNS CredFields") {
		t.Fatalf("unknown key error = %v", err)
	}
}

func TestGenerateWorkflowUsesProfileReferences(t *testing.T) {
	workflow := profilesStart + profilesEnd + domainStart + domainEnd + secretStart + secretEnd
	profiles := map[string]map[string]string{
		"CLOUDPRESS": {
			"TYPE": "CLOUDPRESS", "domain": "$CLOUDPRESS_DOMAIN",
			"base_url": "$CLOUDPRESS_BASE_URL", "api_token": "$CLOUDPRESS_API_TOKEN",
		},
		"UNIFI": {
			"TYPE": "UNIFI", "domain": "$UNIFI_DOMAIN", "api_key": "$UNIFI_API_KEY",
		},
	}
	got, err := generateWorkflow(workflow, profiles)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"CLOUDPRESS_DOMAIN: ${{ vars.CLOUDPRESS_DOMAIN }}",
		"CLOUDPRESS_BASE_URL: ${{ secrets.CLOUDPRESS_BASE_URL }}",
		"CLOUDPRESS_API_TOKEN: ${{ secrets.CLOUDPRESS_API_TOKEN }}",
		"GHA_PROFILES: '[\"CLOUDPRESS\"]'",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("workflow lacks %q", want)
		}
	}
	if strings.Contains(got, "UNIFI_DOMAIN") || strings.Contains(got, "UNIFI_API_KEY") {
		t.Fatal("UnableToGHA provider appeared in workflow")
	}
	if strings.Contains(got, "CLOUDPRESS_DOMAIN: ${{ vars.CLOUDPRESS_DOMAIN }}\n      #\n") {
		t.Fatal("domain list contains a separator comment")
	}
	if again, err := generateWorkflow(got, profiles); err != nil || again != got {
		t.Errorf("generation is not stable: error = %v", err)
	}
}

func TestToEnvSuffix(t *testing.T) {
	for input, want := range map[string]string{
		"api-key": "API_KEY", "KeyId": "KEY_ID", "ClientID": "CLIENT_ID",
		"api_token": "API_TOKEN",
	} {
		if got := toEnvSuffix(input); got != want {
			t.Errorf("toEnvSuffix(%q) = %q, want %q", input, got, want)
		}
	}
}
