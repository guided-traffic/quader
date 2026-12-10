package ci

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// The CI view (R-CI-036, R-UI-279): every mapping of every issuer, grouped into the pipelines its condition pins, with
// the grants it gives resolved to repositories, and the reverse, each repository with the pipelines that reach it. A
// page reads the issuers, the mappings with their bindings and the newest exchanges in a constant number of statements;
// the grants come from the grant index of the replica (authz.Engine.GrantsOf), never from a query per row. The view adds
// no write: an edit is the mapping's own PUT or DELETE with If-Match.

// The kinds of a pipeline's pin (R-CI-036).
const (
	// PinRepository: the condition pins the repository claim with equals or in (one repository, or a few).
	PinRepository = "repository"
	// PinTenant: the condition pins the tenant claim, not the repository: every repository of a group, organisation or
	// workspace.
	PinTenant = "tenant"
	// PinNone: the condition pins neither; the pipeline is every job the condition matches.
	PinNone = "none"
	// PinEveryJob: the issuer's every-job mapping (R-CI-039), which heads its issuer's group.
	PinEveryJob = "every-job"
)

// ViewListBound is how many repositories a grant and how many pipelines a repository show: the rest is counted, and the
// screen links to the whole (the other tab, filtered).
const ViewListBound = 10

// GrantSource is what the CI view asks the grant index (authz.Engine.GrantsOf); the exchange's GrantIndex is another
// question of the same index.
type GrantSource interface {
	GrantsOf(hs []authz.GrantHolder) [][]authz.HeldGrant
	// RepositoriesAt lists the repositories whose artifacts are at the level; nil before the first index.
	RepositoriesAt(level authz.Level) []authz.RepositoryFact
}

// EngineGrants adapts the decision point to GrantSource.
type EngineGrants struct{ Engine *authz.Engine }

// GrantsOf asks the installed index.
func (g EngineGrants) GrantsOf(hs []authz.GrantHolder) [][]authz.HeldGrant {
	return g.Engine.GrantsOf(hs)
}

// RepositoriesAt asks the installed index; nil before the first one.
func (g EngineGrants) RepositoriesAt(level authz.Level) []authz.RepositoryFact {
	if idx := g.Engine.Index(); idx != nil {
		return idx.RepositoriesAt(level)
	}
	return nil
}

// ViewOptions are the collaborators of the view.
type ViewOptions struct {
	DB     Database
	Grants GrantSource
}

// ViewService answers the two lists of the CI view.
type ViewService struct{ o ViewOptions }

// NewView builds the view.
func NewView(o ViewOptions) (*ViewService, error) {
	if o.DB == nil || o.Grants == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "ci: the CI view needs the database and the grant index")
	}
	return &ViewService{o: o}, nil
}

// ViewFilter narrows the lists (R-UI-279): every member is optional.
type ViewFilter struct {
	// Issuer is an issuer's name.
	Issuer string
	// Project is a project key: a pipeline with a mapping of the project's tier, or with a grant on a repository of the
	// project.
	Project string
	// Repository is "<project>/<key>": the pipelines that reach it, or that one repository.
	Repository string
	// Pipeline is a pipeline's key: the repositories it reaches, or that one pipeline.
	Pipeline string
	// WritesOnly keeps what deploys, overwrites or deletes.
	WritesOnly bool
	// Text is matched case-insensitively against the names a row shows.
	Text string
	// Limit and After page the list: After is the sort key of the last row of the page before.
	Limit int
	After []string
}

// PipelinePin is what a pipeline's mappings pin: the kind, the claim and the values.
type PipelinePin struct {
	Kind   string
	Claim  string
	Values []string
}

// ViewGrant is one way a mapping holds actions, with its repositories bounded to ViewListBound.
type ViewGrant struct {
	authz.HeldGrant
	// RepositoryCount is the number of repositories the grant reaches; Repositories holds the first ViewListBound.
	RepositoryCount int
}

