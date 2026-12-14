// Command integrationprofiles validates integration profile credential keys against
// provider CredFields and generates the workflow's environment variable lists.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/DNSControl/dnscontrol/v5/pkg/providers"
	_ "github.com/DNSControl/dnscontrol/v5/pkg/providers/_all"
)

const (
	profilesPath = "integrationTest/profiles.json"
	workflowPath = ".github/workflows/pr_integration_tests.yml"
	domainStart  = "      # BEGIN GENERATED PROVIDER DOMAINS\n"
	domainEnd    = "      # END GENERATED PROVIDER DOMAINS\n"
	secretStart  = "      # BEGIN GENERATED PROVIDER CREDENTIALS\n"
	secretEnd    = "      # END GENERATED PROVIDER CREDENTIALS\n"
)

var envName = regexp.MustCompile(`^[A-Z][A-Z0-9_]*$`)

func main() {
	check := flag.Bool("check", false, "verify generated files are current")
	add := flag.String("add", "", "add an integration profile for a registered provider")
	flag.Parse()
	if err := run(*check, *add); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(check bool, add string) error {
	profileBytes, err := os.ReadFile(profilesPath)
	if err != nil {
		return err
	}
	var profiles map[string]map[string]string
	if err := json.Unmarshal(profileBytes, &profiles); err != nil {
		return fmt.Errorf("%s: %w", profilesPath, err)
	}
	if add != "" {
		if check {
			return errors.New("-add and -check cannot be combined")
		}
		if _, exists := profiles[add]; exists {
			return fmt.Errorf("profile %q already exists", add)
		}
		def, ok := providers.GetDefinition(add)
		if !ok || def.TypeName != add {
			return fmt.Errorf("%q is not a registered provider name", add)
		}
		profiles[add] = newProfile(def)
		profileBytes, err = json.MarshalIndent(profiles, "", "  ")
		if err != nil {
			return err
		}
		profileBytes = append(profileBytes, '\n')
	}
	if err := validateProfiles(profiles); err != nil {
		return err
	}
	workflow, err := os.ReadFile(workflowPath)
	if err != nil {
		return err
	}
	updated, err := generateWorkflow(string(workflow), profiles)
	if err != nil {
		return err
	}
	if check {
		if updated != string(workflow) {
			return fmt.Errorf("%s is stale; run go generate ./", workflowPath)
		}
		return nil
	}
	if add != "" {
		if err := os.WriteFile(profilesPath, profileBytes, 0o644); err != nil {
			return err
		}
	}
	return os.WriteFile(workflowPath, []byte(updated), 0o644)
}

func newProfile(def *providers.Definition) map[string]string {
	p := map[string]string{"TYPE": def.TypeName, "domain": "$" + def.TypeName + "_DOMAIN"}
	for _, field := range def.CredFields {
		if field.Internal {
			continue
		}
		p[field.Key] = "$" + def.TypeName + "_" + toEnvSuffix(field.Key)
	}
	return p
}

func validateProfiles(profiles map[string]map[string]string) error {
	for name, profile := range profiles {
		def, ok := providers.GetDefinition(profile["TYPE"])
		if !ok {
			return fmt.Errorf("profile %q has unknown TYPE %q", name, profile["TYPE"])
		}
		if profile["domain"] == "" {
			return fmt.Errorf("profile %q has no domain", name)
		}
		fields := make(map[string]bool, len(def.CredFields))
		for _, field := range def.CredFields {
			if !field.Internal {
				fields[field.Key] = true
			}
		}
		for key, value := range profile {
			if key != "TYPE" && key != "domain" && !fields[key] {
				return fmt.Errorf("profile %q uses %q, which is absent from %s CredFields", name, key, def.TypeName)
			}
			if strings.HasPrefix(value, "$") && !envName.MatchString(value[1:]) {
				return fmt.Errorf("profile %q has invalid environment reference %q", name, value)
			}
		}
	}
	return nil
}

func generateWorkflow(workflow string, profiles map[string]map[string]string) (string, error) {
	workflow = stripOrReplace(workflow, domainStart, domainEnd,
		"      # PROVIDER DOMAIN LIST\n", "      # PROVIDER SECRET LIST\n")
	workflow = stripOrReplace(workflow, secretStart, secretEnd,
		"      # PROVIDER SECRET LIST\n", "    concurrency:\n")
	if !strings.Contains(workflow, domainStart) || !strings.Contains(workflow, secretStart) {
		return "", errors.New("workflow provider-list markers are missing")
	}
	domains := map[string]bool{}
	credentials := map[string]bool{}
	for _, p := range profiles {
		for key, value := range p {
			if !strings.HasPrefix(value, "$") {
				continue
			}
			name := value[1:]
			if key == "domain" {
				domains[name] = true
				continue
			}
			def, _ := providers.GetDefinition(p["TYPE"])
			public := false
			for _, f := range def.CredFields {
				if f.Key == key {
					public = f.IntegrationPublic
					break
				}
			}
			if previous, ok := credentials[name]; ok && previous != public {
				return "", fmt.Errorf("environment variable %s is both public and secret", name)
			}
			credentials[name] = public
		}
	}
	var domainLines strings.Builder
	domainLines.WriteString(domainStart)
	domainLines.WriteString("      # Domains are GitHub Actions variables.\n")
	for _, name := range sortedKeys(domains) {
		fmt.Fprintf(&domainLines, "      %s: ${{ vars.%s }}\n", name, name)
	}
	domainLines.WriteString(domainEnd)
	workflow = replaceBlock(workflow, domainStart, domainEnd, domainLines.String())
	var credentialLines strings.Builder
	credentialLines.WriteString(secretStart)
	credentialLines.WriteString("      # Credentials use secrets unless CredFields marks them public.\n")
	for _, name := range sortedKeys(credentials) {
		context := "secrets"
		if credentials[name] {
			context = "vars"
		}
		fmt.Fprintf(&credentialLines, "      %s: ${{ %s.%s }}\n", name, context, name)
	}
	credentialLines.WriteString(secretEnd)
	return replaceBlock(workflow, secretStart, secretEnd, credentialLines.String()), nil
}

func stripOrReplace(s, start, end, legacyStart, legacyEnd string) string {
	if strings.Contains(s, start) {
		return s
	}
	i := strings.Index(s, legacyStart)
	j := strings.Index(s, legacyEnd)
	if i < 0 || j <= i {
		return s
	}
	return s[:i] + start + end + s[j:]
}

func replaceBlock(s, start, end, replacement string) string {
	i := strings.Index(s, start)
	j := strings.Index(s, end)
	return s[:i] + replacement + s[j+len(end):]
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

func toEnvSuffix(key string) string {
	var b strings.Builder
	lastUnderscore := false
	runes := []rune(key)
	for i, r := range runes {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if i > 0 && unicode.IsUpper(r) && !lastUnderscore &&
				(unicode.IsLower(runes[i-1]) || unicode.IsDigit(runes[i-1]) ||
					(i+1 < len(runes) && unicode.IsUpper(runes[i-1]) && unicode.IsLower(runes[i+1]))) {
				b.WriteByte('_')
			}
			b.WriteRune(unicode.ToUpper(r))
			lastUnderscore = false
		} else if !lastUnderscore {
			b.WriteByte('_')
			lastUnderscore = true
		}
	}
	return strings.Trim(b.String(), "_")
}
