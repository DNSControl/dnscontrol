package questeldomains

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/DNSControl/dnscontrol/v5/models"
	"github.com/DNSControl/dnscontrol/v5/pkg/diff2"
	"github.com/DNSControl/dnscontrol/v5/pkg/providers"
)

/*
questeldomains.com DNS provider (customer API of the questeldomains.com DNS platform).

Info required in `creds.json`:
   - api_url      base URL of the customer API, for example https://api.example.com/v1
   - api_token    customer API token with the scopes dns:read and dns:write
Optional:
   - division_id        limits reads to one division of the account
   - wait_for_approval  "true": push waits for approvals instead of stopping (default false)
   - approval_timeout   how long to wait for an approval, e.g. "30m" (default 15m)
   - job_timeout        how long to wait for the nameservers, e.g. "10m" (default 10m)
   - withdraw_own_open  "true": withdraw your own open change request of a zone before sending a
                        different one (default false: stop with an error instead)

Every push is one change request per zone. Approval policies of the account apply: a change that
needs an approval is submitted, reported and makes push fail until it is approved, so a CI run
never reports a change as done that is not on the nameservers yet.
*/

type questeldomainsProvider struct {
	api             *apiClient
	waitForApproval bool
	approvalTimeout time.Duration
	jobTimeout      time.Duration
	withdrawOwnOpen bool

	// openRequests holds, per zone, how many open change requests the last record read reported,
	// so the corrections that follow need not ask again when there are none.
	mu           sync.Mutex
	openRequests map[string]int
}

func init() {
	providers.Register[*questeldomainsProvider]("QUESTELDOMAINS", providers.Definition{
		FriendlyName: "questeldomains.com",
		Maintainer:   "@andreassollnet",
		SupportedTypes: []string{
			"Basic8",
			"ALIAS",
			"DS:Cannot:Only for subdomains (delegations); the zone's own DS belongs in the parent zone",
			"HTTPS",
			"LOC",
			"NAPTR",
			"OPENPGPKEY",
			"PTR",
			"SMIMEA",
			"SSHFP",
			"SVCB",
			"TLSA",
		},
		// The apex NS and SOA belong to the platform; other providers' nameservers cannot be added there.
		CanDualHost:         providers.Cannot("The zone apex NS records are managed by the platform."),
		CanUseDSForChildren: providers.Can(),
		CanAutoDNSSEC:       providers.Unimplemented("DNSSEC is switched on and off in the portal or with the customer API."),
		CanGetZonesReason:   "Lists the zones the token can reach.",
		CreateDomainsReason: "Zones are created in the portal or with the customer API (creating a zone may be billable).",
		CredFields: []providers.CredsField{
			{Key: "api_url", Label: "Customer API base URL", Help: "For example https://api.example.com/v1.", Required: true},
			{Key: "api_token", Label: "Customer API token", Help: "A token with the scopes dns:read and dns:write.", Secret: true, Required: true},
			{Key: "division_id", Label: "Division ID", Help: "Optional: only zones of this division."},
			{Key: "wait_for_approval", Label: "Wait for approvals", Help: "true: push waits until changes that need an approval are approved.", ConfirmValue: "true"},
		},
	})
}

// Initialize initializes a fresh provider instance.
func (p *questeldomainsProvider) Initialize(m map[string]string, _ json.RawMessage, _ *providers.CreateOptions) error {
	base := strings.TrimSpace(m["api_url"])
	token := strings.TrimSpace(m["api_token"])
	if base == "" || token == "" {
		return errors.New("questeldomains.com: api_url and api_token are required in creds.json")
	}
	if u, err := url.Parse(base); err != nil || u.Scheme != "https" && u.Hostname() != "localhost" && u.Hostname() != "127.0.0.1" {
		return fmt.Errorf("questeldomains.com: api_url %q must be an https URL", base)
	}
	division := strings.TrimSpace(m["division_id"])
	if division != "" {
		if _, err := strconv.Atoi(division); err != nil {
			return fmt.Errorf("questeldomains.com: division_id %q must be a number", division)
		}
	}
	p.api = newAPIClient(base, token, division)
	p.waitForApproval = strings.EqualFold(strings.TrimSpace(m["wait_for_approval"]), "true")
	p.withdrawOwnOpen = strings.EqualFold(strings.TrimSpace(m["withdraw_own_open"]), "true")
	var err error
	if p.approvalTimeout, err = parseDuration(m["approval_timeout"], 15*time.Minute); err != nil {
		return fmt.Errorf("questeldomains.com: approval_timeout: %w", err)
	}
	if p.jobTimeout, err = parseDuration(m["job_timeout"], 10*time.Minute); err != nil {
		return fmt.Errorf("questeldomains.com: job_timeout: %w", err)
	}
	return nil
}

