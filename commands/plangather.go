package commands

import (
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"strings"
	"sync"

	"github.com/DNSControl/dnscontrol/v5/models"
	"github.com/DNSControl/dnscontrol/v5/pkg/domaintags"
	"github.com/DNSControl/dnscontrol/v5/pkg/providers"
)

// GatherOptions controls Plan.Gather.
type GatherOptions struct {
	// ConcurMax is the most provider calls that run at once (--cmax).
	// 1 or less runs them one at a time.
	ConcurMax int

	// CanConcur reports whether calls to a provider type may run at the
	// same time as each other. If not, they run one at a time, though
	// calls to other provider types still run alongside them. nil uses
	// each provider's CanConcur capability.
	CanConcur func(providerType string) bool
}

// surveyUnit is the zones of one credentials entry that share a driver
// (InitializeProviders makes one driver per creds entry and SERVICE()
// metadata). Each unit is surveyed with one call.
type surveyUnit struct {
	providerType string
	credEntry    string
	driver       models.DNSProvider
	zones        []*ZonePlan
	surveyed     bool // SurveyZones reported the nameservers, so stage 2 skips this unit.
}

// messages are the errors and warnings of one task, printed after all
// tasks finish so that the output does not depend on which ran first.
type messages struct {
	warnings []string
	errs     []error
}

// Gather asks the DNS providers which zones of the plan exist, their IDs
// and their nameservers, and fills in those fields of each ZonePlan (see
// providers.ZoneSurvey). It prints errors and warnings to plan.Out, and
// returns an error if any zone could not be surveyed. Zones whose driver
// is nil are left unknown.
//
// Stage 1 surveys each unit (see surveyUnit): with SurveyZones if the
// provider implements providers.ZoneSurveyor, otherwise with ListZones
// if it implements providers.ZoneLister, otherwise the zones stay unknown.
// Stage 2 calls GetNameservers for each zone of a unit that SurveyZones did
// not report on, unless the zone is missing or its delegation will not be
// checked. Each stage's calls run concurrently (see GatherOptions).
func (plan *Plan) Gather(opts GatherOptions) error {
	canConcur := opts.CanConcur
	if canConcur == nil {
		canConcur = providerCanConcur
	}
	lim := newLimiter(opts.ConcurMax, canConcur)
	want := wantNameservers(plan)
	units := surveyUnits(plan)

	// Stage 1: which zones exist.
	msgs1 := make([]messages, len(units))
	var wg sync.WaitGroup
	for i, u := range units {
		lim.run(&wg, u.providerType, func() { msgs1[i] = u.survey(want) })
	}
	wg.Wait()

	// Stage 2: the nameservers of the zones that stage 1 did not report on.
	type nsTask struct {
		u  *surveyUnit
		zp *ZonePlan
	}
	var tasks []nsTask
	for _, u := range units {
		if u.surveyed {
			continue
		}
		for _, zp := range u.zones {
			if zp.Existence != ZoneMissing && want[zp.UniqueName] {
				tasks = append(tasks, nsTask{u, zp})
			}
		}
	}
	msgs2 := make([]messages, len(tasks))
	for i, t := range tasks {
		lim.run(&wg, t.u.providerType, func() { msgs2[i] = t.u.getNameservers(t.zp) })
	}
	wg.Wait()

	plan.Gathered = true
	nErrs := 0
	for _, m := range append(msgs1, msgs2...) {
		for _, w := range m.warnings {
			plan.Out.Warnf("%s\n", w)
		}
		for _, err := range m.errs {
			plan.Out.Errorf("%s\n", err)
		}
		nErrs += len(m.errs)
	}
	if nErrs != 0 {
		return fmt.Errorf("%d error%s while surveying the zones", nErrs, plural(nErrs))
	}
	return nil
}

// plural returns "s" unless n is 1.
func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

// wantNameservers returns, for each zone (by UniqueName), whether its
// delegation will be checked, and so its nameservers are needed.
func wantNameservers(plan *Plan) map[string]bool {
	want := map[string]bool{}
	for _, zc := range plan.Zones {
		ri := zc.Domain.RegistrarInstance
		want[zc.UniqueName] = !zc.SkipDelegation && ri != nil && ri.ProviderType != "NONE"
	}
	return want
}

// surveyUnits groups the zones of each credentials entry by driver, in
// plan order. Zones with no SERVICE() are left out.
func surveyUnits(plan *Plan) []*surveyUnit {
	var units []*surveyUnit
	for i := range plan.Providers {
		pp := &plan.Providers[i]
		for j := range pp.Creds {
			cp := &pp.Creds[j]
			byMetadata := map[string]*surveyUnit{}
			for k := range cp.Zones {
				zp := &cp.Zones[k]
				if zp.DNSProvider == nil || zp.DNSProvider.Driver == nil {
					continue
				}
				key := string(zp.DNSProvider.Metadata)
				u, ok := byMetadata[key]
				if !ok {
					u = &surveyUnit{providerType: pp.ProviderType, credEntry: cp.CredEntry, driver: zp.DNSProvider.Driver}
					byMetadata[key] = u
					units = append(units, u)
				}
				u.zones = append(u.zones, zp)
			}
		}
	}
	return units
}

