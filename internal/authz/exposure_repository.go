package authz

import (
	"fmt"
	"sort"
	"strings"

	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// ExposedRepository is the repository a [RepositoryExposure] decides on: the addressed repository of an endpoint's requests. UpstreamURL
// is a remote's remote.url, which binds the format's spellings of a name as the grant index binds them; MemberUpstreams are those of a
// virtual repository's effective members of its format, in member order.
type ExposedRepository struct {
	Name            qname.Repo
	Class           repository.Class
	Format          string
	UpstreamURL     string
	MemberUpstreams []string
}

// RepositoryExposure is what one endpoint with exposure rules exposes of one addressed repository, without an index: the rules checked
// as a write of the API checks them, compiled as the grant index compiles them and decided by the decision point's own code
// ([admitsRead], [viewOf]). The format contract's kit decides its requests on an endpoint with rules with it (endpoints.md R-EP-013,
// architecture.md Q-ARCH-1359), so a format's kit cannot admit what the server hides.
type RepositoryExposure struct {
	rules []*compiledRule
	repo  *repoInfo
	reg   *catalog.Registry
}

// NewRepositoryExposure checks and compiles the rules of one endpoint for the repository; nil reg means catalog.Default. A rule names
// the repository or none, a name is taken once, and a rule exposes only while Enabled; no rule exposes nothing. A rule the API refuses
// is an error that names every problem.
func NewRepositoryExposure(reg *catalog.Registry, repo ExposedRepository, rules []ExposureRuleInput) (*RepositoryExposure, error) {
	reg = catalog.Or(reg)
	svc := pureExposureService(reg)
	x := &RepositoryExposure{reg: reg, repo: &repoInfo{repoView: repoView{Name: repo.Name, Class: repo.Class, Format: repo.Format}}}
	x.repo.spell, _ = spellingOf(reg, repo.Format, repo.Class, repo.UpstreamURL)
	for _, up := range repo.MemberUpstreams {
		if x.repo.spell == nil {
			x.repo.spell, _ = spellingOf(reg, repo.Format, repository.Remote, up)
		}
	}
	names := map[string]bool{}
	for i, in := range rules {
		switch {
		case in.Repository != "" && in.Repository != repo.Name.String():
			return nil, fmt.Errorf("the exposure rule %q names the repository %q, not %q", in.Name, in.Repository, repo.Name)
		case names[in.Name]:
			return nil, fmt.Errorf("the exposure rule %q is named twice on the endpoint", in.Name)
		}
		names[in.Name] = true
		in.Repository = repo.Name.String()
		in = normInput(in)
		if ps := svc.validateOn(in, repo.Format, repo.Class); len(ps) > 0 {
			msgs := make([]string, len(ps))
			for j, p := range ps {
				msgs[j] = p.Pointer + " " + p.Rule() + ": " + p.Detail
			}
			return nil, fmt.Errorf("the exposure rule %q is refused: %s", in.Name, strings.Join(msgs, "; "))
		}
		cr, err := compileRule(fmt.Sprintf("rule-%d", i), in.Name, 1, in.Enabled, dimsOf(in), ruleFormatIn(reg, repo.Format))
		if err != nil {
			return nil, fmt.Errorf("the exposure rule %q: %w", in.Name, err)
		}
		x.rules = append(x.rules, cr)
	}
	sort.Slice(x.rules, func(i, j int) bool { return x.rules[i].name < x.rules[j].name }) // the order of the index (buildExposure)
	return x, nil
}

// Admits decides an action on the coordinate as [ExposureCeiling.Admits] decides it on an endpoint with rules for the addressed
// repository: every action but a read is read-only, a read is admitted when an enabled rule exposes the coordinate's item.
func (x *RepositoryExposure) Admits(c Coordinate, a Action) CeilingVerdict {
	if a != Read {
		return CeilingReadOnly
	}
	en, _ := x.reg.Lookup(x.repo.Format)
	return admitsRead(x.rules, x.repo, en.Exposure, c)
}

// View is the view a format filters its documents with on the endpoint, as [ExposureCeiling.View] builds it.
func (x *RepositoryExposure) View() *ExposureView { return viewOf(x.reg, x.rules, x.repo) }

// DocumentPath is the path of a package's document in the repository's format, on which the decision point decides a question about
// the package as a whole (Q-AUTHZ-250); "" for a format without package documents.
func (x *RepositoryExposure) DocumentPath(pkg string) string {
	return documentPathIn(x.reg, x.repo.Format, pkg)
}

// Refusal is the error a request answers when the endpoint's ceiling refuses an action of the coordinate, in the decision point's
// order (ceilingRefusal) and with its outcome (refusal, Decision.Err): 403 endpoint_read_only for a write, the 404 of a missing resource
// for a hidden read; nil when the ceiling admits every action. A coordinate without actions is a read, as Decide reads it.
func (x *RepositoryExposure) Refusal(c Coordinate) error {
	actions := c.Actions
	if len(actions) == 0 {
		actions = []Action{Read}
	}
	reason, a := ceilingRefusal(actions, func(a Action) CeilingVerdict { return x.Admits(c, a) })
	switch reason {
	case "":
		return nil
	case ReasonEndpointReadOnly:
		return Decision{Outcome: DenyVisible, Reason: reason, Missing: a}.Err()
	}
	return Decision{Outcome: DenyHidden, Reason: reason, Missing: a}.Err()
}
