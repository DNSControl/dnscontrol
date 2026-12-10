package main

// Functions for integration_test.go

import (
	"errors"
	"flag"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	dnsv2 "codeberg.org/miekg/dns"
	"github.com/DNSControl/dnscontrol/v5/models"
	"github.com/DNSControl/dnscontrol/v5/pkg/domaintags"
	"github.com/DNSControl/dnscontrol/v5/pkg/nameservers"
	"github.com/DNSControl/dnscontrol/v5/pkg/nameutil"
	"github.com/DNSControl/dnscontrol/v5/pkg/privatetypes"
	"github.com/DNSControl/dnscontrol/v5/pkg/providers"
	"github.com/DNSControl/dnscontrol/v5/pkg/zonerecs"
)

var (
	startIdx     = flag.Int("start", -1, "Test number to begin with")
	endIdx       = flag.Int("end", -1, "Test index to stop after")
	verbose      = flag.Bool("verbose", false, "Print corrections as you run them")
	printElapsed = flag.Bool("elapsed", false, "Print elapsed time for each testgroup")
	budget       = flag.Duration("budget", 0, "Stop starting new testgroups once this much time has elapsed (e.g. 4m30s). 0 means no limit. The testgroup running when the budget expires is allowed to finish.")
)

// Global variable to hold the current DomainConfig for use in NewRecordConfig calls.
// This is an ugly, ugly, hack. We have to find something better.
var globalDC *models.DomainConfig

// Global variable to hold the current DomainConfig     for use in FromRaw calls.
var globalDCN *domaintags.DomainNameVarieties

var globalCfg map[string]string

// Default TTL used in integration tests.
var defaultTTL = uint32(300)

// recOpt is an optional modifier for tr(), such as withTTL() or withMeta().
type recOpt func(*models.RecordConfig)

// Helper function to create a test RecordConfig fixture.
// Optional modifiers are applied in order:
//
//	tr("lab", "A", "10.0.1.1", withTTL(123), withMeta("k1", "v1", "k2", "v2"))
func tr(label string, rtype any, zoneline string, opts ...recOpt) *models.RecordConfig {
	r, err := globalDC.NewRecordConfigParse(label, defaultTTL, rtype, zoneline)
	panicOnErr(err)

	for _, opt := range opts {
		opt(r)
	}
	return r
}

// withTTL sets the TTL of a tr() record.
func withTTL(t uint32) recOpt {
	return func(r *models.RecordConfig) {
		r.TTL = t
	}
}

// withMeta adds key/value pairs to a tr() record. Existing metadata is kept
// unless a key is repeated.
func withMeta(kv ...string) recOpt {
	if len(kv)%2 != 0 {
		panic(fmt.Sprintf("withMeta: expected key/value pairs, got an odd number of arguments: %q", kv))
	}
	return func(r *models.RecordConfig) {
		if r.Metadata == nil {
			r.Metadata = map[string]string{}
		}
		for i := 0; i < len(kv); i += 2 {
			r.Metadata[kv[i]] = kv[i+1]
		}
	}
}

// Helper functions to perform substitutions

func fillTemplate(s string) string {
	return strings.Replace(s, "**current-domain**", globalDC.Name, 1)
}

func getDomainConfigWithNameservers(t *testing.T, prv providers.DNSServiceProvider, domainName string) *models.DomainConfig {
	dc := models.MustNewDomainConfig(domainName)
	dc.PostProcess()

	// fix up nameservers
	ns, err := prv.GetNameservers(domainName)
	if err != nil {
		t.Fatal("Failed getting nameservers", err)
	}
	dc.Nameservers = ns
	nameservers.AddNSRecords(dc)
	return dc
}

