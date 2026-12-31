package main

// Data-driven tests that exercize the DNS Provider APIs.

import (
	"strings"
	"testing"

	dnsv2 "codeberg.org/miekg/dns"
	"github.com/DNSControl/dnscontrol/v5/models"
	_ "github.com/DNSControl/dnscontrol/v5/pkg/providers/_all"
	"github.com/DNSControl/dnscontrol/v5/pkg/txtutil"
)

func TestDNSProviders(t *testing.T) {
	provider, domain, cfg := getProvider(t)
	if provider == nil {
		return
	}
	if domain == "" {
		t.Fatal("NO DOMAIN SET!  Exiting!")
	}

	t.Run(domain, func(t *testing.T) {
		runTests(t, provider, domain, cfg)
	})
}

func TestMakeTests(t *testing.T) {
	dc, err := models.NewDomainConfig("example.com")
	if err != nil {
		t.FailNow()
	}
	globalDC = dc
	globalDCN = dc.DomainNameVarieties()
	globalCfg = map[string]string{}

	_ = makeTests()
}

func makeTests() []*TestGroup {
	sha256hash := strings.Repeat("0123456789abcdef", 4)
	sha512hash := strings.Repeat("0123456789abcdef", 8)
	reversedSha512 := strings.Repeat("fedcba9876543210", 8)

	// Each group of tests begins with testgroup("Title").
	// The system will remove any records so that the tests
	// begin with a clean slate (i.e. no records).

	// Filters:

	// Groups containing unsupported record types are skipped automatically.
	// Only apply to ROUTE53 + GANDI_V5:
	//      only("ROUTE53", "GANDI_V5")
	// Only apply to all providers except ROUTE53 + GANDI_V5:
	//     not("ROUTE53", "GANDI_V5"),
	// Only run this test if all these bool flags are true:
	//     alltrue(*enableCFWorkers, *anotherFlag, myBoolValue)
	// NOTE: You can't mix not() and only()
	//     not("ROUTE53"), only("GCLOUD"),  // ERROR!
	// NOTE: All not()/only() filters must appear before any tc().

	// tc()
	// Each tc() indicates a set of records.  The testgroup tries to
	// migrate from one tc() to the next.  For example the first tc()
	// creates some records. The next tc() might list the same records
	// but adds 1 new record and omits 1.  Therefore migrating to this
	// second tc() results in 1 record being created and 1 deleted; but
	// for some providers it may be converting 1 record to another.
	// Therefore some testgroups are testing the providers ability to
	// transition between different states. Others are just testing
	// whether or not a certain kind of record can be created and
	// deleted.

	// tcEmptyZone() is the same as tc("Empty").  It removes all records.
	// Each testgroup() begins with tcEmptyZone() automagically. You do not
	// have to include the tcEmptyZone() in each testgroup().

	tests := []*TestGroup{
		// START HERE

		// Narrative:  Hello friend!  Are you adding a new DNS provider to
		// DNSControl? That's awesome!  I'm here to help.
		//
		// As you write your code, these tests will help verify that your
		// code is correct and covers all the funny edge-cases that DNS
		// providers throw at us.
		//
		// If you follow these sections marked "Narrative", I'll lead you
		// through the tests. The tests start by testing very basic things
		// (are you talking to the API correctly) and then moves on to
		// more and more esoteric issues.  It's like a video game where
		// you have to solve all the levels but the game lets you skip
		// around as long as all the levels are completed eventually.  Some
		// of the levels you can mark "not relevant" for your provider.
		//
		// Oh wait. I'm getting ahead of myself.  How do you run these
		// tests?  That's documented here:
		// https://docs.dnscontrol.org/developer-info/integration-tests
		// You'll be running these tests a lot. I recommend you make a
		// script that sets the environment variables and runs the tests
		// to make it easy to run the tests.  However don't check that
		// file into a GIT repo... it contains API credentials that are
		// secret!

		///// Basic functionality (add/rename/change/delete).

		// Narrative:  Let's get started!  The first thing to do is to
		// make sure we can create an A record, change it, then delete it.
		// That's the basic Add/Change/Delete process.  Once these three
		// features work you know that your API calls and authentication
		// is working and we can do the most basic operations.

		testgroup("A",
			tc("Create A", tr("testa", dnsv2.TypeA, "1.1.1.1")),
			tc("Change A target", tr("testa", dnsv2.TypeA, "3.3.3.3")),
		),

		// Narrative: Congrats on getting those to work!  Now let's try
		// something a little more difficult.  Let's do that same test at
		// the apex of the domain.  This may "just work" for your
		// provider, or they might require something special like
		// referring to the apex as "@".

		// Same test, but at the apex of the domain.
		testgroup("Apex",
			tc("Create A", tr("@", dnsv2.TypeA, "2.2.2.2")),
			tc("Change A target", tr("@", dnsv2.TypeA, "4.4.4.4")),
		),

		// Narrative: Another edge-case is the wildcard record ("*").  In
		// theory this should "just work" but plenty of vendors require
		// some weird quoting or escaping. None of that should be required
		// but... sigh... they do it anyway.  Let's find out how badly
		// they screwed this up!

		// Same test, but do it with a wildcard.
		testgroup("Protocol-Wildcard",
			not("HEDNS"), // Not supported by dns.he.net due to abuse
			tc("Create wildcard", tr("*", dnsv2.TypeA, "3.3.3.3"), tr("www", dnsv2.TypeA, "5.4.5.4")),
			tc("Delete wildcard", tr("www", dnsv2.TypeA, "5.4.5.4")),
		),

		///// Test the basic DNS types

		// Narrative: That wasn't as hard as expected, eh?  Let's test the
		// other basic record types like AAAA, CNAME, MX and TXT.

		testgroup("AAAA",
			tc("Create AAAA", tr("testaaaa", dnsv2.TypeAAAA, "2607:f8b0:4006:820::2006")),
			tc("Change AAAA target", tr("testaaaa", dnsv2.TypeAAAA, "2607:f8b0:4006:820::2013")),
		),

		// CNAME

		testgroup("CNAME",
			tc("Create a CNAME", tr("testcname", dnsv2.TypeCNAME, "www.google.com.")),
			tc("Change CNAME target", tr("testcname", dnsv2.TypeCNAME, "www.yahoo.com.")),
		),

		testgroup("CNAME-short",
			tc("Create a CNAME",
				tr("foo", dnsv2.TypeA, "1.2.3.4"),
				tr("testcname", dnsv2.TypeCNAME, "foo"),
			),
		),

		// MX

		// Narrative: MX is the first record we're going to test with
		// multiple fields. All records have a target (A records have an
		// IP address, CNAMEs have a destination (called "the canonical
		// name" in the RFCs). MX records have a target (a hostname) but
		// also have a "Preference".  FunFact: The RFCs call this the
		// "preference" but most engineers refer to it as the "priority".
		// Now you know better.
		// Let's make sure your code creates and updates the preference
		// correctly!

		testgroup("MX",
			tc("Create MX apex", tr("@", dnsv2.TypeMX, "5 foo.com.")),
			tc("Change MX apex", tr("@", dnsv2.TypeMX, "5 bar.com.")),
			tc("Create MX", tr("testmx", dnsv2.TypeMX, "5 foo.com.")),
			tc("Change MX target", tr("testmx", dnsv2.TypeMX, "5 bar.com.")),
		),

		testgroup("MX",
			not(
				"NAMECHEAP",
			),
			tc("Create MX", tr("testmx", dnsv2.TypeMX, "5 foo.com.")),
			// TENCENT restricts MX preference to 1-50
			tc("Change MX p", tr("testmx", dnsv2.TypeMX, "50 foo.com.")),
		),

		testgroup("RP",
			tc("Create RP", tr("foo", dnsv2.TypeRP, "user.example.com. bar.com.")),
			tc("Create RP", tr("foo", dnsv2.TypeRP, "other.example.com. bar.com.")),
			tc("Create RP", tr("foo", dnsv2.TypeRP, "other.example.com. example.com.")),
		),
		testgroup("RP",
			tc("Create RP", tr("foo", dnsv2.TypeRP, "user server")),
			tc("Create RP", tr("foo", dnsv2.TypeRP, "user2 server")),
			tc("Create RP", tr("foo", dnsv2.TypeRP, "user2 waiter")),
		),

		// TXT

		// Narrative: TXT records can be very complex but we'll save those
		// tests for later. Let's just test a simple string.

		testgroup("TXT",
			tc("Create TXT", tr("testtxt", dnsv2.TypeTXT, `"simple"`)),
			tc("Change TXT target", tr("testtxt", dnsv2.TypeTXT, `"changed"`)),
		),

		// Test API edge-cases

		// Narrative: I'm proud of you for getting this far.  All the
		// basic types work!  Now let's verify your code handles some of
		// the more interesting ways that updates can happen.  For
		// example, let's try creating many records of the same or
		// different type at once.  Usually this "just works" but maybe
		// there's an off-by-one error lurking. Once these work we'll have
		// a new level of confidence in the code.

		testgroup("ManyAtOnce",
			tc("CreateManyAtLabel", tr("www", dnsv2.TypeA, "1.1.1.1"), tr("www", dnsv2.TypeA, "2.2.2.2"), tr("www", dnsv2.TypeA, "3.3.3.3")),
			tcEmptyZone(),
			tc("Create an A record", tr("www", dnsv2.TypeA, "1.1.1.1")),
			tc("Add at label1", tr("www", dnsv2.TypeA, "1.1.1.1"), tr("www", dnsv2.TypeA, "2.2.2.2")),
			tc("Add at label2", tr("www", dnsv2.TypeA, "1.1.1.1"), tr("www", dnsv2.TypeA, "2.2.2.2"), tr("www", dnsv2.TypeA, "3.3.3.3")),
		),

		testgroup("manyTypesAtOnce",
			// TENCENT restricts MX preference to 1-50
			tc("CreateManyTypesAtLabel", tr("www", dnsv2.TypeA, "1.1.1.1"), tr("testmx", dnsv2.TypeMX, "5 foo.com."), tr("testmx", dnsv2.TypeMX, "50 bar.com.")),
			tcEmptyZone(),
			tc("Create an A record", tr("www", dnsv2.TypeA, "1.1.1.1")),
			tc("Add Type At Label", tr("www", dnsv2.TypeA, "1.1.1.1"), tr("testmx", dnsv2.TypeMX, "5 foo.com.")),
			tc("Add Type At Label", tr("www", dnsv2.TypeA, "1.1.1.1"), tr("testmx", dnsv2.TypeMX, "5 foo.com."), tr("testmx", dnsv2.TypeMX, "50 bar.com.")),
		),

		// Exercise TTL operations.

		// Narrative: TTLs are weird.  They deserve some special tests.
		// First we'll verify some simple cases but then we'll test the
		// weirdest edge-case we've ever seen.

		testgroup("Attl",
			not("DESEC"),   // deSEC does not support TTL lower than 3600.
			not("LINODE"),  // Linode does not support arbitrary TTLs: both are rounded up to 3600.
			not("OPENWRT"), // OpenWRT does not support per record TTL
			not("NETCUP"),  // NETCUP does not support custom TTLs.
			tc("Create Arc", tr("testa", "A", "1.1.1.1", withTTL(333))),
			tc("Change TTL", tr("testa", "A", "1.1.1.1", withTTL(999))),
		),

		testgroup("TTL",
			not("DESEC"),     // deSEC does not support TTL lower than 3600.
			not("NETCUP"),    // NETCUP does not support TTLs.
			not("LINODE"),    // Linode does not support arbitrary TTLs: 666 and 1000 are both rounded up to 3600.
			not("NAMEOCEAN"), // NameOcean takes 5m/15m/30m/1h/1d only: 666 and 1000 both become 900.
			not("OPENWRT"),   // OpenWRT does not support per record TTL
			tc("Start", tr("@", dnsv2.TypeA, "8.8.8.8", withTTL(666)), tr("www", dnsv2.TypeA, "1.2.3.4"), tr("www", dnsv2.TypeA, "5.6.7.8")),
			tc("Change a ttl", tr("@", dnsv2.TypeA, "8.8.8.8", withTTL(1000)), tr("www", dnsv2.TypeA, "1.2.3.4"), tr("www", dnsv2.TypeA, "5.6.7.8")),
			tc("Change single target from set", tr("@", dnsv2.TypeA, "8.8.8.8", withTTL(1000)), tr("www", dnsv2.TypeA, "2.2.2.2"), tr("www", dnsv2.TypeA, "5.6.7.8")),
			tc("Change all ttls", tr("@", dnsv2.TypeA, "8.8.8.8", withTTL(500)), tr("www", dnsv2.TypeA, "2.2.2.2", withTTL(400)), tr("www", dnsv2.TypeA, "5.6.7.8", withTTL(400))),
		),

		// Narrative: Did you see that `not("NETCUP")` code?  NETCUP just
		// plain doesn't support TTLs, so those tests just plain can't
		// ever work.  `not("NETCUP")` tells the test system to skip those
		// tests. There's also `only()` which runs a test only for certain
		// providers.  Those and more are documented above in the
		// "Filters" section, which is on line 664 as I write this.

		// Narrative: Ok, back to testing.  This next test is a strange
		// one. It's a strange situation that happens rarely.  You might
		// want to skip this and come back later, or ask for help on the
		// mailing list.

		// Test: At the start we have a single DNS record at a label.
		// Next we add an additional record at the same label AND change
		// the TTL of the existing record.
		testgroup("add to label and change orig ttl",
			tc("Setup", tr("www", dnsv2.TypeA, "5.6.7.8", withTTL(400))),
			tc("Add at same label, new ttl", tr("www", dnsv2.TypeA, "5.6.7.8", withTTL(700)), tr("www", dnsv2.TypeA, "1.2.3.4", withTTL(700))),
		),

		// Narrative: We're done with TTL tests now.  If you fixed a bug
		// in any of those tests give yourself a pat on the back. Finding
		// bugs is not bad or shameful... it's an opportunity to help the
		// world by fixing a problem!  If only we could fix all the
		// world's problems by editing code!
		//
		// Now let's look at one more edge-case: Can you change the type
		// of a record?  Some providers don't permit this and you have to
		// delete the old record and create a new record in its place.

		testgroup("TypeChange",
			// Test whether the provider properly handles a label changing
			// from one rtype to another.
			tc("Create A", tr("foo", dnsv2.TypeA, "1.2.3.4")),
			tc("Change to MX", tr("foo", dnsv2.TypeMX, "5 mx.google.com.")),
			tc("Change back to A", tr("foo", dnsv2.TypeA, "4.5.6.7")),
		),

		// Narrative: That worked? Of course that worked. You're awesome.
		// Now let's make it even more difficult by involving CNAMEs.  If
		// there is a CNAME at a label, no other records can be at that
		// label. That means the order of updates is critical when
		// changing A->CNAME or CNAME->A.  pkg/diff2 should order the
		// changes properly for you. Let's verify that we got it right!

		testgroup("TypeChangeHard",
			tc("Create a CNAME", tr("foo", dnsv2.TypeCNAME, "google.com.")),
			tc("Change to A record", tr("foo", dnsv2.TypeA, "1.2.3.4")),
			tc("Change back to CNAME", tr("foo", dnsv2.TypeCNAME, "google2.com.")),
		),

		testgroup("HTTPS",
			tc("Create a HTTPS record", tr("@", dnsv2.TypeHTTPS, "0 test.com.")),
			tc("Change HTTPS add pri+params", tr("@", dnsv2.TypeHTTPS, `1 test.com. port="80"`)),
			tc("Change HTTPS change param", tr("@", dnsv2.TypeHTTPS, `1 test.com. port="99"`)),
			tc("Change HTTPS more params", tr("@", dnsv2.TypeHTTPS, `1 test.com. alpn="h2" port="99"`)),
			tc("Change HTTPS all", tr("@", dnsv2.TypeHTTPS, `3 example.com. alpn="h2,h3" port="999"`)),
			tc("Change HTTPS param order", tr("@", dnsv2.TypeHTTPS, `3 example.com. port="999" alpn="h2,h3"`)).ExpectNoChanges(),
		),

		testgroup("HTTPS-Ech",
			not(
				"SAKURACLOUD", // Provider rejects target with "example" in name.
			),
			tc("Start",
				tr("@", dnsv2.TypeHTTPS, `3 example.com. alpn="h2,h3" port="999"`)),
			// The ech values are real, well-formed ECHConfigLists (RFC 9849: version 0xfe0d,
			// X25519 KEM, HKDF-SHA256/AES-128-GCM, public_name example.com / example.net).
			// Some providers (e.g. NAMEOCEAN) reject ech values that don't parse.
			tc("Add an ECH key",
				tr("@", dnsv2.TypeHTTPS, `3 example.com. alpn="h2,h3" port="999" ech="AD7+DQA6AQAgACADHy2i8ev7pmx/hbZ2g5qElCh8T6z+3QvtWJKubSG/WgAEAAEAAQALZXhhbXBsZS5jb20AAA=="`)),
			// ech=1000 is the sentinel produced by ech=IGNORE.
			tc("IGNORE ECH",
				tr("@", dnsv2.TypeHTTPS, `3 example.com. alpn="h2,h3" port="999" ech="1000"`)).ExpectNoChanges(),
			tc("Ignore the ECH key while changing other values",
				tr("@", dnsv2.TypeHTTPS, `3 example.com. alpn="h2" port="80" ech="1000"`)),
			tc("Change the ECH key and other values",
				tr("@", dnsv2.TypeHTTPS, `3 example.com. alpn="h2" port="80" ech="AD7+DQA6AgAgACAxigyvxSoTHMHe6By4iAKdfvdD6FVcR+3k9v4iuua3RwAEAAEAAQALZXhhbXBsZS5uZXQAAA=="`)),
			tc("Another domain with a same ECH value",
				tr("@", dnsv2.TypeHTTPS, `3 yetanother.com. alpn="h2" port="80" ech="AD7+DQA6AgAgACAxigyvxSoTHMHe6By4iAKdfvdD6FVcR+3k9v4iuua3RwAEAAEAAQALZXhhbXBsZS5uZXQAAA=="`)),
		),

		testgroup("SVCB",
			tc("Create a SVCB record", tr("@", dnsv2.TypeSVCB, "0 test.com.")),
			tc("Change SVCB add pri+params", tr("@", dnsv2.TypeSVCB, `1 test.com. port="80"`)),
			tc("Change SVCB change param", tr("@", dnsv2.TypeSVCB, `1 test.com. port="99"`)),
			tc("Change SVCB more params", tr("@", dnsv2.TypeSVCB, `1 test.com. alpn="h2" port="99"`)),
			tc("Change SVCB all", tr("@", dnsv2.TypeSVCB, `3 example.com. alpn="h2,h3" port="999"`)),
			tc("Change SVCB param order", tr("@", dnsv2.TypeSVCB, `3 example.com. port="999" alpn="h2,h3"`)).ExpectNoChanges(),
		),

		testgroup("SVCB-Ech",
			not(
				"SAKURACLOUD", // Provider rejects target with "example" in name.
			),
			tc("Start",
				tr("@", dnsv2.TypeSVCB, `3 example.com. alpn="h2,h3" port="999"`)),
			// The ech values are real, well-formed ECHConfigLists (RFC 9849: version 0xfe0d,
			// X25519 KEM, HKDF-SHA256/AES-128-GCM, public_name example.com / example.net).
			// Some providers (e.g. NAMEOCEAN) reject ech values that don't parse.
			tc("Add an ECH key",
				tr("@", dnsv2.TypeSVCB, `3 example.com. alpn="h2,h3" port="999" ech="AD7+DQA6AQAgACADHy2i8ev7pmx/hbZ2g5qElCh8T6z+3QvtWJKubSG/WgAEAAEAAQALZXhhbXBsZS5jb20AAA=="`)),
			// ech=1000 is the normalized sentinel produced by ech=IGNORE.
			tc("IGNORE ECH",
				tr("@", dnsv2.TypeSVCB, `3 example.com. alpn="h2,h3" port="999" ech="1000"`)).ExpectNoChanges(),
			tc("Ignore the ECH key while changing other values",
				tr("@", dnsv2.TypeSVCB, `3 example.com. alpn="h2" port="80" ech="1000"`)),
			tc("Change the ECH key and other values",
				tr("@", dnsv2.TypeSVCB, `3 example.com. alpn="h2" port="80" ech="AD7+DQA6AgAgACAxigyvxSoTHMHe6By4iAKdfvdD6FVcR+3k9v4iuua3RwAEAAEAAQALZXhhbXBsZS5uZXQAAA=="`)),
			tc("Another domain with a same ECH value",
				tr("@", dnsv2.TypeSVCB, `3 yetanother.com. alpn="h2" port="80" ech="AD7+DQA6AgAgACAxigyvxSoTHMHe6By4iAKdfvdD6FVcR+3k9v4iuua3RwAEAAEAAQALZXhhbXBsZS5uZXQAAA=="`)),
		),

		//// Test edge cases from various types.

		// Narrative: Every DNS record type has some weird edge-case that
		// you wouldn't expect. This is where we test those situations.
		// They're strange, but usually easy to fix or skip.
		//
		// Some of these are testing the provider more than your code.
		//
		// You can't fix your provider's code. That's why there is the
		// auditrecord.go system.  For example, if your provider doesn't
		// support MX records that point to "." (yes, that's a thing),
		// there's nothing you can do other than warn users that it isn't
		// supported.  We do this in the auditrecords.go file in each
		// provider. It contains "rejectif.` statements that detect
		// unsupported situations.  Some good examples are in
		// providers/cscglobal/auditrecords.go. Take a minute to read
		// that.

		testgroup("CNAME",
			tc("Record pointing to @",
				tr("foo", dnsv2.TypeCNAME, fillTemplate("**current-domain**.")),
				tr("@", dnsv2.TypeA, "1.2.3.4"),
			),
		),

		testgroup("ApexMX",
			tc("Record pointing to @",
				tr("foo", dnsv2.TypeMX, fillTemplate("8 **current-domain**.")),
				tr("@", dnsv2.TypeA, "1.2.3.4"),
			),
		),

		// RFC 7505 NullMX
		testgroup("NullMX",
			not(
				"TRANSIP", // TRANSIP is slow and doesn't support NullMX. Skip to save time.
				"LINODE",  // Linode doesn't support setting a null MX record on a subdomain
			),
			tc("create", // Install a Null MX.
				tr("nmx", dnsv2.TypeA, "1.2.3.3"), // Install this so it is ready for the next tc()
				tr("www", dnsv2.TypeA, "1.2.3.9"), // Install this so it is ready for the next tc()
				tr("nmx", dnsv2.TypeMX, "0 ."),
			),
			tc("unnull", // Change to regular MX.
				tr("nmx", dnsv2.TypeA, "1.2.3.3"),
				tr("www", dnsv2.TypeA, "1.2.3.9"),
				tr("nmx", dnsv2.TypeMX, fillTemplate("3 nmx.**current-domain**.")),
				tr("nmx", dnsv2.TypeMX, fillTemplate("9 www.**current-domain**.")),
			),
			tc("renull", // Change back to Null MX.
				tr("nmx", dnsv2.TypeA, "1.2.3.3"),
				tr("www", dnsv2.TypeA, "1.2.3.9"),
				tr("nmx", dnsv2.TypeMX, "0 ."),
			),
		),

		// RFC 7505 NullMX at Apex
		testgroup("NullMXApex",
			not(
				"TRANSIP", // TRANSIP is slow and doesn't support NullMX. Skip to save time.
			),
			tc("create", // Install a Null MX.
				tr("@", dnsv2.TypeA, "1.2.3.2"),   // Install this so it is ready for the next tc()
				tr("www", dnsv2.TypeA, "1.2.3.8"), // Install this so it is ready for the next tc()
				tr("@", dnsv2.TypeMX, "0 ."),
			),
			tc("unnull", // Change to regular MX.
				tr("@", dnsv2.TypeA, "1.2.3.2"),
				tr("www", dnsv2.TypeA, "1.2.3.8"),
				tr("@", dnsv2.TypeMX, fillTemplate("2 **current-domain**.")),
				tr("@", dnsv2.TypeMX, fillTemplate("8 www.**current-domain**.")),
			),
			tc("renull", // Change back to Null MX.
				tr("@", dnsv2.TypeA, "1.2.3.2"),
				tr("www", dnsv2.TypeA, "1.2.3.8"),
				tr("@", dnsv2.TypeMX, "0 ."),
			),
		),

		testgroup("NS",
			not(
				"AZURE_PRIVATE_DNS", // Not supported
				"DNSIMPLE",          // Does not support NS records nor subdomains.
				"DNSKITCHEN",        // Apex NS records are managed by DNS Kitchen.
				"EXOSCALE",          // Not supported.
				"FORTIGATE",         // Not supported
				"NETCUP",            // NS records not currently supported.
			),
			tc("NS for subdomain", tr("xyz", dnsv2.TypeNS, "ns2.foo.com.")),
			tc("Dual NS for subdomain", tr("xyz", dnsv2.TypeNS, "ns2.foo.com."), tr("xyz", dnsv2.TypeNS, "ns1.foo.com.")),
			tc("NS Record pointing to @", tr("@", dnsv2.TypeA, "1.2.3.4"), tr("foo", dnsv2.TypeNS, fillTemplate("**current-domain**."))),
		),

		testgroup("NS only APEX",
			not(
				"AZURE_PRIVATE_DNS", // Apex NS records are managed by Azure.
				"CLOUDPRESS",        // "NS records are not supported on the root of the domain."
				"BUNNY_DNS",         // Apex NS records are managed by BunnyDNS.
				"DNSCALE",           // Apex NS records are managed by DNScale.
				"DNSIMPLE",          // Does not support NS records nor subdomains.
				"DNSKITCHEN",        // Apex NS records are managed by DNS Kitchen.
				"DYNU",              // Apex NS records are managed by Dynu.
				"EXOSCALE",          // Not supported.
				"GANDI_V5",          // "Gandi does not support changing apex NS records. Ignoring ns1.foo.com."
				"GIDINET",           // "GIDINET does not support modifying NS records at apex."
				"IONOS",             // Apex NS records are managed by IONOS.
				"JOKER",             // Not supported via the Zone API.
				"MISAKA",            // Apex NS records are managed by Misaka.io.
				"NAMECHEAP",         // cannot handle single NS at apex but does handle dual
				"NAMEDOTCOM",        // "Ignores @ for NS records"
				"NETCUP",            // NS records not currently supported.
				"NETCUP_V2",         // Apex NS records are immutable in netcup CloudDNS.
				"NEXDNS",            // The apex NS records follow the zone's nameserver group and are not editable.
				"NODERINGS",         // Apex NS records are managed by NodeRings.
				"NS1",               // Test leaves NS1 in a confused state.
				"OPENPROVIDER",      // Openprovider manages the apex NS records and does not allow changing them.
				"PORKBUN",           // Record ignored.
				"NAMEOCEAN",         // Apex NS records are always ns1-ns4.nameocean.net.
				"REALTIMEREGISTER",  // "Cannot be a SOA level record for type NS"
				"SAKURACLOUD",       // Silently ignores requests to remove NS at @.
				"TRANSIP",           // "it is not allowed to have an NS for an @ record"
				"VERCEL",            // "invalid_name - Cannot set NS records at the root level. Only subdomain NS records are supported"
			),
			tc("Single NS at apex", tr("@", dnsv2.TypeNS, "ns1.foo.com.")),
			tc("Dual NS at apex", tr("@", dnsv2.TypeNS, "ns2.foo.com."), tr("@", dnsv2.TypeNS, "ns1.foo.com.")),
		),

		//// TXT tests

		// Narrative: TXT records are weird. It's just text, right?  Sadly
		// "just text" means quotes and other funny characters that might
		// need special handling. In some cases providers ban certain
		// chars in the string.
		//
		// Let's test the weirdness we've found.  I wouldn't bother trying
		// too hard to fix these. Just skip them by updating
		// auditrecords.go for your provider.

		// In this next section we test all the edge cases related to TXT
		// records. Compliance with the RFCs varies greatly with each provider.
		// Rather than creating a "Capability" for each possible different
		// failing or malcompliance (there would be many!), each provider
		// supplies a function AuditRecords() which returns an error if
		// the provider can not support a record.
		// The integration tests use this feedback to skip tests that we know would fail.
		// (Elsewhere the result of AuditRecords() is used in the
		// "dnscontrol check" phase.)

		testgroup("complex TXT",
			// Do not use only()/not() in this section.
			// If your provider needs to skip one of these tests, update
			// "provider/*/recordaudit.AuditRecords()" to reject that kind
			// of record.

			// Some of these test cases are commented out because they test
			// something that isn't widely used or supported.  For example
			// many APIs don't support a backslash (`\`) in a TXT record;
			// luckily we've never seen a need for that "in the wild".  If
			// you want to future-proof your provider, temporarily remove
			// the comments and get those tests working, or reject it using
			// auditrecords.go.

			// ProTip: Unsure how a provider's API escapes something? Try
			// adding the TXT record via the Web UI and watch how the string
			// is escaped when you download the records.

			// Nobody needs this and many APIs don't allow it.
			tc("a 0-byte TXT", tr("foo0", dnsv2.TypeTXT, `""`)),

			// Test edge cases around 255, 255*2, 255*3:
			tc("a 254-byte TXT", tr("foo254", dnsv2.TypeTXT, txtutil.ZoneifyQuoted(txtutil.ToChunks(strings.Repeat("A", 254))))), // 255-1
			tc("a 255-byte TXT", tr("foo255", dnsv2.TypeTXT, txtutil.ZoneifyQuoted(txtutil.ToChunks(strings.Repeat("B", 255))))), // 255
			tc("a 256-byte TXT", tr("foo256", dnsv2.TypeTXT, txtutil.ZoneifyQuoted(txtutil.ToChunks(strings.Repeat("C", 256))))), // 255+1
			tc("a 509-byte TXT", tr("foo509", dnsv2.TypeTXT, txtutil.ZoneifyQuoted(txtutil.ToChunks(strings.Repeat("D", 509))))), // 255*2-1
			tc("a 510-byte TXT", tr("foo510", dnsv2.TypeTXT, txtutil.ZoneifyQuoted(txtutil.ToChunks(strings.Repeat("E", 510))))), // 255*2
			tc("a 511-byte TXT", tr("foo511", dnsv2.TypeTXT, txtutil.ZoneifyQuoted(txtutil.ToChunks(strings.Repeat("F", 511))))), // 255*2+1
			tc("a 764-byte TXT", tr("foo764", dnsv2.TypeTXT, txtutil.ZoneifyQuoted(txtutil.ToChunks(strings.Repeat("G", 764))))), // 255*3-1
			tc("a 765-byte TXT", tr("foo765", dnsv2.TypeTXT, txtutil.ZoneifyQuoted(txtutil.ToChunks(strings.Repeat("H", 765))))), // 255*3
			tc("a 766-byte TXT", tr("foo766", dnsv2.TypeTXT, txtutil.ZoneifyQuoted(txtutil.ToChunks(strings.Repeat("J", 766))))), // 255*3+1
			// tcEmptyZone(),

			tc("TXT with 1 single-quote", tr("foosq", dnsv2.TypeTXT, `"quo'te"`)),
			tc("TXT with 1 backtick", tr("foobt", dnsv2.TypeTXT, "\"blah`blah\"")),
			tc("TXT with 1 dq-1interior", tr("foodq", dnsv2.TypeTXT, `"in\"side"`)),
			tc("TXT with 2 dq-2interior", tr("foodqs", dnsv2.TypeTXT, `"in\"ter\"ior"`)),
			tc("TXT with 1 dq-left", tr("foodqs", dnsv2.TypeTXT, `"\"left"`)),
			tc("TXT with 1 dq-right", tr("foodqs", dnsv2.TypeTXT, `"right\""`)),

			// Semicolons don't need special treatment.
			// https://serverfault.com/questions/743789
			tc("TXT with semicolon", tr("foosc1", dnsv2.TypeTXT, `"semi;colon"`)),
			tc("TXT with semicolon ws", tr("foosc2", dnsv2.TypeTXT, `"wssemi ; colon"`)),

			tc("TXT interior ws", tr("foosp", dnsv2.TypeTXT, `"with spaces"`)),
			// tc("TXT leading ws", tr("foowsb", dnsv2.TypeTXT, txtutil.ZoneifyQuoted(txtutil.ToChunks(" leadingspace")))),
			tc("TXT trailing ws", tr("foows1", dnsv2.TypeTXT, `"trailingws "`)),

			// Vultr syntax-checks TXT records with SPF contents.
			tc("Create a TXT/SPF", tr("foo", dnsv2.TypeTXT, `"v=spf1 ip4:99.99.99.99 -all"`)),

			// Nobody needs this and many APIs don't allow it.
			// tc("Create TXT with frequently difficult characters", tr("fooex", dnsv2.TypeTXT, txtutil.ZoneifyQuoted(txtutil.ToChunks(`!^.*$@#%^&()([][{}{<></:;-_=+\`)))),
		),

		testgroup("TXT backslashes",
			tc("TXT with backslashs",
				tr("fooosbs1", dnsv2.TypeTXT, `"1back\\slash"`),
				tr("fooosbs2", dnsv2.TypeTXT, `"2back\\\\slash"`),
				tr("fooosbs3", dnsv2.TypeTXT, `"3back\\\\\\slash"`),
				tr("fooosbs4", dnsv2.TypeTXT, `"4back\\\\\\\\slash"`)),
		),

		//
		// API Edge Cases
		//

		// Narrative: Congratulate yourself for getting this far.
		// Seriously.  Buy yourself a beer or other beverage.  Kick back.
		// Take a break.  Ok, break over!  Time for some more weird edge
		// cases.

		// DNSControl downcases all DNS labels. These tests make sure
		// that's all done correctly.
		testgroup("Case Sensitivity",
			// The decoys are required so that there is at least one actual
			// change in each tc.
			tc("Create CAPS", tr("BAR", dnsv2.TypeMX, "5 BAR.com.")),
			tc("Downcase label", tr("bar", dnsv2.TypeMX, "5 BAR.com."), tr("decoy", dnsv2.TypeA, "1.1.1.1")),
			tc("Downcase target", tr("bar", dnsv2.TypeMX, "5 bar.com."), tr("decoy", dnsv2.TypeA, "2.2.2.2")),
			tc("Upcase both", tr("BAR", dnsv2.TypeMX, "5 BAR.COM."), tr("decoy", dnsv2.TypeA, "3.3.3.3")),
		),

		// Make sure we can manipulate one DNS record when there is
		// another at the same label.
		testgroup("testByLabel",
			tc("initial",
				tr("foo", dnsv2.TypeA, "1.2.3.4"),
				tr("foo", dnsv2.TypeA, "2.3.4.5"),
			),
			tc("changeOne",
				tr("foo", dnsv2.TypeA, "1.2.3.4"),
				tr("foo", dnsv2.TypeA, "3.4.5.6"), // Change
			),
			tc("deleteOne",
				tr("foo", dnsv2.TypeA, "1.2.3.4"),
				// tr("foo", dnsv2.TypeA, "3.4.5.6"), // Delete
			),
			tc("addOne",
				tr("foo", dnsv2.TypeA, "1.2.3.4"),
				tr("foo", dnsv2.TypeA, "3.4.5.6"), // Add
			),
		),

		// Make sure we can manipulate one DNS record when there is
		// another at the same RecordSet.
		testgroup("testByRecordSet",
			tc("initial",
				tr("bar", dnsv2.TypeA, "1.2.3.4"),
				tr("foo", dnsv2.TypeA, "2.3.4.5"),
				tr("foo", dnsv2.TypeA, "3.4.5.6"),
				tr("foo", dnsv2.TypeMX, fillTemplate("10 foo.**current-domain**.")),
				tr("foo", dnsv2.TypeMX, fillTemplate("20 bar.**current-domain**.")),
			),
			tc("changeOne",
				tr("bar", dnsv2.TypeA, "1.2.3.4"),
				tr("foo", dnsv2.TypeA, "2.3.4.5"),
				tr("foo", dnsv2.TypeA, "8.8.8.8"), // Change
				tr("foo", dnsv2.TypeMX, fillTemplate("10 foo.**current-domain**.")),
				tr("foo", dnsv2.TypeMX, fillTemplate("20 bar.**current-domain**.")),
			),
			tc("deleteOne",
				tr("bar", dnsv2.TypeA, "1.2.3.4"),
				tr("foo", dnsv2.TypeA, "2.3.4.5"),
				// tr("foo", dnsv2.TypeA, "8.8.8.8"),  // Delete
				tr("foo", dnsv2.TypeMX, fillTemplate("10 foo.**current-domain**.")),
				tr("foo", dnsv2.TypeMX, fillTemplate("20 bar.**current-domain**.")),
			),
			tc("addOne",
				tr("bar", dnsv2.TypeA, "1.2.3.4"),
				tr("foo", dnsv2.TypeA, "2.3.4.5"),
				tr("foo", dnsv2.TypeA, "8.8.8.8"), // Add
				tr("foo", dnsv2.TypeMX, fillTemplate("10 foo.**current-domain**.")),
				tr("foo", dnsv2.TypeMX, fillTemplate("20 bar.**current-domain**.")),
			),
		),

		// Narrative: Here we test the IDNA (internationalization)
		// features.  But first a joke:
		// Q: What do you call someone that speaks 2 languages?
		// A: bilingual
		// Q: What do you call someone that speaks 3 languages?
		// A: trilingual
		// Q: What do you call someone that speaks 1 language?
		// A: American
		// Get it?  Well, that's why I'm not a stand-up comedian.
		// Anyway... let's make sure foreign languages work.

		testgroup("IDNA",
			not("SOFTLAYER"),
			// SOFTLAYER: fails at direct internationalization, punycode works, of course.
			tc("Internationalized name", tr("ööö", dnsv2.TypeA, "1.2.3.4")),
			tc("Change IDN", tr("ööö", dnsv2.TypeA, "2.2.2.2")),
			tc("Chinese label", tr("中文", dnsv2.TypeA, "1.2.3.4")),
			tc("Internationalized CNAME Target", cname("a", "ööö.com.")),
		),
		testgroup("IDNAs in CNAME targets",
			//not("CLOUDFLAREAPI"),
			// LINODE: hostname validation does not allow the target domain TLD
			tc("IDN CNAME AND Target", cname("öoö", "ööö.企业.")),
		),

		//// Optional record types:

		// Narrative: Many DNS record types are optional.  If the provider
		// supports them, SupportedTypes declares that support. Here we test
		// those records. Each of these should (1) create
		// the record, (2) test changing additional fields one at a time,
		// maybe 2 at a time, (3) delete the record. If you can do those 3
		// things, we're pretty sure you've implemented it correctly.

		testgroup("CAA",
			tc("CAA record", tr("@", dnsv2.TypeCAA, `0 issue "letsencrypt.org"`)),
			tc("CAA change tag", tr("@", dnsv2.TypeCAA, `0 issuewild "letsencrypt.org"`)),
			tc("CAA change target", tr("@", dnsv2.TypeCAA, `0 issuewild "example.com"`)),
			tc("CAA many records", tr("@", dnsv2.TypeCAA, `0 issuewild ";"`)),
			// Test support of spaces in the 3rd field. Some providers don't
			// support this.  See providers/exoscale/auditrecords.go as an example.
			tc("CAA whitespace", tr("@", dnsv2.TypeCAA, `0 issue "letsencrypt.org; validationmethods=dns-01; accounturi=https://acme-v02.api.letsencrypt.org/acme/acct/1234"`)),
		),

		testgroup("CAA",
			not(
				"NAMECHEAP",
			),
			tc("CAA record", tr("@", dnsv2.TypeCAA, `0 issue "letsencrypt.org"`)),
			tc("CAA change flag", tr("@", dnsv2.TypeCAA, `128 issue "letsencrypt.org"`)),
		),

		// LOCation records. // No.47
		testgroup("LOC",
			// 42 21 54     N  71 06  18     W -24m 30m
			tc("Single LOC record", tr("@", dnsv2.TypeLOC, "42 21 54.000 N 71 06 18.000 W -24.05m 30m 0.00m 0.00m")),
			// 42 21 54     N  71 06  18     W -24m 30m
			tc("Update single LOC record", tr("@", dnsv2.TypeLOC, "42 21 54.000 N 71 06 18.000 W -24.06m 30m 10m 0.00m")),
			tc("Multiple LOC records-create a-d modify apex", // create a-d, modify @
				// 42 21 54     N  71 06  18     W -24m 30m
				tr("@", dnsv2.TypeLOC, "42 21 54.000 N 71 06 18.000 W -24m 30m 0.00m 0.00m"),
				// 42 21 43.952 N  71 5   6.344  W -24m 1m 200m
				tr("a", dnsv2.TypeLOC, "42 21 43.950 N 71 05 6.340 W -24.33m 1m 200m 10m"),
				// 52 14 05     N  00 08  50     E 10m
				tr("b", dnsv2.TypeLOC, "52 14 5.000 N 00 08 50.000 E 10.22m 0.00m 0.00m 0.00m"),
				// 32  7 19     S 116  2  25     E 10m
				tr("c", dnsv2.TypeLOC, "32 07 19.000 S 116 02 25.000 E 10m 0.00m 0.00m 0.00m"),
				// 42 21 28.764 N  71 00  51.617 W -44m 2000m
				tr("d", dnsv2.TypeLOC, "42 21 28.760 N 71 00 51.620 W -44m 2000m 0.00m 0.00m"),
			),
		),

		// Narrative: NAPTR records are used by IP telephony ("SIP")
		// systems. NAPTR records are rarely used, but if you use them
		// you'll want to use DNSControl because editing them is a pain.
		// If you want a fun read, check this out:
		// https://www.devever.net/~hl/sip-victory

		testgroup("NAPTR",
			not("GANDI_V5"),
			tc("NAPTR record", tr("test", dnsv2.TypeNAPTR, `100 10 "U" "E2U+sip" "!^.*$!sip:customer-service@example.com!" .`)),
			tc("NAPTR second record",
				tr("test", dnsv2.TypeNAPTR, `100 10 "U" "E2U+sip" "!^.*$!sip:customer-service@example.com!" .`),
				tr("test", dnsv2.TypeNAPTR, `102 10 "U" "E2U+email" "!^.*$!mailto:information@example.com!" .`),
			),
			// AllowNoChanges: providers that audit-reject multiple NAPTRs at
			// one label (e.g. GIGAHOST) skip "NAPTR second record" above, so
			// this state may already be converged.
			tc("NAPTR delete second record", tr("test", dnsv2.TypeNAPTR, `100 10 "U" "E2U+sip" "!^.*$!sip:customer-service@example.com!" .`)).AllowNoChanges(),
			tc("NAPTR change order", tr("test", dnsv2.TypeNAPTR, `103 10 "U" "E2U+email" "!^.*$!mailto:information@example.com!" .`)),
			tc("NAPTR change preference", tr("test", dnsv2.TypeNAPTR, `103 20 "U" "E2U+email" "!^.*$!mailto:information@example.com!" .`)),
			tc("NAPTR change flags", tr("test", dnsv2.TypeNAPTR, `103 20 "A" "E2U+email" "!^.*$!mailto:information@example.com!" .`)),
			tc("NAPTR change service", tr("test", dnsv2.TypeNAPTR, `103 20 "A" "E2U+sip" "!^.*$!mailto:information@example.com!" .`)),
			tc("NAPTR change regexp", tr("test", dnsv2.TypeNAPTR, `103 20 "A" "E2U+sip" "!^.*$!sip:customer-service@example.com!" .`)),
			tc("NAPTR remove regexp and add target", tr("test", dnsv2.TypeNAPTR, `103 20 "A" "E2U+sip" "" example.foo.com.`)),
			tc("NAPTR change target", tr("test", dnsv2.TypeNAPTR, `103 20 "A" "E2U+sip" "" example2.foo.com.`)),
		),

		// ClouDNS provider can work with PTR records, but you need to create special type of zone
		testgroup("PTR",
			not("CLOUDNS",
				"CONSTELLIX", // PTR only in reverse zones: "The name is not valid"
				"FORTIGATE",  // FortiGate does not really support ARPA Zones and handles PTR records really weired
			),
			tc("Create PTR record", tr("4", dnsv2.TypePTR, "foo.com.")),
			tc("Modify PTR record", tr("4", dnsv2.TypePTR, "bar.com.")),
		),

		// Narrative: SOA records are ignored by most DNS providers. They
		// auto-generate the values and ignore your SOA data. Don't
		// implement the SOA record unless your provide can not work
		// without them, like BIND.

		// SOA
		testgroup("SOA",
			not("HOSTINGDE"), // Has its own group below.
			tcEmptyZone(),    // Required or only the first run passes.
			// Providers such as Route53 cannot delete the mandatory SOA during
			// the empty-zone setup. It may therefore already have this value
			// when a previous run stopped after this test.
			tc("Create SOA record", tr("@", dnsv2.TypeSOA, "kim.ns.cloudflare.com. dns.cloudflare.com. 2037190000 10000 2400 604800 3600")).AllowNoChanges(),
			tc("Modify SOA ns    ", tr("@", dnsv2.TypeSOA, "mmm.ns.cloudflare.com. dns.cloudflare.com. 2037190000 10000 2400 604800 3600")),
			tc("Modify SOA mbox  ", tr("@", dnsv2.TypeSOA, "mmm.ns.cloudflare.com. eee.cloudflare.com. 2037190000 10000 2400 604800 3600")),
			tc("Modify SOA refres", tr("@", dnsv2.TypeSOA, "mmm.ns.cloudflare.com. eee.cloudflare.com. 2037190000 10001 2400 604800 3600")),
			tc("Modify SOA retry ", tr("@", dnsv2.TypeSOA, "mmm.ns.cloudflare.com. eee.cloudflare.com. 2037190000 10001 2401 604800 3600")),
			tc("Modify SOA expire", tr("@", dnsv2.TypeSOA, "mmm.ns.cloudflare.com. eee.cloudflare.com. 2037190000 10001 2401 604801 3600")),
			tc("Modify SOA minttl", tr("@", dnsv2.TypeSOA, "mmm.ns.cloudflare.com. eee.cloudflare.com. 2037190000 10001 2401 604801 3601")),
		),

		// hosting.de derives the primary nameserver of a zone from its
		// nameserver set, so a change to the ns produces no correction here.
		// The group above expects one, which is correct for the providers that
		// store the SOA as a record.
		testgroup("SOA",
			only("HOSTINGDE"),
			tcEmptyZone(), // Required or only the first run passes.
			tc("Create SOA record", tr("@", dnsv2.TypeSOA, "kim.ns.cloudflare.com. dns.cloudflare.com. 2037190000 10000 2400 604800 3600")).AllowNoChanges(),
			tc("Modify SOA ns    ", tr("@", dnsv2.TypeSOA, "mmm.ns.cloudflare.com. dns.cloudflare.com. 2037190000 10000 2400 604800 3600")).AllowNoChanges(),
			tc("Modify SOA mbox  ", tr("@", dnsv2.TypeSOA, "mmm.ns.cloudflare.com. eee.cloudflare.com. 2037190000 10000 2400 604800 3600")),
			tc("Modify SOA refres", tr("@", dnsv2.TypeSOA, "mmm.ns.cloudflare.com. eee.cloudflare.com. 2037190000 10001 2400 604800 3600")),
			tc("Modify SOA retry ", tr("@", dnsv2.TypeSOA, "mmm.ns.cloudflare.com. eee.cloudflare.com. 2037190000 10001 2401 604800 3600")),
			tc("Modify SOA expire", tr("@", dnsv2.TypeSOA, "mmm.ns.cloudflare.com. eee.cloudflare.com. 2037190000 10001 2401 604801 3600")),
			tc("Modify SOA minttl", tr("@", dnsv2.TypeSOA, "mmm.ns.cloudflare.com. eee.cloudflare.com. 2037190000 10001 2401 604801 3601")),
		),

		testgroup("SRV",
			tc("SRV record", tr("_sip._tcp", dnsv2.TypeSRV, "5 6 7 foo.com.")),
			tc("Second SRV record, same prio", tr("_sip._tcp", dnsv2.TypeSRV, "5 6 7 foo.com."), tr("_sip._tcp", dnsv2.TypeSRV, "5 60 70 foo2.com.")),
			tc("3 SRV", tr("_sip._tcp", dnsv2.TypeSRV, "5 6 7 foo.com."), tr("_sip._tcp", dnsv2.TypeSRV, "5 60 70 foo2.com."), tr("_sip._tcp", dnsv2.TypeSRV, "15 65 75 foo3.com.")),
			tc("Delete one", tr("_sip._tcp", dnsv2.TypeSRV, "5 6 7 foo.com."), tr("_sip._tcp", dnsv2.TypeSRV, "15 65 75 foo3.com.")),
			tc("Change Target", tr("_sip._tcp", dnsv2.TypeSRV, "5 6 7 foo.com."), tr("_sip._tcp", dnsv2.TypeSRV, "15 65 75 foo4.com.")),
			tc("Change Priority", tr("_sip._tcp", dnsv2.TypeSRV, "52 6 7 foo.com."), tr("_sip._tcp", dnsv2.TypeSRV, "15 65 75 foo4.com.")),
			tc("Change Weight", tr("_sip._tcp", dnsv2.TypeSRV, "52 62 7 foo.com."), tr("_sip._tcp", dnsv2.TypeSRV, "15 65 75 foo4.com.")),
			tc("Change Port", tr("_sip._tcp", dnsv2.TypeSRV, "52 62 72 foo.com."), tr("_sip._tcp", dnsv2.TypeSRV, "15 65 75 foo4.com.")),
			tcEmptyZone(),
			tc("Null Target", tr("_sip._tcp", dnsv2.TypeSRV, "15 65 75 .")),
		),

		// https://github.com/DNSControl/dnscontrol/issues/2066
		testgroup("SRV",
			not(
				"NETCUP",    // NETCUP does not support per record TTL
				"OPENWRT",   // OpenWRT does not support per record TTL
				"NAMECHEAP", // Namecheap does not support per record TTL
				"UNIFI",     // Per record TTLs not supported.
			),
			tc("Create SRV333", tr("_sip._tcp", dnsv2.TypeSRV, "5 6 7 foo.com.", withTTL(333))),
			// The next TTL needs to fall in a different bucket than the previous one for LINODE
			tc("Change TTL4400", tr("_sip._tcp", dnsv2.TypeSRV, "5 6 7 foo.com.", withTTL(4400))),
		),

		testgroup("SSHFP",
			tc("SSHFP record",
				tr("@", dnsv2.TypeSSHFP, "1 1 66c7d5540b7d75a1fb4c84febfa178ad99bdd67c")),
			tc("SSHFP change algorithm",
				tr("@", dnsv2.TypeSSHFP, "2 1 66c7d5540b7d75a1fb4c84febfa178ad99bdd67c")),
			tc("SSHFP change fingerprint and type",
				tr("@", dnsv2.TypeSSHFP, "2 2 745a635bc46a397a5c4f21d437483005bcc40d7511ff15fbfafe913a081559bc")),
		),

		testgroup("TLSA",
			tc("TLSA record", tr("_443._tcp", dnsv2.TypeTLSA, "3 1 1 "+sha256hash)),
			tc("TLSA change usage", tr("_443._tcp", dnsv2.TypeTLSA, "2 1 1 "+sha256hash)),
			tc("TLSA change selector", tr("_443._tcp", dnsv2.TypeTLSA, "2 0 1 "+sha256hash)),
			tc("TLSA change matchingtype", tr("_443._tcp", dnsv2.TypeTLSA, "2 0 2 "+sha512hash)),
			tc("TLSA change certificate", tr("_443._tcp", dnsv2.TypeTLSA, "2 0 2 "+reversedSha512)),
		),

		testgroup("DS",
			not("CLOUDFLAREAPI", "POWERDNS"), // PowerDNS: DS records are not supported for the apex domain.
			// Use a valid digest value here.  Some providers verify that a valid digest is in use.  See RFC 4034 and
			// https://www.iana.org/assignments/dns-sec-alg-numbers/dns-sec-alg-numbers.xhtml
			// https://www.iana.org/assignments/ds-rr-types/ds-rr-types.xhtml
			tc("DS create", tr("@", dnsv2.TypeDS, "1 13 1 da39a3ee5e6b4b0d3255bfef95601890afd80709")),
			tc("DS change", tr("@", dnsv2.TypeDS, "8857 8 2 4b9b6b073edd97feb5bc12dc4e1b32d2c6af7ae23a293936ceb87bb10494ec44")),
			tc("DS change f1", tr("@", dnsv2.TypeDS, "3 8 2 4b9b6b073edd97feb5bc12dc4e1b32d2c6af7ae23a293936ceb87bb10494ec44")),
			tc("DS change f2", tr("@", dnsv2.TypeDS, "3 13 2 4b9b6b073edd97feb5bc12dc4e1b32d2c6af7ae23a293936ceb87bb10494ec44")),
			tc("DS change f3+4", tr("@", dnsv2.TypeDS, "3 13 1 da39a3ee5e6b4b0d3255bfef95601890afd80709")),
			tc("DS delete 1, create child", tr("another-child", dnsv2.TypeDS, "44 13 2 4b9b6b073edd97feb5bc12dc4e1b32d2c6af7ae23a293936ceb87bb10494ec44")),
			tc("add 2 more DS",
				tr("another-child", dnsv2.TypeDS, "44 13 2 4b9b6b073edd97feb5bc12dc4e1b32d2c6af7ae23a293936ceb87bb10494ec44"),
				tr("another-child", dnsv2.TypeDS, "1501 13 1 ee02c885b5b4ed64899f2d43eb2b8e6619bdb50c"),
				tr("another-child", dnsv2.TypeDS, "1502 8 2 2fa14f53e6b15cac9ac77846c7be87862c2a7e9ec0c6cea319db939317f126ed"),
				tr("another-child", dnsv2.TypeDS, "65535 13 2 2fa14f53e6b15cac9ac77846c7be87862c2a7e9ec0c6cea319db939317f126ed"),
			),
			// These are the same as below.
			tc("DSchild create", tr("child", dnsv2.TypeDS, "1 13 1 da39a3ee5e6b4b0d3255bfef95601890afd80709")),
			tc("DSchild change", tr("child", dnsv2.TypeDS, "8857 8 2 4b9b6b073edd97feb5bc12dc4e1b32d2c6af7ae23a293936ceb87bb10494ec44")),
			tc("DSchild change f1", tr("child", dnsv2.TypeDS, "3 8 2 4b9b6b073edd97feb5bc12dc4e1b32d2c6af7ae23a293936ceb87bb10494ec44")),
			tc("DSchild change f2", tr("child", dnsv2.TypeDS, "3 13 2 4b9b6b073edd97feb5bc12dc4e1b32d2c6af7ae23a293936ceb87bb10494ec44")),
			tc("DSchild change f3+4", tr("child", dnsv2.TypeDS, "3 13 1 da39a3ee5e6b4b0d3255bfef95601890afd80709")),
			tc("DSchild delete 1, create child", tr("another-child", dnsv2.TypeDS, "44 13 2 4b9b6b073edd97feb5bc12dc4e1b32d2c6af7ae23a293936ceb87bb10494ec44")),
		),

		testgroup("DS (children only)",
			not("CLOUDNS", "CLOUDFLAREAPI", "DNSKITCHEN", "NAMEOCEAN", "NETCUP_V2"), // DNSKITCHEN, NAMEOCEAN, NETCUP_V2: a DS needs the child's NS records first
			// Use a valid digest value here.  Some providers verify that a valid digest is in use.  See RFC 4034 and
			// https://www.iana.org/assignments/dns-sec-alg-numbers/dns-sec-alg-numbers.xhtml
			// https://www.iana.org/assignments/ds-rr-types/ds-rr-types.xhtml
			tc("DSchild create", tr("child", dnsv2.TypeDS, "1 14 4 417212fd1c8bc5896fefd8db58af824545e85b0d0546409366a30aef7269fae258173bd185fb262c86f3bb86fba04368")),
			tc("DSchild change", tr("child", dnsv2.TypeDS, "8857 8 2 4b9b6b073edd97feb5bc12dc4e1b32d2c6af7ae23a293936ceb87bb10494ec44")),
			tc("DSchild change f1", tr("child", dnsv2.TypeDS, "3 8 2 4b9b6b073edd97feb5bc12dc4e1b32d2c6af7ae23a293936ceb87bb10494ec44")),
			tc("DSchild change f2", tr("child", dnsv2.TypeDS, "3 13 2 4b9b6b073edd97feb5bc12dc4e1b32d2c6af7ae23a293936ceb87bb10494ec44")),
			tc("DSchild change f3+4", tr("child", dnsv2.TypeDS, "3 14 4 3115238f89e0bf5252d9718113b1b9fff854608d84be94eefb9210dc1cc0b4f3557342a27465cfacc42ef137ae9a5489")),
			tc("DSchild delete 1, create child", tr("another-child", dnsv2.TypeDS, "44 13 2 4b9b6b073edd97feb5bc12dc4e1b32d2c6af7ae23a293936ceb87bb10494ec44")),
			tc("add 2 more DSchild",
				tr("another-child", dnsv2.TypeDS, "44 13 2 4b9b6b073edd97feb5bc12dc4e1b32d2c6af7ae23a293936ceb87bb10494ec44"),
				tr("another-child", dnsv2.TypeDS, "1501 14 4 109bb6b5b6d5547c1ce03c7a8bd7d8f80c1cb0957f50c4f7fda04692079917e4f9cad52b878f3d8234e1a170b154b72d"),
				tr("another-child", dnsv2.TypeDS, "1502 8 2 2fa14f53e6b15cac9ac77846c7be87862c2a7e9ec0c6cea319db939317f126ed"),
				tr("another-child", dnsv2.TypeDS, "65535 13 2 2fa14f53e6b15cac9ac77846c7be87862c2a7e9ec0c6cea319db939317f126ed"),
			),
		),

		testgroup("DS (children only) CLOUDNS",
			only("CLOUDNS", "CLOUDFLAREAPI", "DNSKITCHEN", "NAMEOCEAN", "NETCUP_V2"),
			// Cloudns requires NS records before creating DS Record. Verify
			// they are done in the right order, even if they are listed in
			// the wrong order in dnsconfig.js.
			tc("create DS",
				// we test that provider correctly handles creating NS first by reversing the entries here
				tr("child", dnsv2.TypeDS, "35632 13 1 1E07663FF507A40874B8605463DD41DE482079D6"),
				tr("child", dnsv2.TypeNS, "ns101.cloudns.net."),
			),
			tc("modify field 1",
				tr("child", dnsv2.TypeDS, "2075 13 1 2706D12E256C8FDD9BFB45EFB25FE537E21A82F6"),
				tr("child", dnsv2.TypeNS, "ns101.cloudns.net."),
			),
			tc("modify field 3",
				tr("child", dnsv2.TypeDS, "2075 13 2 3F7A1EAC8C813A0BEBD0C3B8AAB387E31945EA0CD5E1D84A2E8E27674566C156"),
				tr("child", dnsv2.TypeNS, "ns101.cloudns.net."),
			),
			tc("modify field 2+3",
				tr("child", dnsv2.TypeDS, "2159 1 4 F50BEFEA333EE2901D72D31A08E1A3CD3F7E943FF4B38CF7C8AD92807F5302F76FB0B419182C0F47FFC71CBCB6EF4BD4"),
				tr("child", dnsv2.TypeNS, "ns101.cloudns.net."),
			),
			tc("modify field 2",
				tr("child", dnsv2.TypeDS, "63909 3 4 EEC7FA02E6788DA889B2CE41D43D92F948AB126EDCF83B7037E73CE9531C8E7E45653ABBAA76C2D6E42F98316EDE599B"),
				tr("child", dnsv2.TypeNS, "ns101.cloudns.net."),
			),
			// tc("modify field 2", tr("child", dnsv2.TypeDS, "65535 254 4 0123456789ABCDEF")),
			tc("delete 1, create 1",
				tr("another-child", dnsv2.TypeDS, "35632 13 4 F5F32ABCA6B01AA7A9963012F90B7C8523A1D946185A3AD70B67F3C9F18E7312FA9DD6AB2F7D8382F789213DB173D429"),
				tr("another-child", dnsv2.TypeNS, "ns101.cloudns.net."),
			),
			tc("add 2 more DS",
				tr("another-child", dnsv2.TypeDS, "35632 13 4 F5F32ABCA6B01AA7A9963012F90B7C8523A1D946185A3AD70B67F3C9F18E7312FA9DD6AB2F7D8382F789213DB173D429"),
				tr("another-child", dnsv2.TypeDS, "2159 1 4 F50BEFEA333EE2901D72D31A08E1A3CD3F7E943FF4B38CF7C8AD92807F5302F76FB0B419182C0F47FFC71CBCB6EF4BD4"),
				tr("another-child", dnsv2.TypeDS, "63909 3 4 EEC7FA02E6788DA889B2CE41D43D92F948AB126EDCF83B7037E73CE9531C8E7E45653ABBAA76C2D6E42F98316EDE599B"),
				tr("another-child", dnsv2.TypeNS, "ns101.cloudns.net."),
			),
			// in CLouDNS  we must delete DS Record before deleting NS record
			// should no longer be necessary, provider should handle order correctly
			// tc("delete all DS",
			//	tr("another-child", dnsv2.TypeNS, "ns101.cloudns.net."),
			//),
		),
		testgroup("DHCID",
			tc("Create DHCID record", tr("test", dnsv2.TypeDHCID, "AAIBY2/AuCccgoJbsaxcQc9TUapptP69lOjxfNuVAA2kjEA=")),
			tc("Modify DHCID record", tr("test", dnsv2.TypeDHCID, "AAAAAAAAuCccgoJbsaxcQc9TUapptP69lOjxfNuVAA2kjEA=")),
		),

		testgroup("DNAME",
			tc("Create DNAME record", tr("test", dnsv2.TypeDNAME, "example.com.")),
			tc("Modify DNAME record", tr("test", dnsv2.TypeDNAME, "example.net.")),
			tc("Create DNAME record in non-FQDN", tr("a", dnsv2.TypeDNAME, "b")),
		),

		testgroup("DNSKEY",
			tc("Create DNSKEY record", tr("test", dnsv2.TypeDNSKEY, "257 3 13 fRnjbeUVyKvz1bDx2lPmu3KY1k64T358t8kP6Hjveos=")),
			tc("Modify DNSKEY record 1", tr("test", dnsv2.TypeDNSKEY, "256 3 13 fRnjbeUVyKvz1bDx2lPmu3KY1k64T358t8kP6Hjveos=")),
			tc("Modify DNSKEY record 2", tr("test", dnsv2.TypeDNSKEY, "256 3 13 whjtMiJP9C86l0oTJUxemuYtQ0RIZePWt6QETC2kkKM=")),
			tc("Modify DNSKEY record 3", tr("test", dnsv2.TypeDNSKEY, "256 3 15 whjtMiJP9C86l0oTJUxemuYtQ0RIZePWt6QETC2kkKM=")),
		),

		//// Vendor-specific record types

		// Narrative: DNSControl supports DNS records that don't exist!
		// Well, they exist for particular vendors.  Let's test each of
		// them here. If you are writing a new provider, I have some good
		// news: These don't apply to you!

		testgroup("ALIAS on apex",
			tc("ALIAS at root", tr("@", "ALIAS", "foo.com.")),
			tc("change it", tr("@", "ALIAS", "foo2.com.")),
		),

		testgroup("ALIAS to nonfqdn",
			not(
				"DNSMADEEASY", // DME validates ANAME target resolvability at create time; an unpublished in-zone target can't resolve
				"NAMEOCEAN",   // Also resolves the ALIAS target when it is saved.
			),
			tc("ALIAS at root",
				tr("foo", dnsv2.TypeA, "1.2.3.4"),
				alias("@", "foo"),
			),
		),

		testgroup("ALIAS on subdomain",
			not("TRANSIP"), // TransIP does support ALIAS records, but only for apex records (@)
			tc("ALIAS at subdomain", tr("test", "ALIAS", "foo.com.")),
			tc("change it", tr("test", "ALIAS", "foo2.com.")),
		),

		// AZURE features

		testgroup("AZURE_ALIAS_A",
			tc("create dependent A records",
				tr("foo.a", dnsv2.TypeA, "1.2.3.4"),
				tr("quux.a", dnsv2.TypeA, "2.3.4.5"),
			),
			tc("ALIAS to A record in same zone",
				tr("foo.a", dnsv2.TypeA, "1.2.3.4"),
				tr("quux.a", dnsv2.TypeA, "2.3.4.5"),
				tr("bar.a", "AZURE_ALIAS", fillTemplate(`A "/subscriptions/**subscription-id**/resourceGroups/**resource-group**/providers/Microsoft.Network/dnszones/**current-domain**/A/foo.a"`)),
			),
			tc("change aliasA",
				tr("foo.a", dnsv2.TypeA, "1.2.3.4"),
				tr("quux.a", dnsv2.TypeA, "2.3.4.5"),
				tr("bar.a", "AZURE_ALIAS", fillTemplate(`A "/subscriptions/**subscription-id**/resourceGroups/**resource-group**/providers/Microsoft.Network/dnszones/**current-domain**/A/quux.a"`)),
			),
			tc("change backA",
				tr("foo.a", dnsv2.TypeA, "1.2.3.4"),
				tr("quux.a", dnsv2.TypeA, "2.3.4.5"),
				tr("bar.a", "AZURE_ALIAS", fillTemplate(`A "/subscriptions/**subscription-id**/resourceGroups/**resource-group**/providers/Microsoft.Network/dnszones/**current-domain**/A/foo.a"`)),
			),
		),

		testgroup("AZURE_ALIAS_CNAME",
			tc("create dependent CNAME records",
				tr("foo.cname", dnsv2.TypeCNAME, "google.com."),
				tr("quux.cname", dnsv2.TypeCNAME, "google2.com."),
			),
			tc("ALIAS to CNAME record in same zone",
				tr("foo.cname", dnsv2.TypeCNAME, "google.com."),
				tr("quux.cname", dnsv2.TypeCNAME, "google2.com."),
				tr("bar.cname", "AZURE_ALIAS", fillTemplate(`CNAME "/subscriptions/**subscription-id**/resourceGroups/**resource-group**/providers/Microsoft.Network/dnszones/**current-domain**/CNAME/foo.cname"`)),
			),
			tc("change aliasCNAME",
				tr("foo.cname", dnsv2.TypeCNAME, "google.com."),
				tr("quux.cname", dnsv2.TypeCNAME, "google2.com."),
				tr("bar.cname", "AZURE_ALIAS", fillTemplate(`CNAME "/subscriptions/**subscription-id**/resourceGroups/**resource-group**/providers/Microsoft.Network/dnszones/**current-domain**/CNAME/quux.cname"`)),
			),
			tc("change backCNAME",
				tr("foo.cname", dnsv2.TypeCNAME, "google.com."),
				tr("quux.cname", dnsv2.TypeCNAME, "google2.com."),
				tr("bar.cname", "AZURE_ALIAS", fillTemplate(`CNAME "/subscriptions/**subscription-id**/resourceGroups/**resource-group**/providers/Microsoft.Network/dnszones/**current-domain**/CNAME/foo.cname"`)),
			),
		),

		// ROUTE53 features

		testgroup("R53_ALIAS2",
			tc("create dependent records",
				tr("kyle", dnsv2.TypeA, "1.2.3.4"),
				tr("cartman", dnsv2.TypeA, "2.3.4.5"),
			),
			tc("ALIAS to A record in same zone",
				tr("kyle", dnsv2.TypeA, "1.2.3.4"),
				tr("cartman", dnsv2.TypeA, "2.3.4.5"),
				tr("kenny", "R53_ALIAS", fillTemplate(`A kyle.**current-domain**. false ""`)),
			),
			tc("modify an r53 alias",
				tr("kyle", dnsv2.TypeA, "1.2.3.4"),
				tr("cartman", dnsv2.TypeA, "2.3.4.5"),
				tr("kenny", "R53_ALIAS", fillTemplate(`A cartman.**current-domain**. false ""`)),
			),
		),

		testgroup("R53_ALIAS_ORDER",
			tc("create target cnames",
				tr("dev-system18", dnsv2.TypeCNAME, "ec2-54-91-33-155.compute-1.amazonaws.com."),
				tr("dev-system19", dnsv2.TypeCNAME, "ec2-54-91-99-999.compute-1.amazonaws.com."),
			),
			tc("add an alias to 18",
				tr("dev-system18", dnsv2.TypeCNAME, "ec2-54-91-33-155.compute-1.amazonaws.com."),
				tr("dev-system19", dnsv2.TypeCNAME, "ec2-54-91-99-999.compute-1.amazonaws.com."),
				tr("dev-system", "R53_ALIAS", fillTemplate(`CNAME dev-system18.**current-domain**. false ""`)),
			),
			tc("modify alias to 19",
				tr("dev-system18", dnsv2.TypeCNAME, "ec2-54-91-33-155.compute-1.amazonaws.com."),
				tr("dev-system19", dnsv2.TypeCNAME, "ec2-54-91-99-999.compute-1.amazonaws.com."),
				tr("dev-system", "R53_ALIAS", fillTemplate(`CNAME dev-system19.**current-domain**. false ""`)),
			),
			tc("remove alias",
				tr("dev-system18", dnsv2.TypeCNAME, "ec2-54-91-33-155.compute-1.amazonaws.com."),
				tr("dev-system19", dnsv2.TypeCNAME, "ec2-54-91-99-999.compute-1.amazonaws.com."),
			),
			tc("add an alias back",
				tr("dev-system18", dnsv2.TypeCNAME, "ec2-54-91-33-155.compute-1.amazonaws.com."),
				tr("dev-system19", dnsv2.TypeCNAME, "ec2-54-91-99-999.compute-1.amazonaws.com."),
				tr("dev-system", "R53_ALIAS", fillTemplate(`CNAME dev-system19.**current-domain**. false ""`)),
			),
			tc("remove cnames",
				tr("dev-system", "R53_ALIAS", fillTemplate(`CNAME dev-system19.**current-domain**. false ""`)),
			),
		),

		testgroup("R53_ALIAS_CNAME",
			tc("create alias+cname in one step",
				tr("dev-system", "R53_ALIAS", fillTemplate(`CNAME dev-system18.**current-domain**. false ""`)),
				tr("dev-system18", dnsv2.TypeCNAME, "ec2-54-91-33-155.compute-1.amazonaws.com."),
			),
		),

		testgroup("R53_ALIAS_Loop",
			// This will always be skipped because rejectifTargetEqualsLabel
			// will always flag it as not permitted.
			// See https://github.com/DNSControl/dnscontrol/issues/2107
			tc("loop should fail",
				tr("test-islandora", "R53_ALIAS", fillTemplate(`CNAME test-islandora.**current-domain**. false ""`)),
			),
		),

		// Bug https://github.com/DNSControl/dnscontrol/issues/2285
		testgroup("R53_alias pre-existing",
			tc("Create some records",
				tr("dev-system", "R53_ALIAS", fillTemplate(`CNAME dev-system18.**current-domain**. false ""`)),
				tr("dev-system18", dnsv2.TypeCNAME, "ec2-54-91-33-155.compute-1.amazonaws.com."),
			),
			tc("Add a new record - ignoring foo",
				tr("bar", dnsv2.TypeA, "1.2.3.4"),
				ignoreName("dev-system*"),
			),
		),

		testgroup("R53_alias evaluate_target_health",
			tc("Create alias and cname",
				tr("test-record", "R53_ALIAS", fillTemplate(`CNAME test-record-1.**current-domain**. false ""`)),
				tr("test-record-1", dnsv2.TypeCNAME, "ec2-54-91-33-155.compute-1.amazonaws.com."),
			),
			tc("modify evaluate target health",
				tr("test-record", "R53_ALIAS", fillTemplate(`CNAME test-record-1.**current-domain**. true ""`)),
				tr("test-record-1", dnsv2.TypeCNAME, "ec2-54-91-33-155.compute-1.amazonaws.com."),
			),
		),

		// Bug https://github.com/DNSControl/dnscontrol/issues/3493
		// Summary: R53_ALIAS -> CNAME conversion doesn't work.
		testgroup("R53_B3493",
			// Create the R53_ALIAS:
			tc("b3493 create alias+cname in one step",
				tr("dev-system", "R53_ALIAS", fillTemplate(`CNAME dev-system18.**current-domain**. false ""`)),
				tr("dev-system18", dnsv2.TypeCNAME, "ec2-54-91-33-155.compute-1.amazonaws.com."),
			),
			// Convert R53_ALIAS -> CNAME.
			tc("convert r53alias to cname",
				tr("dev-system", dnsv2.TypeCNAME, fillTemplate("dev-system18.**current-domain**.")),
				tr("dev-system18", dnsv2.TypeCNAME, "ec2-54-91-33-155.compute-1.amazonaws.com."),
			),
		),
		// Verify CNAME -> R53_ALIAS works too. (not part of the bug, but worth verifying)
		testgroup("R53_B3493_REV",
			// Create the CNAME
			tc("b3493 create cnames",
				tr("dev-system", dnsv2.TypeCNAME, fillTemplate("dev-system18.**current-domain**.")),
				tr("dev-system18", dnsv2.TypeCNAME, "ec2-54-91-33-155.compute-1.amazonaws.com."),
			),
			// Convert CNAME -> R53_ALIAS.
			tc("convert cname to r53_alias",
				tr("dev-system", "R53_ALIAS", fillTemplate(`CNAME dev-system18.**current-domain**. false ""`)),
				tr("dev-system18", dnsv2.TypeCNAME, "ec2-54-91-33-155.compute-1.amazonaws.com."),
			),
		),

		// Route 53 weighted routing
		testgroup("R53_WEIGHT",
			only("ROUTE53"),
			tc("create weighted A records",
				tr("weighted", "A", "1.2.3.4", withMeta("r53_weight", "70", "r53_set_identifier", "web1")),
				tr("weighted", "A", "5.6.7.8", withMeta("r53_weight", "30", "r53_set_identifier", "web2")),
			),
			tc("change weight",
				tr("weighted", "A", "1.2.3.4", withMeta("r53_weight", "50", "r53_set_identifier", "web1")),
				tr("weighted", "A", "5.6.7.8", withMeta("r53_weight", "50", "r53_set_identifier", "web2")),
			),
			tc("change target of one weighted record",
				tr("weighted", "A", "9.10.11.12", withMeta("r53_weight", "50", "r53_set_identifier", "web1")),
				tr("weighted", "A", "5.6.7.8", withMeta("r53_weight", "50", "r53_set_identifier", "web2")),
			),
			tc("delete one weighted record",
				tr("weighted", "A", "5.6.7.8", withMeta("r53_weight", "50", "r53_set_identifier", "web2")),
			),
			tc("add back and change set identifier",
				tr("weighted", "A", "9.10.11.12", withMeta("r53_weight", "50", "r53_set_identifier", "primary")),
				tr("weighted", "A", "5.6.7.8", withMeta("r53_weight", "50", "r53_set_identifier", "secondary")),
			),
		),

		testgroup("R53_WEIGHT_CNAME",
			only("ROUTE53"),
			tc("create weighted CNAME records",
				tr("cdn", "CNAME", "east.cdn.example.com.", withMeta("r53_weight", "70", "r53_set_identifier", "east")),
				tr("cdn", "CNAME", "west.cdn.example.com.", withMeta("r53_weight", "30", "r53_set_identifier", "west")),
			),
			tc("modify weighted CNAME",
				tr("cdn", "CNAME", "east.cdn.example.com.", withMeta("r53_weight", "50", "r53_set_identifier", "east")),
				tr("cdn", "CNAME", "west.cdn.example.com.", withMeta("r53_weight", "50", "r53_set_identifier", "west")),
			),
		),

		testgroup("R53_WEIGHT_MIXED",
			only("ROUTE53"),
			tc("create weighted and non-weighted records",
				tr("normal", dnsv2.TypeA, "1.2.3.4"),
				tr("weighted", "A", "5.6.7.8", withMeta("r53_weight", "70", "r53_set_identifier", "web1")),
				tr("weighted", "A", "9.10.11.12", withMeta("r53_weight", "30", "r53_set_identifier", "web2")),
			),
			tc("modify weighted, keep non-weighted",
				tr("normal", dnsv2.TypeA, "1.2.3.4"),
				tr("weighted", "A", "5.6.7.8", withMeta("r53_weight", "50", "r53_set_identifier", "web1")),
				tr("weighted", "A", "9.10.11.12", withMeta("r53_weight", "50", "r53_set_identifier", "web2")),
			),
		),

		// Route 53 geolocation routing
		testgroup("R53_GEOLOCATION",
			only("ROUTE53"),
			tc("create geolocated A records",
				tr("geo", dnsv2.TypeA, "192.0.2.1", withMeta("r53_set_identifier", "de", "r53_geo_country", "DE")),
				tr("geo", dnsv2.TypeA, "192.0.2.2", withMeta("r53_set_identifier", "eu", "r53_geo_continent", "EU")),
				tr("geo", dnsv2.TypeA, "192.0.2.3", withMeta("r53_set_identifier", "ca", "r53_geo_country", "US", "r53_geo_subdivision", "CA")),
				tr("geo", dnsv2.TypeA, "192.0.2.4", withMeta("r53_set_identifier", "default", "r53_geo_country", "*")),
			),
			tc("change target IP",
				tr("geo", dnsv2.TypeA, "192.0.2.11", withMeta("r53_set_identifier", "de", "r53_geo_country", "DE")),
				tr("geo", dnsv2.TypeA, "192.0.2.2", withMeta("r53_set_identifier", "eu", "r53_geo_continent", "EU")),
				tr("geo", dnsv2.TypeA, "192.0.2.3", withMeta("r53_set_identifier", "ca", "r53_geo_country", "US", "r53_geo_subdivision", "CA")),
				tr("geo", dnsv2.TypeA, "192.0.2.4", withMeta("r53_set_identifier", "default", "r53_geo_country", "*")),
			),
			tc("swap country and continent and rename the default set identifier",
				tr("geo", dnsv2.TypeA, "192.0.2.11", withMeta("r53_set_identifier", "de", "r53_geo_continent", "EU")),
				tr("geo", dnsv2.TypeA, "192.0.2.2", withMeta("r53_set_identifier", "eu", "r53_geo_country", "DE")),
				tr("geo", dnsv2.TypeA, "192.0.2.3", withMeta("r53_set_identifier", "ca", "r53_geo_country", "US", "r53_geo_subdivision", "NY")),
				tr("geo", dnsv2.TypeA, "192.0.2.4", withMeta("r53_set_identifier", "fallback", "r53_geo_country", "*")),
			),
			tc("switch geolocation to simple A",
				tr("geo", dnsv2.TypeA, "192.0.2.99"),
			),
			tc("switch simple A to geolocation",
				tr("geo", dnsv2.TypeA, "192.0.2.1", withMeta("r53_set_identifier", "eu", "r53_geo_continent", "EU")),
				tr("geo", dnsv2.TypeA, "192.0.2.4", withMeta("r53_set_identifier", "default", "r53_geo_country", "*")),
			),
			tc("switch geolocation to weighted A",
				tr("geo", dnsv2.TypeA, "192.0.2.1", withMeta("r53_weight", "70", "r53_set_identifier", "web1")),
				tr("geo", dnsv2.TypeA, "192.0.2.4", withMeta("r53_weight", "30", "r53_set_identifier", "web2")),
			),
			tc("switch weighted A to geolocation",
				tr("geo", dnsv2.TypeA, "192.0.2.1", withMeta("r53_set_identifier", "eu", "r53_geo_continent", "EU")),
				tr("geo", dnsv2.TypeA, "192.0.2.4", withMeta("r53_set_identifier", "default", "r53_geo_country", "*")),
			),
			tc("delete geolocated A records and create geolocated CNAME records",
				tr("geocname", dnsv2.TypeCNAME, "eu.example.com.", withMeta("r53_set_identifier", "eu", "r53_geo_continent", "EU")),
				tr("geocname", dnsv2.TypeCNAME, "default.example.com.", withMeta("r53_set_identifier", "default", "r53_geo_country", "*")),
			),
		),

		testgroup("R53_GEOLOCATION_ALIAS",
			only("ROUTE53"),
			tc("create targets and geolocated R53_ALIAS records",
				tr("geo-t1", dnsv2.TypeA, "192.0.2.10"),
				tr("geo-t2", dnsv2.TypeA, "192.0.2.20"),
				tr("geoalias", "R53_ALIAS", fillTemplate(`A geo-t1.**current-domain**. false ""`), withMeta("r53_set_identifier", "eu", "r53_geo_continent", "EU")),
				tr("geoalias", "R53_ALIAS", fillTemplate(`A geo-t2.**current-domain**. false ""`), withMeta("r53_set_identifier", "default", "r53_geo_country", "*")),
			),
			tc("replace geolocated alias target and delete old target",
				tr("geo-t2", dnsv2.TypeA, "192.0.2.20"),
				tr("geo-t3", dnsv2.TypeA, "192.0.2.30"),
				tr("geoalias", "R53_ALIAS", fillTemplate(`A geo-t3.**current-domain**. false ""`), withMeta("r53_set_identifier", "eu2", "r53_geo_continent", "EU")),
				tr("geoalias", "R53_ALIAS", fillTemplate(`A geo-t2.**current-domain**. false ""`), withMeta("r53_set_identifier", "default", "r53_geo_country", "*")),
			),
			tc("switch alias to plain A at same set identifier",
				tr("geo-t2", dnsv2.TypeA, "192.0.2.20"),
				tr("geo-t3", dnsv2.TypeA, "192.0.2.30"),
				tr("geoalias", dnsv2.TypeA, "192.0.2.50", withMeta("r53_set_identifier", "eu2", "r53_geo_continent", "EU")),
				tr("geoalias", "R53_ALIAS", fillTemplate(`A geo-t2.**current-domain**. false ""`), withMeta("r53_set_identifier", "default", "r53_geo_country", "*")),
			),
		),

		// Tencent Cloud DNSPod resolution lines and weighted routing.
		// China site line list: https://cloud.tencent.com/document/product/1427/56167
		testgroup("TENCENTDNS_LINE_WEIGHT",
			only("TENCENTDNS"),
			alltrue(!strings.EqualFold(globalCfg["site"], "intl")),
			tc("create records on the default and telecom lines",
				tr("tencent-line", dnsv2.TypeA, "1.2.3.4"),
				tr("tencent-line", dnsv2.TypeA, "1.2.3.4", withMeta("tencentdns_line", "电信")),
			),
			tc("change the telecom record value",
				tr("tencent-line", dnsv2.TypeA, "1.2.3.4"),
				tr("tencent-line", dnsv2.TypeA, "5.6.7.8", withMeta("tencentdns_line", "电信")),
			),
			tc("change the record line",
				tr("tencent-line", dnsv2.TypeA, "1.2.3.4"),
				tr("tencent-line", dnsv2.TypeA, "5.6.7.8", withMeta("tencentdns_line", "联通")),
			),
			tc("delete line metadata",
				tr("tencent-line", dnsv2.TypeA, "1.2.3.4"),
				tr("tencent-line", dnsv2.TypeA, "5.6.7.8"),
			),
			tc("restore line metadata",
				tr("tencent-line", dnsv2.TypeA, "1.2.3.4"),
				tr("tencent-line", dnsv2.TypeA, "5.6.7.8", withMeta("tencentdns_line", "电信")),
			),
			tc("delete only the line-specific record",
				tr("tencent-line", dnsv2.TypeA, "1.2.3.4"),
			),
			tcEmptyZone(),
			tc("create weighted records",
				tr("tencent-weight", dnsv2.TypeA, "1.2.3.4", withMeta("tencentdns_weight", "80")),
				tr("tencent-weight", dnsv2.TypeA, "5.6.7.8", withMeta("tencentdns_weight", "20")),
			),
			tc("change weights",
				tr("tencent-weight", dnsv2.TypeA, "1.2.3.4", withMeta("tencentdns_weight", "50")),
				tr("tencent-weight", dnsv2.TypeA, "5.6.7.8", withMeta("tencentdns_weight", "50")),
			),
			tc("delete weight metadata",
				tr("tencent-weight", dnsv2.TypeA, "1.2.3.4"),
				tr("tencent-weight", dnsv2.TypeA, "5.6.7.8"),
			),
			tc("explicit zero weights are equivalent to omitted weights",
				tr("tencent-weight", dnsv2.TypeA, "1.2.3.4", withMeta("tencentdns_weight", "0")),
				tr("tencent-weight", dnsv2.TypeA, "5.6.7.8", withMeta("tencentdns_weight", "0")),
			).ExpectNoChanges(),
		),

		// R53_WEIGHT_HEALTH_CHECK: Not included as an integration test because
		// health checks are external AWS resources that must be pre-provisioned.
		// The R53_HEALTH_CHECK_ID modifier is tested implicitly through the
		// provider code and audit validation.

		// CLOUDFLAREAPI features

		// CLOUDFLAREAPI: Redirects:

		// go test -v -args -verbose -profile CLOUDFLAREAPI -cfredirect=true  // Convert: Test Single Redirects

		// This test is commented out because of this error:
		// "helpers_integration_test.go:241: not entitled: the use of operator Matches is not allowed, a Business plan or a WAF Advanced plan is required"
		// There's no obvious way to have this test only run when a Business plan is used.
		// testgroup("CF_REDIRECT_CONVERT",
		// 	only("CLOUDFLAREAPI"),
		// 	alltrue(cfSingleRedirectEnabled()),
		// 	tc("start301", cfRedir("cnn.**current-domain**/*", "https://www.cnn.com/$1")),
		// 	tc("convert302", cfRedirTemp("cnn.**current-domain**/*", "https://www.cnn.com/$1")),
		// ),

		testgroup("CLOUDFLAREAPI_SINGLE_REDIRECT",
			only("CLOUDFLAREAPI"),
			alltrue(cfSingleRedirectEnabled()),
			tc("start301", cfSingleRedirect(`name1`, `301`, `http.host eq "cnn.slackoverflow.com"`, `concat("https://www.cnn.com", http.request.uri.path)`)),
			tc("changecode", cfSingleRedirect(`name1`, `302`, `http.host eq "cnn.slackoverflow.com"`, `concat("https://www.cnn.com", http.request.uri.path)`)),
			tc("changewhen", cfSingleRedirect(`name1`, `302`, `http.host eq "msnbc.slackoverflow.com"`, `concat("https://www.cnn.com", http.request.uri.path)`)),
			tc("changethen", cfSingleRedirect(`name1`, `302`, `http.host eq "msnbc.slackoverflow.com"`, `concat("https://www.msnbc.com", http.request.uri.path)`)),
			tc("changename", cfSingleRedirect(`name1bis`, `302`, `http.host eq "msnbc.slackoverflow.com"`, `concat("https://www.msnbc.com", http.request.uri.path)`)),
		),

		// CLOUDFLAREAPI: PROXY

		testgroup("CF_PROXY A create",
			only("CLOUDFLAREAPI"),
			tc("proxyoff", tr("prxy", dnsv2.TypeA, "174.136.107.111", withMeta("cloudflare_proxy", "off"))), tcEmptyZone(),
			tc("proxyon", tr("prxy", dnsv2.TypeA, "174.136.107.111", withMeta("cloudflare_proxy", "on"))), tcEmptyZone(),
		),

		testgroup("CF_PROXY A off to on",
			only("CLOUDFLAREAPI"),
			tc("proxyoff", tr("prxy", dnsv2.TypeA, "174.136.107.111", withMeta("cloudflare_proxy", "off"))), tc("proxyon", tr("prxy", dnsv2.TypeA, "174.136.107.111", withMeta("cloudflare_proxy", "on"))),
		),

		testgroup("CF_PROXY A on to off",
			only("CLOUDFLAREAPI"),
			tc("proxyon", tr("prxy", dnsv2.TypeA, "174.136.107.111", withMeta("cloudflare_proxy", "on"))), tc("proxyoff", tr("prxy", dnsv2.TypeA, "174.136.107.111", withMeta("cloudflare_proxy", "off"))),
		),

		testgroup("CF_PROXY CNAME create",
			only("CLOUDFLAREAPI"),
			tc("cproxyoff", tr("cproxy", dnsv2.TypeCNAME, "example.com.", withMeta("cloudflare_proxy", "off"))), tcEmptyZone(),
			tc("cproxyon", tr("cproxy", dnsv2.TypeCNAME, "example.com.", withMeta("cloudflare_proxy", "on"))), tcEmptyZone(),
		),

		testgroup("CF_PROXY CNAME off to on",
			only("CLOUDFLAREAPI"),
			tc("cproxyoff", tr("cproxy", dnsv2.TypeCNAME, "example.com.", withMeta("cloudflare_proxy", "off"))), tc("cproxyon", tr("cproxy", dnsv2.TypeCNAME, "example.com.", withMeta("cloudflare_proxy", "on"))),
		),

		testgroup("CF_PROXY CNAME on to off",
			only("CLOUDFLAREAPI"),
			tc("cproxyon", tr("cproxy", dnsv2.TypeCNAME, "example.com.", withMeta("cloudflare_proxy", "on"))), tc("cproxyoff", tr("cproxy", dnsv2.TypeCNAME, "example.com.", withMeta("cloudflare_proxy", "off"))),
		),

		// CLOUDFLAREAPI: CNAME FLATTENING (requires paid plan)

		testgroup("CF_CNAME_FLATTEN create",
			only("CLOUDFLAREAPI"),
			alltrue(*enableCFFlatten),
			tc("flattenoff", tr("cflatten", dnsv2.TypeCNAME, "example.com.", withMeta("cloudflare_cname_flatten", "off"))), tcEmptyZone(),
			tc("flattenon", tr("cflatten", dnsv2.TypeCNAME, "example.com.", withMeta("cloudflare_cname_flatten", "on"))), tcEmptyZone(),
		),

		testgroup("CF_CNAME_FLATTEN off to on",
			only("CLOUDFLAREAPI"),
			alltrue(*enableCFFlatten),
			tc("flattenoff", tr("cflatten", dnsv2.TypeCNAME, "example.com.", withMeta("cloudflare_cname_flatten", "off"))), tc("flattenon", tr("cflatten", dnsv2.TypeCNAME, "example.com.", withMeta("cloudflare_cname_flatten", "on"))),
		),

		testgroup("CF_CNAME_FLATTEN on to off",
			only("CLOUDFLAREAPI"),
			alltrue(*enableCFFlatten),
			tc("flattenon", tr("cflatten", dnsv2.TypeCNAME, "example.com.", withMeta("cloudflare_cname_flatten", "on"))), tc("flattenoff", tr("cflatten", dnsv2.TypeCNAME, "example.com.", withMeta("cloudflare_cname_flatten", "off"))),
		),

		// CLOUDFLAREAPI: COMMENTS (works on all plans)

		testgroup("CF_COMMENT create",
			only("CLOUDFLAREAPI"),
			domainMeta(map[string]string{"cloudflare_manage_comments": "true"}),
			tc("comment_create", tr("cmnt", dnsv2.TypeA, "174.136.107.111", withMeta("cloudflare_comment", "Test comment"))),
			tc("comment_change", tr("cmnt", dnsv2.TypeA, "174.136.107.111", withMeta("cloudflare_comment", "Changed comment"))),
			tc("comment_remove", tr("cmnt", dnsv2.TypeA, "174.136.107.111")),
		),

		// CLOUDFLAREAPI: TAGS (requires paid plan)

		testgroup("CF_TAGS create",
			only("CLOUDFLAREAPI"),
			alltrue(*enableCFTags),
			domainMeta(map[string]string{"cloudflare_manage_tags": "true"}),
			tc("tags_create", tr("tags", dnsv2.TypeA, "174.136.107.111", withMeta("cloudflare_tags", "tag1,tag2"))),
			tc("tags_change", tr("tags", dnsv2.TypeA, "174.136.107.111", withMeta("cloudflare_tags", "tag2,tag3"))),
			tc("tags_remove", tr("tags", dnsv2.TypeA, "174.136.107.111")),
		),

		testgroup("CF_WORKER_ROUTE",
			only("CLOUDFLAREAPI"),
			alltrue(*enableCFWorkers),
			// TODO(fdcastel): Add worker scripts via api call before test execution
			tc("simple", tr("@", "CF_WORKER_ROUTE", fillTemplate(`"cnn.**current-domain**/*" "dnscontrol_integrationtest_cnn"`), withTTL(1))),
			tc("changeScript", tr("@", "CF_WORKER_ROUTE", fillTemplate(`"cnn.**current-domain**/*" "dnscontrol_integrationtest_msnbc"`), withTTL(1))),
			tc("changePattern", tr("@", "CF_WORKER_ROUTE", fillTemplate(`"cable.**current-domain**/*" "dnscontrol_integrationtest_msnbc"`), withTTL(1))),
			tcEmptyZone(),
			tc("createMultiple",
				tr("@", "CF_WORKER_ROUTE", fillTemplate(`"cnn.**current-domain**/*" "dnscontrol_integrationtest_cnn"`), withTTL(1)),
				tr("@", "CF_WORKER_ROUTE", fillTemplate(`"msnbc.**current-domain**/*" "dnscontrol_integrationtest_msnbc"`), withTTL(1)),
			),
			tc("addOne",
				tr("@", "CF_WORKER_ROUTE", fillTemplate(`"msnbc.**current-domain**/*" "dnscontrol_integrationtest_msnbc"`), withTTL(1)),
				tr("@", "CF_WORKER_ROUTE", fillTemplate(`"cnn.**current-domain**/*" "dnscontrol_integrationtest_cnn"`), withTTL(1)),
				tr("@", "CF_WORKER_ROUTE", fillTemplate(`"api.**current-domain**/cnn/*" "dnscontrol_integrationtest_cnn"`), withTTL(1)),
			),
			tc("changeOne",
				tr("@", "CF_WORKER_ROUTE", fillTemplate(`"msn.**current-domain**/*" "dnscontrol_integrationtest_msnbc"`), withTTL(1)),
				tr("@", "CF_WORKER_ROUTE", fillTemplate(`"cnn.**current-domain**/*" "dnscontrol_integrationtest_cnn"`), withTTL(1)),
				tr("@", "CF_WORKER_ROUTE", fillTemplate(`"api.**current-domain**/cnn/*" "dnscontrol_integrationtest_cnn"`), withTTL(1)),
			),
			tc("deleteOne",
				tr("@", "CF_WORKER_ROUTE", fillTemplate(`"msn.**current-domain**/*" "dnscontrol_integrationtest_msnbc"`), withTTL(1)),
				tr("@", "CF_WORKER_ROUTE", fillTemplate(`"api.**current-domain**/cnn/*" "dnscontrol_integrationtest_cnn"`), withTTL(1)),
			),
		),

		testgroup("ADGUARDHOME_A_PASSTHROUGH",
			only("ADGUARDHOME"),
			tc("simple", tr("foo", "ADGUARDHOME_A_PASSTHROUGH", `""`)),
		),

		testgroup("ADGUARDHOME_AAAA_PASSTHROUGH",
			only("ADGUARDHOME"),
			tc("simple", tr("foo", "ADGUARDHOME_AAAA_PASSTHROUGH", `""`)),
		),

		// MikroTik RouterOS features

		testgroup("MIKROTIK_FWD",
			only("MIKROTIK"),
			tc("create FWD record",
				tr("internal", "MIKROTIK_FWD", "10.0.0.1"),
			),
			tc("change FWD target",
				tr("internal", "MIKROTIK_FWD", "10.0.0.2"),
			),
			tc("FWD with match_subdomain",
				tr("internal", "MIKROTIK_FWD", "10.0.0.2", withMeta("match_subdomain", "true")),
			),
			tc("FWD with address_list",
				tr("internal", "MIKROTIK_FWD", "10.0.0.2", withMeta("address_list", "mylist")),
			),
			tc("FWD with comment",
				tr("internal", "MIKROTIK_FWD", "10.0.0.2", withMeta("comment", "test forward")),
			),
			tc("multiple FWD records",
				tr("internal", "MIKROTIK_FWD", "10.0.0.2"),
				tr("vpn", "MIKROTIK_FWD", "192.168.1.1"),
			),
			tc("delete one FWD",
				tr("vpn", "MIKROTIK_FWD", "192.168.1.1"),
			),
		),

		testgroup("MIKROTIK_NXDOMAIN",
			only("MIKROTIK"),
			tc("create NXDOMAIN",
				mikrotikNxdomain("blocked"),
			),
			tc("multiple NXDOMAIN",
				mikrotikNxdomain("blocked"),
				mikrotikNxdomain("ads"),
			),
			tc("delete one NXDOMAIN",
				mikrotikNxdomain("ads"),
			),
		),

		testgroup("MIKROTIK_METADATA",
			only("MIKROTIK"),
			tc("A record with comment",
				tr("meta", dnsv2.TypeA, "1.2.3.4", withMeta("comment", "test comment")),
			),
			tc("change comment",
				tr("meta", dnsv2.TypeA, "1.2.3.4", withMeta("comment", "updated comment")),
			),
			tc("A with match_subdomain",
				tr("wildmeta", dnsv2.TypeA, "1.2.3.4", withMeta("match_subdomain", "true")),
			),
		),

		// VERCEL features(?)

		// Turns out that Vercel does support whitespace in the CAA record,
		// but it only supports `cansignhttpexchanges` field, all other fields,
		// `validationmethods`, `accounturi` are not supported
		//
		// In order to test the `CAA whitespace` capabilities and quirks, let's go!
		testgroup("VERCEL CAA whitespace - cansignhttpexchanges",
			only(
				"VERCEL",
			),
			tc("CAA whitespace - cansignhttpexchanges", tr("@", dnsv2.TypeCAA, `128 issue "digicert.com; cansignhttpexchanges=yes"`)),
		),

		// OVH features

		testgroup("structured TXT",
			only("OVH"),
			tc("Create TXT",
				tr("spf", dnsv2.TypeTXT, `"v=spf1 ip4:99.99.99.99 -all"`),
				tr("dkim._domainkey", dnsv2.TypeTXT, `"v=DKIM1;t=s;p=MIGfMA0GCSqGSIb3DQEBAQUAA4GNADCBiQKBgQCzwOUgwGWVIwQG8PBl89O37BdaoqEd/rT6r/Iot4PidtPJkPbVxWRi0mUgduAnsO8zHCz2QKAd5wPe9+l+Stwy6e0h27nAOkI/Edx3qwwWqWSUfwfIBWZG+lrFrhWgSIWCj2/TMkMMzBZJdhVszCzdGQiNPkGvKgjfqW5T0TZt0QIDAQAB"`),
				tr("_dmarc", dnsv2.TypeTXT, `"v=DMARC1; p=none; rua=mailto:dmarc@yourdomain.com"`)),
			tc("Update TXT",
				tr("spf", dnsv2.TypeTXT, `"v=spf1 a mx -all"`),
				tr("dkim._domainkey", dnsv2.TypeTXT, `"v=DKIM1;t=s;p=MIGfMA0GCSqGSIb3DQEBAQUAA4GNADCBiQKBgQDk72yk6UML8LGIXFobhvx6UDUntqGzmyie2FLMyrOYk1C7CVYR139VMbO9X1rFvZ8TaPnMCkMbuEGWGgWNc27MLYKfI+wP/SYGjRS98TNl9wXxP8tPfr6id5gks95sEMMaYTu8sctnN6sBOvr4hQ2oipVcBn/oxkrfhqvlcat5gQIDAQAB"`),
				tr("_dmarc", dnsv2.TypeTXT, `"v=DMARC1; p=none; rua=mailto:dmarc@example.com"`)),
		),

		testgroup("structured TXT as native records",
			only("OVH"),
			tc("Create native OVH records",
				tr("spf", dnsv2.TypeTXT, `"v=spf1 ip4:99.99.99.99 -all"`, withMeta("create_ovh_native_record", "SPF")),
				tr("dkim._domainkey", dnsv2.TypeTXT, `"v=DKIM1;t=s;p=MIGfMA0GCSqGSIb3DQEBAQUAA4GNADCBiQKBgQCzwOUgwGWVIwQG8PBl89O37BdaoqEd/rT6r/Iot4PidtPJkPbVxWRi0mUgduAnsO8zHCz2QKAd5wPe9+l+Stwy6e0h27nAOkI/Edx3qwwWqWSUfwfIBWZG+lrFrhWgSIWCj2/TMkMMzBZJdhVszCzdGQiNPkGvKgjfqW5T0TZt0QIDAQAB"`, withMeta("create_ovh_native_record", "DKIM")),
				tr("_dmarc", dnsv2.TypeTXT, `"v=DMARC1; p=none; rua=mailto:dmarc@yourdomain.com"`, withMeta("create_ovh_native_record", "DMARC"))),
			tc("Update native OVH records",
				tr("spf", dnsv2.TypeTXT, `"v=spf1 a mx -all"`, withMeta("create_ovh_native_record", "SPF")),
				tr("dkim._domainkey", dnsv2.TypeTXT, `"v=DKIM1;t=s;p=MIGfMA0GCSqGSIb3DQEBAQUAA4GNADCBiQKBgQDk72yk6UML8LGIXFobhvx6UDUntqGzmyie2FLMyrOYk1C7CVYR139VMbO9X1rFvZ8TaPnMCkMbuEGWGgWNc27MLYKfI+wP/SYGjRS98TNl9wXxP8tPfr6id5gks95sEMMaYTu8sctnN6sBOvr4hQ2oipVcBn/oxkrfhqvlcat5gQIDAQAB"`, withMeta("create_ovh_native_record", "DKIM")),
				tr("_dmarc", dnsv2.TypeTXT, `"v=DMARC1; p=none; rua=mailto:dmarc@example.com"`, withMeta("create_ovh_native_record", "DMARC"))),
			tc("Create native OVH DKIM record longer than 255 bytes",
				tr("dkimbig._domainkey", dnsv2.TypeTXT, `"v=DKIM1; t=s; p=MIIBIjANBgkqhkiG9w0BAQEFAAOCAQ8AMIIBCgKCAQEAtNHHaHjrlPU5hvNyp5LKkhINqUNo3rwvHP3RMYvBMdxs0W34SLMc52QSn+O8QN5P2rU9Hs3qiD5kaIjGfU77EwMnrUh0MhRgWPKED5R66/BXYh9tIv9aLBeGgrO8Tj1zvW2CO9HI9V5TcuEe8OKgY4EvtuBtlgG7DbM2fwm2VL9nbvM15hxQjAkDxfDNBLMXozs" "k86Fp9EzOwtUykRH1VoCusC0qYqmOMpPknDoJ2vJKZMm1Cpx0ICnsdWbmLVKPpgdBdj28jCXU/bm4jvXcSL9oGb3rBxVmpsgA+JHEZH2XMbDDzHjLnH7DsavP/Xth19KA/opQ4h6vFxAQOX+yzQIDAQAB"`, withMeta("create_ovh_native_record", "DKIM"))),
		),

		// CLOUDNS features

		// NB(tlim): This is disabled because we don't have access to an account
		// with this feature. Neither Free nor Premium include it.
		//
		// You know your account has geodns enabled if this outputs: "1"
		// curl -X POST https://api.cloudns.net/dns/is-geodns-available.json -d "auth-id=YOUR_ID" -d "auth-password=YOUR_PASSWORD" | jq .
		//
		// testgroup("CLOUDNS geodns tests",
		// 	only("CLOUDNS"),
		// 	tc("Add record with geodns code", tr("@", dnsv2.TypeA, "1.2.3.4", withMeta("cloudns_geodns_code", "US"))),
		// 	tc("Update record with default geodns code", tr("@", dnsv2.TypeA, "1.2.3.4", withMeta("cloudns_geodns_code", "DEFAULT"))),
		// 	tc("Update record with geodns code", tr("@", dnsv2.TypeA, "1.2.3.4", withMeta("cloudns_geodns_code", "BR"))),
		// 	tc("Delete metadata from record", tr("@", dnsv2.TypeA, "1.2.3.4")),
		// 	tc("Update a record with the value DEFAULT after removing the metadata should do nothing", tr("@", dnsv2.TypeA, "1.2.3.4", withMeta("cloudns_geodns_code", "DEFAULT"))).ExpectNoChanges(),
		// ),

		// PORKBUN features

		testgroup("PORKBUN url forwarding tests",
			only("PORKBUN"),
			tc("Add a urlfwd", tr("urlfwd1", "PORKBUN_URLFWD", `"http://example.com"`)),
			tc("Update a urlfwd with metadata", tr("urlfwd1", "PORKBUN_URLFWD", `"http://example.com"`, withMeta(
				"type", "permanent",
				"includePath", "yes",
				"wildcard", "no",
			))),
			tc("Add a url", tr("urlfwd2", "URL", `"http://example.com"`)),
			tc("Update a url with metadata", tr("urlfwd2", "URL", `"http://example.com"`, withMeta(
				"includePath", "yes",
				"wildcard", "no",
			))),
			tc("Add a url301", tr("urlfwd3", "URL301", `"http://example.com"`)),
			tc("Update a url with metadata", tr("urlfwd3", "URL301", `"http://example.com"`, withMeta(
				"includePath", "yes",
				"wildcard", "no",
			))),
		),

		// DOMAINNAMESHOP features

		testgroup("DOMAINNAMESHOP url forwarding tests",
			only("DOMAINNAMESHOP"),
			tc("Add a URL forward", tr("fwd", "URL", `"https://example.com"`)),
			tc("Change URL target", tr("fwd", "URL", `"https://example.org/path"`)),
			tc("Change URL to FRAME", tr("fwd", "FRAME", `"https://example.org/path"`)),
			tc("Add apex forward",
				tr("@", "URL", `"https://example.com"`),
				tr("fwd", "FRAME", `"https://example.org/path"`),
			),
			tc("Replace forward with A record", tr("@", "URL", `"https://example.com"`), tr("fwd", dnsv2.TypeA, "1.2.3.4")),
			tc("Replace A record with forward", tr("@", "URL", `"https://example.com"`), tr("fwd", "URL", `"https://example.com"`)),
		),

		// GCORE features

		testgroup("GCORE metadata tests",
			only("GCORE"),
			tc("Add record with metadata", tr("@", dnsv2.TypeA, "1.2.3.4", withMeta(
				"gcore_filters", "geodistance,false;first_n,false,2",
				"gcore_asn", "1234,2345",
				"gcore_continents", "as,na,an,sa,oc,eu,af",
				"gcore_countries", "cn,us",
				"gcore_latitude", "12.34",
				"gcore_longitude", "67.89",
				"gcore_notes", "test",
				"gcore_weight", "12",
				"gcore_ip", "1.2.3.4",
			))),
			tc("Update record with metadata", tr("@", dnsv2.TypeA, "1.2.3.4", withMeta(
				"gcore_filters", "healthcheck,false;geodns,false;first_n,false,3",
				"gcore_failover_protocol", "HTTP",
				"gcore_failover_port", "443",
				"gcore_failover_frequency", "300",
				"gcore_failover_timeout", "10",
				"gcore_failover_method", "POST",
				"gcore_failover_url", "/test",
				"gcore_failover_tls", "false",
				"gcore_failover_regexp", "",
				"gcore_failover_host", "example.com",
				"gcore_asn", "2345,3456",
				"gcore_continents", "as,na",
				"gcore_countries", "gb,fr",
				"gcore_latitude", "12.89",
				"gcore_longitude", "34.56",
				"gcore_notes", "test2",
				"gcore_weight", "34",
				"gcore_ip", "4.3.2.1",
			))),
			tc("Delete metadata from record", tr("@", dnsv2.TypeA, "1.2.3.4")),
		),

		// NAMECHEAP features

		testgroup("NAMECHEAP url redirect records",
			only("NAMECHEAP"),
			tc("Create the three types",
				tr("unmasked", "URL", `"https://example.com"`),
				tr("permanent", "URL301", `"https://example.com"`),
				tr("masked", "FRAME", `"https://example.com"`),
			),
			tc("VERIFY PREVIOUS",
				tr("unmasked", "URL", `"https://example.com"`),
				tr("permanent", "URL301", `"https://example.com"`),
				tr("masked", "FRAME", `"https://example.com"`),
			).ExpectNoChanges(),
		),

		testgroup("OPENPGPKEY",
			tc("OPENPGPKEY records",
				tr("bb7d0cf1ee44aca0bcc0f739b77b935f13aec2fd537f5c29dedd883d._openpgpkey", dnsv2.TypeOPENPGPKEY, "mDMEAAAAARYJKwYBBAHaRw8BAQdAO2uf8a0MUkNWUHzey8FhYJP2SS+061pF+GFK23egV9K0JEV4YW1wbGUgMSA8ZXhhbXBsZS0xQGRuc2NvbnRyb2wub3JnPoh+BBMWCgAmFiEEwP53wg/jSbhjzamYC/4c89luNM4FAgAAAAECGwECHgUCF4AACgkQC/4c89luNM4/LgEA8ARj4iJ0fVrpRRnhrTtlGwos170TDhTuZfPoGMqweS0A/1GWtg6/ywR4EPtRu+p9WogsQmO1HOk3ag3I5d7iP18C"),
				tr("6c9b19cb967b563d9d96b341ad4a89a74444c6f18e9530f4623817fe._openpgpkey", dnsv2.TypeOPENPGPKEY, "mDMEAAAAARYJKwYBBAHaRw8BAQdAxCQnAKBDmA75+73+3lYVXDwrMUbaR61fNZgGeOHwmDq0JEV4YW1wbGUgMiA8ZXhhbXBsZS0yQGRuc2NvbnRyb2wub3JnPoh+BBMWCgAmFiEEYZ3PIZnaOWQrPxj6VX+9VdC3r4wFAgAAAAECGwECHgUCF4AACgkQVX+9VdC3r4xq6wEAl2ujFSqWwc2wQuHedpFrSTN9Gh7cIziKCZ3f8BGSRTgBAIvjKlWLLLBu0FPpCVlcfkpsZMV5YRrg90k+D+O4zZ4M"),
			),
			tc("OPENPGPKEY record change same format",
				tr("bb7d0cf1ee44aca0bcc0f739b77b935f13aec2fd537f5c29dedd883d._openpgpkey", dnsv2.TypeOPENPGPKEY, "mDMEAAAAARYJKwYBBAHaRw8BAQdAFHHsHVzE1rvYcCmX7Sn5X3p71eF5qo02mO/IuULrCPW0JEV4YW1wbGUgMSA8ZXhhbXBsZS0xQGRuc2NvbnRyb2wub3JnPoh+BBMWCgAmFiEEkwXxX/eDCW05Qn5tBI42Nn4+OuIFAgAAAAECGwECHgUCF4AACgkQBI42Nn4+OuL/qgD/S2rZm2Lafp11mr5q4jIBZ4DCS/Xl+Gm4ADvoPGpzkzwBALZqxlCToP4KQ0RI2ZlqtGQSy+fHDVxat0q7pFZsRo0K"),
				tr("6c9b19cb967b563d9d96b341ad4a89a74444c6f18e9530f4623817fe._openpgpkey", dnsv2.TypeOPENPGPKEY, "mDMEAAAAARYJKwYBBAHaRw8BAQdAQWiJ4gXP6wC2wQ7h7odcLpZU+mQD2rHiqtTgj+1e6ou0JEV4YW1wbGUgMiA8ZXhhbXBsZS0yQGRuc2NvbnRyb2wub3JnPoh+BBMWCgAmFiEE/tuN1tP/jpKko/EvTN4yJT7efAsFAgAAAAECGwECHgUCF4AACgkQTN4yJT7efAuxPQD/aEhrJaCX9FD1IkjA/8UmK0nokjtJNy46It3IWTGT4EQBAJI6goeRQBJqu/UnHmjv0OfqBQQCt87f9zXqZxLjiIQN"),
			),
			tc("OPENPGPKEY record change different formats",
				tr("bb7d0cf1ee44aca0bcc0f739b77b935f13aec2fd537f5c29dedd883d._openpgpkey", dnsv2.TypeOPENPGPKEY, "mDMEAAAAARYJKwYBBAHaRw8BAQdAFHHsHVzE1rvYcCmX7Sn5X3p71eF5qo02mO/IuULrCPW0JEV4YW1wbGUgMSA8ZXhhbXBsZS0xQGRuc2NvbnRyb2wub3JnPoh+BBMWCgAmFiEEkwXxX/eDCW05Qn5tBI42Nn4+OuIFAgAAAAECGwECHgUCF4AACgkQBI42Nn4+OuL/qgD/S2rZm2Lafp11mr5q4jIBZ4DCS/Xl+Gm4ADvoPGpzkzwBALZqxlCToP4KQ0RI2ZlqtGQSy+fHDVxat0q7pFZsRo0K"),
				tr("6c9b19cb967b563d9d96b341ad4a89a74444c6f18e9530f4623817fe._openpgpkey", dnsv2.TypeOPENPGPKEY, "mDMEAAAAARYJKwYBBAHaRw8BAQdAQWiJ4gXP6wC2wQ7h7odcLpZU+mQD2rHiqtTgj+1e6ou0JEV4YW1wbGUgMiA8ZXhhbXBsZS0yQGRuc2NvbnRyb2wub3JnPoh+BBMWCgAmFiEE/tuN1tP/jpKko/EvTN4yJT7efAsFAgAAAAECGwECHgUCF4AACgkQTN4yJT7efAuxPQD/aEhrJaCX9FD1IkjA/8UmK0nokjtJNy46It3IWTGT4EQBAJI6goeRQBJqu/UnHmjv0OfqBQQCt87f9zXqZxLjiIQN"),
			).ExpectNoChanges(),
		),

		testgroup("SMIMEA",
			tc("SMIMEA record", tr("_443._tcp", dnsv2.TypeSMIMEA, "3 1 1 "+sha256hash)),
			tc("SMIMEA change usage", tr("_443._tcp", dnsv2.TypeSMIMEA, "2 1 1 "+sha256hash)),
			tc("SMIMEA change selector", tr("_443._tcp", dnsv2.TypeSMIMEA, "2 0 1 "+sha256hash)),
			tc("SMIMEA change matchingtype", tr("_443._tcp", dnsv2.TypeSMIMEA, "2 0 2 "+sha512hash)),
			tc("SMIMEA change certificate", tr("_443._tcp", dnsv2.TypeSMIMEA, "2 0 2 "+reversedSha512)),
		),

		testgroup("Bunny DNS smart routing",
			only("BUNNY_DNS"),
			tc("Create geographic A", tr("smart", dnsv2.TypeA, "1.2.3.4", withMeta(
				"bunny_smart_routing_type", "geographic",
				"bunny_geolocation_latitude", "40.7128",
				"bunny_geolocation_longitude", "-74.006",
			))),
			tc("Ignore unrelated metadata", tr("smart", dnsv2.TypeA, "1.2.3.4", withMeta(
				"bunny_smart_routing_type", "geographic",
				"bunny_geolocation_latitude", "40.7128",
				"bunny_geolocation_longitude", "-74.006",
				"unrelated", "ignored",
			))).ExpectNoChanges(),
			tc("Change geographic coordinates", tr("smart", dnsv2.TypeA, "1.2.3.4", withMeta(
				"bunny_smart_routing_type", "geographic",
				"bunny_geolocation_latitude", "48.8566",
				"bunny_geolocation_longitude", "2.3522",
			))),
			tc("Switch to latency routing", tr("smart", dnsv2.TypeA, "1.2.3.4", withMeta(
				"bunny_smart_routing_type", "latency",
				"bunny_latency_zone", "NY",
			))),
			tc("Disable smart routing", tr("smart", dnsv2.TypeA, "1.2.3.4")),
			tc("Create latency AAAA", tr("smartv6", dnsv2.TypeAAAA, "2607:f8b0:4006:820::2006", withMeta(
				"bunny_smart_routing_type", "latency",
				"bunny_latency_zone", "NY",
			))),
		),

		testgroup("Bunny DNS health monitoring",
			only("BUNNY_DNS"),
			tc("Create monitored A", tr("monitor", dnsv2.TypeA, "1.2.3.4", withMeta("bunny_monitor_type", "ping"))),
			tc("Ignore unrelated metadata", tr("monitor", dnsv2.TypeA, "1.2.3.4", withMeta(
				"bunny_monitor_type", "ping",
				"unrelated", "ignored",
			))).ExpectNoChanges(),
			tc("Change monitor type", tr("monitor", dnsv2.TypeA, "1.2.3.4", withMeta("bunny_monitor_type", "http"))),
			tc("Disable monitoring", tr("monitor", dnsv2.TypeA, "1.2.3.4")),
			tc("Create monitored AAAA", tr("monitorv6", dnsv2.TypeAAAA, "2607:f8b0:4006:820::2006", withMeta("bunny_monitor_type", "ping"))),
			tc("Create monitored CNAME", tr("monitorc", dnsv2.TypeCNAME, "www.google.com.", withMeta("bunny_monitor_type", "http"))),
			tc("Disable CNAME monitoring", tr("monitorc", dnsv2.TypeCNAME, "www.google.com.")),
		),

		testgroup("Bunny DNS Pull Zone",
			only("BUNNY_DNS"),
			tc("Create PZ", tr("@", "BUNNY_DNS_PZ", "6214614", withTTL(1))),
			tc("Change PZ", tr("@", "BUNNY_DNS_PZ", "6214615", withTTL(1))),
		),

		testgroup("Bunny DNS Script",
			only("BUNNY_DNS"),
			tc("Create Script", bunnyScriptCode("fn", "export default { async fetch() { return new Response('hello'); } };", 1)),
			tc("Change Script", bunnyScriptCode("fn", "export default { async fetch() { return new Response('world'); } };", 2)),
			tc("Delete Script"),
		),

		// HEDNS: Dynamic DNS

		testgroup("HEDNS_DYNAMIC A lifecycle",
			only("HEDNS"),
			// Create a dynamic A record and verify target changes preserve the flag.
			tc("Create dynamic A", tr("hdyn", dnsv2.TypeA, "1.2.3.4", withMeta("hedns_dynamic", "on"))),
			tc("Change target preserves dynamic", tr("hdyn", dnsv2.TypeA, "5.6.7.8", withMeta("hedns_dynamic", "on"))),
			// Toggle dynamic off, then back on.
			tc("Turn off dynamic", tr("hdyn", dnsv2.TypeA, "5.6.7.8", withMeta("hedns_dynamic", "off"))),
			tc("Turn on dynamic", tr("hdyn", dnsv2.TypeA, "5.6.7.8", withMeta("hedns_dynamic", "on"))),
			// Change target without specifying hedns_dynamic — it should stay dynamic.
			tc("Inherit dynamic on modify", tr("hdyn", dnsv2.TypeA, "10.0.0.1")),
			// Create a non-dynamic record alongside.
			tc("Add static record", tr("hdyn", dnsv2.TypeA, "10.0.0.1"), tr("hstatic", dnsv2.TypeA, "2.2.2.2")),
		),

		testgroup("HEDNS_DYNAMIC AAAA+TXT",
			only("HEDNS"),
			tc("Create dynamic AAAA", tr("hdynv6", dnsv2.TypeAAAA, "2607:f8b0:4006:820::2006", withMeta("hedns_dynamic", "on"))),
			tc("Change dynamic AAAA target", tr("hdynv6", dnsv2.TypeAAAA, "2607:f8b0:4006:820::2013", withMeta("hedns_dynamic", "on"))),
			tc("Create dynamic TXT", tr("hdyntxt", dnsv2.TypeTXT, `"dynamic-value"`, withMeta("hedns_dynamic", "on"))),
			tc("Turn off dynamic TXT", tr("hdyntxt", dnsv2.TypeTXT, `"dynamic-value"`, withMeta("hedns_dynamic", "off"))),
		),

		testgroup("HEDNS_DDNS_KEY",
			only("HEDNS"),
			// Setting a DDNS key implicitly enables dynamic.
			tc("Create A with DDNS key (implicit dynamic)", tr("hkey", dnsv2.TypeA, "1.2.3.4", withMeta("hedns_dynamic", "on", "hedns_ddns_key", "key1"))),
			// Change target and key together.
			tc("Change target + key", tr("hkey", dnsv2.TypeA, "5.6.7.8", withMeta("hedns_dynamic", "on", "hedns_ddns_key", "key2"))),
			// AAAA with DDNS key.
			tc("Create AAAA with DDNS key", tr("hkeyv6", dnsv2.TypeAAAA, "2607:f8b0:4006:820::2006", withMeta("hedns_dynamic", "on", "hedns_ddns_key", "v6key"))),
			tc("Change AAAA target + key", tr("hkeyv6", dnsv2.TypeAAAA, "2607:f8b0:4006:820::2013", withMeta("hedns_dynamic", "on", "hedns_ddns_key", "newv6key"))),
		),

		testgroup("HEDNS_DYNAMIC mixed records",
			only("HEDNS"),
			tc("Create mix of dynamic and static",
				tr("hdmix-dyn", dnsv2.TypeA, "1.1.1.1", withMeta("hedns_dynamic", "on")),
				tr("hdmix-static", dnsv2.TypeA, "2.2.2.2"),
			),
			tc("Modify only the static record",
				tr("hdmix-dyn", dnsv2.TypeA, "1.1.1.1", withMeta("hedns_dynamic", "on")),
				tr("hdmix-static", dnsv2.TypeA, "3.3.3.3"),
			),
		),

		testgroup("CSYNC",
			tc("Create", tr("lab", dnsv2.TypeCSYNC, `66 3 A NS AAAA`)),
			tc("mod serial", tr("lab", dnsv2.TypeCSYNC, `67 3 A NS AAAA`)),
			tc("mod flags", tr("lab", dnsv2.TypeCSYNC, `67 1 A NS AAAA`)),
			tc("mod bitmap", tr("lab", dnsv2.TypeCSYNC, `67 1 NS AAAA`)),
		),

		//// IGNORE* features

		// Narrative: You're basically done now. These remaining tests
		// exercise the NO_PURGE and IGNORE* features.  These are handled
		// by the pkg/diff2 module. If they work for any provider, they
		// should work for all providers.  However we're going to test
		// them anyway because one never knows.  Ready?  Let's go!

		testgroup("IGNORE main",
			// Vercel has a very strict rate limit, let's just skip IGNORE* tests for Vercel
			not("VERCEL"),
			not("FORTIGATE"), // TXT records not supported
			not("NETBIRD"),   // MX/TXT records not supported
			not("OPENWRT"),   // OpenWRT does not support TXT records
			tc("Create some records",
				tr("foo", dnsv2.TypeA, "1.2.3.4"),
				tr("foo", dnsv2.TypeA, "2.3.4.5"),
				tr("foo", dnsv2.TypeTXT, `"simple"`),
				tr("bar", dnsv2.TypeA, "5.4.5.4"),
				tr("mail", dnsv2.TypeCNAME, "ghs.googlehosted.com."),
			),

			tc("ignore label",
				// NB(tlim): This ignores 1 record of a recordSet. This should
				// fail for diff2.ByRecordSet() providers if diff2 is not
				// implemented correctly.
				// tr("foo", dnsv2.TypeA, "1.2.3.4"),
				// tr("foo", dnsv2.TypeA, "2.3.4.5"),
				// tr("foo", dnsv2.TypeTXT, txtutil.ZoneifyQuoted(txtutil.ToChunks("simple"))),
				tr("bar", dnsv2.TypeA, "5.4.5.4"),
				tr("mail", dnsv2.TypeCNAME, "ghs.googlehosted.com."),
				ignore("foo", "", ""),
			).ExpectNoChanges(),
			tc("VERIFY PREVIOUS",
				tr("foo", dnsv2.TypeA, "1.2.3.4"),
				tr("foo", dnsv2.TypeA, "2.3.4.5"),
				tr("foo", dnsv2.TypeTXT, `"simple"`),
				tr("bar", dnsv2.TypeA, "5.4.5.4"),
				tr("mail", dnsv2.TypeCNAME, "ghs.googlehosted.com."),
			).ExpectNoChanges(),

			tc("ignore label,type",
				// tr("foo", dnsv2.TypeA, "1.2.3.4"),
				// tr("foo", dnsv2.TypeA, "2.3.4.5"),
				tr("foo", dnsv2.TypeTXT, `"simple"`),
				tr("bar", dnsv2.TypeA, "5.4.5.4"),
				tr("mail", dnsv2.TypeCNAME, "ghs.googlehosted.com."),
				ignore("foo", "A", ""),
			).ExpectNoChanges(),
			tc("VERIFY PREVIOUS",
				tr("foo", dnsv2.TypeA, "1.2.3.4"),
				tr("foo", dnsv2.TypeA, "2.3.4.5"),
				tr("foo", dnsv2.TypeTXT, `"simple"`),
				tr("bar", dnsv2.TypeA, "5.4.5.4"),
				tr("mail", dnsv2.TypeCNAME, "ghs.googlehosted.com."),
			).ExpectNoChanges(),

			tc("ignore label,type,target",
				// tr("foo", dnsv2.TypeA, "1.2.3.4"),
				tr("foo", dnsv2.TypeA, "2.3.4.5"),
				tr("foo", dnsv2.TypeTXT, `"simple"`),
				tr("bar", dnsv2.TypeA, "5.4.5.4"),
				tr("mail", dnsv2.TypeCNAME, "ghs.googlehosted.com."),
				ignore("foo", "A", "1.2.3.4"),
			).ExpectNoChanges(),
			tc("VERIFY PREVIOUS",
				tr("foo", dnsv2.TypeA, "1.2.3.4"),
				tr("foo", dnsv2.TypeA, "2.3.4.5"),
				tr("foo", dnsv2.TypeTXT, `"simple"`),
				tr("bar", dnsv2.TypeA, "5.4.5.4"),
				tr("mail", dnsv2.TypeCNAME, "ghs.googlehosted.com."),
			).ExpectNoChanges(),

			tc("ignore type",
				// tr("foo", dnsv2.TypeA, "1.2.3.4"),
				// tr("foo", dnsv2.TypeA, "2.3.4.5"),
				tr("foo", dnsv2.TypeTXT, `"simple"`),
				// tr("bar", dnsv2.TypeA, "5.4.5.4"),
				tr("mail", dnsv2.TypeCNAME, "ghs.googlehosted.com."),
				ignore("", "A", ""),
			).ExpectNoChanges(),
			tc("VERIFY PREVIOUS",
				tr("foo", dnsv2.TypeA, "1.2.3.4"),
				tr("foo", dnsv2.TypeA, "2.3.4.5"),
				tr("foo", dnsv2.TypeTXT, `"simple"`),
				tr("bar", dnsv2.TypeA, "5.4.5.4"),
				tr("mail", dnsv2.TypeCNAME, "ghs.googlehosted.com."),
			).ExpectNoChanges(),

			tc("ignore type,target",
				tr("foo", dnsv2.TypeA, "1.2.3.4"),
				// tr("foo", dnsv2.TypeA, "2.3.4.5"),
				tr("foo", dnsv2.TypeTXT, `"simple"`),
				tr("bar", dnsv2.TypeA, "5.4.5.4"),
				tr("mail", dnsv2.TypeCNAME, "ghs.googlehosted.com."),
				ignore("", "A", "2.3.4.5"),
			).ExpectNoChanges(),
			tc("VERIFY PREVIOUS",
				tr("foo", dnsv2.TypeA, "1.2.3.4"),
				tr("foo", dnsv2.TypeA, "2.3.4.5"),
				tr("foo", dnsv2.TypeTXT, `"simple"`),
				tr("bar", dnsv2.TypeA, "5.4.5.4"),
				tr("mail", dnsv2.TypeCNAME, "ghs.googlehosted.com."),
			).ExpectNoChanges(),

			tc("ignore target",
				tr("foo", dnsv2.TypeA, "1.2.3.4"),
				// tr("foo", dnsv2.TypeA, "2.3.4.5"),
				tr("foo", dnsv2.TypeTXT, `"simple"`),
				tr("bar", dnsv2.TypeA, "5.4.5.4"),
				tr("mail", dnsv2.TypeCNAME, "ghs.googlehosted.com."),
				ignore("", "", "2.3.4.5"),
			).ExpectNoChanges(),
			tc("VERIFY PREVIOUS",
				tr("foo", dnsv2.TypeA, "1.2.3.4"),
				tr("foo", dnsv2.TypeA, "2.3.4.5"),
				tr("foo", dnsv2.TypeTXT, `"simple"`),
				tr("bar", dnsv2.TypeA, "5.4.5.4"),
				tr("mail", dnsv2.TypeCNAME, "ghs.googlehosted.com."),
			).ExpectNoChanges(),

			// Many types:
			tc("ignore manytypes",
				// tr("foo", dnsv2.TypeA, "1.2.3.4"),
				// tr("foo", dnsv2.TypeA, "2.3.4.5"),
				// tr("foo", dnsv2.TypeTXT, txtutil.ZoneifyQuoted(txtutil.ToChunks("simple"))),
				// tr("bar", dnsv2.TypeA, "5.4.5.4"),
				tr("mail", dnsv2.TypeCNAME, "ghs.googlehosted.com."),
				ignore("", "A,TXT", ""),
			).ExpectNoChanges(),
			tc("VERIFY PREVIOUS",
				tr("foo", dnsv2.TypeA, "1.2.3.4"),
				tr("foo", dnsv2.TypeA, "2.3.4.5"),
				tr("foo", dnsv2.TypeTXT, `"simple"`),
				tr("bar", dnsv2.TypeA, "5.4.5.4"),
				tr("mail", dnsv2.TypeCNAME, "ghs.googlehosted.com."),
			).ExpectNoChanges(),

			// Target with wildcard:
			tc("ignore label,type,target=*",
				tr("foo", dnsv2.TypeA, "1.2.3.4"),
				tr("foo", dnsv2.TypeA, "2.3.4.5"),
				tr("foo", dnsv2.TypeTXT, `"simple"`),
				tr("bar", dnsv2.TypeA, "5.4.5.4"),
				// tr("mail", dnsv2.TypeCNAME, "ghs.googlehosted.com."),
				ignore("", "CNAME", "*.googlehosted.com."),
			).ExpectNoChanges(),
			tc("VERIFY PREVIOUS",
				tr("foo", dnsv2.TypeA, "1.2.3.4"),
				tr("foo", dnsv2.TypeA, "2.3.4.5"),
				tr("foo", dnsv2.TypeTXT, `"simple"`),
				tr("bar", dnsv2.TypeA, "5.4.5.4"),
				tr("mail", dnsv2.TypeCNAME, "ghs.googlehosted.com."),
			).ExpectNoChanges(),
		),

		// Same as "main" but with an apex ("@") record.
		testgroup("IGNORE apex",
			not("FORTIGATE"), // TXT records not supported
			// Vercel has a very strict rate limit, let's just skip IGNORE* tests for Vercel
			not("VERCEL"),
			not("NETBIRD"), // MX/TXT records not supported
			not("OPENWRT"), // OpenWRT does not support TXT records
			tc("Create some records",
				tr("@", dnsv2.TypeA, "1.2.3.4"),
				tr("@", dnsv2.TypeA, "2.3.4.5"),
				tr("@", dnsv2.TypeTXT, `"simple"`),
				tr("bar", dnsv2.TypeA, "5.4.5.4"),
				tr("mail", dnsv2.TypeCNAME, "ghs.googlehosted.com."),
			),

			tc("apex label",
				// NB(tlim): This ignores 1 record of a recordSet. This should
				// fail for diff2.ByRecordSet() providers if diff2 is not
				// implemented correctly.
				// tr("@", dnsv2.TypeA, "1.2.3.4"),
				// tr("@", dnsv2.TypeA, "2.3.4.5"),
				// tr("@", dnsv2.TypeTXT, txtutil.ZoneifyQuoted(txtutil.ToChunks("simple"))),
				tr("bar", dnsv2.TypeA, "5.4.5.4"),
				tr("mail", dnsv2.TypeCNAME, "ghs.googlehosted.com."),
				ignore("@", "", ""),
				// ignore("", "NS", ""),
				// NB(tlim): .UnsafeIgnore is needed because the NS records
				// that providers injects into zones are treated like input
				// from dnsconfig.js.
			).ExpectNoChanges().UnsafeIgnore(),
			tc("VERIFY PREVIOUS",
				tr("@", dnsv2.TypeA, "1.2.3.4"),
				tr("@", dnsv2.TypeA, "2.3.4.5"),
				tr("@", dnsv2.TypeTXT, `"simple"`),
				tr("bar", dnsv2.TypeA, "5.4.5.4"),
				tr("mail", dnsv2.TypeCNAME, "ghs.googlehosted.com."),
			).ExpectNoChanges(),

			tc("apex label,type",
				// tr("@", dnsv2.TypeA, "1.2.3.4"),
				// tr("@", dnsv2.TypeA, "2.3.4.5"),
				tr("@", dnsv2.TypeTXT, `"simple"`),
				tr("bar", dnsv2.TypeA, "5.4.5.4"),
				tr("mail", dnsv2.TypeCNAME, "ghs.googlehosted.com."),
				ignore("@", "A", ""),
			).ExpectNoChanges(),
			tc("VERIFY PREVIOUS",
				tr("@", dnsv2.TypeA, "1.2.3.4"),
				tr("@", dnsv2.TypeA, "2.3.4.5"),
				tr("@", dnsv2.TypeTXT, `"simple"`),
				tr("bar", dnsv2.TypeA, "5.4.5.4"),
				tr("mail", dnsv2.TypeCNAME, "ghs.googlehosted.com."),
			).ExpectNoChanges(),

			tc("apex label,type,target",
				// tr("@", dnsv2.TypeA, "1.2.3.4"),
				tr("@", dnsv2.TypeA, "2.3.4.5"),
				tr("@", dnsv2.TypeTXT, `"simple"`),
				tr("bar", dnsv2.TypeA, "5.4.5.4"),
				tr("mail", dnsv2.TypeCNAME, "ghs.googlehosted.com."),
				ignore("@", "A", "1.2.3.4"),
				// NB(tlim): .UnsafeIgnore is needed because the NS records
				// that providers injects into zones are treated like input
				// from dnsconfig.js.
			).ExpectNoChanges().UnsafeIgnore(),
			tc("VERIFY PREVIOUS",
				tr("@", dnsv2.TypeA, "1.2.3.4"),
				tr("@", dnsv2.TypeA, "2.3.4.5"),
				tr("@", dnsv2.TypeTXT, `"simple"`),
				tr("bar", dnsv2.TypeA, "5.4.5.4"),
				tr("mail", dnsv2.TypeCNAME, "ghs.googlehosted.com."),
			).ExpectNoChanges(),

			tc("apex type",
				// tr("@", dnsv2.TypeA, "1.2.3.4"),
				// tr("@", dnsv2.TypeA, "2.3.4.5"),
				tr("@", dnsv2.TypeTXT, `"simple"`),
				// tr("bar", dnsv2.TypeA, "5.4.5.4"),
				tr("mail", dnsv2.TypeCNAME, "ghs.googlehosted.com."),
				ignore("", "A", ""),
			).ExpectNoChanges(),
			tc("VERIFY PREVIOUS",
				tr("@", dnsv2.TypeA, "1.2.3.4"),
				tr("@", dnsv2.TypeA, "2.3.4.5"),
				tr("@", dnsv2.TypeTXT, `"simple"`),
				tr("bar", dnsv2.TypeA, "5.4.5.4"),
				tr("mail", dnsv2.TypeCNAME, "ghs.googlehosted.com."),
			).ExpectNoChanges(),

			tc("apex type,target",
				tr("@", dnsv2.TypeA, "1.2.3.4"),
				// tr("@", dnsv2.TypeA, "2.3.4.5"),
				tr("@", dnsv2.TypeTXT, `"simple"`),
				tr("bar", dnsv2.TypeA, "5.4.5.4"),
				tr("mail", dnsv2.TypeCNAME, "ghs.googlehosted.com."),
				ignore("", "A", "2.3.4.5"),
			).ExpectNoChanges(),
			tc("VERIFY PREVIOUS",
				tr("@", dnsv2.TypeA, "1.2.3.4"),
				tr("@", dnsv2.TypeA, "2.3.4.5"),
				tr("@", dnsv2.TypeTXT, `"simple"`),
				tr("bar", dnsv2.TypeA, "5.4.5.4"),
				tr("mail", dnsv2.TypeCNAME, "ghs.googlehosted.com."),
			).ExpectNoChanges(),

			tc("apex target",
				tr("@", dnsv2.TypeA, "1.2.3.4"),
				// tr("@", dnsv2.TypeA, "2.3.4.5"),
				tr("@", dnsv2.TypeTXT, `"simple"`),
				tr("bar", dnsv2.TypeA, "5.4.5.4"),
				tr("mail", dnsv2.TypeCNAME, "ghs.googlehosted.com."),
				ignore("", "", "2.3.4.5"),
			).ExpectNoChanges(),
			tc("VERIFY PREVIOUS",
				tr("@", dnsv2.TypeA, "1.2.3.4"),
				tr("@", dnsv2.TypeA, "2.3.4.5"),
				tr("@", dnsv2.TypeTXT, `"simple"`),
				tr("bar", dnsv2.TypeA, "5.4.5.4"),
				tr("mail", dnsv2.TypeCNAME, "ghs.googlehosted.com."),
			).ExpectNoChanges(),

			// Many types:
			tc("apex manytypes",
				// tr("@", dnsv2.TypeA, "1.2.3.4"),
				// tr("@", dnsv2.TypeA, "2.3.4.5"),
				// tr("@", dnsv2.TypeTXT, txtutil.ZoneifyQuoted(txtutil.ToChunks("simple"))),
				// tr("bar", dnsv2.TypeA, "5.4.5.4"),
				tr("mail", dnsv2.TypeCNAME, "ghs.googlehosted.com."),
				ignore("", "A,TXT", ""),
			).ExpectNoChanges(),
			tc("VERIFY PREVIOUS",
				tr("@", dnsv2.TypeA, "1.2.3.4"),
				tr("@", dnsv2.TypeA, "2.3.4.5"),
				tr("@", dnsv2.TypeTXT, `"simple"`),
				tr("bar", dnsv2.TypeA, "5.4.5.4"),
				tr("mail", dnsv2.TypeCNAME, "ghs.googlehosted.com."),
			).ExpectNoChanges(),
		),

		// IGNORE with unsafe notation

		testgroup("IGNORE unsafe",
			// Vercel has a very strict rate limit, let's just skip IGNORE* tests for Vercel
			not("VERCEL"),

			tc("Create some records",
				tr("foo", dnsv2.TypeTXT, `"simple"`),
				tr("foo", dnsv2.TypeA, "1.2.3.4"),
				tr("@", dnsv2.TypeTXT, `"asimple"`),
				tr("@", dnsv2.TypeA, "2.2.2.2"),
			),

			tc("ignore unsafe apex",
				tr("foo", dnsv2.TypeTXT, `"simple"`),
				tr("foo", dnsv2.TypeA, "1.2.3.4"),
				tr("@", dnsv2.TypeTXT, `"asimple"`),
				tr("@", dnsv2.TypeA, "2.2.2.2"),
				ignore("@", "", ""),
			).ExpectNoChanges().UnsafeIgnore(),
			tc("VERIFY PREVIOUS",
				tr("foo", dnsv2.TypeTXT, `"simple"`),
				tr("foo", dnsv2.TypeA, "1.2.3.4"),
				tr("@", dnsv2.TypeTXT, `"asimple"`),
				tr("@", dnsv2.TypeA, "2.2.2.2"),
			).ExpectNoChanges(),

			tc("ignore unsafe label",
				tr("foo", dnsv2.TypeTXT, `"simple"`),
				tr("foo", dnsv2.TypeA, "1.2.3.4"),
				tr("@", dnsv2.TypeTXT, `"asimple"`),
				tr("@", dnsv2.TypeA, "2.2.2.2"),
				ignore("foo", "", ""),
			).ExpectNoChanges().UnsafeIgnore(),
			tc("VERIFY PREVIOUS",
				tr("foo", dnsv2.TypeTXT, `"simple"`),
				tr("foo", dnsv2.TypeA, "1.2.3.4"),
				tr("@", dnsv2.TypeTXT, `"asimple"`),
				tr("@", dnsv2.TypeA, "2.2.2.2"),
			).ExpectNoChanges(),
		),

		// IGNORE with wildcards

		testgroup("IGNORE wilds",
			// Vercel has a very strict rate limit, let's just skip IGNORE* tests for Vercel
			not("VERCEL"),
			not("FORTIGATE"), // TXT records not supported
			not("NETBIRD"),   // MX/TXT records not supported
			not("OPENWRT"),   // OpenWRT does not support TXT records
			tc("Create some records",
				tr("foo.bat", dnsv2.TypeA, "1.2.3.4"),
				tr("foo.bat", dnsv2.TypeA, "2.3.4.5"),
				tr("foo.bat", dnsv2.TypeTXT, `"simple"`),
				tr("bar.bat", dnsv2.TypeA, "5.4.5.4"),
				tr("mail.bat", dnsv2.TypeCNAME, "ghs.googlehosted.com."),
			),

			tc("ignore label=foo.*",
				// tr("foo.bat", dnsv2.TypeA, "1.2.3.4"),
				// tr("foo.bat", dnsv2.TypeA, "2.3.4.5"),
				// tr("foo.bat", dnsv2.TypeTXT, txtutil.ZoneifyQuoted(txtutil.ToChunks("simple"))),
				tr("bar.bat", dnsv2.TypeA, "5.4.5.4"),
				tr("mail.bat", dnsv2.TypeCNAME, "ghs.googlehosted.com."),
				ignore("foo.*", "", ""),
			).ExpectNoChanges(),
			tc("VERIFY PREVIOUS",
				tr("foo.bat", dnsv2.TypeA, "1.2.3.4"),
				tr("foo.bat", dnsv2.TypeA, "2.3.4.5"),
				tr("foo.bat", dnsv2.TypeTXT, `"simple"`),
				tr("bar.bat", dnsv2.TypeA, "5.4.5.4"),
				tr("mail.bat", dnsv2.TypeCNAME, "ghs.googlehosted.com."),
			).ExpectNoChanges(),

			tc("ignore label=foo.bat,type",
				// tr("foo.bat", dnsv2.TypeA, "1.2.3.4"),
				// tr("foo.bat", dnsv2.TypeA, "2.3.4.5"),
				tr("foo.bat", dnsv2.TypeTXT, `"simple"`),
				// tr("bar.bat", dnsv2.TypeA, "5.4.5.4"),
				tr("mail.bat", dnsv2.TypeCNAME, "ghs.googlehosted.com."),
				ignore("*.bat", "A", ""),
			).ExpectNoChanges(),
			tc("VERIFY PREVIOUS",
				tr("foo.bat", dnsv2.TypeA, "1.2.3.4"),
				tr("foo.bat", dnsv2.TypeA, "2.3.4.5"),
				tr("foo.bat", dnsv2.TypeTXT, `"simple"`),
				tr("bar.bat", dnsv2.TypeA, "5.4.5.4"),
				tr("mail.bat", dnsv2.TypeCNAME, "ghs.googlehosted.com."),
			).ExpectNoChanges(),

			tc("ignore target=*.domain",
				tr("foo.bat", dnsv2.TypeA, "1.2.3.4"),
				tr("foo.bat", dnsv2.TypeA, "2.3.4.5"),
				tr("foo.bat", dnsv2.TypeTXT, `"simple"`),
				tr("bar.bat", dnsv2.TypeA, "5.4.5.4"),
				// tr("mail.bat", dnsv2.TypeCNAME, "ghs.googlehosted.com."),
				ignore("", "", "*.googlehosted.com."),
			).ExpectNoChanges(),
			tc("VERIFY PREVIOUS",
				tr("foo.bat", dnsv2.TypeA, "1.2.3.4"),
				tr("foo.bat", dnsv2.TypeA, "2.3.4.5"),
				tr("foo.bat", dnsv2.TypeTXT, `"simple"`),
				tr("bar.bat", dnsv2.TypeA, "5.4.5.4"),
				tr("mail.bat", dnsv2.TypeCNAME, "ghs.googlehosted.com."),
			).ExpectNoChanges(),
		),

		// IGNORE with changes
		testgroup("IGNORE with modify",
			not(
				"NAMECHEAP", // Will fail until converted to use diff2 module.
				"VERCEL",    // Vercel has a very strict rate limit, let's just skip IGNORE* tests for Vercel
			),
			tc("Create some records",
				tr("foo", dnsv2.TypeA, "1.1.1.1"),
				tr("foo", dnsv2.TypeA, "9.9.9.9"),
				tr("foo", dnsv2.TypeAAAA, "2003:dd:d7ff::fe71:aaaa"),
				tr("foo", dnsv2.TypeMX, "10 aspmx.l.google.com."),
				tr("foo", dnsv2.TypeMX, "20 alt1.aspmx.l.google.com."),
				tr("zzz", dnsv2.TypeA, "3.3.3.3"),
				tr("zzz", dnsv2.TypeA, "4.4.4.4"),
				tr("zzz", dnsv2.TypeAAAA, "2003:dd:d7ff::fe71:cccc"),
			),

			// ByZone: Change (anywhere)
			tc("IGNORE change ByZone",
				ignore("zzz", "A", ""),
				tr("foo", dnsv2.TypeA, "1.1.1.1"),
				tr("foo", dnsv2.TypeA, "11.11.11.11"), // CHANGE
				tr("foo", dnsv2.TypeAAAA, "2003:dd:d7ff::fe71:aaaa"),
				tr("foo", dnsv2.TypeMX, "10 aspmx.l.google.com."),
				tr("foo", dnsv2.TypeMX, "20 alt1.aspmx.l.google.com."),
				// tr("zzz", dnsv2.TypeA, "3.3.3.3"),
				// tr("zzz", dnsv2.TypeA, "4.4.4.4"),
				tr("zzz", dnsv2.TypeAAAA, "2003:dd:d7ff::fe71:cccc"),
			),
			tc("VERIFY PREVIOUS",
				tr("foo", dnsv2.TypeA, "1.1.1.1"),
				tr("foo", dnsv2.TypeA, "11.11.11.11"),
				tr("foo", dnsv2.TypeAAAA, "2003:dd:d7ff::fe71:aaaa"),
				tr("foo", dnsv2.TypeMX, "10 aspmx.l.google.com."),
				tr("foo", dnsv2.TypeMX, "20 alt1.aspmx.l.google.com."),
				tr("zzz", dnsv2.TypeA, "3.3.3.3"),
				tr("zzz", dnsv2.TypeA, "4.4.4.4"),
				tr("zzz", dnsv2.TypeAAAA, "2003:dd:d7ff::fe71:cccc"),
			).ExpectNoChanges(),

			// ByLabel: Change within a (name) while we ignore the rest
			tc("IGNORE change ByLabel",
				ignore("foo", "MX", ""),
				tr("foo", dnsv2.TypeA, "1.1.1.1"),
				tr("foo", dnsv2.TypeA, "12.12.12.12"), // CHANGE
				tr("foo", dnsv2.TypeAAAA, "2003:dd:d7ff::fe71:aaaa"),
				// tr("foo", dnsv2.TypeMX, "10 aspmx.l.google.com."),
				// tr("foo", dnsv2.TypeMX, "20 alt1.aspmx.l.google.com"),
				tr("zzz", dnsv2.TypeA, "3.3.3.3"),
				tr("zzz", dnsv2.TypeA, "4.4.4.4"),
				tr("zzz", dnsv2.TypeAAAA, "2003:dd:d7ff::fe71:cccc"),
			),
			tc("VERIFY PREVIOUS",
				tr("foo", dnsv2.TypeA, "1.1.1.1"),
				tr("foo", dnsv2.TypeA, "12.12.12.12"),
				tr("foo", dnsv2.TypeAAAA, "2003:dd:d7ff::fe71:aaaa"),
				tr("foo", dnsv2.TypeMX, "10 aspmx.l.google.com."),
				tr("foo", dnsv2.TypeMX, "20 alt1.aspmx.l.google.com."),
				tr("zzz", dnsv2.TypeA, "3.3.3.3"),
				tr("zzz", dnsv2.TypeA, "4.4.4.4"),
				tr("zzz", dnsv2.TypeAAAA, "2003:dd:d7ff::fe71:cccc"),
			).ExpectNoChanges(),

			// ByRecordSet: Change within a (name+type) while we ignore the rest
			tc("IGNORE change ByRecordSet",
				ignore("foo", "MX,AAAA", ""),
				tr("foo", dnsv2.TypeA, "1.1.1.1"),
				tr("foo", dnsv2.TypeA, "13.13.13.13"), // CHANGE
				// tr("foo", dnsv2.TypeAAAA, "2003:dd:d7ff::fe71:aaaa"),
				// tr("foo", dnsv2.TypeMX, "10 aspmx.l.google.com."),
				// tr("foo", dnsv2.TypeMX, "20 alt1.aspmx.l.google.com"),
				tr("zzz", dnsv2.TypeA, "3.3.3.3"),
				tr("zzz", dnsv2.TypeA, "4.4.4.4"),
				tr("zzz", dnsv2.TypeAAAA, "2003:dd:d7ff::fe71:cccc"),
			),
			tc("VERIFY PREVIOUS",
				tr("foo", dnsv2.TypeA, "1.1.1.1"),
				tr("foo", dnsv2.TypeA, "13.13.13.13"),
				tr("foo", dnsv2.TypeAAAA, "2003:dd:d7ff::fe71:aaaa"),
				tr("foo", dnsv2.TypeMX, "10 aspmx.l.google.com."),
				tr("foo", dnsv2.TypeMX, "20 alt1.aspmx.l.google.com."),
				tr("zzz", dnsv2.TypeA, "3.3.3.3"),
				tr("zzz", dnsv2.TypeA, "4.4.4.4"),
				tr("zzz", dnsv2.TypeAAAA, "2003:dd:d7ff::fe71:cccc"),
			).ExpectNoChanges(),

			// Change within a (name+type+data) ("ByRecord")
			tc("IGNORE change ByRecord",
				ignore("foo", "A", "1.1.1.1"),
				// tr("foo", dnsv2.TypeA, "1.1.1.1"),
				tr("foo", dnsv2.TypeA, "14.14.14.14"),
				tr("foo", dnsv2.TypeAAAA, "2003:dd:d7ff::fe71:aaaa"),
				tr("foo", dnsv2.TypeMX, "10 aspmx.l.google.com."),
				tr("foo", dnsv2.TypeMX, "20 alt1.aspmx.l.google.com."),
				tr("zzz", dnsv2.TypeA, "3.3.3.3"),
				tr("zzz", dnsv2.TypeA, "4.4.4.4"),
				tr("zzz", dnsv2.TypeAAAA, "2003:dd:d7ff::fe71:cccc"),
			),
			tc("VERIFY PREVIOUS",
				tr("foo", dnsv2.TypeA, "1.1.1.1"),
				tr("foo", dnsv2.TypeA, "14.14.14.14"),
				tr("foo", dnsv2.TypeAAAA, "2003:dd:d7ff::fe71:aaaa"),
				tr("foo", dnsv2.TypeMX, "10 aspmx.l.google.com."),
				tr("foo", dnsv2.TypeMX, "20 alt1.aspmx.l.google.com."),
				tr("zzz", dnsv2.TypeA, "3.3.3.3"),
				tr("zzz", dnsv2.TypeA, "4.4.4.4"),
				tr("zzz", dnsv2.TypeAAAA, "2003:dd:d7ff::fe71:cccc"),
			).ExpectNoChanges(),
		),

		// IGNORE repro bug reports

		// https://github.com/DNSControl/dnscontrol/issues/2285
		testgroup("IGNORE_TARGET b2285",
			// Vercel has a very strict rate limit, let's just skip IGNORE* tests for Vercel
			not("VERCEL"),
			tc("Create some records",
				tr("foo", dnsv2.TypeCNAME, "redact1.acm-validations.aws."),
				tr("bar", dnsv2.TypeCNAME, "redact2.acm-validations.aws."),
			),
			tc("Add a new record - ignoring test.foo.com.",
				ignoreTarget("**.acm-validations.aws.", "CNAME"),
			).ExpectNoChanges(),
			tc("VERIFY PREVIOUS",
				tr("foo", dnsv2.TypeCNAME, "redact1.acm-validations.aws."),
				tr("bar", dnsv2.TypeCNAME, "redact2.acm-validations.aws."),
			).ExpectNoChanges(),
		),

		// https://github.com/DNSControl/dnscontrol/issues/2822
		// Don't send empty updates.
		// A carefully constructed IGNORE() can ignore all the
		// changes. This resulted in the deSEC provider generating an
		// empty upsert, which the API rejected.
		testgroup("IGNORE everything b2822",
			// Vercel has a very strict rate limit, let's just skip IGNORE* tests for Vercel
			not("VERCEL"),
			tc("Create some records",
				tr("dyndns-city1", dnsv2.TypeA, "91.42.1.1"),
				tr("dyndns-city2", dnsv2.TypeA, "91.42.1.2"),
				tr("dyndns-city1", dnsv2.TypeAAAA, "2003:dd:d7ff::fe71:ce77"),
				tr("dyndns-city2", dnsv2.TypeAAAA, "2003:dd:d7ff::fe71:ce78"),
			),
			tc("ignore them all",
				tr("dyndns-city1", dnsv2.TypeA, "91.42.1.1"),
				tr("dyndns-city2", dnsv2.TypeA, "91.42.1.2"),
				tr("dyndns-city1", dnsv2.TypeAAAA, "2003:dd:d7ff::fe71:ce77"),
				tr("dyndns-city2", dnsv2.TypeAAAA, "2003:dd:d7ff::fe71:ce78"),
				ignore("dyndns-city1", "A,AAAA", ""),
				ignore("dyndns-city2", "A,AAAA", ""),
			).ExpectNoChanges().UnsafeIgnore(),
			tc("VERIFY PREVIOUS",
				tr("dyndns-city1", dnsv2.TypeA, "91.42.1.1"),
				tr("dyndns-city2", dnsv2.TypeA, "91.42.1.2"),
				tr("dyndns-city1", dnsv2.TypeAAAA, "2003:dd:d7ff::fe71:ce77"),
				tr("dyndns-city2", dnsv2.TypeAAAA, "2003:dd:d7ff::fe71:ce78"),
			).ExpectNoChanges(),
		),

		// https://github.com/DNSControl/dnscontrol/issues/3227
		testgroup("IGNORE w/change b3227",
			not(
				"NAMECHEAP", // Will fail until converted to use diff2 module.
				"VERCEL",    // Vercel has a very strict rate limit, let's just skip IGNORE* tests for Vercel
			),
			tc("Create some records",
				tr("testignore", dnsv2.TypeA, "8.8.8.8"),
				tr("testdefined", dnsv2.TypeA, "9.9.9.9"),
			),
			tc("ignore",
				// tr("testignore", dnsv2.TypeA, "8.8.8.8"),
				tr("testdefined", dnsv2.TypeA, "9.9.9.9"),
				ignore("testignore", "", ""),
			).ExpectNoChanges(),
			tc("VERIFY PREVIOUS",
				tr("testignore", dnsv2.TypeA, "8.8.8.8"),
				tr("testdefined", dnsv2.TypeA, "9.9.9.9"),
			).ExpectNoChanges(),

			tc("Verify nothing changed",
				tr("testignore", dnsv2.TypeA, "8.8.8.8"),
				tr("testdefined", dnsv2.TypeA, "9.9.9.9"),
			).ExpectNoChanges(),
			tc("VERIFY PREVIOUS",
				tr("testignore", dnsv2.TypeA, "8.8.8.8"),
				tr("testdefined", dnsv2.TypeA, "9.9.9.9"),
			).ExpectNoChanges(),

			tc("ignore with change",
				// tr("testignore", dnsv2.TypeA, "8.8.8.8"),
				tr("testdefined", dnsv2.TypeA, "2.2.2.2"),
				ignore("testignore", "", ""),
			),
			tc("VERIFY PREVIOUS",
				tr("testignore", dnsv2.TypeA, "8.8.8.8"),
				tr("testdefined", dnsv2.TypeA, "2.2.2.2"),
			).ExpectNoChanges(),
		),

		// Narrative: Some providers send the list of DNS records one
		// "page" at a time. The data you get includes a flag that
		// indicates you to the request is incomplete and you need to
		// request the next page of data.  They don't realize that
		// computers have gigabytes of RAM and the largest DNS zone might
		// have kilobytes of records.  Unneeded complexity... sigh.
		//
		// Let's test to make sure we got the paging right. I always fear
		// off-by-one errors when I write this kind of code. Like... if a
		// get tells you it has returned a page that starts at record 0
		// and includes 100 records, should the next "get" request records
		// starting at 99 or 100 or 101?
		//
		// These tests can be VERY slow. That's why we use not() and
		// only() to skip these tests for providers that doesn't use
		// paging.

		testgroup("pager101",
			// Tests the paging code of providers.  Many providers page at 100.
			// Notes:
			//  - Gandi: page size is 100, therefore we test here but not other pager tests.
			//  - DIGITALOCEAN: page size is 100 (default: 20)
			//  - VERCEL: up to 100 per pages
			not(
				"AZURE_DNS",         // Removed because it is too slow
				"AZURE_PRIVATE_DNS", // Removed because it is too slow
				"BUNNY_DNS",         // Believed to not page.
				"CLOUDFLAREAPI",     // Infinite pagesize but due to slow speed, skipping.
				"CLOUDNS",           // Removed because it is too slow
				"CNR",               // Test breaks limits.
				"CSCGLOBAL",         // Doesn't page. Works fine.  Due to the slow API we skip.
				"DESEC",             // Skip due to daily update limits.
				"DIGITALOCEAN",      // No paging. Why bother?
				"DNSIMPLE",          // Daily update quota.
				"FORTIGATE",         // No paging
				"GANDI_V5",          // Their API is so damn slow. We'll add it back as needed.
				"HEDNS",             // Doesn't page. Works fine.  Due to the slow API we skip.
				"LINODE",            // Believed to not page.
				"LOOPIA",            // Their API is so damn slow. Plus, no paging.
				"MISAKA",            // Believed to not page.
				"NAMEDOTCOM",        // Their API is so damn slow. We'll add it back as needed.
				"NETLIFY",           // Belived to not page.
				"NEXDNS",            // Belived to not page.
				"NS1",               // Free acct only allows 50 records, therefore we skip
				"OPENPROVIDER",      // Bulk cleanup intermittently fails with API gateway timeouts.
				"OVH",               // Believed to not page.
				"TRANSIP",           // Doesn't page. Works fine.  Due to the slow API we skip.
				"VERCEL",            // Rate limit 100 creation per hour, 101 needs an hour, too much
				"VULTR",             // Historically excluded from this test (previously via -end 34).
			),
			/*
				FYI:
				Known pagers: (should run this test)
				AXFRDDNS, AXFRDDNS_DNSSEC, BIND, GCLOUD, LUADNS,
				MYTHICBEASTS, NAMEOCEAN, NETNOD, POWERDNS, ROUTE53,
				SAKURACLOUD
				Known non-pagers: (should NOT run this test)
				ALIDNS, BUNNY_DNS, LINODE, MISAKA, NETLIFY, NEXDNS, OVH
			*/
			tc("99 records", manyA("pager101-rec%04d", "1.2.3.4", 99)...),
			tc("100 records", manyA("pager101-rec%04d", "1.2.3.4", 100)...),
			tc("101 records", manyA("pager101-rec%04d", "1.2.3.4", 101)...),
		),

		testgroup("pager601",
			only(
				// Only list providers that definitely need this test and can run it quickly.
				"ORACLE",
				"ROUTE53", // Fancy batching code needs testing.
			),
			tc("601 records", manyA("pager601-rec%04d", "1.2.3.4", 600)...),
			tc("Update 601 records", manyA("pager601-rec%04d", "1.2.3.5", 600)...),
		),

		testgroup("pager1201",
			only(
				// Only list providers that definitely need this test and can run it quickly.
				"GCLOUD",
				"HOSTINGDE",
				"ORACLE",
				"ROUTE53", // Fancy batching code needs testing.
			),
			tc("1200 records", manyA("pager1201-rec%04d", "1.2.3.4", 1200)...),
			tc("Update 1200 records", manyA("pager1201-rec%04d", "1.2.3.5", 1200)...),
		),

		// Test the boundaries of Google' batch system.
		// 1200 is used because it is larger than batchMax.
		// https://github.com/DNSControl/dnscontrol/pull/2762#issuecomment-1877825559
		testgroup("batchRecordswithOthers",
			only(
				//"GCLOUD",
				"HOSTINGDE", // Pages.
				"ORACLE",
			),
			tc("1200 records",
				manyA("batch-rec%04d", "1.2.3.4", 1200)...),
			tc("Update 1200 records and Create others", append(
				manyA("batch-arec%04d", "1.2.3.4", 1200),
				manyA("batch-rec%04d", "1.2.3.5", 1200)...)...),
			tc("Update 1200 records and Create and Delete others", append(
				manyA("batch-rec%04d", "1.2.3.4", 1200),
				manyA("batch-zrec%04d", "1.2.3.4", 1200)...)...),
		),

		// Clear everything out.
		testgroup("CLEAR"), //tc("Create A", tr("testa", dnsv2.TypeA, "1.1.1.1")),

		// This MUST be the last test.
		testgroup("final",
			tc("final", tr("final", dnsv2.TypeTXT, `"TestDNSProviders was successful!"`)),
		),

		// Narrative: Congrats! You're done!  If you've made it this far
		// you're very close to being able to submit your PR.  Here's
		// some tips:

		// 1. Ask for help!  It is normal to submit a PR when most (but
		//    not all) tests are passing.  The community would be glad to
		//    help fix the remaining tests.
		// 2. Take a moment to clean up your code. Delete debugging
		//    statements, add comments, run "staticcheck".
		// 3. Thing change: Once your PR is accepted, re-run these tests
		//    every quarter. There may be library updates, API changes,
		//    etc.
	}

	return tests
}