// ViewMapping is a mapping of a pipeline with its grants.
type ViewMapping struct {
	Mapping Mapping
	Grants  []ViewGrant
}

// Pipeline is one row of the view by pipeline: an issuer with what its mappings pin (R-CI-036).
type Pipeline struct {
	// Key identifies the row across pages and reads: issuer, pin, ref and environment.
	Key        string
	Issuer     string
	IssuerKind string
	Recipe     string
	Pin        PipelinePin
	// Ref and Environment are what the mappings pin of the ref and the environment, empty when they do not.
	Ref         []string
	Environment []string
	// Name is the repository path of the newest exchange of a pinned repository, "" when none is known.
	Name         string
	Mappings     []ViewMapping
	LastExchange *time.Time
	// Writes: a grant deploys, overwrites or deletes somewhere.
	Writes bool
	// Actions are what the grants give together, on some repository or per job; Templated says a grant's repositories are a
	// template of the job's claims, so some of what the pipeline reaches is decided per job.
	Actions   authz.ActionSet
	Templated bool

	// reach is every repository the pipeline's grants reach, with the actions, for the filters and the other tab.
	reach map[qname.Repo]reached
}

type reached struct {
	fact    authz.RepositoryFact
	actions authz.ActionSet
}

// PipelineReach is a pipeline as a repository's row names it: the pipeline and the actions it holds there.
type PipelineReach struct {
	Key        string
	Issuer     string
	IssuerKind string
	Pin        PipelinePin
	Ref        []string
	Name       string
	Mappings   []string
	Actions    authz.ActionSet
}

// RepositoryReach is one row of the view by repository.
type RepositoryReach struct {
	Repository authz.RepositoryFact
	// EveryPrivateCIToken: the artifacts are internal and an issuer the filter keeps is private, so every token of it reads them
	// (R-AUTHZ-030, H-1052 of docs/security/visibility.md); a public issuer's token does not (Q-AUTHZ-268).
	EveryPrivateCIToken bool
	// Pipelines are the first ViewListBound pipelines that reach it; PipelineCount counts them all.
	Pipelines     []PipelineReach
	PipelineCount int
	// Actions are what the pipelines hold there together.
	Actions authz.ActionSet
}

// PipelinePage and RepositoryPage are one page of each list; More says a further page exists.
type PipelinePage struct {
	Items []Pipeline
	More  bool
}

// RepositoryPage is one page of the view by repository.
type RepositoryPage struct {
	Items []RepositoryReach
	More  bool
}

// PipelineSortKey is the sort key of a pipeline, the values the API's cursor carries: issuer, the pin's order, the name
// as shown, the key.
func PipelineSortKey(p Pipeline) []string {
	return []string{p.Issuer, pinOrder(p.Pin.Kind) + strings.ToLower(pipelineLabel(p)), p.Key}
}

// RepositoryCount is the number of repositories the pipeline's grants reach.
func (p Pipeline) RepositoryCount() int { return len(p.reach) }

// RepositorySortKey is the sort key of a repository row: its name.
func RepositorySortKey(r RepositoryReach) []string { return []string{r.Repository.Name.String()} }

func pinOrder(kind string) string {
	switch kind {
	case PinEveryJob:
		return "!"
	case PinTenant:
		return "1"
	case PinNone:
		return "2"
	}
	return "0"
}

// pipelineLabel is what the row is called: the newest path, else the pinned values.
func pipelineLabel(p Pipeline) string {
	if p.Name != "" {
		return p.Name
	}
	return strings.Join(p.Pin.Values, ", ")
}

// Pipelines answers one page of the view by pipeline.
func (s *ViewService) Pipelines(ctx context.Context, f ViewFilter) (PipelinePage, error) {
	all, _, err := s.pipelines(ctx)
	if err != nil {
		return PipelinePage{}, err
	}
	return pipelinePage(all, f), nil
}