func parseDuration(value string, fallback time.Duration) (time.Duration, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return fallback, nil
	}
	d, err := time.ParseDuration(value)
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("%q is not a positive duration such as 10m", value)
	}
	return d, nil
}

// GetNameservers returns the zone's apex NS records as published by the platform.
func (p *questeldomainsProvider) GetNameservers(domain string) ([]*models.Nameserver, error) {
	rrsets, _, err := p.api.getRRsets(domain)
	if err != nil {
		return nil, err
	}
	apex := strings.TrimSuffix(strings.ToLower(domain), ".")
	var names []string
	for _, rrset := range rrsets {
		if strings.EqualFold(rrset.Type, "NS") && strings.TrimSuffix(strings.ToLower(rrset.Name), ".") == apex {
			for _, r := range rrset.Records {
				if !r.Disabled {
					names = append(names, r.Content)
				}
			}
		}
	}
	return models.ToNameserversStripTD(names)
}

// GetZoneRecords gets the records of a zone and returns them in RecordConfig format.
// It first waits for DNS jobs of the zone that are still queued or running, so the
// records it reads are the ones that stay published.
func (p *questeldomainsProvider) GetZoneRecords(dc *models.DomainConfig) (models.Records, error) {
	rrsets, state, err := p.api.readQuietZone(dc.Name, p.jobTimeout)
	if err != nil {
		return nil, err
	}
	p.rememberOpenRequests(dc.Name, state.OpenChangeRequests)
	existing := models.Records{}
	for _, rrset := range rrsets {
		// The SOA is the platform's.
		if strings.EqualFold(rrset.Type, "SOA") {
			continue
		}
		rcs, err := toRC(dc, rrset)
		if err != nil {
			return nil, err
		}
		existing = append(existing, rcs...)
	}
	return existing, nil
}

// GetZoneRecordsCorrections returns a list of corrections that will turn existing records into dc.Records.
func (p *questeldomainsProvider) GetZoneRecordsCorrections(dc *models.DomainConfig, existing models.Records) ([]*models.Correction, int, error) {
	changes, actualChangeCount, err := diff2.ByRecordSet(existing, dc, nil)
	if err != nil {
		return nil, 0, err
	}
	ops, msgs, reports := toNative(changes)

	var corrections []*models.Correction
	for _, r := range reports {
		corrections = append(corrections, &models.Correction{Msg: r})
	}

	var open []changeRequest
	if !p.knownNoOpenRequests(dc.Name) {
		if open, err = p.api.openChangeRequests(dc.Name); err != nil {
			return nil, 0, err
		}
	}
	for _, cr := range open {
		corrections = append(corrections, &models.Correction{Msg: describeOpen(cr)})
	}
	if len(ops) == 0 {
		return corrections, actualChangeCount, nil
	}

	msg := "Changes (one change request):\n" + strings.Join(msgs, "\n")
	decision, err := p.planAgainstOpen(open, ops)
	if err != nil {
		return nil, 0, err
	}
	switch decision.kind {
	case alreadyOpen:
		// The same change waits already: never file it twice.
		corrections = append(corrections, &models.Correction{
			Msg: msg + fmt.Sprintf("\n(already submitted as change request %d)", decision.id),
			F: func() error {
				return errors.New(pendingMessage(decision.id, 0))
			},
		})
	case conflict:
		corrections = append(corrections, &models.Correction{
			Msg: msg,
			F: func() error {
				return fmt.Errorf("questeldomains.com: zone %s has open change request %d with different changes; approve, reject or withdraw it first (or set withdraw_own_open for your own requests)", dc.Name, decision.id)
			},
		})
	default:
		withdraw := decision.withdraw
		corrections = append(corrections, &models.Correction{
			Msg: msg,
			F: func() error {
				for _, id := range withdraw {
					if err := p.api.cancelChangeRequest(id, "Replaced by a newer dnscontrol push."); err != nil {
						return fmt.Errorf("questeldomains.com: withdrawing change request %d: %w", id, err)
					}
				}
				return p.submit(dc.Name, ops)
			},
		})
	}
	return corrections, actualChangeCount, nil
}

