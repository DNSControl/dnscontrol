package route53

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/credentials/stscreds"
	r53 "github.com/aws/aws-sdk-go-v2/service/route53"
	r53Types "github.com/aws/aws-sdk-go-v2/service/route53/types"
	r53d "github.com/aws/aws-sdk-go-v2/service/route53domains"
	r53dTypes "github.com/aws/aws-sdk-go-v2/service/route53domains/types"
	"github.com/aws/aws-sdk-go-v2/service/sts"
	"github.com/gobwas/glob"

	"github.com/DNSControl/dnscontrol/v5/models"
	"github.com/DNSControl/dnscontrol/v5/pkg/diff2"
	"github.com/DNSControl/dnscontrol/v5/pkg/dnssort"
	"github.com/DNSControl/dnscontrol/v5/pkg/printer"
	"github.com/DNSControl/dnscontrol/v5/pkg/privatetypes"
	"github.com/DNSControl/dnscontrol/v5/pkg/providers"
	"github.com/DNSControl/dnscontrol/v5/pkg/r53meta"
)

type route53Provider struct {
	observer      providers.ConversionObserver
	client        *r53.Client
	registrar     *r53d.Client
	delegationSet *string
	zonesMu       sync.Mutex
	zonesByID     map[string]r53Types.HostedZone
	zonesByDomain map[string]r53Types.HostedZone
}

func (r *route53Provider) SetConversionObserver(observer providers.ConversionObserver) {
	r.observer = observer
}

func (r *route53Provider) Initialize(conf map[string]string, _ json.RawMessage, options *providers.CreateOptions) error {
	opts := options.WithDefaults()
	r.observer = opts.ConversionObserver
	// AWS European Sovereign Cloud (aws.eu) does not support registering domains, at least not yet.
	// Let us assume only the global AWS is capable of registering domains currently.
	if opts.RequestedRole == providers.KindRegistrar && conf["Region"] != "" && conf["Region"] != "us-east-1" {
		return errors.New("domain register endpoint is only supported on the global AWS region us-east-1")
	}
	return r.initializeAWS(conf)
}

func (r *route53Provider) initializeAWS(m map[string]string) error {
	optFns := []func(*config.LoadOptions) error{}

	if m["Region"] != "" {
		// AWS European Sovereign Cloud (aws.eu) region eusc-de-east-1 uses a separate Route 53 API endpoint from the global AWS
		optFns = append(optFns, config.WithRegion(m["Region"]))
	} else {
		// Route53 uses a global endpoint and route53domains
		// currently only has a single regional endpoint in us-east-1
		// https://docs.aws.amazon.com/general/latest/gr/rande.html#r53_region
		optFns = append(optFns, config.WithRegion("us-east-1"))
	}

	keyID, secretKey, tokenID, roleArn, externalID := m["KeyId"], m["SecretKey"], m["Token"], m["RoleArn"], m["ExternalId"]
	// Token is optional and left empty unless required
	if keyID != "" || secretKey != "" {
		optFns = append(optFns, config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(keyID, secretKey, tokenID)))
	}

	profile := m["Profile"]
	if profile != "" && (keyID != "" || secretKey != "") {
		return errors.New("route53: cannot set both Profile and KeyId/SecretKey")
	}
	if profile != "" {
		optFns = append(optFns, config.WithSharedConfigProfile(profile))
	}

	config, err := config.LoadDefaultConfig(context.Background(), optFns...)
	if err != nil {
		return err
	}

	if roleArn != "" {
		stsClient := sts.NewFromConfig(config)
		sessionName := fmt.Sprintf("dnscontrol-route53-%d", time.Now().Unix())

		var assumeOpts []func(*stscreds.AssumeRoleOptions)
		if externalID != "" {
			assumeOpts = append(assumeOpts, func(o *stscreds.AssumeRoleOptions) { o.ExternalID = aws.String(externalID) })
		}
		assumeOpts = append(assumeOpts, func(o *stscreds.AssumeRoleOptions) { o.RoleSessionName = sessionName })

		stsCredsProvider := stscreds.NewAssumeRoleProvider(stsClient, roleArn, assumeOpts...)
		config.Credentials = aws.NewCredentialsCache(stsCredsProvider)
	}

	var dls *string
	if val, ok := m["DelegationSet"]; ok {
		printer.Printf("ROUTE53 DelegationSet %s configured\n", val)
		dls = aws.String(val)
	}
	r.client = r53.NewFromConfig(config)
	r.registrar = r53d.NewFromConfig(config)
	r.delegationSet = dls
	r.zonesByDomain = make(map[string]r53Types.HostedZone)
	r.zonesByID = make(map[string]r53Types.HostedZone)
	return r.getZones()
}