// pipelinePage filters and sorts the pipelines and cuts the page after f.After.
func pipelinePage(all []Pipeline, f ViewFilter) PipelinePage {
	var rows []Pipeline
	for _, p := range all {
		if f.keeps(p) {
			rows = append(rows, p)
		}
	}
	slices.SortFunc(rows, func(a, b Pipeline) int { return slices.Compare(PipelineSortKey(a), PipelineSortKey(b)) })
	start := 0
	if len(f.After) > 0 {
		start, _ = slices.BinarySearchFunc(rows, f.After, func(p Pipeline, after []string) int {
			if slices.Compare(PipelineSortKey(p), after) <= 0 {
				return -1
			}
			return 1
		})
	}
	rows = rows[start:]
	page := PipelinePage{Items: rows}
	if f.Limit > 0 && len(rows) > f.Limit {
		page.Items, page.More = rows[:f.Limit], true
	}
	return page
}

// Repositories answers one page of the view by repository.
func (s *ViewService) Repositories(ctx context.Context, f ViewFilter) (RepositoryPage, error) {
	all, issuers, err := s.pipelines(ctx)
	if err != nil {
		return RepositoryPage{}, err
	}
	out := s.repositoryRows(all, issuers, f)
	start := 0
	if len(f.After) == 1 {
		start, _ = slices.BinarySearchFunc(out, f.After[0], func(r RepositoryReach, after string) int {
			if r.Repository.Name.String() <= after {
				return -1
			}
			return 1
		})
	}
	out = out[start:]
	page := RepositoryPage{Items: out}
	if f.Limit > 0 && len(out) > f.Limit {
		page.Items, page.More = out[:f.Limit], true
	}
	return page, nil
}

// repositoryRows turns the pipelines around: each repository they reach with the pipelines and their actions there, and
// each internal repository while a private issuer is in the question, sorted by name and filtered.
func (s *ViewService) repositoryRows(all []Pipeline, issuers map[string]Issuer, f ViewFilter) []RepositoryReach {
	private := privateIssuer(issuers, f.Issuer)
	rows := map[qname.Repo]*RepositoryReach{}
	pipes := map[qname.Repo][]PipelineReach{}
	for _, p := range all {
		if f.Issuer != "" && p.Issuer != f.Issuer || f.Pipeline != "" && p.Key != f.Pipeline {
			continue
		}
		for name, r := range p.reach {
			if f.WritesOnly && !writes(r.actions) {
				continue
			}
			row := rows[name]
			if row == nil {
				row = &RepositoryReach{Repository: r.fact, EveryPrivateCIToken: private && r.fact.Artifacts == authz.LevelInternal}
				rows[name] = row
			}
			row.Actions |= r.actions
			pipes[name] = append(pipes[name], PipelineReach{
				Key: p.Key, Issuer: p.Issuer, IssuerKind: p.IssuerKind, Pin: p.Pin, Ref: p.Ref, Name: pipelineLabel(p),
				Mappings: mappingNames(p.Mappings), Actions: r.actions,
			})
		}
	}
	// Every token of a private issuer reads an internal repository (H-1052), whatever its mappings grant: listed unless the
	// question is about writes, one pipeline's grants or public issuers alone, whose tokens read no internal repository.
	if private && !f.WritesOnly && f.Pipeline == "" {
		for _, fact := range s.o.Grants.RepositoriesAt(authz.LevelInternal) {
			if rows[fact.Name] == nil {
				rows[fact.Name] = &RepositoryReach{Repository: fact, EveryPrivateCIToken: true}
			}
		}
	}
	out := make([]RepositoryReach, 0, len(rows))
	for name, row := range rows {
		if !f.keepsRepository(*row) {
			continue
		}
		ps := pipes[name]
		slices.SortFunc(ps, func(a, b PipelineReach) int {
			return slices.Compare([]string{a.Issuer, a.Name, a.Key}, []string{b.Issuer, b.Name, b.Key})
		})
		row.PipelineCount = len(ps)
		row.Pipelines = ps[:min(len(ps), ViewListBound)]
		out = append(out, *row)
	}
	slices.SortFunc(out, func(a, b RepositoryReach) int {
		return strings.Compare(a.Repository.Name.String(), b.Repository.Name.String())
	})
	return out
}