// testPermitted returns nil if the test is permitted, otherwise an
// error explaining why it is not.
func testPermitted(p string, f TestGroup) error {
	// not() and only() can't be mixed.
	if len(f.only) != 0 && len(f.not) != 0 {
		return errors.New("invalid filter: can't mix not() and only()")
	}
	// TODO(tlim): Have a separate validation pass so that such mistakes
	// are more visible?

	// If there are any trueflags, make sure they are all true.
	for _, c := range f.trueflags {
		if !c {
			return fmt.Errorf("excluded by alltrue(%v)", f.trueflags)
		}
	}

	// Every record type used in the group must be supported by the provider.
	// The whole group is skipped, since skipping individual steps would leave
	// the zone in an unexpected state for the steps that follow.
	for _, tst := range f.tests {
		for _, r := range tst.Records {
			if r.TypeNum == 0 {
				panic(fmt.Sprintf("testgroup %q: record %q of type %q has no TypeNum", f.Desc, r.GetLabel(), r.Type))
			}
			if !providers.RecordTypeSupported(*providerFlag, r.TypeNum, r.GetLabel()) {
				return fmt.Errorf("provider does not support %s", r.Type)
			}
		}
	}

	// If there are any "only" items, you must be one of them.
	if len(f.only) != 0 {
		if slices.Contains(f.only, p) {
			return nil
		}
		return errors.New("disabled by only")
	}

	// If there are any "not" items, you must NOT be one of them.
	if len(f.not) != 0 {
		for _, provider := range f.not {
			if p == provider {
				return fmt.Errorf("excluded by not(\"%s\")", provider)
			}
		}
		return nil
	}

	return nil
}

// makeChanges runs one set of DNS record tests. Returns true on success.
func makeChanges(t *testing.T, prv providers.DNSServiceProvider, dc *models.DomainConfig, tst *TestCase, desc string, expectChanges bool, origConfig map[string]string, domainMeta map[string]string) bool {

	return t.Run(desc+":"+tst.Desc, func(t *testing.T) {
		dom, _ := dc.Copy()

		// Apply domain-level metadata if provided (e.g., for Cloudflare comments/tags management)
		if domainMeta != nil {
			if dom.Metadata == nil {
				dom.Metadata = make(map[string]string)
			}
			maps.Copy(dom.Metadata, domainMeta)
		}

		// testRecords holds only the records this test case contributes. dom
		// additionally contains the zone's delegation NS records, which
		// getDomainConfigWithNameservers() synthesized via
		// nameservers.AddNSRecords(). Those must not be audited: in production
		// AuditRecords() runs in pkg/normalize on the user's records, long
		// before generateDelegationCorrections() synthesizes the apex NS
		// records. Auditing them here makes a provider that rejects apex NS
		// records (or NS records generally) skip every test in the suite.
		testRecords := make(models.Records, 0, len(tst.Records))
		for _, r := range tst.Records {
			rc := models.RecordConfig(*r)

			replaceIntegrationTargetTokens(&rc, origConfig["SubscriptionID"], origConfig["ResourceGroup"])

			dom.Records = append(dom.Records, &rc)
			testRecords = append(testRecords, &rc)
		}
		dom.Unmanaged = tst.Unmanaged
		dom.UnmanagedUnsafe = tst.UnmanagedUnsafe
		// Bind will refuse a DDNS update when the resulting zone
		// contains a NS record without an associated address
		// records (A or AAAA). In order to run the integration tests
		// against bind, the initial zone contains the following records:
		// - `@ NS dummy-ns.example.com`
		// - `dummy-ns A 9.8.7.6`
		// We 'hardcode' an ignore rule for the `A` record.
		dom.Unmanaged = append(dom.Unmanaged, &models.UnmanagedConfig{
			LabelPattern:  "dummy-ns",
			RTypePattern:  "A",
			TargetPattern: "",
		})
		dom2, _ := dom.Copy()

		// testRecords shares its pointers with dom.Records, so the records
		// audited here are the same objects this test will push.
		if err := providers.AuditRecords(*providerFlag, testRecords); err != nil {
			t.Skipf("***SKIPPED(PROVIDER DOES NOT SUPPORT '%s' ::%q)", err, desc)
			return
		}

		//fmt.Printf("DEBUG: Running test %q: Names %q %q %q\n", desc, dom.Name, dom.NameRaw, dom.NameUnicode)

		// get and run corrections for first time

		_, corrections, actualChangeCount, err := zonerecs.CorrectZoneRecords(prv, dom)
		if err != nil {
			t.Fatal(fmt.Errorf("runTests: CZR %w", err))
		}
		if tst.Changeless {
			if actualChangeCount != 0 {
				t.Logf("Expected 0 corrections on FIRST run, but found %d.", actualChangeCount)
				for i, c := range corrections {
					t.Logf("UNEXPECTED #%d: %s", i, c.Msg)
				}
				t.FailNow()
			}
		} else if (len(corrections) == 0 && expectChanges) && (tst.Desc != "Empty") && !tst.ChangesOptional {
			t.Fatalf("Expected changes, but got none")
		}
		for _, c := range corrections {
			if *verbose {
				t.Log("\n" + c.Msg)
			}
			if c.F != nil { // F == nil if there is just a msg, no action.
				err = c.F()
				if err != nil {
					t.Fatal(err)
				}
			}
		}

		// If we just emptied out the zone, no need for a second pass.
		if len(tst.Records) == 0 {
			return
		}

		// run a second time and expect zero corrections

		_, corrections, actualChangeCount, err = zonerecs.CorrectZoneRecords(prv, dom2)
		if err != nil {
			t.Fatal(err)
		}
		if actualChangeCount != 0 {
			t.Logf("Expected 0 corrections on second run, but found %d.", actualChangeCount)
			for i, c := range corrections {
				t.Logf("UNEXPECTED #%d: %s", i, c.Msg)
			}
			t.FailNow()
		}
	})
}