// survey is stage 1 for one unit.
func (u *surveyUnit) survey(want map[string]bool) (m messages) {
	if s, ok := u.driver.(providers.ZoneSurveyor); ok {
		u.surveyed = true
		qs := make([]*providers.ZoneSurvey, len(u.zones))
		for i, zp := range u.zones {
			qs[i] = &providers.ZoneSurvey{
				Name:            zp.Name,
				Tag:             zp.Tag,
				UniqueName:      zp.UniqueName,
				DomainConfig:    zp.Domain,
				WantNameservers: want[zp.UniqueName],
			}
		}
		if err := s.SurveyZones(qs); err != nil {
			m.errs = append(m.errs, fmt.Errorf("%s: SurveyZones: %w", u.credEntry, err))
			return m
		}
		for i, q := range qs {
			if err := applySurvey(u.zones[i], q); err != nil {
				m.errs = append(m.errs, fmt.Errorf("%s: zone %s: %w", u.credEntry, u.zones[i].UniqueName, err))
			}
		}
		return m
	}

	lister, ok := u.driver.(providers.ZoneLister)
	if !ok {
		return m // The zones stay unknown.
	}
	names, err := lister.ListZones()
	if err != nil {
		m.errs = append(m.errs, fmt.Errorf("%s: ListZones: %w", u.credEntry, err))
		return m
	}
	exists := map[string]bool{}
	for _, n := range names {
		exists[normalizeZoneName(n)] = true
	}
	// ListZones knows nothing of tags, so every tag of a zone name counts.
	byName := map[string][]string{}
	var names2 []string // Zone names with more than one tag, in plan order.
	for _, zp := range u.zones {
		byName[zp.Name] = append(byName[zp.Name], zp.UniqueName)
		if len(byName[zp.Name]) == 2 {
			names2 = append(names2, zp.Name)
		}
		if exists[zp.Name] {
			zp.Existence, zp.ZoneID = ZoneExists, zp.Name
		} else {
			zp.Existence = ZoneMissing
		}
	}
	for _, n := range names2 {
		m.warnings = append(m.warnings, fmt.Sprintf("%s: %s: whether each exists may be unreliable because %s does not implement SurveyZones",
			u.credEntry, strings.Join(byName[n], ", "), u.providerType))
	}
	return m
}

// getNameservers is stage 2 for one zone.
func (u *surveyUnit) getNameservers(zp *ZonePlan) (m messages) {
	nss, err := u.driver.GetNameservers(zp.Name)
	if err != nil {
		m.errs = append(m.errs, fmt.Errorf("%s: zone %s: GetNameservers: %w", u.credEntry, zp.UniqueName, err))
		return m
	}
	nss, err = normalizeNameservers(nss)
	if err != nil {
		m.errs = append(m.errs, fmt.Errorf("%s: zone %s: GetNameservers: %w", u.credEntry, zp.UniqueName, err))
		return m
	}
	zp.Nameservers, zp.NameserversKnown = nss, true
	return m
}

// applySurvey copies what SurveyZones reported about one zone to zp,
// checking it first. An error about whether the zone exists leaves it
// unknown; an error about its nameservers leaves them unknown.
func applySurvey(zp *ZonePlan, q *providers.ZoneSurvey) error {
	if q.Err != nil {
		return q.Err
	}
	switch {
	case q.Exists && q.ID == "":
		return errors.New("SurveyZones reported that the zone exists, but no ID")
	case !q.Exists && q.ID != "":
		return fmt.Errorf("SurveyZones reported that the zone does not exist, but an ID (%q)", q.ID)
	case !q.Exists:
		zp.Existence = ZoneMissing
		return nil
	}
	zp.Existence, zp.ZoneID = ZoneExists, q.ID
	if !q.NameserversKnown {
		return nil
	}
	nss, err := normalizeNameservers(q.Nameservers)
	if err != nil {
		return fmt.Errorf("SurveyZones: %w", err)
	}
	addrs, err := normalizeAddrs(q.NameserverAddrs, nss)
	if err != nil {
		return fmt.Errorf("SurveyZones: %w", err)
	}
	zp.Nameservers, zp.NameserversKnown, zp.NameserverAddrs = nss, true, addrs
	return nil
}

// normalizeZoneName returns a zone name as ListZones may report it
// (Unicode, uppercase, a trailing dot) the way ZonePlan.Name stores it:
// punycode, lowercase, no trailing dot.
func normalizeZoneName(name string) string {
	return domaintags.EfficientToASCII(strings.TrimSuffix(name, "."))
}