func init() {
	providers.Register[*route53Provider]("ROUTE53", providers.Definition{
		FriendlyName: "Amazon Route 53",
		Maintainer:   "@tresni",
		SupportedTypes: []string{
			"Basic8",
			"HTTPS",
			"PTR",
			"R53_ALIAS",
			"SOA",
			"SSHFP",
			"SVCB",
			"TLSA",
			"ALIAS:Cannot:R53 does not provide a generic ALIAS functionality. Use R53_ALIAS instead.",
		},
		OfficiallySupported: providers.Can(),
		CredFields: []providers.CredsField{
			{
				Key:    "Region",
				Label:  "AWS Region to use for Route 53 control plane",
				Help:   "Leave blank to use default global Route 53 in us-east-1. Type \"eusc-de-east-1\" for AWS European Sovereign Cloud.",
				EnvVar: "AWS_DEFAULT_REGION",
			},
			{
				Key:      "_authMethod",
				Label:    "Which authentication method do you want to use?",
				Help:     "Named profile reads ~/.aws/config and supports SSO. Static access key uses KeyId/SecretKey. Default credential chain relies on the AWS SDK to discover credentials from the environment or instance role.",
				Choices:  []string{"Named profile (~/.aws/config, including SSO)", "Static access key", "Default credential chain"},
				Required: true,
				Internal: true,
			},
			{
				Key:      "Profile",
				Label:    "AWS profile name",
				Help:     "Name of the profile in ~/.aws/config to use. For SSO profiles, run `aws sso login` before invoking dnscontrol.",
				Required: true,
				ShowIf:   map[string]string{"_authMethod": "Named profile (~/.aws/config, including SSO)"},
			},
			{
				Key:      "KeyId",
				Label:    "AWS access key ID",
				Help:     "The AWS_ACCESS_KEY_ID for an IAM user or role with Route 53 permissions.",
				EnvVar:   "AWS_ACCESS_KEY_ID",
				Required: true,
				ShowIf:   map[string]string{"_authMethod": "Static access key"},
			},
			{
				Key:      "SecretKey",
				Label:    "AWS secret access key",
				Help:     "The AWS_SECRET_ACCESS_KEY paired with the access key ID.",
				EnvVar:   "AWS_SECRET_ACCESS_KEY",
				Secret:   true,
				Required: true,
				ShowIf:   map[string]string{"_authMethod": "Static access key"},
			},
			{
				Key:    "Token",
				Label:  "AWS session token",
				Help:   "STS session token. Leave blank unless you are using temporary credentials.",
				EnvVar: "AWS_SESSION_TOKEN",
				Secret: true,
				ShowIf: map[string]string{"_authMethod": "Static access key"},
			},
			{
				Key:   "RoleArn",
				Label: "Role ARN to assume",
				Help:  "If set, dnscontrol will call sts:AssumeRole on this ARN using the source credentials selected above. Leave blank to use the source credentials directly.",
			},
			{
				Key:   "ExternalId",
				Label: "External ID for AssumeRole",
				Help:  "External ID required by some trust policies. Only relevant when RoleArn is set.",
			},
			{
				Key:   "DelegationSet",
				Label: "Reusable delegation set ID",
				Help:  "Existing Route 53 reusable delegation set ID (the value after /delegationset/). Only applied when creating new domains.",
			},
		},
		PortalURL:      "https://console.aws.amazon.com/route53/",
		Notes:          "Route53 supports several auth methods: a named profile from ~/.aws/config (including AWS IAM Identity Center / SSO), static access keys, or the SDK's default credential chain (environment variables, EC2 instance role, etc.). RoleArn can be layered on top of any of these.",
		RecordIdentity: r53RecordIdentity,
	})
}

func withRetry(f func() error) {
	const maxRetries = 23
	// TODO: exponential backoff
	const sleepTime = 5 * time.Second
	var currentRetry int
	for {
		err := f()
		if err == nil {
			return
		}
		if strings.Contains(err.Error(), "Rate exceeded") {
			currentRetry++
			if currentRetry >= maxRetries {
				return
			}
			printer.Printf("============ Route53 rate limit exceeded. Waiting %s to retry.\n", sleepTime)
			time.Sleep(sleepTime)
		} else {
			return
		}
	}
}

// ListZones lists the zones on this account.
func (r *route53Provider) ListZones() ([]string, error) {
	r.zonesMu.Lock()
	defer r.zonesMu.Unlock()
	var zones []string
	for i := range r.zonesByDomain {
		zones = append(zones, i)
	}
	return zones, nil
}

func (r *route53Provider) getZoneByDomain(domain string) (r53Types.HostedZone, bool) {
	r.zonesMu.Lock()
	defer r.zonesMu.Unlock()
	zone, ok := r.zonesByDomain[domain]
	return zone, ok
}

func (r *route53Provider) getZoneByID(id string) (r53Types.HostedZone, bool) {
	r.zonesMu.Lock()
	defer r.zonesMu.Unlock()
	zone, ok := r.zonesByID[id]
	return zone, ok
}