type openDecisionKind int

const (
	submitNew openDecisionKind = iota
	alreadyOpen
	conflict
)

type openDecision struct {
	kind     openDecisionKind
	id       int
	withdraw []int
}

// planAgainstOpen decides what to do with the zone's open change requests: an identical one
// is not filed again; a different one blocks, unless it is the caller's own and withdraw_own_open
// is set. Two different open changes would otherwise run in the order of their approvals.
func (p *questeldomainsProvider) planAgainstOpen(open []changeRequest, ops []patchOperation) (openDecision, error) {
	var withdraw []int
	for _, summary := range open {
		cr, err := p.api.getChangeRequest(summary.ID)
		if err != nil {
			return openDecision{}, err
		}
		if sameOperations(cr, ops) {
			return openDecision{kind: alreadyOpen, id: cr.ID}, nil
		}
		if p.withdrawOwnOpen && cr.CanCancel && cr.Action == "patch_rrsets" {
			withdraw = append(withdraw, cr.ID)
			continue
		}
		return openDecision{kind: conflict, id: cr.ID}, nil
	}
	return openDecision{kind: submitNew, withdraw: withdraw}, nil
}

func describeOpen(cr changeRequest) string {
	state := "waits for approval"
	if cr.Status == "scheduled" {
		state = "is approved and scheduled"
	}
	msg := fmt.Sprintf("NOTE: change request %d (%s by %s) %s", cr.ID, cr.Action, cr.RequestedBy.Name, state)
	if cr.ExecuteAt != nil {
		msg += " for " + *cr.ExecuteAt
	}
	if cr.Overdue {
		msg += " (planned time passed, runs once approved)"
	}
	return msg
}

// submit sends one change request and follows it to the nameservers.
func (p *questeldomainsProvider) submit(zoneName string, ops []patchOperation) error {
	s, err := p.api.patchRRsets(zoneName, ops, "dnscontrol push")
	if err != nil {
		return err
	}
	jobID := ""
	switch s.Status {
	case "applied":
		if s.JobID != nil {
			jobID = *s.JobID
		}
	case "pending_approval":
		if !p.waitForApproval {
			return errors.New(pendingMessage(s.ChangeRequestID, 0))
		}
		if jobID, err = p.api.waitForApproval(s.ChangeRequestID, p.approvalTimeout); err != nil {
			return err
		}
	default:
		return fmt.Errorf("questeldomains.com: change request %d has status %s: %s", s.ChangeRequestID, s.Status, s.Next)
	}
	if jobID == "" {
		return fmt.Errorf("questeldomains.com: change request %d was accepted without a job", s.ChangeRequestID)
	}
	return p.api.waitForJob(jobID, p.jobTimeout)
}

// ListZones returns all the zones the token can reach.
func (p *questeldomainsProvider) ListZones() ([]string, error) {
	return p.api.listZones()
}

func (p *questeldomainsProvider) rememberOpenRequests(zoneName string, n *int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if n == nil {
		delete(p.openRequests, zoneName)
		return
	}
	if p.openRequests == nil {
		p.openRequests = map[string]int{}
	}
	p.openRequests[zoneName] = *n
}

// knownNoOpenRequests reports, once, whether the record read just before found no open change
// request for the zone. Without a count it is false, and the corrections ask the API.
func (p *questeldomainsProvider) knownNoOpenRequests(zoneName string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	n, ok := p.openRequests[zoneName]
	delete(p.openRequests, zoneName)
	return ok && n == 0
}
