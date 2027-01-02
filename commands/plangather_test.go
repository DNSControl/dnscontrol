package commands

import (
	"bytes"
	"errors"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/DNSControl/dnscontrol/v5/models"
	"github.com/DNSControl/dnscontrol/v5/pkg/printer"
	"github.com/DNSControl/dnscontrol/v5/pkg/providers"
)

// fakeDNS is a DNS provider driver that implements only models.DNSProvider.
type fakeDNS struct {
	ns    map[string][]string // GetNameservers results, by zone name.
	nsErr map[string]error
	delay time.Duration // How long each call takes.

	mu      sync.Mutex
	nsCalls []string

	running, maxRunning *atomic.Int32 // Calls in progress; may be shared by several fakes.
}

func newFakeDNS() *fakeDNS {
	return &fakeDNS{ns: map[string][]string{}, nsErr: map[string]error{}, running: &atomic.Int32{}, maxRunning: &atomic.Int32{}}
}

// call records that a call is in progress for the length of the delay.
func (f *fakeDNS) call() {
	n := f.running.Add(1)
	defer f.running.Add(-1)
	for {
		m := f.maxRunning.Load()
		if n <= m || f.maxRunning.CompareAndSwap(m, n) {
			break
		}
	}
	time.Sleep(f.delay)
}

func (f *fakeDNS) AuditRecords(models.Records) []error { return nil }
func (f *fakeDNS) GetZoneRecords(*models.DomainConfig) (models.Records, error) {
	return nil, nil
}

func (f *fakeDNS) GetZoneRecordsCorrections(*models.DomainConfig, models.Records) ([]*models.Correction, int, error) {
	return nil, 0, nil
}

func (f *fakeDNS) GetNameservers(domain string) ([]*models.Nameserver, error) {
	f.call()
	f.mu.Lock()
	f.nsCalls = append(f.nsCalls, domain)
	f.mu.Unlock()
	if err := f.nsErr[domain]; err != nil {
		return nil, err
	}
	return models.ToNameservers(f.ns[domain])
}

func (f *fakeDNS) calls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	c := slices.Clone(f.nsCalls)
	slices.Sort(c)
	return c
}

// fakeLister is a fakeDNS that implements providers.ZoneLister.
type fakeLister struct {
	*fakeDNS
	zones     []string
	listErr   error
	listCalls atomic.Int32
}

func (f *fakeLister) ListZones() ([]string, error) {
	f.call()
	f.listCalls.Add(1)
	return f.zones, f.listErr
}

// fakeSurveyor is a fakeDNS that implements providers.ZoneSurveyor.
type fakeSurveyor struct {
	*fakeDNS
	survey func([]*providers.ZoneSurvey) error
}

func (f *fakeSurveyor) SurveyZones(zs []*providers.ZoneSurvey) error {
	f.call()
	return f.survey(zs)
}

// svc is a SERVICE() for gatherZone.
type svc struct {
	cred, ptype string
	driver      models.DNSProvider
	metadata    string
}

// gatherZone makes a zone with the given registrar type and SERVICE()s.
func gatherZone(name, registrarType string, services ...svc) *models.DomainConfig {
	dc := models.MustNewDomainConfig(name)
	dc.RegistrarName = "reg"
	dc.RegistrarInstance = &models.RegistrarInstance{Name: "reg", ProviderType: registrarType}
	for _, s := range services {
		dc.DNSProviderInstances = append(dc.DNSProviderInstances, &models.DNSProviderInstance{
			Name: s.cred, ProviderType: s.ptype,
			Driver:   s.driver,
			Metadata: []byte(s.metadata),
		})
	}
	return dc
}

// gatherPlan makes a plan of the zones, printing to buf with preset p.
func gatherPlan(buf *bytes.Buffer, p printer.Preset, zones ...*models.DomainConfig) *Plan {
	plan := GeneratePlan(&models.DNSConfig{Domains: zones}, nil, printer.NewOutput(buf, p))
	return &plan
}