func (r *route53Provider) getZones() error {
	r.zonesMu.Lock()
	defer r.zonesMu.Unlock()
	var nextMarker *string
	for {
		var out *r53.ListHostedZonesOutput
		var err error
		withRetry(func() error {
			inp := &r53.ListHostedZonesInput{Marker: nextMarker}
			out, err = r.client.ListHostedZones(context.Background(), inp)
			return err
		})
		if err != nil && strings.Contains(err.Error(), "is not authorized") {
			return errors.New("check your credentials, you're not authorized to perform actions on Route 53 AWS Service")
		} else if err != nil {
			return err
		}
		for _, z := range out.HostedZones {
			r.addZoneToCacheLocked(z)
		}
		if out.NextMarker != nil {
			nextMarker = out.NextMarker
		} else {
			break
		}
	}
	return nil
}

// addZoneToCacheLocked adds the given zone to the cache.
// The caller must hold zonesMu.
func (r *route53Provider) addZoneToCacheLocked(z r53Types.HostedZone) {
	domain := strings.TrimSuffix(aws.ToString(z.Name), ".")
	r.zonesByDomain[domain] = z
	r.zonesByID[parseZoneID(aws.ToString(z.Id))] = z
}

type errDomainNoExist struct {
	domain string
}

type errZoneNoExist struct {
	zoneID string
}

func (e errDomainNoExist) Error() string {
	return fmt.Sprintf("Domain %s not found in your route 53 account", e.domain)
}

func (e errZoneNoExist) Error() string {
	return fmt.Sprintf("Zone with id %s not found in your route 53 account", e.zoneID)
}

func (r *route53Provider) GetNameservers(domain string) ([]*models.Nameserver, error) {
	zone, ok := r.getZoneByDomain(domain)
	if !ok {
		return nil, errDomainNoExist{domain}
	}
	var z *r53.GetHostedZoneOutput
	var err error
	withRetry(func() error {
		z, err = r.client.GetHostedZone(context.Background(), &r53.GetHostedZoneInput{Id: zone.Id})
		return err
	})
	if err != nil {
		return nil, err
	}

	var nss []string
	if z.DelegationSet != nil {
		nss = z.DelegationSet.NameServers
	}
	return models.ToNameservers(nss)
}

func (r *route53Provider) GetZoneRecords(dc *models.DomainConfig) (models.Records, error) {
	domain := dc.Name
	meta := dc.Metadata

	// If the zone_id is specified in meta, use it.
	if zoneID, ok := meta["zone_id"]; ok {
		zone, found := r.getZoneByID(zoneID)
		if !found {
			return nil, errZoneNoExist{zoneID}
		}
		return r.getZoneRecords(dc, zone)
	}

	//	fmt.Printf("DEBUG: ROUTE53 zones:\n")
	//	for i, j := range r.zonesByDomain {
	//		fmt.Printf("       %s: %v\n", i, aws.ToString(j.Id))
	//	}

	// Otherwise, use the domain name to look up the zone.
	if zone, ok := r.getZoneByDomain(domain); ok {
		return r.getZoneRecords(dc, zone)
	}

	// Not found there?  Error.
	return nil, errDomainNoExist{domain}
}

func (r *route53Provider) getZone(dc *models.DomainConfig) (r53Types.HostedZone, error) {
	if zoneID, ok := dc.Metadata["zone_id"]; ok {
		zone, ok := r.getZoneByID(zoneID)
		if !ok {
			return r53Types.HostedZone{}, errZoneNoExist{zoneID}
		}
		return zone, nil
	}

	if zone, ok := r.getZoneByDomain(dc.Name); ok {
		return zone, nil
	}

	return r53Types.HostedZone{}, errDomainNoExist{dc.Name}
}

func (r *route53Provider) getZoneRecords(dc *models.DomainConfig, zone r53Types.HostedZone) (models.Records, error) {
	records, err := r.fetchRecordSets(zone.Id)
	if err != nil {
		return nil, err
	}

	var existingRecords models.Records
	for _, set := range records {
		before := providers.BeginToRC(r.observer, "nativeToRecords", set)
		rts, err := nativeToRecords(dc, set, unescape(zone.Name))
		providers.EndToRC(r.observer, "nativeToRecords", before, set, rts, err)
		if err != nil {
			return nil, err
		}
		existingRecords = append(existingRecords, rts...)
	}
	return existingRecords, nil
}

