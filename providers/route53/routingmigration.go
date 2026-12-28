package route53

import (
	"fmt"
	"slices"
	"strings"

	r53Types "github.com/aws/aws-sdk-go-v2/service/route53/types"

	"github.com/DNSControl/dnscontrol/v5/models"
	"github.com/DNSControl/dnscontrol/v5/pkg/diff2"
	"github.com/DNSControl/dnscontrol/v5/pkg/dnsgraph"
	"github.com/DNSControl/dnscontrol/v5/pkg/r53meta"
)

type routingGroupKey struct{ name, typ string }

func routingGroup(record *models.RecordConfig) routingGroupKey {
	return routingGroupKey{record.GetLabelFQDN(), r53meta.EffectiveType(record)}
}

// A same-zone alias depends on targets of its own DNS type. The old alias
// must go before its target is deleted, but an UPSERT or atomic replacement
// leaves the target available. Keeping that backward edge can create a cycle
// when the new alias reaches the old target through an intermediate alias.
func routingDependencies(inst diff2.Change, remaining map[routingGroupKey]bool) []dnsgraph.Dependency {
	if remaining == nil { // No migration ordering pass.
		return nil
	}
	deps := inst.GetDependencies()
	r := changeRecord(inst)
	if r.Type != "R53_ALIAS" {
		return deps
	}
	typ := r53meta.EffectiveType(r)
	for i := range deps {
		deps[i].OnlyType = typ
	}
	return slices.DeleteFunc(deps, func(dep dnsgraph.Dependency) bool {
		target := routingGroupKey{strings.TrimSuffix(dep.NameFQDN, "."), typ}
		return dep.Type == dnsgraph.BackwardDependency && remaining[target]
	})
}

// One dependency graph node represents either an ordinary change or a whole
// replacement. No batch boundary may separate the deletes from the creates.
type r53ChangeStep struct {
	atomic     bool
	name       string
	recordType string
	deps       []dnsgraph.Dependency
	changes    []r53Types.Change
	descs      []string
}

// Unchanged aliases can connect two migrations through a chain of targets.
// Include them in the ordering graph only: these nodes carry no AWS changes.
func withUnchangedAliases(steps []*r53ChangeStep, diff diff2.ByResults, zoneID string) []*r53ChangeStep {
	changed := make(map[models.RecordKey]bool)
	for _, inst := range diff.Instructions {
		if len(inst.New) > 0 && inst.New[0].Type == "R53_ALIAS" {
			changed[inst.Key] = true
		}
	}
	for _, r := range diff.DesiredPlus {
		if r.Type != "R53_ALIAS" || changed[r.Key()] {
			continue
		}
		alias := r.AsR53ALIAS()
		if parseZoneID(alias.ZoneID) != zoneID {
			continue
		}
		steps = append(steps, &r53ChangeStep{
			name:       r.GetLabelFQDN(),
			recordType: alias.AliasType,
			deps: []dnsgraph.Dependency{{
				NameFQDN: alias.Target,
				OnlyType: alias.AliasType,
				Type:     dnsgraph.ForwardDependency,
			}},
		})
	}
	return steps
}

func (s *r53ChangeStep) GetType() dnsgraph.NodeType             { return dnsgraph.Change }
func (s *r53ChangeStep) GetName() string                        { return s.name }
func (s *r53ChangeStep) GetRecordType() string                  { return s.recordType }
func (s *r53ChangeStep) GetDependencies() []dnsgraph.Dependency { return s.deps }

type routingMigration struct {
	key     routingGroupKey
	creates []r53Types.Change
	msgs    []string
	step    *r53ChangeStep
}

// Value, TTL and health-check updates at an unchanged location remain UPSERTs.
func inMigration(inst diff2.Change) bool {
	switch inst.Type {
	case diff2.CREATE, diff2.DELETE:
		return true
	case diff2.CHANGE:
		return r53meta.GeolocationScope(inst.Old[0]) != r53meta.GeolocationScope(inst.New[0])
	}
	return false
}

// Preserved values may share an ordinary multi-value set only if all fields
// that apply to the entire set stay unchanged.
func conflictsWithPreserved(r, kept *models.RecordConfig) bool {
	scope, other := r53meta.GeolocationScope(r), r53meta.GeolocationScope(kept)
	if scope == "" || other == "" {
		return scope != other
	}
	if r53RecordIdentity(r) != r53RecordIdentity(kept) {
		return scope == other
	}
	return scope != other || r.Type != kept.Type || r.Type == "CNAME" || r.Type == "R53_ALIAS" ||
		r.TTL != kept.TTL || r.Metadata[r53meta.HealthCheckID] != kept.Metadata[r53meta.HealthCheckID]
}

// routingMigrations groups actual changes, so a preserved set omitted from
// dnsconfig.js doesn't turn an independent addition into a replacement.
func routingMigrations(dc *models.DomainConfig, diff diff2.ByResults) (map[routingGroupKey]*routingMigration, error) {
	type group struct {
		removing, adding, geo bool
	}
	groups := map[routingGroupKey]*group{}
	for _, inst := range diff.Instructions {
		if !inMigration(inst) {
			continue
		}
		key := routingGroup(changeRecord(inst))
		g := groups[key]
		if g == nil {
			g = &group{}
			groups[key] = g
		}
		if len(inst.Old) > 0 {
			g.removing = true
			g.geo = g.geo || r53meta.HasGeolocation(inst.Old[0])
		}
		if len(inst.New) > 0 {
			g.adding = true
			g.geo = g.geo || r53meta.HasGeolocation(inst.New[0])
		}
	}

	// Normalization checks only configured records. A preserved set may still
	// conflict with a new policy, identifier or location, including across aliases.
	preserved := diff.DesiredPlus[len(dc.Records):]
	protected := map[routingGroupKey]models.Records{}
	for _, r := range preserved {
		key := routingGroup(r)
		protected[key] = append(protected[key], r)
	}
	for _, r := range dc.Records {
		key := routingGroup(r)
		for _, kept := range protected[key] {
			if conflictsWithPreserved(r, kept) {
				return nil, fmt.Errorf("cannot change %s %s: %s is protected by IGNORE*() or NO_PURGE", key.name, key.typ, kept.GetTargetField())
			}
		}
	}

	migrations := map[routingGroupKey]*routingMigration{}
	for key, g := range groups {
		if !g.geo || !g.removing || !g.adding {
			continue
		}
		if dc.KeepUnknown || len(protected[key]) > 0 {
			return nil, fmt.Errorf("cannot replace Route53 record sets for %s %s: protected by IGNORE*() or NO_PURGE", key.name, key.typ)
		}
		migrations[key] = &routingMigration{key: key}
	}
	return migrations, nil
}

// A non-report instruction covers a single set, even for multiple values.
func changeRecord(inst diff2.Change) *models.RecordConfig {
	if len(inst.New) != 0 {
		return inst.New[0]
	}
	return inst.Old[0]
}
