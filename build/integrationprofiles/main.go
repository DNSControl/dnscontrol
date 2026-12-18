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
	"gopkg.in/yaml.v3"
)

const (
	profilesPath  = "integrationTest/profiles.json"
	workflowPath  = ".github/workflows/pr_integration_tests.yml"
	domainStart   = "      # BEGIN GENERATED PROVIDER DOMAINS\n"
	domainEnd     = "      # END GENERATED PROVIDER DOMAINS\n"
	secretStart   = "      # BEGIN GENERATED PROVIDER CREDENTIALS\n"
	secretEnd     = "      # END GENERATED PROVIDER CREDENTIALS\n"
	profilesStart = "          # BEGIN GENERATED GHA PROFILES\n"
	profilesEnd   = "          # END GENERATED GHA PROFILES\n"
)

var envName = regexp.MustCompile(`^[A-Z][A-Z0-9_]*$`)

// defaultDomains gives a fallback for domain variables that must always be
// set, even when vars.* is empty (as it is for pull requests from forks).
// BIND needs no credentials, so it is tested on every PR.
var defaultDomains = map[string]string{
	"BIND_DOMAIN": "example.com",
}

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
		if !envName.MatchString(name) {
			return fmt.Errorf("invalid profile name %q: use only A-Z, 0-9, and _, starting with a letter", name)
		}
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
	if err := validateProfiles(profiles); err != nil {
		return "", err
	}
	workflow = stripOrReplace(workflow, domainStart, domainEnd,
		"      # PROVIDER DOMAIN LIST\n", "      # PROVIDER SECRET LIST\n")
	workflow = stripOrReplace(workflow, secretStart, secretEnd,
		"      # PROVIDER SECRET LIST\n", "    concurrency:\n")
	if !strings.Contains(workflow, domainStart) || !strings.Contains(workflow, secretStart) || !strings.Contains(workflow, profilesStart) {
		return "", errors.New("workflow provider-list markers are missing")
	}
	eligible := eligibleProfiles(profiles)
	listJSON, err := json.Marshal(eligible)
	if err != nil {
		return "", err
	}
	profileYAML, err := yaml.Marshal(map[string]string{"GHA_PROFILES": string(listJSON)})
	if err != nil {
		return "", err
	}
	var profileLines strings.Builder
	profileLines.WriteString(profilesStart)
	for line := range strings.SplitSeq(strings.TrimSuffix(string(profileYAML), "\n"), "\n") {
		profileLines.WriteString("          ")
		profileLines.WriteString(line)
		profileLines.WriteByte('\n')
	}
	profileLines.WriteString(profilesEnd)
	workflow = replaceBlock(workflow, profilesStart, profilesEnd, profileLines.String())
	var domainLines strings.Builder
	domainLines.WriteString(domainStart)
	domainLines.WriteString("      # Domains are GitHub Actions variables.\n")
	seenDomains := map[string]bool{}
	for _, profileName := range eligible {
		value := profiles[profileName]["domain"]
		if !strings.HasPrefix(value, "$") || seenDomains[value] {
			continue
		}
		seenDomains[value] = true
		name := value[1:]
		if def, ok := defaultDomains[name]; ok {
			fmt.Fprintf(&domainLines, "      %s: ${{ vars.%s || '%s' }}\n", name, name, def)
		} else {
			fmt.Fprintf(&domainLines, "      %s: ${{ vars.%s }}\n", name, name)
		}
	}
	domainLines.WriteString(domainEnd)
	workflow = replaceBlock(workflow, domainStart, domainEnd, domainLines.String())
	var credentialLines strings.Builder
	credentialLines.WriteString(secretStart)
	credentialLines.WriteString("      # Provider parameters are GitHub Actions secrets.\n")
	seenCredentials := map[string]bool{}
	for _, profileName := range eligible {
		p := profiles[profileName]
		var names []string
		for key, value := range p {
			if key == "TYPE" || key == "domain" || !strings.HasPrefix(value, "$") || seenCredentials[value] {
				continue
			}
			seenCredentials[value] = true
			names = append(names, value[1:])
		}
		slices.Sort(names)
		for _, name := range names {
			fmt.Fprintf(&credentialLines, "      %s: ${{ secrets.%s }}\n", name, name)
		}
		if len(names) > 0 {
			credentialLines.WriteString("      #\n")
		}
	}
	credentialLines.WriteString(secretEnd)
	return replaceBlock(workflow, secretStart, secretEnd, credentialLines.String()), nil
}

func eligibleProfiles(profiles map[string]map[string]string) []string {
	var eligible []string
	for _, name := range sortedKeys(profiles) {
		def, ok := providers.GetDefinition(profiles[name]["TYPE"])
		if ok && !def.UnableToGHA {
			eligible = append(eligible, name)
		}
	}
	return eligible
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