// GetZoneRecordsCorrections returns a list of corrections that will turn existing records into dc.Records.
func (r *route53Provider) GetZoneRecordsCorrections(dc *models.DomainConfig, existingRecords models.Records) ([]*models.Correction, int, error) {
	zone, err := r.getZone(dc)
	if err != nil {
		return nil, 0, err
	}

	// update zone_id to current zone.id if not specified by the user
	for _, want := range dc.Records {
		if want.Type == "R53_ALIAS" {
			f := want.AsR53ALIAS()
			if f.ZoneID == "" {
				f.ZoneID = getZoneID(zone, want)
				want.SetRDATA(f)
			}
		}
	}

	var corrections []*models.Correction
	changes := []r53Types.Change{}
	changeDesc := []string{} // TODO(tlim): This should be a [][]string so that we aren't joining strings until the last moment.

	// Amazon Route53 is a "ByRecordSet" API.
	// At each label:rtype pair, we either delete all records or UPSERT the desired records.
	diff, err := diff2.ByRecordSetWithResults(existingRecords, dc, r53ComparableFunc)
	if err != nil {
		return nil, 0, err
	}
	instructions, actualChangeCount := diff.Instructions, diff.ActualChangeCount
	unsupported := map[routingGroupKey]string{}
	for _, record := range existingRecords {
		if policy := record.Metadata[r53UnsupportedPolicy]; policy != "" {
			unsupported[routingGroup(record)] = policy
		}
	}
	if len(unsupported) > 0 {
		desiredGroups := map[routingGroupKey]bool{}
		for _, want := range dc.Records {
			desiredGroups[routingGroup(want)] = true
		}
		for _, inst := range instructions {
			if inst.Type == diff2.REPORT {
				continue
			}
			record := changeRecord(inst)
			key := routingGroup(record)
			policy, ok := unsupported[key]
			if !ok || (inst.Type == diff2.DELETE && !desiredGroups[key]) {
				continue
			}
			// IGNORE_NAME matches configuration types, so include every sibling
			// in the effective AWS group, even those with supported policies.
			recordTypes := map[string]bool{}
			for _, existing := range existingRecords {
				if routingGroup(existing) == key {
					recordTypes[existing.Type] = true
				}
			}
			types := strings.Join(slices.Sorted(maps.Keys(recordTypes)), ",")
			return nil, 0, fmt.Errorf("cannot change %s %s: it uses Route53 %s routing, which DNSControl does not manage; remove the conflicting record from dnsconfig.js and add IGNORE_NAME(%q, %q)", key.name, key.typ, policy, glob.QuoteMeta(record.GetLabel()), types)
		}
	}
	migrations, err := routingMigrations(dc, diff)
	if err != nil {
		return nil, 0, err
	}
	var steps []*r53ChangeStep
	var reports []*models.Correction
	var remaining map[routingGroupKey]bool
	if len(migrations) > 0 && !diff2.DisableOrdering {
		remaining = make(map[routingGroupKey]bool)
		for _, r := range diff.DesiredPlus {
			remaining[routingGroup(r)] = true
		}
	}

	for _, inst := range instructions {
		if inst.Type == diff2.REPORT {
			reports = append(reports, &models.Correction{Msg: inst.MsgsJoined})
			continue
		}
		instNameFQDN := inst.Key.NameFQDN
		instType, setIdentifier, _ := strings.Cut(inst.Key.Type, "!")
		migration := migrations[routingGroup(changeRecord(inst))]
		if !inMigration(inst) {
			migration = nil
		}
		var deletion r53Types.Change
		if inst.Type == diff2.DELETE || (migration != nil && len(inst.Old) > 0) {
			if instType == "SOA" { // SOA may only be updated.
				actualChangeCount--
				continue
			}
			// AWS requires the entire original set for DELETE.
			set, ok := inst.Old[0].Original.(r53Types.ResourceRecordSet)
			if !ok {
				return nil, 0, fmt.Errorf("cannot delete %s %s without original record set", instNameFQDN, instType)
			}
			deletion = r53Types.Change{Action: r53Types.ChangeActionDelete, ResourceRecordSet: &set}
		}

		chg := deletion
		if inst.Type == diff2.CREATE || inst.Type == diff2.CHANGE {
			// To CREATE/CHANGE, build a new record set from the desired state and UPSERT it.

			// Make the rrset to be UPSERTed:
			var rrset *r53Types.ResourceRecordSet
			if instType == "R53_ALIAS" || strings.HasPrefix(instType, "R53_ALIAS_") {
				// A R53_ALIAS_* requires ResourceRecordSet to a single item, not a list.
				if len(inst.New) != 1 {
					return nil, 0, fmt.Errorf("cannot apply %s at %s (set identifier %q): expected one alias target, got %d; check IGNORE rules", instType, instNameFQDN, setIdentifier, len(inst.New))
				}
				rrset = aliasToRRSet(zone, inst.New[0])
				rrset.Name = aws.String(instNameFQDN)
			} else {
				// Make a list of all the records to be installed at label:rtype
				rrset = &r53Types.ResourceRecordSet{
					Name: aws.String(instNameFQDN),
					Type: r53Types.RRType(instType),
				}

				for _, rec := range inst.New {
					rr := r53Types.ResourceRecord{
						Value: aws.String(rec.GetRDATA().String()),
					}
					rrset.ResourceRecords = append(rrset.ResourceRecords, rr)
					ttl := int64(rec.TTL)
					rrset.TTL = &ttl
				}
			}

			// Apply routing policy fields from record metadata.
			if setIdentifier != "" {
				rrset.SetIdentifier = aws.String(setIdentifier)
				applyR53RoutingFieldsToRRSet(rrset, inst.New[0])
			}

			chg = r53Types.Change{
				Action:            r53Types.ChangeActionUpsert,
				ResourceRecordSet: rrset,
			}
		}

		deps := routingDependencies(inst, remaining)
		if migration == nil {
			steps = append(steps, &r53ChangeStep{
				name:       inst.GetName(),
				recordType: r53meta.EffectiveType(changeRecord(inst)),
				deps:       deps,
				changes:    []r53Types.Change{chg},
				descs:      []string{inst.MsgsJoined},
			})
			continue
		}
		if migration.step == nil {
			migration.step = &r53ChangeStep{
				atomic:     true,
				name:       migration.key.name,
				recordType: migration.key.typ,
			}
			steps = append(steps, migration.step)
		}
		migration.msgs = append(migration.msgs, inst.MsgsJoined)
		migration.step.deps = append(migration.step.deps, deps...)
		if deletion.ResourceRecordSet != nil {
			migration.step.changes = append(migration.step.changes, deletion)
		}
		if inst.Type != diff2.DELETE {
			chg.Action = r53Types.ChangeActionCreate
			migration.creates = append(migration.creates, chg)
		}
	}

	if len(migrations) > 0 {
		for _, m := range migrations {
			m.step.changes = append(m.step.changes, m.creates...)
			m.step.descs = make([]string, len(m.step.changes))
			m.step.descs[0] = strings.Join(m.msgs, "\n")
		}
		if !diff2.DisableOrdering {
			steps = withUnchangedAliases(steps, diff, parseZoneID(aws.ToString(zone.Id)))
			ordered := dnssort.SortUsingGraph(steps)
			for _, step := range ordered.UnresolvedRecords {
				if step.atomic {
					return nil, 0, fmt.Errorf("cannot safely order Route53 routing migration for %s %s: unresolved dependencies", step.name, step.recordType)
				}
			}
			steps = ordered.SortedRecords
		}
	}

	atomicRanges := map[int]int{}
	for _, step := range steps {
		start := len(changes)
		changes = append(changes, step.changes...)
		changeDesc = append(changeDesc, step.descs...)
		if step.atomic {
			atomicRanges[start] = len(changes)
		}
	}

	addCorrection := func(msg string, req *r53.ChangeResourceRecordSetsInput) {
		corrections = append(corrections,
			&models.Correction{
				Msg: msg,
				F: func() error {
					var err error
					req.HostedZoneId = zone.Id
					withRetry(func() error {
						_, err = r.client.ChangeResourceRecordSets(context.Background(), req)
						return err
					})
					return err
				},
			})
	}

	// Send the changes in as few API calls as possible.
	for start := 0; start < len(changes); {
		end, atomic := atomicRanges[start]
		if !atomic {
			end = start + 1
			for end < len(changes) {
				if _, ok := atomicRanges[end]; ok {
					break
				}
				end++
			}
		}
		batcher := newChangeBatcher(changes[start:end])
		for batcher.Next() {
			first, last := batcher.Batch()
			if atomic && !batchCoversRange(first, last, end-start) {
				return nil, 0, fmt.Errorf("route53: routing policy migration (%d changes) exceeds AWS change-batch limits and cannot be applied atomically", end-start)
			}
			batch := changes[start+first : start+last]
			var descs []string
			for _, desc := range changeDesc[start+first : start+last] {
				if desc != "" {
					descs = append(descs, desc)
				}
			}
			descBatchStr := strings.Join(descs, "\n")
			req := &r53.ChangeResourceRecordSetsInput{
				ChangeBatch: &r53Types.ChangeBatch{Changes: batch},
			}
			addCorrection(descBatchStr, req)
		}
		if err := batcher.Err(); err != nil {
			return nil, 0, err
		}
		start = end
	}

	return append(reports, corrections...), actualChangeCount, nil
}