// findZone returns the ZonePlan of a zone (by UniqueName) at a creds entry.
func findZone(t *testing.T, plan *Plan, uniqueName, cred string) *ZonePlan {
	t.Helper()
	for i := range plan.Providers {
		for j := range plan.Providers[i].Creds {
			cp := &plan.Providers[i].Creds[j]
			for k := range cp.Zones {
				if cp.CredEntry == cred && cp.Zones[k].UniqueName == uniqueName {
					return &cp.Zones[k]
				}
			}
		}
	}
	t.Fatalf("zone %s at %s is not in the plan", uniqueName, cred)
	return nil
}

func nsNames(nss []*models.Nameserver) []string {
	var r []string
	for _, n := range nss {
		r = append(r, n.Name)
	}
	return r
}

func TestGatherListZones(t *testing.T) {
	l := &fakeLister{fakeDNS: newFakeDNS(), zones: []string{"A.COM.", "xn--d1a.com", "other.com"}}
	l.ns["a.com"] = []string{"ns1.example.net"}
	lz := svc{"lister", "LISTER", l, ""}
	var buf bytes.Buffer
	plan := gatherPlan(&buf, printer.PresetFull,
		gatherZone("a.com", "GANDI_V5", lz),
		gatherZone("b.com", "GANDI_V5", lz), // Missing.
		gatherZone("д.com", "GANDI_V5", lz), // Exists; listed as punycode.
		gatherZone("none.com", "NONE", lz),  // Missing; no delegation.
		gatherZone("noreg.com", "NONE", lz), // Missing.
		gatherZone("other.com", "NONE", lz), // Exists; no delegation, so no GetNameservers.
		gatherZone("nosvc.com", "GANDI_V5"), // No SERVICE(): not surveyed.
	)
	if err := plan.Gather(GatherOptions{ConcurMax: 10}); err != nil {
		t.Fatal(err)
	}
	if n := l.listCalls.Load(); n != 1 {
		t.Errorf("ListZones was called %d times, want 1", n)
	}
	for _, tt := range []struct {
		zone string
		want ZoneExistence
		id   string
	}{
		{"a.com", ZoneExists, "a.com"},
		{"b.com", ZoneMissing, ""},
		{"xn--d1a.com", ZoneExists, "xn--d1a.com"},
		{"none.com", ZoneMissing, ""},
		{"other.com", ZoneExists, "other.com"},
	} {
		zp := findZone(t, plan, tt.zone, "lister")
		if zp.Existence != tt.want || zp.ZoneID != tt.id {
			t.Errorf("%s: got %v %q, want %v %q", tt.zone, zp.Existence, zp.ZoneID, tt.want, tt.id)
		}
	}
	// GetNameservers is called for zones that exist and whose delegation is checked.
	if got, want := l.calls(), []string{"a.com", "xn--d1a.com"}; !slices.Equal(got, want) {
		t.Errorf("GetNameservers calls: got %v, want %v", got, want)
	}
	a := findZone(t, plan, "a.com", "lister")
	if !a.NameserversKnown || !slices.Equal(nsNames(a.Nameservers), []string{"ns1.example.net"}) {
		t.Errorf("a.com nameservers: %v %v", a.NameserversKnown, nsNames(a.Nameservers))
	}
	d := findZone(t, plan, "xn--d1a.com", "lister")
	if !d.NameserversKnown || d.Nameservers == nil || len(d.Nameservers) != 0 {
		t.Errorf("xn--d1a.com: an empty list should be known and empty, got %v %#v", d.NameserversKnown, d.Nameservers)
	}
	if o := findZone(t, plan, "other.com", "lister"); o.NameserversKnown {
		t.Errorf("other.com: nameservers should not be gathered")
	}
	if buf.Len() != 0 {
		t.Errorf("unexpected output:\n%s", buf.String())
	}
}

