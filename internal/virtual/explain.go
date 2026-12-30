package virtual

import (
	"context"
	"slices"

	"github.com/guided-traffic/quader/internal/qname"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/repository"
)

// The decisions of the resolution explanation (R-REPO-019). The first five are the reasons of
// the route (repository.Drop*), the others come from the member's delivery rules, the caller's rights and the
// state of the member.
const (
	DecisionDisabled         = repository.DropDisabled
	DecisionNotAdmitted      = repository.DropNotAdmitted
	DecisionPinnedOut        = repository.DropPinnedOut
	DecisionClaimedElsewhere = repository.DropClaimedElsewhere
	DecisionRefusedClaimed   = repository.DropRefusedClaimed
	DecisionNotAllowed       = "not-allowed"
	DecisionNoRead           = "no-read"
	DecisionNoCacheFill      = "no-cache-fill"
	DecisionHit              = "hit"
	DecisionMiss             = "miss"
	DecisionNegative         = "negative"
	DecisionOffline          = "offline"
	DecisionCircuitOpen      = "circuit-open"
)

// Explanation is the answer of GET /api/v1/repositories/{key}/resolution?path= (R-REPO-019): per
// member the decision and its reason, for the calling principal, without transferring content and
// without contacting an upstream.
type Explanation struct {
	Repository string           `json:"repository"`
	Descriptor ExplainedPath    `json:"descriptor"`
	DecidedBy  *Decided         `json:"decidedBy,omitempty"`
	Members    []MemberDecision `json:"members"`
	// UnreadableMembers counts the members the caller cannot read; their keys appear only to a
	// holder of repositories:read-config, who gets them as decisions `no-read` and a count of 0.
	// On an endpoint with exposure rules it counts every member for a caller without that permission.
	UnreadableMembers int `json:"unreadableMembers"`
}

// ExplainedPath is what the explanation read for the path asked: the stored path the format's request of it is decided on, which a
// format whose clients ask other paths than it stores maps the client's path to (formats.StoredPather), its kind, and the package and
// version it names (R-REPO-019).
type ExplainedPath struct {
	Path    string `json:"path"`
	Kind    string `json:"kind"`
	Package string `json:"package,omitempty"`
	Version string `json:"version,omitempty"`
}

// Explained is the descriptor as the explanation's answer names it.
func (d Descriptor) Explained() ExplainedPath {
	return ExplainedPath{Path: d.Path, Kind: string(d.Kind), Package: d.Package, Version: d.Version}
}

// Decided says what narrowed the members: the pattern of a claim or a pin rule and, for a claim,
// the claimants the caller can read.
type Decided struct {
	Claim     string       `json:"claim,omitempty"`
	Pin       string       `json:"pin,omitempty"`
	ClaimedBy []qname.Repo `json:"claimedBy,omitempty"`
}

// MemberDecision is one member's line. Key is the member as the member list writes it: the bare key of a member of the
// virtual repository's project, upstream/<key> for a member of the project upstream (R-REPO-071). UpstreamState is the
// state of a placeholder (R-REPO-072): a member of upstream that is not active. DecidedBy is the claim or the pin rule that decides
// the member where it is another one than the answer's: in a Docker Hub remote a rule on either name of an official image decides both
// (formats/oci.md Q-OCI-37920).
type MemberDecision struct {
	Key           string   `json:"key"`
	Class         string   `json:"class"`
	Decision      string   `json:"decision"`
	DecidedBy     *Decided `json:"decidedBy,omitempty"`
	UpstreamState string   `json:"upstreamState,omitempty"`
}