// batchCoversRange reports whether a single batch [first,last) spans all n
// changes. An atomic replacement is only safe if the batcher emitted it as one batch.
func batchCoversRange(first, last, n int) bool {
	return first == 0 && last == n
}

func nativeToRecords(dc *models.DomainConfig, set r53Types.ResourceRecordSet, origin string) (models.Records, error) {
	if origin != dc.Name {
		panic(fmt.Sprintf("Obviously I don't understand what's going on. %q != %q", origin, dc.Name))
	}
	var results models.Records
	if set.AliasTarget != nil {

		rc, err := dc.NewRecordConfig(dc.LabelFromFQDNNoDot(unescape(set.Name)), 300,
			privatetypes.TypeR53ALIAS,
			string(set.Type),
			aws.ToString(set.AliasTarget.DNSName),
			strconv.FormatBool(set.AliasTarget.EvaluateTargetHealth),
			aws.ToString(set.AliasTarget.HostedZoneId),
		)
		if err != nil {
			return nil, err
		}
		applyR53RoutingMeta(rc, set)
		rc.Original = set

		results = append(results, rc)
	} else if set.TrafficPolicyInstanceId != nil {
		// skip traffic policy records
	} else {
		for _, rec := range set.ResourceRecords {
			switch rtype := set.Type; rtype {
			case r53Types.RRTypeSpf:
				// route53 uses a custom record type for SPF
				rtype = "TXT"
				fallthrough
			default:
				rtypeString := string(rtype)
				val := *rec.Value

				// AWS Route53 has a bug.  Sometimes it returns a target
				// without a trailing dot. In this case we add the dot.  It is
				// not risky to "just add the dot" because this field never
				// includes shortnames.  That said, we only do it for certain
				// record types where we can show the problem exists.
				// 2022-02-23: NS records do NOT have this bug.
				//
				// NOTE: The dot is missing when the record is added via the
				// AWS web console manually.
				//
				// The next "dnscontrol push" will update the record, even
				// though it doesn't seem to be broken. This only happens once
				// per record.  Sadly the updates only fix the first record.
				// So, if n records are affected by this bug, the next n
				// pushes will be required to clean up all the records.
				// Someone converting a new zone will see this issue for the
				// first n pushes. It will seem odd but this is AWS's bug.
				// The UPSERT command only fixes the first record, even if
				// the UPSET received a list of corrections.
				if rtypeString == "CNAME" || rtypeString == "MX" {
					if !strings.HasSuffix(val, ".") {
						val = val + "."
					}
				}
				// Update: 2026-07-25:
				// Decision: Don't use nrc.TARGET_IS_FQDN_NO_DOT to work around this bug.
				// Why? Too risky. We know the exact situation where a "." is
				// needed and can target the workaround to that exact situation.
				// Using nrc.TARGET_IS_FQDN_NO_DOT will work, but will be extra
				// work for all other records.

				rc, err := dc.NewRecordConfigParse(dc.LabelFromFQDNNoDot(unescape(set.Name)),
					uint32(aws.ToInt64(set.TTL)),
					rtypeString,
					val,
				)
				if err != nil {
					return nil, fmt.Errorf("unparsable record type=%q val=%q received from ROUTE53: %w", rtypeString, val, err)
				}
				rc.Original = set
				applyR53RoutingMeta(rc, set)

				results = append(results, rc)
			}
		}
	}
	return results, nil
}