func TestGatherSplitHorizonWarning(t *testing.T) {
	l := &fakeLister{fakeDNS: newFakeDNS(), zones: []string{"x.com"}}
	lz := svc{"lister", "LISTER", l, ""}
	var buf bytes.Buffer
	plan := gatherPlan(&buf, printer.PresetFull,
		gatherZone("x.com!inside", "NONE", lz),
		gatherZone("x.com!outside", "NONE", lz),
		gatherZone("y.com", "NONE", lz),
	)
	if err := plan.Gather(GatherOptions{ConcurMax: 1}); err != nil {
		t.Fatal(err)
	}
	for _, u := range []string{"x.com!inside", "x.com!outside"} {
		if zp := findZone(t, plan, u, "lister"); zp.Existence != ZoneExists || zp.ZoneID != "x.com" {
			t.Errorf("%s: got %v %q", u, zp.Existence, zp.ZoneID)
		}
	}
	want := "WARNING: lister: x.com!inside, x.com!outside: whether each exists may be unreliable because LISTER does not implement SurveyZones\n"
	if got := buf.String(); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestGatherSurveyZones(t *testing.T) {
	s := &fakeSurveyor{fakeDNS: newFakeDNS()}
	var got []providers.ZoneSurvey
	s.survey = func(zs []*providers.ZoneSurvey) error {
		for _, z := range zs {
			got = append(got, *z)
			switch z.UniqueName {
			case "a.com!inside":
				z.Exists, z.ID = true, "Z-INSIDE"
				z.Nameservers = []*models.Nameserver{{Name: "NS1.Example.NET."}, {Name: "ns2.example.net"}}
				z.NameserversKnown = true
				z.NameserverAddrs = map[string]models.NameserverAddrs{
					"ns1.example.net.": {
						IPv4: []netip.Addr{netip.MustParseAddr("192.0.2.1")},
						IPv6: []netip.Addr{netip.MustParseAddr("2001:db8::1"), netip.MustParseAddr("::ffff:192.0.2.2")},
					},
				}
			case "b.com":
				// Missing.
			case "c.com":
				z.Exists, z.ID = true, "Z-C" // Nameservers unknown.
			}
		}
		return nil
	}
	sz := svc{"surveyor", "SURVEYOR", s, ""}
	var buf bytes.Buffer
	plan := gatherPlan(&buf, printer.PresetFull,
		gatherZone("a.com!inside", "GANDI_V5", sz),
		gatherZone("b.com", "GANDI_V5", sz),
		gatherZone("c.com", "NONE", sz),
	)
	if err := plan.Gather(GatherOptions{ConcurMax: 10}); err != nil {
		t.Fatal(err)
	}

	// What SurveyZones was asked.
	if len(got) != 3 {
		t.Fatalf("SurveyZones got %d zones", len(got))
	}
	if q := got[0]; q.Name != "a.com" || q.Tag != "inside" || q.UniqueName != "a.com!inside" || q.DomainConfig == nil || !q.WantNameservers {
		t.Errorf("SurveyZones query: %+v", q)
	}
	if got[2].WantNameservers {
		t.Errorf("c.com has registrar NONE, so WantNameservers should be false")
	}

	a := findZone(t, plan, "a.com!inside", "surveyor")
	if a.Existence != ZoneExists || a.ZoneID != "Z-INSIDE" || !a.NameserversKnown {
		t.Errorf("a.com!inside: %v %q %v", a.Existence, a.ZoneID, a.NameserversKnown)
	}
	if g := nsNames(a.Nameservers); !slices.Equal(g, []string{"ns1.example.net", "ns2.example.net"}) {
		t.Errorf("a.com!inside nameservers: %v", g)
	}
	addrs, ok := a.NameserverAddrs["ns1.example.net"]
	if !ok || len(a.NameserverAddrs) != 1 {
		t.Fatalf("a.com!inside addrs: %v", a.NameserverAddrs)
	}
	if g := addrs.IPv4; !slices.Equal(g, []netip.Addr{netip.MustParseAddr("192.0.2.1"), netip.MustParseAddr("192.0.2.2")}) {
		t.Errorf("IPv4: %v", g)
	}
	if g := addrs.IPv6; !slices.Equal(g, []netip.Addr{netip.MustParseAddr("2001:db8::1")}) {
		t.Errorf("IPv6: %v", g)
	}
	if b := findZone(t, plan, "b.com", "surveyor"); b.Existence != ZoneMissing || b.ZoneID != "" {
		t.Errorf("b.com: %v %q", b.Existence, b.ZoneID)
	}
	if c := findZone(t, plan, "c.com", "surveyor"); c.Existence != ZoneExists || c.NameserversKnown {
		t.Errorf("c.com: %v %v", c.Existence, c.NameserversKnown)
	}
	// SurveyZones reported on every zone, so GetNameservers is not called.
	if c := s.calls(); len(c) != 0 {
		t.Errorf("GetNameservers was called: %v", c)
	}
}

func TestGatherSurveyZonesErrors(t *testing.T) {
	s := &fakeSurveyor{fakeDNS: newFakeDNS()}
	s.survey = func(zs []*providers.ZoneSurvey) error {
		for _, z := range zs {
			switch z.Name {
			case "noid.com":
				z.Exists = true
			case "idmissing.com":
				z.ID = "Z1"
			case "err.com":
				z.Exists, z.ID, z.Err = true, "Z2", errors.New("boom")
			case "badaddr.com":
				z.Exists, z.ID, z.NameserversKnown = true, "Z3", true
				z.Nameservers = []*models.Nameserver{{Name: "ns1.example.net"}}
				z.NameserverAddrs = map[string]models.NameserverAddrs{"ns9.example.net": {}}
			case "bad4.com":
				z.Exists, z.ID, z.NameserversKnown = true, "Z4", true
				z.Nameservers = []*models.Nameserver{{Name: "ns1.example.net"}}
				z.NameserverAddrs = map[string]models.NameserverAddrs{"ns1.example.net": {IPv4: []netip.Addr{netip.MustParseAddr("2001:db8::1")}}}
			}
		}
		return nil
	}
	sz := svc{"surveyor", "SURVEYOR", s, ""}
	var buf bytes.Buffer
	plan := gatherPlan(&buf, printer.PresetFull,
		gatherZone("noid.com", "NONE", sz),
		gatherZone("idmissing.com", "NONE", sz),
		gatherZone("err.com", "NONE", sz),
		gatherZone("badaddr.com", "NONE", sz),
		gatherZone("bad4.com", "NONE", sz),
	)
	err := plan.Gather(GatherOptions{ConcurMax: 10})
	if err == nil || err.Error() != "5 errors while surveying the zones" {
		t.Errorf("Gather() error = %v", err)
	}
	for _, z := range []string{"noid.com", "idmissing.com", "err.com"} {
		if zp := findZone(t, plan, z, "surveyor"); zp.Existence != ExistenceUnknown {
			t.Errorf("%s: got %v, want unknown", z, zp.Existence)
		}
	}
	// A bad nameserver report leaves the zone existing, with unknown nameservers.
	for _, z := range []string{"badaddr.com", "bad4.com"} {
		if zp := findZone(t, plan, z, "surveyor"); zp.Existence != ZoneExists || zp.NameserversKnown {
			t.Errorf("%s: got %v %v", z, zp.Existence, zp.NameserversKnown)
		}
	}
	want := `ERROR: surveyor: zone noid.com: SurveyZones reported that the zone exists, but no ID
ERROR: surveyor: zone idmissing.com: SurveyZones reported that the zone does not exist, but an ID ("Z1")
ERROR: surveyor: zone err.com: boom
ERROR: surveyor: zone badaddr.com: SurveyZones: addresses for "ns9.example.net", which is not one of the nameservers
ERROR: surveyor: zone bad4.com: SurveyZones: nameserver ns1.example.net: 2001:db8::1 is not an IPv4 address
`
	if got := buf.String(); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}

	// An error from SurveyZones itself leaves every zone unknown.
	s.survey = func([]*providers.ZoneSurvey) error { return errors.New("API down") }
	buf.Reset()
	plan = gatherPlan(&buf, printer.PresetFull, gatherZone("a.com", "NONE", sz))
	if err := plan.Gather(GatherOptions{ConcurMax: 10}); err == nil {
		t.Error("Gather() should fail")
	}
	if zp := findZone(t, plan, "a.com", "surveyor"); zp.Existence != ExistenceUnknown {
		t.Errorf("a.com: got %v", zp.Existence)
	}
	if got := buf.String(); got != "ERROR: surveyor: SurveyZones: API down\n" {
		t.Errorf("got %q", got)
	}
}