// privateIssuer reports whether an issuer the filter names, or any issuer without one, is private (public_issuer false): its tokens
// read every internal repository (R-AUTHZ-030, Q-CI-112).
func privateIssuer(issuers map[string]Issuer, name string) bool {
	for _, is := range issuers {
		if !is.PublicIssuer && (name == "" || is.Name == name) {
			return true
		}
	}
	return false
}

func mappingNames(ms []ViewMapping) []string {
	out := make([]string, 0, len(ms))
	for _, m := range ms {
		out = append(out, m.Mapping.ShortName())
	}
	return out
}

// keeps applies the filter to a pipeline.
func (f ViewFilter) keeps(p Pipeline) bool {
	switch {
	case f.Issuer != "" && p.Issuer != f.Issuer,
		f.Pipeline != "" && p.Key != f.Pipeline,
		f.WritesOnly && !p.Writes:
		return false
	}
	if f.Repository != "" {
		name, err := qname.ParseRepo(f.Repository)
		if err != nil {
			return false
		}
		if _, ok := p.reach[name]; !ok {
			return false
		}
	}
	if f.Project != "" && !p.touchesProject(f.Project) {
		return false
	}
	if t := strings.ToLower(strings.TrimSpace(f.Text)); t != "" {
		return slices.ContainsFunc(p.texts(), func(s string) bool { return strings.Contains(strings.ToLower(s), t) })
	}
	return true
}

func (p Pipeline) touchesProject(key string) bool {
	for _, m := range p.Mappings {
		if m.Mapping.Project == key {
			return true
		}
	}
	for name := range p.reach {
		if name.Project == key {
			return true
		}
	}
	return false
}

// texts are what a text filter looks in: the names the row shows.
func (p Pipeline) texts() []string {
	out := []string{p.Issuer, p.Name}
	out = append(out, p.Pin.Values...)
	out = append(out, p.Ref...)
	out = append(out, p.Environment...)
	for _, m := range p.Mappings {
		out = append(out, m.Mapping.Name, m.Mapping.Project)
		out = append(out, m.Mapping.Grants.Policies...)
		out = append(out, m.Mapping.Grants.Groups...)
		for _, g := range m.Grants {
			out = append(out, g.Policy, g.Group)
		}
	}
	for name := range p.reach {
		out = append(out, name.String())
	}
	return out
}

// keepsRepository applies the filter to a repository row: the issuer, pipeline and writes filters chose its pipelines
// already.
func (f ViewFilter) keepsRepository(r RepositoryReach) bool {
	name := r.Repository.Name
	switch {
	case f.Project != "" && name.Project != f.Project,
		f.Repository != "" && name.String() != f.Repository:
		return false
	}
	if t := strings.ToLower(strings.TrimSpace(f.Text)); t != "" {
		return strings.Contains(strings.ToLower(name.String()), t) || strings.Contains(strings.ToLower(r.Repository.Format), t)
	}
	return true
}

func writes(a authz.ActionSet) bool {
	return a.Has(authz.Deploy) || a.Has(authz.Overwrite) || a.Has(authz.Delete)
}