// applyR53RoutingMeta populates RecordConfig metadata from native Route 53
// routing-policy fields (SetIdentifier, Weight, HealthCheckId, GeoLocation,
// and unsupported policies).
func applyR53RoutingMeta(rc *models.RecordConfig, set r53Types.ResourceRecordSet) {
	unsupported := r53UnsupportedPolicies(set)
	if set.SetIdentifier == nil && set.GeoLocation == nil && len(unsupported) == 0 {
		return
	}
	if rc.Metadata == nil {
		rc.Metadata = map[string]string{}
	}
	if len(unsupported) != 0 {
		rc.Metadata[r53UnsupportedPolicy] = strings.Join(unsupported, ", ")
	}
	if value := aws.ToString(set.SetIdentifier); value != "" {
		rc.Metadata[r53meta.SetIdentifier] = value
	}
	if set.Weight != nil {
		rc.Metadata[r53meta.Weight] = strconv.FormatInt(*set.Weight, 10)
	}
	if set.HealthCheckId != nil {
		rc.Metadata[r53meta.HealthCheckID] = aws.ToString(set.HealthCheckId)
	}
	if geo := set.GeoLocation; geo != nil {
		if value := aws.ToString(geo.CountryCode); value != "" {
			rc.Metadata[r53meta.GeoCountry] = value
		}
		if value := aws.ToString(geo.ContinentCode); value != "" {
			rc.Metadata[r53meta.GeoContinent] = value
		}
		if value := aws.ToString(geo.SubdivisionCode); value != "" {
			rc.Metadata[r53meta.GeoSubdivision] = value
		}
	}
}

// r53ComparableFunc includes Route 53 routing-policy metadata in record
// comparison so that changes to weight, health check, geolocation, or
// unsupported policies are detected by the diff.
func r53ComparableFunc(rc *models.RecordConfig) string {
	var parts []string
	if w, ok := rc.Metadata[r53meta.Weight]; ok && w != "" {
		parts = append(parts, r53meta.Weight+"="+w)
	}
	if hc, ok := rc.Metadata[r53meta.HealthCheckID]; ok && hc != "" {
		parts = append(parts, r53meta.HealthCheckID+"="+hc)
	}
	if scope := r53meta.GeolocationScope(rc); scope != "" {
		parts = append(parts, "geo="+scope)
	}
	if policy := rc.Metadata[r53UnsupportedPolicy]; policy != "" {
		parts = append(parts, "unsupported="+policy)
	}
	return strings.Join(parts, ",")
}