func TestGatherNoListerAndErrors(t *testing.T) {
	// A provider with neither SurveyZones nor ListZones: existence is
	// unknown, but GetNameservers is still asked.
	d := newFakeDNS()
	d.ns["a.com"] = []string{"ns1.plain.net"}
	d.nsErr["b.com"] = errors.New("no such zone")
	// A provider whose ListZones fails.
	l := &fakeLister{fakeDNS: newFakeDNS(), listErr: errors.New("forbidden")}
	var buf bytes.Buffer
	plan := gatherPlan(&buf, printer.PresetFull,
		gatherZone("a.com", "GANDI_V5", svc{"plain", "PLAIN", d, ""}),
		gatherZone("b.com", "GANDI_V5", svc{"plain", "PLAIN", d, ""}),
		gatherZone("c.com", "GANDI_V5", svc{"lister", "LISTER", l, ""}),
	)
	err := plan.Gather(GatherOptions{ConcurMax: 10})
	if err == nil || err.Error() != "2 errors while surveying the zones" {
		t.Errorf("Gather() error = %v", err)
	}
	a := findZone(t, plan, "a.com", "plain")
	if a.Existence != ExistenceUnknown || !a.NameserversKnown || !slices.Equal(nsNames(a.Nameservers), []string{"ns1.plain.net"}) {
		t.Errorf("a.com: %v %v %v", a.Existence, a.NameserversKnown, nsNames(a.Nameservers))
	}
	if b := findZone(t, plan, "b.com", "plain"); b.NameserversKnown {
		t.Errorf("b.com: GetNameservers failed, so the nameservers should be unknown")
	}
	if c := findZone(t, plan, "c.com", "lister"); c.Existence != ExistenceUnknown {
		t.Errorf("c.com: got %v", c.Existence)
	}
	want := "ERROR: lister: ListZones: forbidden\nERROR: plain: zone b.com: GetNameservers: no such zone\n"
	if got := buf.String(); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestGatherGroupsByMetadata(t *testing.T) {
	// One creds entry, two SERVICE() metadata: two drivers, surveyed separately.
	l1 := &fakeLister{fakeDNS: newFakeDNS(), zones: []string{"a.com"}}
	l2 := &fakeLister{fakeDNS: newFakeDNS(), zones: []string{"b.com"}}
	var buf bytes.Buffer
	plan := gatherPlan(&buf, printer.PresetFull,
		gatherZone("a.com", "NONE", svc{"lister", "LISTER", l1, `{"x":1}`}),
		gatherZone("b.com", "NONE", svc{"lister", "LISTER", l2, `{"x":2}`}),
		gatherZone("c.com", "NONE", svc{"lister", "LISTER", l1, `{"x":1}`}),
	)
	if err := plan.Gather(GatherOptions{ConcurMax: 10}); err != nil {
		t.Fatal(err)
	}
	if l1.listCalls.Load() != 1 || l2.listCalls.Load() != 1 {
		t.Errorf("ListZones calls: %d %d, want 1 1", l1.listCalls.Load(), l2.listCalls.Load())
	}
	for _, z := range []string{"a.com", "b.com"} {
		if zp := findZone(t, plan, z, "lister"); zp.Existence != ZoneExists {
			t.Errorf("%s: got %v", z, zp.Existence)
		}
	}
	if zp := findZone(t, plan, "c.com", "lister"); zp.Existence != ZoneMissing {
		t.Errorf("c.com: got %v", zp.Existence)
	}
}

func TestGatherConcurrency(t *testing.T) {
	// concurMax limits all calls; a provider type that can not run
	// concurrently runs one call at a time.
	running, maxAll := &atomic.Int32{}, &atomic.Int32{}
	newL := func() *fakeLister {
		l := &fakeLister{fakeDNS: newFakeDNS()}
		l.delay = 20 * time.Millisecond
		l.running, l.maxRunning = running, maxAll
		return l
	}
	serial := newFakeDNS() // Its own counters.
	serial.delay = 20 * time.Millisecond
	var zones []*models.DomainConfig
	for i, n := range []string{"a", "b", "c", "d", "e", "f"} {
		zones = append(zones, gatherZone(n+".com", "NONE", svc{"l" + n, "LISTER", newL(), ""}))
		zones = append(zones, gatherZone(n+".org", "GANDI_V5", svc{"serial", "SERIAL", serial, string(rune('0' + i))}))
	}
	for _, tt := range []struct {
		concurMax   int
		wantAllMax  int32 // The most LISTER calls at once.
		serialLimit int32
	}{
		{1, 1, 1},
		{3, 3, 1},
	} {
		running.Store(0)
		maxAll.Store(0)
		serial.maxRunning.Store(0)
		var buf bytes.Buffer
		plan := gatherPlan(&buf, printer.PresetFull, zones...)
		err := plan.Gather(GatherOptions{
			ConcurMax: tt.concurMax,
			CanConcur: func(pt string) bool { return pt != "SERIAL" },
		})
		if err != nil {
			t.Fatal(err)
		}
		if got := maxAll.Load(); got > tt.wantAllMax || (tt.wantAllMax > 1 && got < 2) {
			t.Errorf("concurMax %d: %d LISTER calls ran at once, want at most %d (and some concurrency)", tt.concurMax, got, tt.wantAllMax)
		}
		if got := serial.maxRunning.Load(); got != tt.serialLimit {
			t.Errorf("concurMax %d: %d SERIAL calls ran at once, want %d", tt.concurMax, got, tt.serialLimit)
		}
		if c := serial.calls(); len(c) != 6 {
			t.Errorf("SERIAL GetNameservers calls: %v", c)
		}
		serial.nsCalls = nil
	}
}

func TestPrintPlanGathered(t *testing.T) {
	l := &fakeLister{fakeDNS: newFakeDNS(), zones: []string{"a.com"}}
	l.ns["a.com"] = []string{"ns1.example.net", "ns2.example.net"}
	d := newFakeDNS()
	zones := func() []*models.DomainConfig {
		return []*models.DomainConfig{
			gatherZone("a.com", "GANDI_V5", svc{"lister", "LISTER", l, ""}),
			gatherZone("b.com", "GANDI_V5", svc{"lister", "LISTER", l, ""}),
			gatherZone("c.com", "NONE", svc{"lister", "LISTER", l, ""}),
			gatherZone("d.com", "NONE", svc{"plain", "PLAIN", d, ""}),
			gatherZone("e.com", "NONE"),
		}
	}
	for _, tt := range []struct {
		preset printer.Preset
		want   string
	}{
		{printer.PresetFull, `LISTER
  lister
    a.com (reg)
    b.com (reg) [missing]
    c.com [missing]
PLAIN
  plain
    d.com [unknown]
(no DNS provider)
    e.com
`},
		{printer.PresetDebug, `LISTER
  lister
    a.com (reg) [id=a.com ns=ns1.example.net,ns2.example.net]
    b.com (reg) [missing]
    c.com [missing]
PLAIN
  plain
    d.com [unknown]
(no DNS provider)
    e.com
`},
	} {
		var gbuf, buf bytes.Buffer
		plan := gatherPlan(&gbuf, tt.preset, zones()...)
		if err := plan.Gather(GatherOptions{ConcurMax: 1}); err != nil {
			t.Fatal(err)
		}
		plan.Out = printer.NewOutput(&buf, printer.PresetFull)
		if tt.preset == printer.PresetDebug {
			plan.Out = printer.NewOutput(&buf, printer.PresetDebug)
		}
		PrintPlan(*plan)
		got := buf.String()
		if tt.preset == printer.PresetDebug {
			// Remove the "[plan]" labels.
			var lines []string
			for line := range strings.Lines(got) {
				lines = append(lines, strings.TrimPrefix(line, "[plan]               "))
			}
			got = strings.Join(lines, "")
		}
		if got != tt.want {
			t.Errorf("%s: got:\n%s\nwant:\n%s", tt.preset, got, tt.want)
		}
	}
}