func replaceIntegrationTargetTokens(rc *models.RecordConfig, subscriptionID, resourceGroup string) {
	if rc.Type != "AZURE_ALIAS" {
		return
	}

	originalTarget := rc.AsAZUREALIAS().Target
	target := strings.NewReplacer(
		"**subscription-id**", subscriptionID,
		"**resource-group**", strings.ToLower(resourceGroup),
	).Replace(originalTarget)
	if target == originalTarget {
		return
	}

	if rc.Type == "AZURE_ALIAS" {
		rd := rc.AsAZUREALIAS()
		rd.Target = target
		rc.SetRDATA(rd)
		return
	}

	rc.ClearRDATA()
}

func runTests(t *testing.T, prv providers.DNSServiceProvider, domainName string, origConfig map[string]string) {
	runStart := time.Now()
	dc := getDomainConfigWithNameservers(t, prv, domainName)
	globalDC = dc
	globalCfg = origConfig

	testGroups := makeTests()

	firstGroup := *startIdx
	if firstGroup == -1 {
		firstGroup = 0
	}
	lastGroup := *endIdx
	if lastGroup == -1 {
		lastGroup = len(testGroups)
	}

	curGroup := -1
	for gIdx, group := range testGroups {
		// Abide by -start -end flags
		curGroup++
		if curGroup < firstGroup || curGroup > lastGroup {
			continue
		}

		// Abide by -budget: once the time budget is spent, don't start any
		// more testgroups. Report each one as skipped so the log shows where
		// the run stopped.
		if *budget > 0 && time.Since(runStart) >= *budget {
			t.Run(fmt.Sprintf("%02d:%s ***SKIPPED(budget %v exhausted)***:Empty", gIdx, group.Desc, *budget), func(t *testing.T) {
				t.SkipNow()
			})
			continue
		}

		// Abide by filter
		// fmt.Printf("DEBUG testPermitted: prov=%q profile=%q\n", *providerFlag, *profileFlag)
		if err := testPermitted(*profileFlag, *group); err != nil {
			t.Run(fmt.Sprintf("%02d:%s ***SKIPPED(%v)***:Empty", gIdx, group.Desc, err), func(t *testing.T) {
				t.SkipNow()
			})
			continue
		}

		// Start the testgroup with a clean slate.
		makeChanges(t, prv, dc, tc("Empty"), "Clean Slate", false, nil, nil)

		// Run the tests.
		start := time.Now()

		for _, tst := range group.tests {
			// TODO(tlim): This is the old version. It skipped the remaining tc() statements if one failed.
			// The new code continues to test the remaining tc() statements.  Keeping this as a comment
			// in case we ever want to do something similar.
			// https://github.com/DNSControl/dnscontrol/pull/2252#issuecomment-1492204409
			//      makeChanges(t, prv, dc, tst, fmt.Sprintf("%02d:%s", gIdx, group.Desc), true, origConfig)
			//      if t.Failed() {
			//        break
			//      }
			if ok := makeChanges(t, prv, dc, tst, fmt.Sprintf("%02d:%s", gIdx, group.Desc), true, origConfig, group.domainMeta); !ok {
				break
			}
		}

		elapsed := time.Since(start)
		if *printElapsed {
			fmt.Printf("ELAPSED %02d %7.2f %q\n", gIdx, elapsed.Seconds(), group.Desc)
		}
	}
}