// applyR53RoutingFieldsToRRSet sets the Route 53 routing fields on a
// ResourceRecordSet based on the RecordConfig metadata.
func applyR53RoutingFieldsToRRSet(rrset *r53Types.ResourceRecordSet, rc *models.RecordConfig) {
	if w, ok := rc.Metadata[r53meta.Weight]; ok && w != "" {
		weight, err := strconv.ParseInt(w, 10, 64)
		if err == nil {
			rrset.Weight = &weight
		}
	}
	if hc, ok := rc.Metadata[r53meta.HealthCheckID]; ok && hc != "" {
		rrset.HealthCheckId = aws.String(hc)
	}
	rrset.GeoLocation = r53GeoLocation(rc)
}

func aliasToRRSet(zone r53Types.HostedZone, r *models.RecordConfig) *r53Types.ResourceRecordSet {
	f := r.AsR53ALIAS()
	target := f.Target
	zoneID := getZoneID(zone, r)
	evalTargetHealth, err := strconv.ParseBool(f.EvalTargetHealth)
	if err != nil {
		evalTargetHealth = false
	}
	rrset := &r53Types.ResourceRecordSet{
		Type: r53Types.RRType(f.AliasType),
		AliasTarget: &r53Types.AliasTarget{
			DNSName:              &target,
			HostedZoneId:         aws.String(zoneID),
			EvaluateTargetHealth: evalTargetHealth,
		},
	}
	return rrset
}

func getZoneID(zone r53Types.HostedZone, r *models.RecordConfig) string {
	zoneID := r.AsR53ALIAS().ZoneID
	if zoneID == "" {
		zoneID = aws.ToString(zone.Id)
	}
	return parseZoneID(zoneID)
}

/** Removes "/hostedzone/"" prefix from AWS ZoneId. */
func parseZoneID(zoneID string) string {
	return strings.TrimPrefix(zoneID, "/hostedzone/")
}

func (r *route53Provider) GetRegistrarCorrections(dc *models.DomainConfig) ([]*models.Correction, error) {
	corrections := []*models.Correction{}
	actualSet, err := r.getRegistrarNameservers(&dc.Name)
	if err != nil {
		return nil, err
	}
	sort.Strings(actualSet)
	actual := strings.Join(actualSet, ",")

	expectedSet := []string{}
	for _, ns := range dc.Nameservers {
		expectedSet = append(expectedSet, ns.Name)
	}
	sort.Strings(expectedSet)
	expected := strings.Join(expectedSet, ",")

	if actual != expected {
		return []*models.Correction{
			{
				Msg: fmt.Sprintf("Update nameservers %s -> %s", actual, expected),
				F: func() error {
					_, err := r.updateRegistrarNameservers(dc.Name, expectedSet)
					return err
				},
			},
		}, nil
	}

	return corrections, nil
}

func (r *route53Provider) getRegistrarNameservers(domainName *string) ([]string, error) {
	var domainDetail *r53d.GetDomainDetailOutput
	var err error
	withRetry(func() error {
		domainDetail, err = r.registrar.GetDomainDetail(context.Background(), &r53d.GetDomainDetailInput{DomainName: domainName})
		return err
	})
	if err != nil {
		return nil, err
	}

	nameservers := []string{}
	for _, ns := range domainDetail.Nameservers {
		nameservers = append(nameservers, aws.ToString(ns.Name))
	}

	return nameservers, nil
}

func (r *route53Provider) updateRegistrarNameservers(domainName string, nameservers []string) (*string, error) {
	servers := make([]r53dTypes.Nameserver, len(nameservers))
	for i := range nameservers {
		servers[i] = r53dTypes.Nameserver{Name: aws.String(nameservers[i])}
	}
	var domainUpdate *r53d.UpdateDomainNameserversOutput
	var err error
	withRetry(func() error {
		domainUpdate, err = r.registrar.UpdateDomainNameservers(context.Background(), &r53d.UpdateDomainNameserversInput{
			DomainName:  aws.String(domainName),
			Nameservers: servers,
		})
		return err
	})
	if err != nil {
		return nil, err
	}

	return domainUpdate.OperationId, nil
}