// normalizeNameserverName lowercases a nameserver name and removes its trailing dot.
func normalizeNameserverName(name string) string {
	return strings.ToLower(strings.TrimSuffix(name, "."))
}

// normalizeNameservers returns copies of nss with normalized names.
// An empty list stays empty (not nil), as it means "none".
func normalizeNameservers(nss []*models.Nameserver) ([]*models.Nameserver, error) {
	out := make([]*models.Nameserver, 0, len(nss))
	for _, ns := range nss {
		if ns == nil || normalizeNameserverName(ns.Name) == "" {
			return nil, errors.New("a nameserver has no name")
		}
		out = append(out, &models.Nameserver{Name: normalizeNameserverName(ns.Name)})
	}
	return out, nil
}

// normalizeAddrs checks the nameserver addresses a provider reported and
// returns them keyed by normalized name. Every key must be one of nss.
// IPv4-mapped IPv6 addresses are moved to IPv4.
func normalizeAddrs(in map[string]models.NameserverAddrs, nss []*models.Nameserver) (map[string]models.NameserverAddrs, error) {
	if len(in) == 0 {
		return nil, nil
	}
	out := make(map[string]models.NameserverAddrs, len(in))
	for name, a := range in {
		n := normalizeNameserverName(name)
		if !slices.ContainsFunc(nss, func(ns *models.Nameserver) bool { return ns.Name == n }) {
			return nil, fmt.Errorf("addresses for %q, which is not one of the nameservers", name)
		}
		var v4, v6 []netip.Addr
		for _, ip := range a.IPv4 {
			ip = ip.Unmap()
			if !ip.Is4() {
				return nil, fmt.Errorf("nameserver %s: %v is not an IPv4 address", n, ip)
			}
			v4 = append(v4, ip)
		}
		for _, ip := range a.IPv6 {
			switch {
			case ip.Is4In6():
				v4 = append(v4, ip.Unmap())
			case ip.Is6():
				v6 = append(v6, ip)
			default:
				return nil, fmt.Errorf("nameserver %s: %v is not an IPv6 address", n, ip)
			}
		}
		out[n] = models.NameserverAddrs{IPv4: v4, IPv6: v6}
	}
	return out, nil
}

// limiter runs tasks concurrently: at most max at once, and at most one
// at a time for each provider type that can not run concurrently.
type limiter struct {
	slots     chan struct{}
	canConcur func(string) bool

	mu    sync.Mutex
	locks map[string]*sync.Mutex // By provider type.
}

func newLimiter(concurMax int, canConcur func(string) bool) *limiter {
	return &limiter{slots: make(chan struct{}, max(concurMax, 1)), canConcur: canConcur, locks: map[string]*sync.Mutex{}}
}

// run runs f in a new goroutine, which wg waits for.
func (l *limiter) run(wg *sync.WaitGroup, providerType string, f func()) {
	wg.Go(func() {
		// Take the provider type's lock before a slot, so that a task
		// waiting for the lock does not hold a slot.
		if !l.canConcur(providerType) {
			m := l.lock(providerType)
			m.Lock()
			defer m.Unlock()
		}
		l.slots <- struct{}{}
		defer func() { <-l.slots }()
		f()
	})
}

func (l *limiter) lock(providerType string) *sync.Mutex {
	l.mu.Lock()
	defer l.mu.Unlock()
	m, ok := l.locks[providerType]
	if !ok {
		m = &sync.Mutex{}
		l.locks[providerType] = m
	}
	return m
}

// initPlanDrivers creates the DNS provider drivers of the plan's
// (zone, SERVICE()) pairs, as InitializeProviders does (one per creds
// entry and SERVICE() metadata), and sets each DNSProviderInstance.Driver.
// Registrars, and providers not in the plan, are not created.
func initPlanDrivers(cfg *models.DNSConfig, providerConfigs map[string]map[string]string, plan Plan) error {
	type key struct{ credEntry, metadata string }
	drivers := map[key]providers.DNSServiceProvider{}
	for _, pp := range plan.Providers {
		for _, cp := range pp.Creds {
			for _, zp := range cp.Zones {
				p := zp.DNSProvider
				if p == nil || p.Driver != nil {
					continue
				}
				k := key{p.Name, string(p.Metadata)}
				d, ok := drivers[k]
				if !ok {
					dCfg := cfg.DNSProvidersByName[p.Name]
					if dCfg == nil {
						return fmt.Errorf("DNS provider %q is not defined", p.Name)
					}
					var err error
					d, err = providers.CreateDNSProvider(dCfg.Type, providerConfigs[p.Name], p.Metadata)
					if err != nil {
						return fmt.Errorf("failed to initialize DNS provider %q: %w", p.Name, err)
					}
					drivers[k] = d
				}
				p.Driver = d
			}
		}
	}
	return nil
}