// pipelines reads every mapping, groups them into pipelines and resolves their grants: the issuers, the mappings with
// their policies, groups and suspension, and the newest exchanges, each in one statement. The issuers come back by ID.
func (s *ViewService) pipelines(ctx context.Context) ([]Pipeline, map[string]Issuer, error) {
	var issuers map[string]Issuer
	var ms []Mapping
	var last []q.CiViewLastExchangesRow
	err := s.o.DB.Read(ctx, func(db q.DBTX) error {
		qs := q.New(db)
		list, err := qs.CiIssuerList(ctx)
		if err != nil {
			return err
		}
		issuers = make(map[string]Issuer, len(list))
		for _, r := range list {
			is := toIssuerFromList(r)
			issuers[is.ID] = is
		}
		rows, err := qs.CiMappingListAll(ctx)
		if err != nil {
			return err
		}
		if ms, err = readMappings(ctx, qs, listRows(rows)); err != nil {
			return err
		}
		var ids, repos []string
		seen := map[[2]string]bool{}
		for _, m := range ms {
			is, ok := issuers[m.IssuerID]
			if !ok {
				continue
			}
			pin := pinOf(m.Match, is.Profile().Roles)
			if pin.Kind != PinRepository || pin.Claim != is.Profile().Roles.RepositoryID.String() {
				continue
			}
			for _, v := range pin.Values {
				if k := [2]string{m.IssuerID, v}; !seen[k] {
					seen[k] = true
					ids, repos = append(ids, m.IssuerID), append(repos, v)
				}
			}
		}
		if len(ids) == 0 {
			return nil
		}
		last, err = qs.CiViewLastExchanges(ctx, q.CiViewLastExchangesParams{IssuerIds: ids, RepositoryIds: repos})
		return err
	})
	if err != nil {
		return nil, nil, err
	}
	return buildPipelines(issuers, ms, last, s.o.Grants), issuers, nil
}

// buildPipelines groups the mappings into pipelines and fills their grants from the index, the notes of R-CI-032 from
// the grants the index resolves, and the names and the newest exchanges from the issuance records.
func buildPipelines(issuers map[string]Issuer, ms []Mapping, last []q.CiViewLastExchangesRow, grants GrantSource) []Pipeline {
	holders := make([]authz.GrantHolder, len(ms))
	for i, m := range ms {
		h := authz.GrantHolder{PrincipalID: m.PrincipalID, Inline: m.Grants.Inline, ProjectID: m.ProjectID, ProjectKey: m.Project}
		if m.Project == "" {
			h.Groups = m.GroupIDs // a project tier carries no groups (Q-CI-26), as a bundle's contribution does not
		}
		holders[i] = h
	}
	held := grants.GrantsOf(holders)
	type lastOf struct {
		at   time.Time
		path string
	}
	newest := map[[2]string]lastOf{}
	for _, r := range last {
		newest[[2]string{r.IssuerID, r.RepositoryID}] = lastOf{at: time.UnixMicro(r.IssuedUs).UTC(), path: r.RepositoryPath}
	}
	byKey := map[string]*Pipeline{}
	var order []string
	for i, m := range ms {
		is, ok := issuers[m.IssuerID]
		if !ok {
			continue
		}
		roles := is.Profile().Roles
		pin := pinOf(m.Match, roles)
		if m.Tier == claims.TierEveryJob {
			pin = PipelinePin{Kind: PinEveryJob} // every valid job of the issuer: the head of its group (R-CI-039)
		}
		ref, env := m.Match.PinnedValues(roles.Ref), m.Match.PinnedValues(roles.Environment)
		key := strings.Join([]string{is.Name, pin.Kind, pin.Claim, strings.Join(pin.Values, ","), strings.Join(ref, ","), strings.Join(env, ",")}, "|")
		p := byKey[key]
		if p == nil {
			p = &Pipeline{
				Key: key, Issuer: is.Name, IssuerKind: is.Kind, Recipe: is.Recipe, Pin: pin, Ref: ref, Environment: env,
				reach: map[qname.Repo]reached{},
			}
			if pin.Kind == PinRepository && pin.Claim == roles.RepositoryID.String() {
				var paths []string
				for _, v := range pin.Values {
					if l, ok := newest[[2]string{is.ID, v}]; ok {
						if l.path != "" {
							paths = append(paths, l.path)
						}
						if p.LastExchange == nil || l.at.After(*p.LastExchange) {
							at := l.at
							p.LastExchange = &at
						}
					}
				}
				if len(paths) == len(pin.Values) {
					p.Name = strings.Join(paths, ", ")
				}
			} else if pin.Kind == PinRepository {
				p.Name = strings.Join(pin.Values, ", ") // pinned by the path: the path is its name
			}
			byKey[key] = p
			order = append(order, key)
		}
		vm := ViewMapping{Mapping: m}
		var policyActions []claims.Action
		for _, g := range held[i] {
			g.Actions &^= authz.SetOf(authz.Manage) // a CI token never holds manage (R-CI-013)
			if g.Actions == 0 {
				continue
			}
			if g.Kind != authz.SourceInline {
				for _, a := range g.Actions.Strings() {
					policyActions = append(policyActions, claims.Action(a))
				}
			}
			for _, r := range g.Repositories {
				acts := g.Actions
				if r.Class == repository.Virtual {
					acts &= authz.SetOf(authz.Read) // only read has an effect on a virtual repository (R-AUTHZ-009)
				}
				if acts == 0 {
					continue
				}
				cur := p.reach[r.Name]
				cur.fact, cur.actions = r, cur.actions|acts
				p.reach[r.Name] = cur
				p.Actions |= acts
				if writes(acts) {
					p.Writes = true
				}
			}
			if g.Templated {
				p.Templated, p.Actions = true, p.Actions|g.Actions
				if writes(g.Actions) {
					p.Writes = true
				}
			}
			vg := ViewGrant{HeldGrant: g, RepositoryCount: len(g.Repositories)}
			vg.Repositories = g.Repositories[:min(len(g.Repositories), ViewListBound)]
			vm.Grants = append(vm.Grants, vg)
		}
		// The note of R-CI-032 from the actions the index resolves, so the view reads no group's actions per mapping
		// (fillUnconfirmed does for one mapping's page).
		vm.Mapping.Unconfirmed = claims.Unconfirmed(is.Facts(m.Project), claims.SaveInput{Match: m.Match, Grants: m.Grants, PolicyActions: policyActions})
		p.Mappings = append(p.Mappings, vm)
	}
	out := make([]Pipeline, 0, len(order))
	for _, k := range order {
		p := byKey[k]
		if name := pickedName(p); name != "" {
			p.Name = name
		}
		out = append(out, *p)
	}
	return out
}