func (r *route53Provider) fetchRecordSets(zoneID *string) ([]r53Types.ResourceRecordSet, error) {
	if zoneID == nil || *zoneID == "" {
		return nil, nil
	}
	var next *string
	var nextType r53Types.RRType
	var nextIdentifier *string
	var records []r53Types.ResourceRecordSet
	for {
		listInput := &r53.ListResourceRecordSetsInput{
			HostedZoneId:          zoneID,
			StartRecordName:       next,
			StartRecordType:       nextType,
			StartRecordIdentifier: nextIdentifier,
			MaxItems:              aws.Int32(100),
		}
		var list *r53.ListResourceRecordSetsOutput
		var err error
		withRetry(func() error {
			list, err = r.client.ListResourceRecordSets(context.Background(), listInput)
			return err
		})
		if err != nil {
			return nil, err
		}

		records = append(records, list.ResourceRecordSets...)
		if list.NextRecordName != nil {
			next = list.NextRecordName
			nextType = list.NextRecordType
			nextIdentifier = list.NextRecordIdentifier
		} else {
			break
		}
	}
	return records, nil
}

// we have to process names from route53 to match what we expect and to remove their odd octal encoding.
func unescape(s *string) string {
	if s == nil {
		return ""
	}
	name := strings.TrimSuffix(*s, ".")
	name = strings.ReplaceAll(name, `\052`, "*") // TODO: escape all octal sequences
	return name
}

func (r *route53Provider) EnsureZoneExists(dc *models.DomainConfig) error {
	domain := dc.Name
	if _, ok := r.getZoneByDomain(domain); ok {
		return nil
	}
	if r.delegationSet != nil {
		printer.Printf("Adding zone for %s to route 53 account with delegationSet %s\n", domain, *r.delegationSet)
	} else {
		printer.Printf("Adding zone for %s to route 53 account\n", domain)
	}
	in := &r53.CreateHostedZoneInput{
		Name:            &domain,
		DelegationSetId: r.delegationSet,
		CallerReference: aws.String(strconv.FormatInt(time.Now().UnixNano(), 10)),
	}

	var z *r53.CreateHostedZoneOutput
	var err error
	withRetry(func() error {
		z, err = r.client.CreateHostedZone(context.Background(), in)
		return err
	})
	if err != nil {
		return err
	}
	r.zonesMu.Lock()
	defer r.zonesMu.Unlock()
	r.addZoneToCacheLocked(*z.HostedZone)
	return nil
}

// changeBatcher takes a set of r53Types.Changes and turns them into a series of
// batches that meet the limits of the ChangeResourceRecordSets API.
//
// See also: https://docs.aws.amazon.com/Route53/latest/DeveloperGuide/DNSLimitations.html#limits-api-requests-changeresourcerecordsets
type changeBatcher struct {
	changes []r53Types.Change

	maxSize  int // Max records per request.
	maxChars int // Max record value characters per request.

	start, end int   // Cursors into changes.
	err        error // Populated by Next.
}

// newChangeBatcher returns a new changeBatcher.
func newChangeBatcher(changes []r53Types.Change) *changeBatcher {
	return &changeBatcher{
		changes:  changes,
		maxSize:  1000,  // "A request cannot contain more than 1,000 ResourceRecord elements."
		maxChars: 32000, // "The sum of the number of characters (including spaces) in all Value elements in a request cannot exceed 32,000 characters."
	}
}

// Next returns true if there is another batch of Changes.
// It returns false if there are no more batches or an error occurred.
func (b *changeBatcher) Next() bool {
	if b.end >= len(b.changes) || b.err != nil {
		return false
	}

	start, end := b.end, b.end
	var (
		reqSize  int
		reqChars int
	)
	for end < len(b.changes) {
		c := &b.changes[end]

		// Check that we won't exceed 1000 ResourceRecords in the request.
		if c.ResourceRecordSet == nil {
			end++
			continue
		}

		rrsetSize := len(c.ResourceRecordSet.ResourceRecords)
		if c.Action == r53Types.ChangeActionUpsert {
			// "When the value of the Action element is UPSERT, each ResourceRecord element is counted twice."
			rrsetSize *= 2
		}
		newReqSize := reqSize + rrsetSize
		if newReqSize > b.maxSize {
			break
		}
		reqSize = newReqSize

		// Check that we won't exceed 32000 Value characters in the request.
		var rrsetChars int
		for _, rr := range c.ResourceRecordSet.ResourceRecords {
			rrsetChars += utf8.RuneCountInString(aws.ToString(rr.Value))
		}
		if c.Action == r53Types.ChangeActionUpsert {
			// "When the value of the Action element is UPSERT, each character in a Value element is counted twice."
			rrsetChars *= 2
		}
		newReqChars := reqChars + rrsetChars
		if newReqChars > b.maxChars {
			break
		}
		reqChars = newReqChars

		end++
	}

	if start == end {
		b.err = errors.New("could not create ChangeResourceRecordSets request within AWS API limits")
		return false
	}

	b.start = start
	b.end = end

	return true
}

// Batch returns the current batch. It should only be called
// after Next returns true.
func (b *changeBatcher) Batch() (start, end int) {
	return b.start, b.end
}

// Err returns the error encountered during the previous call to Next.
func (b *changeBatcher) Err() error {
	return b.err
}