type TestGroup struct {
	Desc       string
	only       []string
	not        []string
	trueflags  []bool
	domainMeta map[string]string
	tests      []*TestCase
}

type TestCase struct {
	Desc            string
	Records         models.Records
	Unmanaged       []*models.UnmanagedConfig
	UnmanagedUnsafe bool // DISABLE_IGNORE_SAFETY_CHECK
	Changeless      bool // set to true if any changes would be an error
	ChangesOptional bool // set to true if either changes or no changes are acceptable
}

// ExpectNoChanges indicates that no changes is not an error, it is a requirement.
func (tc *TestCase) ExpectNoChanges() *TestCase {
	tc.Changeless = true
	return tc
}

// AllowNoChanges indicates that an already-converged first run is acceptable.
func (tc *TestCase) AllowNoChanges() *TestCase {
	tc.ChangesOptional = true
	return tc
}

// UnsafeIgnore is the equivalent of DISABLE_IGNORE_SAFETY_CHECK.
func (tc *TestCase) UnsafeIgnore() *TestCase {
	tc.UnmanagedUnsafe = true
	return tc
}

func SetLabel(r *models.RecordConfig, label, domain string) {
	r.Name = label
	r.NameFQDN = nameutil.ToFqdnWithDot(label, "**current-domain**.")
}

func cfSingleRedirectEnabled() bool {
	return (*enableCFRedirectMode)
}

// Keep the typed constructor until the zone parser unescapes quotes in the
// when/then expressions instead of retaining the escape backslashes.
func cfSingleRedirect(name string, code any, when, then string) *models.RecordConfig {
	r, err := globalDC.NewRecordConfig("@", 1, privatetypes.TypeCLOUDFLAREAPISINGLEREDIRECT, name, code, when, then)
	panicOnErr(err)
	return r
}

// Keep the typed constructor: the code is JavaScript, which would need RFC1035
// quoting at every call site to survive tr's zone parser.
func bunnyScriptCode(name, code string, ttl uint32) *models.RecordConfig {
	r, err := globalDC.NewRecordConfig(name, ttl, privatetypes.TypeBUNNYDNSSCRIPT, code)
	panicOnErr(err)
	return r
}

// Keep the typed constructor until the zone parser returns empty RDATA instead
// of nil for MIKROTIK_NXDOMAIN.
func mikrotikNxdomain(name string) *models.RecordConfig {
	r, err := globalDC.NewRecordConfig(name, defaultTTL, privatetypes.TypeMIKROTIKNXDOMAIN)
	panicOnErr(err)
	return r
}

// cname converts Unicode targets to punycode; tr's zone parser does not.
func cname(name, target string) *models.RecordConfig {
	target = fillTemplate(target)
	r, err := globalDC.NewRecordConfig(name, defaultTTL, dnsv2.TypeCNAME, target)
	panicOnErr(err)
	return r
}

// Keep relative-target coverage until ALIAS's zone parser resolves targets
// against the domain's origin, as the typed constructor does.
func alias(name, target string) *models.RecordConfig {
	target = fillTemplate(target)
	r, err := globalDC.NewRecordConfig(name, defaultTTL, privatetypes.TypeALIAS, target)
	panicOnErr(err)
	return r
}