// pickedName is a pipeline's name from the picker's labels (R-CI-038): the label of every pinned repository or tenant, from any
// of the pipeline's mappings; "" where one has none, so the newest exchange or the values name it.
func pickedName(p *Pipeline) string {
	if p.Pin.Kind != PinRepository && p.Pin.Kind != PinTenant {
		return ""
	}
	labels := make([]string, 0, len(p.Pin.Values))
	for _, v := range p.Pin.Values {
		label := ""
		for _, m := range p.Mappings {
			if l := m.Mapping.Labels[v]; l != "" {
				label = l
				break
			}
		}
		if label == "" {
			return ""
		}
		labels = append(labels, label)
	}
	return strings.Join(labels, ", ")
}

// pinOf is what a condition pins of a pipeline (R-CI-036), read by the pin rules' own reading of the top level
// (claims.Node.PinnedValues): the repository ID, else the repository path, else the tenant.
func pinOf(n claims.Node, roles claims.Roles) PipelinePin {
	for _, ref := range []claims.ClaimRef{roles.RepositoryID, roles.RepositoryPath} {
		if ref.IsZero() {
			continue
		}
		if vs := n.PinnedValues(ref); vs != nil {
			return PipelinePin{Kind: PinRepository, Claim: ref.String(), Values: vs}
		}
	}
	if !roles.TenantID.IsZero() {
		if vs := n.PinnedValues(roles.TenantID); vs != nil {
			return PipelinePin{Kind: PinTenant, Claim: roles.TenantID.String(), Values: vs}
		}
	}
	return PipelinePin{Kind: PinNone}
}