// Explain evaluates R-REPO-019 steps 1 to 6 for the caller and reports per member of the virtual
// repository, in the order of its member list, what would happen to it. A member the caller cannot
// read is not named (Security notes of repositories-and-proxy.md): it counts in UnreadableMembers,
// and its key, like the keys of the repositories that hold a claim, only reaches a holder of
// repositories:read-config. A member of the project upstream is the exception: its key is the same
// in every installation, so it is named to every caller, as no-read when the caller cannot read it,
// and a placeholder carries its state (R-REPO-019, R-REPO-072). On an endpoint with exposure rules
// a caller without repositories:read-config is told of no member at all, one of upstream included:
// every member counts in UnreadableMembers and none is decided (R-EP-018). The permission is the gate of step 1,
// which the operation declares.
func (r *Resolver) Explain(ctx context.Context, c Caller, v repository.Repository, d Descriptor) (Explanation, error) {
	p, err := r.plan(ctx, c, v, d, true)
	if err != nil {
		return Explanation{}, err
	}
	readConfig := r.o.Decider.HoldsOn(c.Index, c.Subject, string(authz.RepositoriesRead))
	ex := Explanation{
		Repository: v.Name.String(),
		Descriptor: d.Explained(),
		Members:    []MemberDecision{},
	}
	if !readConfig {
		ex.UnreadableMembers = p.Unreadable
	}
	ex.DecidedBy = r.decidedBy(ctx, c, p.Route.Decision, readConfig)
	if c.Subject.ExposureRules && !readConfig {
		ex.UnreadableMembers = len(v.Members())
		return ex, nil
	}
	for _, m := range v.Members() {
		line := MemberDecision{Key: repository.MemberRef(v.Name.Project, m.Name), Class: string(m.Class)}
		if m.Placeholder() {
			line.UpstreamState = string(m.Upstream.State)
		}
		if _, described := d.member(m.Format); !described {
			// A member of a format the replica does not know takes no part; its read was never asked, so only a holder of
			// repositories:read-config learns of it.
			if !readConfig {
				continue
			}
			line.Decision = DecisionNotAdmitted
		} else if !p.usable[m.Name.String()].read {
			// A member of the project upstream is named to every caller: its key is the same in every installation.
			if !readConfig && m.Upstream == nil {
				continue
			}
			line.Decision = DecisionNoRead
		} else {
			if line.Decision, err = r.decide(ctx, c, p, m); err != nil {
				return Explanation{}, err
			}
			line.DecidedBy = r.decidedBy(ctx, c, p.Route.MemberDecisions[m.Name], readConfig)
		}
		ex.Members = append(ex.Members, line)
	}
	return ex, nil
}

// decidedBy reports the claim or the pin rule of a decision, with the claimants the caller may know;
// nil for a decision without one.
func (r *Resolver) decidedBy(ctx context.Context, c Caller, rd repository.RouteDecision, readConfig bool) *Decided {
	switch rd.Kind {
	case repository.DecidedByPin:
		return &Decided{Pin: rd.Pattern}
	case repository.DecidedByClaim:
		claimedBy := rd.ClaimedBy
		if c.Subject.ExposureRules && !readConfig {
			claimedBy = nil // a claimant may be a member, which the endpoint names to nobody (R-EP-018)
		} else if !readConfig {
			claimedBy, _ = r.o.Decider.ReadableOn(ctx, c.Index, c.Subject, claimedBy)
		}
		return &Decided{Claim: rd.Pattern, ClaimedBy: slices.Clone(claimedBy)}
	}
	return nil
}

// decide is the line of a member the caller can read, decided with the descriptor of the member's own format (Descriptor.Members).
func (r *Resolver) decide(ctx context.Context, c Caller, p *Plan, m repository.Repository) (string, error) {
	switch {
	case p.Virtual.Disabled:
		return DecisionDisabled, nil
	case !p.Route.Admitted:
		return DecisionNotAdmitted, nil
	}
	if why, dropped := p.Route.Dropped[m.Name]; dropped {
		return why, nil
	}
	d, described := p.Descriptor.member(m.Format)
	if !described {
		return DecisionNotAdmitted, nil
	}
	if m.Class == repository.Local {
		held, err := r.o.Locals.Holds(ctx, m, d)
		if err != nil {
			return "", err
		}
		return hitOrMiss(held), nil
	}
	if r.o.Remotes == nil {
		return DecisionOffline, nil
	}
	if name := d.Name(); name != "" {
		refused, err := r.o.Router.RemoteRefused(ctx, m, name, &p.Virtual)
		if err != nil {
			return "", err
		}
		if refused {
			return DecisionRefusedClaimed, nil
		}
	}
	mem := Member{Repo: m, ID: repoID(m), MayFill: p.usable[m.Name.String()].fill}
	rc := r.call(c, p.Virtual, mem, d)
	cached, err := r.o.Remotes.Cached(ctx, rc)
	if errs.IsRuleRefusal(err) {
		return DecisionNotAllowed, nil // the member's delivery rules refuse it, whatever its cache holds (R-CUR-004)
	}
	if err != nil {
		return "", err
	}
	if cached {
		return DecisionHit, nil
	}
	if d.StoredOnly {
		return DecisionMiss, nil // its upstream is not asked for the path (Q-GENERIC-29)
	}
	if !mem.MayFill {
		return DecisionNoCacheFill, nil
	}
	st, err := r.o.Remotes.EntryState(ctx, mem.ID, d.Path)
	if err != nil {
		return "", err
	}
	switch {
	case st.Negative:
		return DecisionNegative, nil
	case st.Offline:
		return DecisionOffline, nil
	case st.CircuitOpenFor > 0:
		return DecisionCircuitOpen, nil
	}
	return DecisionMiss, nil
}

func hitOrMiss(held bool) string {
	if held {
		return DecisionHit
	}
	return DecisionMiss
}