func ignoreName(labelSpec string) *models.RecordConfig {
	return ignore(labelSpec, "*", "*")
}

func ignoreTarget(targetSpec string, typeSpec string) *models.RecordConfig {
	return ignore("*", typeSpec, targetSpec)
}

func ignore(labelSpec string, typeSpec string, targetSpec string) *models.RecordConfig {
	// There is no "ignore" record.  IGNORE is a macro in helpers.js that records info
	// into the DomainConfig.  Since we want to be able to test it, we stash the info
	// in Metadata then later we pluck it out and put it on the domain in test.
	r := &models.RecordConfig{Type: "IGNORE", Metadata: map[string]string{}}

	// We stash the *Spec values in Metadata temporarily. Later in tc() we
	// pluck them out and install them in the DomainConfig.
	r.Metadata["ignore_LabelPattern"] = labelSpec
	r.Metadata["ignore_RTypePattern"] = typeSpec
	r.Metadata["ignore_TargetPattern"] = targetSpec
	return r
}

func manyA(namePattern, target string, n int) models.Records {
	recs := models.Records{}
	for i := range n {
		recs = append(recs, tr(fmt.Sprintf(namePattern, i), dnsv2.TypeA, target))
	}
	return recs
}

func testgroup(desc string, items ...any) *TestGroup {
	group := &TestGroup{Desc: desc}
	for _, item := range items {
		switch v := item.(type) {
		case notFilter:
			if len(group.tests) != 0 {
				fmt.Printf("ERROR: not() must be before all tc(): %v\n", desc)
				os.Exit(1)
			}
			group.not = append(group.not, v.names...)
		case onlyFilter:
			if len(group.tests) != 0 {
				fmt.Printf("ERROR: only() must be before all tc(): %v\n", desc)
				os.Exit(1)
			}
			group.only = append(group.only, v.names...)
		case alltrueFilter:
			if len(group.tests) != 0 {
				fmt.Printf("ERROR: alltrue() must be before all tc(): %v\n", desc)
				os.Exit(1)
			}
			group.trueflags = append(group.trueflags, v.flags...)
		case domainMetaFilter:
			if len(group.tests) != 0 {
				fmt.Printf("ERROR: domainMeta() must be before all tc(): %v\n", desc)
				os.Exit(1)
			}
			if group.domainMeta == nil {
				group.domainMeta = make(map[string]string)
			}
			maps.Copy(group.domainMeta, v.meta)
		case *TestCase:
			group.tests = append(group.tests, v)
		default:
			fmt.Printf("I don't know about type %T (%v)\n", v, v)
		}
	}
	return group
}

func tc(desc string, recs ...*models.RecordConfig) *TestCase {
	var records models.Records
	var unmanagedItems []*models.UnmanagedConfig
	for _, r := range recs {
		if r == nil {
			continue
		}
		switch r.Type {
		case "IGNORE":
			unmanagedItems = append(unmanagedItems, &models.UnmanagedConfig{
				LabelPattern:  r.Metadata["ignore_LabelPattern"],
				RTypePattern:  r.Metadata["ignore_RTypePattern"],
				TargetPattern: r.Metadata["ignore_TargetPattern"],
			})
			continue
		default:
			records = append(records, r)
		}
	}
	return &TestCase{
		Desc:      desc,
		Records:   records,
		Unmanaged: unmanagedItems,
	}
}

func tcEmptyZone() *TestCase {
	return tc("Empty")
}

type notFilter struct {
	names []string
}

func not(n ...string) notFilter {
	return notFilter{names: n}
}

type onlyFilter struct {
	names []string
}

func only(n ...string) onlyFilter {
	return onlyFilter{names: n}
}

type alltrueFilter struct {
	flags []bool
}

func alltrue(f ...bool) alltrueFilter {
	return alltrueFilter{flags: f}
}

type domainMetaFilter struct {
	meta map[string]string
}

func domainMeta(m map[string]string) domainMetaFilter {
	return domainMetaFilter{meta: m}
}
