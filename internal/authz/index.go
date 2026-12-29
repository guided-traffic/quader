package authz

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/qname"

	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/wellknown"
)

// Label identifies the state of the database an index was built from: the epoch
// and changed_at of the two change areas it depends on (R-AUTHZ-028). Two
// labels are equal only if both pairs are equal, so an epoch number that later
// writes reused after a failover that lost commits is still told apart.
type Label struct {
	AuthzEpoch int64
	AuthzAt    time.Time
	RepoEpoch  int64
	RepoAt     time.Time
}

// Equal compares both pairs, instants included.
func (l Label) Equal(o Label) bool {
	return l.AuthzEpoch == o.AuthzEpoch && l.AuthzAt.Equal(o.AuthzAt) &&
		l.RepoEpoch == o.RepoEpoch && l.RepoAt.Equal(o.RepoAt)
}

// Snapshot is every input of the grant index as read in one transaction
// (R-AUTHZ-028 "Consistent build").
type Snapshot struct {
	Label Label
	// Started is the local time at which the build began; it is the instant at
	// which the index counts as confirmed (R-AUTHZ-028).
	Started      time.Time
	Policies     []q.AuthzBuildPoliciesRow
	Selectors    []q.AuthzBuildSelectorsRow
	Patterns     []q.AuthzBuildPatternsRow
	Entries      []q.AuthzBuildEntriesRow
	Bindings     []q.AuthzBuildBindingsRow
	Repositories []q.AuthzBuildRepositoriesRow
	// Projects and ProjectMembers are the rows of project and project_member in the
	// same snapshot (R-AUTHZ-026); the entries of project policies are in Entries.
	Projects       []q.AuthzBuildProjectsRow
	ProjectMembers []q.AuthzBuildProjectMembersRow
	// Exposure are the endpoint exposure rules of the active repositories
	// (endpoints.md R-EP-012), read in the same snapshot.
	Exposure []q.EndpointsExposureBuildRow
	// CIMappings are the CI identity mappings that are enabled with an active
	// principal, with their grant versions (Q-CI-47, R-CI-017, ci.go): a CI token
	// keeps a contribution only while its mapping is one of them at the grant version
	// the contribution carries.
	CIMappings []q.CiMappingsActiveRow
	// AccountGrants are the actions of the repositories' service accounts on their repositories (R-AUTHZ-039), read in the
	// same snapshot.
	AccountGrants []q.AuthzBuildAccountGrantsRow
	// >>> M2 virtual

	// VirtualMembers and DeployTargets are the rows of virtual_members and
	// virtual_deploy_targets in the same snapshot: the members and the deploy
	// target of a virtual repository are rows, not part of its document
	// (R-REPO-017, Q-REPO-104).
	VirtualMembers []q.AuthzBuildVirtualMembersRow
	DeployTargets  []q.AuthzBuildDeployTargetsRow

	// <<< M2 virtual

	// Distribution are the rows of repository_bastion in the same snapshot: the Bastions each repository is distributed through
	// (R-AUTHZ-043, bastion.md R-BAS-134).
	Distribution []q.AuthzBuildDistributionRow
}

// repoInfo is a repository as the index knows it.
type repoInfo struct {
	repoView
	// artifacts and wiki are the visibility levels of the two parts of the repository (R-AUTHZ-033, R-AUTHZ-034); a stored
	// value that is no level reads as private, the most restrictive.
	artifacts, wiki Level
	// hide is the per-repository hideExistence: "inherit", "true" or "false".
	hide string
	// unlisted: a level reads only the repository itself and its files by their exact paths, never a listing (unlisted, formats/generic.md
	// R-GENERIC-018).
	unlisted bool
	// members and deployTarget are the keys of a virtual repository's members and
	// of its deploy target (R-AUTHZ-009).
	members      []qname.Repo
	deployTarget qname.Repo
	// chains holds, for a virtual repository with a virtual member, the nested virtual repositories each of its effective members is
	// reached through, outermost first, by the member's key (repositories-and-proxy.md R-REPO-018): the depth-first expansion of the
	// repository's own resolution, each repository at its first occurrence, so the gate of each is decided on the path the resolver
	// takes (rule 2: rule 1 at each level). A direct member and a repository of a virtual repository without virtual members have none.
	chains map[qname.Repo][]qname.Repo
	// below holds, for a virtual repository with a virtual member, every repository it reaches through nested virtual repositories:
	// the nested ones that take part and their members, computed once with chains, each repository visited once. Index.reaches reads it.
	below map[qname.Repo]bool
	// cacheFill is the cacheFillAction of a remote repository.
	cacheFill string
	// disabled is the repository's switch; the fixed rule of a system subject (system.go) and the reach (reach.go) read it.
	disabled bool
	// certificateReaders: the repository admits certificate readers (formats/clamav.md R-CLAMAV-010, Q-CLAMAV-13), which the fixed
	// rule of the certificate subject reads (certificate.go): a system repository of the project upstream whose declaration lets
	// clients in, while its switch (upstream_repository.clients_enabled) is on. Nothing new is stored.
	certificateReaders bool
	// ownership is the packageOwnership of a local repository, "" when the
	// document has none (R-AUTHZ-018).
	ownership string
	// proj is the project the repository belongs to (Q-AUTHZ-206); projectID and project
	// are its ID and key. Every repository has one; a row whose project the snapshot does
	// not hold (which the foreign key rules out) keeps proj nil and takes no role.
	proj      *projectInfo
	projectID string
	project   string
	// bastions are the principal IDs of the Bastion registrations the repository is distributed through (R-AUTHZ-043), sorted;
	// nil for a repository distributed through none.
	bastions []string
	// spell is the format's spellings of a name bound to the upstream of a remote repository (repository.SpellingsOn), nil for one
	// whose names have one spelling (otherSpelling) and for a virtual repository, whose members each keep their own (via).
	spell func(name string) (canonical, other string)
	// spellRules is spell as the rules a statement of the database applies (repository.SpellingsOn), nil where spell is nil or
	// the format states no rules (CompileRows then leaves a row a spelling decides to Go).
	spellRules []catalog.Rewrite
	// via says how the members of a virtual repository name a package (linkMemberNames), the zero value for another class.
	via memberNames
	// repoPaths is the format's catalog.Exposure.RepositoryPaths, nil where it declares none (ofRepository).
	repoPaths func(path string) bool
}

// memberNames says how the members of a virtual repository that take part name a package (formats/oci.md Q-OCI-29060). Only a decision at
// the virtual repository itself, before a member is chosen, reads it: a decision about a member reads that member's own spellings.
type memberNames struct {
	// spell is the spellings of the first member of the repository's format whose names have two, nil for none.
	spell func(name string) (canonical, other string)
	// plain: some member's names have one spelling.
	plain bool
}

// add counts a member of a virtual repository of the format.
func (n *memberNames) add(format string, m *repoInfo) {
	switch {
	case m.spell == nil || m.Format != format:
		n.plain = true
	case n.spell == nil:
		n.spell = m.spell
	}
}

// namesIn is the repository in whose names a rule of the repository v is read for a decision about the repository r: r, a member of v or v
// itself. A member of another format, which only a virtual repository of files takes, is decided on the paths v's format gives.
func (v *repoInfo) namesIn(r *repoInfo) *repoInfo {
	if r == nil || r.Format != v.Format {
		return v
	}
	return r
}

// ofRepository reports whether a coordinate without a package names a path its format answers for the repository as a whole and that
// names nothing the repository holds (catalog.Exposure.RepositoryPaths: Go's relayed supported, latest and tiles). A grant, a token
// scope and a CI mapping's grant match it as the repository-level coordinate, whatever their patterns (authorization.md Q-AUTHZ-460), as
// an endpoint's rules decide it on the repository (endpoints.md Q-EP-118).
func (r *repoInfo) ofRepository(pkg, path string) bool {
	return r != nil && r.repoPaths != nil && pkg == "" && path != "" && r.repoPaths(path)
}

// spellingOf is repository.SpellingsOn for a repository of the class: nil and nil for one that is no remote.
func spellingOf(reg *catalog.Registry, format string, class repository.Class, upstreamURL string) (func(string) (string, string), []catalog.Rewrite) {
	e, known := catalog.Or(reg).Lookup(format)
	if !known || class != repository.Remote {
		return nil, nil
	}
	return repository.SpellingsOn(e, upstreamURL)
}

// otherSpelling returns the other spelling of a coordinate's package in the repository and the path in it, "" and "" when the package
// has one: on an OCI remote of Docker Hub without a namespace prefix `nginx` and `library/nginx` are one image (formats/oci.md
// Q-OCI-279), and a pattern of a grant, a token scope or an exposure rule written for either spelling matches it. A path inside the
// package carries the package's name as its first segments; any other path has no other spelling.
func (r *repoInfo) otherSpelling(pkg, path string) (altPkg, altPath string) {
	if r == nil {
		return "", ""
	}
	return respelled(r.spell, pkg, path)
}

// respelled is otherSpelling for a function of spellings, nil for one spelling.
func respelled(spell func(string) (string, string), pkg, path string) (altPkg, altPath string) {
	if spell == nil || pkg == "" {
		return "", ""
	}
	canonical, other := spell(pkg)
	switch {
	case other == "":
		return "", ""
	case pkg == canonical:
		altPkg = other
	default:
		altPkg = canonical
	}
	if rest, ok := strings.CutPrefix(path, pkg+"/"); ok {
		altPath = altPkg + "/" + rest
	}
	return altPkg, altPath
}

// projectInfo is a project as the index knows it: its members by principal ID, users and
// groups, with their role (Q-AUTHZ-207).
type projectInfo struct {
	id, key string
	// level is the project's visibility level (R-AUTHZ-033); a repository's levels lie at most at it.
	level   Level
	members map[string]ProjectRole
	// sources are the sources a role names in a decision, "role:<projectKey>:<role>" per role
	// (R-AUTHZ-015, R-AUTHZ-029), built once so that a decision allocates none.
	sources [ProjectRoleOwner + 1]string
}

// source is the decision source of a role in the project.
func (p *projectInfo) source(r ProjectRole) string {
	if !r.Valid() {
		return ""
	}
	return p.sources[r]
}

// membership is one membership row as the index keeps it by principal: the project and the
// role (Q-AUTHZ-207).
type membership struct {
	p    *projectInfo
	role ProjectRole
}

// grant is one entry of a policy seen from the evaluator: the actions the
// principal holds on the repositories the policy's selectors cover, narrowed to
// the policy's package and path patterns (R-AUTHZ-015).
type grant struct {
	policy string
	// project is the ID of the policy's project, "" for a global policy: a CI mapping of a project tier is
	// granted by its project's policies only (Q-CI-26).
	project string
	actions ActionSet
	res     resourceSet
}

// accountGrant is what a repository's service account holds on its repository (R-AUTHZ-039): the actions, narrowed to read and
// manage on a virtual repository as every grant is (R-AUTHZ-009), and the source a decision names, account:sa:<stored name>.
type accountGrant struct {
	actions ActionSet
	source  string
}

// Index is the compiled grant index of one replica (R-AUTHZ-028). It is
// immutable once built: requests read it without locks and a new one replaces it
// atomically.
type Index struct {
	label   Label
	started time.Time
	// repos by qualified name, byID by ID (the grants name a repository by its ID).
	repos map[qname.Repo]*repoInfo
	byID  map[int64]*repoInfo
	// grants maps repository ID, then principal ID, to the compiled grants.
	grants map[int64]map[string][]grant
	// bindings maps a principal ID to the system roles bound to it.
	bindings map[string]roleSet
	// ci maps the name of a CI identity mapping principal to its ID.
	ci map[string]string
	// groupNames maps the ID of a group that a policy entry names to its name: a CI token's mappings list
	// groups by ID (R-CI-013), and the owners a CI publish claims show a group by name (ownership_ci.go). A
	// group no entry names holds no grant, so it needs no entry here.
	groupNames map[string]string
	// ciTexts maps the ID of a CI mapping principal, of a group or of a service account to the policy entries naming it, in
	// the text of the policy: the exchange answers a CI token's policy and group grants, and those of its service accounts
	// (R-CI-024), as `<action>:<selector>` items with the selectors as the policy writes them (R-CI-007, ci_scope.go).
	ciTexts map[string][]textGrant
	// ciActive maps the IDs of the active CI mappings to their grant versions (Snapshot.CIMappings, Q-CI-47,
	// R-CI-017).
	ciActive map[string]int64
	// exposure maps an endpoint name to its compiled exposure rules (R-EP-013).
	exposure map[string]*endpointExposure
	// projects maps a project key to the project (R-AUTHZ-026).
	projects map[string]*projectInfo
	// memberships maps the principal ID of a user or a group to its memberships, so that the roles
	// of a subject are derived from its user ID and group IDs alone, whatever the number of projects
	// (R-AUTHZ-015 performance target, R-ARCH-033).
	memberships map[string][]membership
	// accounts maps a repository ID, then the principal ID of one of its service accounts, to the actions the account holds
	// on it (R-AUTHZ-039, Q-AUTHZ-296): a grant source beside the policies and the project roles.
	accounts map[int64]map[string]accountGrant
	// policies and entries count what went in, for metrics and diagnostics.
	policies int
	// publicContent: the artifacts of some repository are public (PublicContent).
	publicContent bool
	// publicThrough holds the principal IDs of the Bastion registrations that distribute some repository whose artifacts are public
	// (PublicDistributed).
	publicThrough map[string]bool
}

// PublicContent reports whether the artifacts of some repository are `public`: the fact behind `publicContent` of
// login-options and `anonymousReads` of a Bastion's handshake (R-AUTH-037, R-BAS-019). The default endpoint's ceiling
// (R-EP-010) is the caller's to apply.
func (x *Index) PublicContent() bool { return x.publicContent }

// Levels reports the visibility levels of a repository's artifacts and wiki; ok is false for a repository the index does not
// know. The Bastion's shape and the handlers' warnings read it (R-BAS-012, R-REPO-004).
func (x *Index) Levels(key qname.Repo) (artifacts, wiki Level, ok bool) {
	r := x.repos[key]
	if r == nil {
		return LevelPrivate, LevelPrivate, false
	}
	return r.artifacts, r.wiki, true
}

// Label returns the label of the index.
func (x *Index) Label() Label { return x.label }

// Epoch returns the authorization epoch the index was built at.
func (x *Index) Epoch() int64 { return x.label.AuthzEpoch }

func parseRepoConfig(raw []byte) (c struct {
	HideExistence string `json:"hideExistence"`
	// Unlisted narrows what a level reads (leveledBy, R-GENERIC-018).
	Unlisted bool `json:"unlisted"`
	// Disabled is read for the fixed rule of the system subjects (system.go) and for the reach a Bastion keeps answers on
	// (reach.go): a client's request on a disabled repository is answered by the repository layer. A document that does not parse
	// counts as disabled (addRepositories).
	Disabled bool `json:"disabled"`
	Remote   struct {
		CacheFillAction string `json:"cacheFillAction"`
		// URL is the upstream, which a format with two spellings of a name reads (repoInfo.spell).
		URL string `json:"url"`
	} `json:"remote"`
	Local struct {
		PackageOwnership string `json:"packageOwnership"`
	} `json:"local"`
}, ok bool,
) {
	if len(raw) == 0 {
		return c, true
	}
	if err := json.Unmarshal(raw, &c); err != nil {
		return c, false
	}
	return c, true
}

type patternKey struct{ dim, mode string }

// builder holds the lookups of one BuildIndex run.
type builder struct {
	x    *Index
	log  *slog.Logger
	reg  *catalog.Registry
	byID map[int64]*repoInfo
	list []*repoInfo
	// selectors, patterns and entries are the snapshot's rows by policy ID.
	selectors map[string][]q.AuthzBuildSelectorsRow
	patterns  map[string]map[patternKey][]string
	entries   map[string][]q.AuthzBuildEntriesRow
	// matchCache remembers which repositories a pattern or class selector covers,
	// so policies that repeat a selector pay for it once. The key names the project
	// the match is restricted to, so a global selector and the same selector of a
	// project policy never share a result (R-AUTHZ-026).
	matchCache map[string][]*repoInfo
	// projectByID maps a project ID to its entry, for the policies that name it.
	projectByID map[string]*projectInfo
}

// BuildIndex compiles a snapshot. It is a pure function: the same snapshot gives
// the same index. A policy that cannot be compiled (it passed validation when
// written, so this signals a corrupt row) is skipped and logged: skipping only
// removes rights, it never adds any.
func BuildIndex(s *Snapshot, reg *catalog.Registry, log *slog.Logger) *Index {
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	b := &builder{
		x: &Index{
			label: s.Label, started: s.Started,
			repos:       make(map[qname.Repo]*repoInfo, len(s.Repositories)),
			grants:      map[int64]map[string][]grant{},
			bindings:    map[string]roleSet{},
			ci:          map[string]string{},
			groupNames:  map[string]string{},
			ciTexts:     map[string][]textGrant{},
			projects:    map[string]*projectInfo{},
			memberships: map[string][]membership{},
			accounts:    map[int64]map[string]accountGrant{},
		},
		log: log, reg: catalog.Or(reg), byID: make(map[int64]*repoInfo, len(s.Repositories)),
		selectors:  map[string][]q.AuthzBuildSelectorsRow{},
		patterns:   map[string]map[patternKey][]string{},
		entries:    map[string][]q.AuthzBuildEntriesRow{},
		matchCache: map[string][]*repoInfo{}, projectByID: map[string]*projectInfo{},
	}
	b.addProjects(s.Projects, s.ProjectMembers)
	b.addRepositories(s.Repositories, s.VirtualMembers, s.DeployTargets)
	b.linkChains()
	b.linkMemberNames()
	b.x.byID = b.byID
	b.x.ciActive = activeCIMappings(s.CIMappings)
	b.x.exposure = buildExposure(s.Exposure, b.byID, b.reg, log)
	b.addDistribution(s.Distribution)
	b.addAccountGrants(s.AccountGrants)
	for _, r := range s.Bindings {
		if r.PrincipalProject != "" {
			// A project service account takes no system role (Q-AUTHZ-175); the write
			// refuses it, so a row like this came in some other way. Fail closed.
			log.Error("authz: role binding skipped, its principal is a project service account", "role", r.Role, "principal", r.PrincipalID)
			continue
		}
		b.x.bindings[r.PrincipalID] |= Role(r.Role).bit()
	}
	for _, r := range s.Selectors {
		b.selectors[r.PolicyID] = append(b.selectors[r.PolicyID], r)
	}
	for _, r := range s.Patterns {
		m := b.patterns[r.PolicyID]
		if m == nil {
			m = map[patternKey][]string{}
			b.patterns[r.PolicyID] = m
		}
		k := patternKey{r.Dimension, r.Mode}
		m[k] = append(m[k], r.Pattern)
	}
	for _, r := range s.Entries {
		b.entries[r.PolicyID] = append(b.entries[r.PolicyID], r)
		switch r.PrincipalKind {
		case dbCIMapping:
			b.x.ci[r.PrincipalName] = r.PrincipalID
		case dbGroup:
			b.x.groupNames[r.PrincipalID] = r.PrincipalName
		}
	}
	for _, p := range s.Policies {
		if p.ResourceType != "repository" {
			continue // build policies are P1 (R-AUTHZ-027)
		}
		if p.ProjectID != "" && b.projectByID[p.ProjectID] == nil {
			continue // a project the snapshot does not hold covers nothing
		}
		b.addPolicy(p)
	}
	return b.x
}

// addProjects reads the projects and their members. A member is kept by principal ID
// whatever its kind; the table admits users and groups only (Q-AUTHZ-183), and the
// questions of project.go refuse a subject that is neither. A role that is none of the
// four is skipped (fail closed).
func (b *builder) addProjects(rows []q.AuthzBuildProjectsRow, members []q.AuthzBuildProjectMembersRow) {
	for _, r := range rows {
		level, _ := ParseLevel(r.Visibility)
		pi := &projectInfo{id: r.ID, key: r.Key, level: level, members: map[string]ProjectRole{}}
		for role := ProjectRoleReader; role <= ProjectRoleOwner; role++ {
			pi.sources[role] = "role:" + r.Key + ":" + role.String()
		}
		b.x.projects[r.Key] = pi
		b.projectByID[r.ID] = pi
	}
	for _, m := range members {
		pi := b.projectByID[m.ProjectID]
		role, ok := ParseProjectRole(m.Role)
		if pi == nil || !ok || m.PrincipalID == "" {
			continue
		}
		if m.PrincipalKind != dbUser && m.PrincipalKind != dbGroup {
			// The table admits users and groups only (a trigger of 00019); a row of another kind
			// came in some other way and grants nothing (fail closed, Q-AUTHZ-215).
			b.log.Error("authz: membership skipped, its principal is neither a user nor a group", "project", pi.key, "principal", m.PrincipalID)
			continue
		}
		if m.PrincipalAutoJoin {
			// Every user is in an auto-join group, so its role would reach every user
			// (R-AUTHZ-026, Q-AUTHZ-200); the member write
			// refuses one, so this group became auto-join later. Fail closed.
			b.log.Error("authz: membership skipped, its group is an auto-join group", "project", pi.key, "principal", m.PrincipalID)
			continue
		}
		if _, dup := pi.members[m.PrincipalID]; dup {
			continue // the primary key holds one row per principal and project
		}
		pi.members[m.PrincipalID] = role
		b.x.memberships[m.PrincipalID] = append(b.x.memberships[m.PrincipalID], membership{p: pi, role: role})
	}
}

func (b *builder) addRepositories(rows []q.AuthzBuildRepositoriesRow, members []q.AuthzBuildVirtualMembersRow, targets []q.AuthzBuildDeployTargetsRow) {
	// A member is named by its own project: the virtual repository's, or the built-in project upstream, whose repositories a
	// virtual repository of any project lists (R-REPO-071). A deploy target is always of the virtual repository's project (AI006).
	memberNames := map[int64][]qname.Repo{}
	for _, m := range members {
		memberNames[m.VirtualID] = append(memberNames[m.VirtualID], qname.Repo{Project: m.MemberProject, Key: m.MemberKey})
	}
	targetKey := map[int64]string{}
	for _, t := range targets {
		targetKey[t.VirtualID] = t.TargetKey
	}
	clients := b.clientsKeys()
	for _, r := range rows {
		cfg, ok := parseRepoConfig(r.Config)
		project := r.ProjectKey
		members := memberNames[r.ID]
		var target qname.Repo
		if k := targetKey[r.ID]; k != "" {
			target = qname.Repo{Project: project, Key: k}
		}
		artifacts, _ := ParseLevel(r.VisibilityArtifacts)
		wiki, _ := ParseLevel(r.VisibilityWiki)
		wiki = min(wiki, artifacts) // the database holds the order; a state that breaks it never reads wider than the artifacts
		info := &repoInfo{
			repoView:  repoView{ID: r.ID, Name: qname.Repo{Project: r.ProjectKey, Key: r.Key}, Class: repository.Class(r.Class), Format: r.Format},
			artifacts: artifacts, wiki: wiki,
			hide: cfg.HideExistence, unlisted: cfg.Unlisted, members: members, deployTarget: target,
			cacheFill: cfg.Remote.CacheFillAction, ownership: cfg.Local.PackageOwnership, disabled: cfg.Disabled,
			certificateReaders: r.ClientsEnabled && project == wellknown.ProjectKey && clients[r.Key],
		}
		info.spell, info.spellRules = spellingOf(b.reg, r.Format, info.Class, cfg.Remote.URL)
		if e, known := catalog.Or(b.reg).Lookup(r.Format); known {
			info.repoPaths = e.Exposure.RepositoryPaths
		}
		if artifacts == LevelPublic {
			b.x.publicContent = true
		}
		if pi := b.projectByID[r.ProjectID]; pi != nil {
			info.proj, info.projectID, info.project = pi, pi.id, pi.key
		}
		if info.hide == "" {
			info.hide = "inherit"
		}
		if !ok {
			// An unreadable document fails closed (Q-AUTHZ-541): disabled, as the repository layer loads the same row, hidden, and read
			// by a level in no listing. A disabled repository is asked to fill nothing, so cacheFill needs no value.
			info.ownership, info.unlisted, info.disabled, info.hide = OwnershipEnforce, true, true, "true"
		}
		b.x.repos[info.Name] = info
		b.byID[r.ID] = info
		b.list = append(b.list, info)
	}
}

// linkChains computes the chains of every virtual repository with a virtual member (repoInfo.chains): depth-first in member order,
// a nested virtual repository's members in its place, each repository at its first occurrence and each virtual repository entered
// once, so a stored cycle, which a save refuses, ends the walk.
func (b *builder) linkChains() {
	for _, v := range b.list {
		if v.Class != repository.Virtual || !slices.ContainsFunc(v.members, func(k qname.Repo) bool {
			m := b.x.repos[k]
			return m != nil && m.Class == repository.Virtual
		}) {
			continue
		}
		v.chains, v.below = map[qname.Repo][]qname.Repo{}, map[qname.Repo]bool{}
		seen := map[qname.Repo]bool{v.Name: true}
		var walk func(r *repoInfo, chain []qname.Repo)
		walk = func(r *repoInfo, chain []qname.Repo) {
			for _, k := range r.members {
				if seen[k] {
					continue
				}
				seen[k] = true
				v.below[k] = true
				m := b.x.repos[k]
				if m != nil && m.Class == repository.Virtual {
					// A disabled nested virtual repository is not expanded, as the repository snapshot does not expand it
					// (R-REPO-018, Q-REPO-588): a repository below it that the list reaches again is reached on that path.
					if !m.disabled {
						walk(m, append(slices.Clip(chain), k))
					}
					continue
				}
				if len(chain) > 0 {
					v.chains[k] = slices.Clone(chain)
				}
			}
		}
		walk(v, nil)
	}
}

// linkMemberNames computes how the members of every virtual repository name a package (memberNames), over the local and remote
// repositories of its walk (linkChains): depth-first through the nested virtual repositories that are not disabled, each repository once. A
// disabled member takes no part and says nothing; one that is being deleted is not in the index. repository.virtualState.link computes the
// same two facts of the repository model.
func (b *builder) linkMemberNames() {
	for _, v := range b.list {
		if v.Class != repository.Virtual {
			continue
		}
		seen := map[qname.Repo]bool{v.Name: true}
		var walk func(r *repoInfo)
		walk = func(r *repoInfo) {
			for _, k := range r.members {
				m := b.x.repos[k]
				if m == nil || m.disabled || seen[k] {
					continue
				}
				seen[k] = true
				if m.Class == repository.Virtual {
					walk(m)
					continue
				}
				v.via.add(v.Format, m)
			}
		}
		walk(v)
	}
}

// addAccountGrants reads the actions of the repositories' service accounts (R-AUTHZ-039). A row whose repository the snapshot
// does not hold (being deleted, not active) grants nothing, and a row whose actions do not parse is skipped and logged:
// skipping only removes rights.
func (b *builder) addAccountGrants(rows []q.AuthzBuildAccountGrantsRow) {
	for _, r := range rows {
		info := b.byID[r.RepositoryID]
		if info == nil {
			continue
		}
		acts, err := actionsFromStored(r.Actions)
		if err != nil {
			b.log.Error("authz: actions of a repository's service account skipped", "account", r.PrincipalName, "err", err)
			continue
		}
		if info.Class == repository.Virtual {
			acts &= virtualActions
		}
		if acts == 0 {
			continue
		}
		m := b.x.accounts[r.RepositoryID]
		if m == nil {
			m = map[string]accountGrant{}
			b.x.accounts[r.RepositoryID] = m
		}
		m[r.PrincipalID] = accountGrant{actions: acts, source: "account:sa:" + r.PrincipalName}
	}
}

// accountGrantOf is what the subject holds on the repository as one of the repository's service accounts (R-AUTHZ-039); ok is
// false for every other subject, a CI token and an anonymous caller included.
func (x *Index) accountGrantOf(sub Subject, repoID int64) (accountGrant, bool) {
	if sub.Anonymous || kindOf(sub) != kindServiceAccount || sub.ID == "" {
		return accountGrant{}, false
	}
	g, ok := x.accounts[repoID][sub.ID]
	return g, ok
}

// covered lists the repositories a selector covers. A project policy's selector
// covers only repositories of that project (project is its ID, "" for a global
// policy): a key selector whose repository is not in the project covers nothing
// (a move refuses to take a repository out while one names it, R-REPO-060), a
// pattern or class selector is matched against the project's repositories only.
func (b *builder) covered(sel selector, project string) []*repoInfo {
	if sel.kind == selKey {
		if r := b.byID[sel.repoID]; r != nil && (project == "" || r.projectID == project) {
			return []*repoInfo{r}
		}
		return nil
	}
	k := project + "\x00" + sel.text(nil)
	if got, ok := b.matchCache[k]; ok {
		return got
	}
	var out []*repoInfo
	for _, r := range b.list {
		if project != "" && r.projectID != project {
			continue
		}
		if sel.matches(r.repoView) {
			out = append(out, r)
		}
	}
	b.matchCache[k] = out
	return out
}

// policyRepos resolves the selectors of a policy and lists the repositories they
// cover, each once. It returns nil for an inert policy or one with a selector
// that does not compile.
func (b *builder) policyRepos(p q.AuthzBuildPoliciesRow) []*repoInfo {
	var sels []selector
	for _, r := range b.selectors[p.ID] {
		sel, err := selectorOfRow(r, b.contextOf(p.ProjectID))
		if err != nil {
			b.log.Error("authz: policy skipped, its selector does not compile", "policy", p.Name, "err", err)
			return nil
		}
		sels = append(sels, sel)
	}
	seen := map[int64]bool{}
	var repos []*repoInfo
	for _, sel := range sels {
		for _, r := range b.covered(sel, p.ProjectID) {
			if !seen[r.ID] {
				seen[r.ID] = true
				repos = append(repos, r)
			}
		}
	}
	return repos
}

// resourcesFor compiles the pattern lists of a policy for the repositories of
// one format: its package-name comparison and the case fold of its paths (nil: no folding, Q-AUTHZ-254).
func (b *builder) resourcesFor(p q.AuthzBuildPoliciesRow, names, pathFold catalog.Names) (resourceSet, error) {
	pk := b.patterns[p.ID]
	pkg, err := compileSet(dimPackage, pk[patternKey{"package", "include"}], pk[patternKey{"package", "exclude"}], names)
	if err != nil {
		return resourceSet{}, err
	}
	path, err := compileSet(dimPath, pk[patternKey{"path", "include"}], pk[patternKey{"path", "exclude"}], pathFold)
	if err != nil {
		return resourceSet{}, err
	}
	return resourceSet{packages: pkg, paths: path}, nil
}

// addPolicy expands one policy into the grants of the repositories it covers.
func (b *builder) addPolicy(p q.AuthzBuildPoliciesRow) {
	repos := b.policyRepos(p)
	if len(repos) == 0 {
		return // an inert policy matches nothing
	}
	// The patterns are compiled once per name rule: the repositories of formats
	// without package names share one set, every other format has its own.
	byRule := map[string]*resourceSet{}
	// effective collects, per CI mapping principal and group, the actions its entries give on some covered
	// repository, for ciTexts.
	effective := map[string]ActionSet{}
	for _, r := range repos {
		names, pathFold := namesIn(b.reg, r.Format), pathFoldIn(b.reg, r.Format)
		key := ""
		if names != nil || pathFold != nil {
			key = r.Format
		}
		if byRule[key] == nil {
			rs, err := b.resourcesFor(p, names, pathFold)
			if err != nil {
				b.log.Error("authz: policy skipped, its patterns do not compile", "policy", p.Name, "err", err)
				return
			}
			byRule[key] = &rs
		}
		for _, e := range b.entries[p.ID] {
			if e.PrincipalProject != "" && e.PrincipalProject != p.ProjectID {
				// A project service account is granted by the policies of its project
				// only (Q-AUTHZ-175), whatever the stored entry says.
				b.log.Error("authz: entry skipped, its principal is a service account of another project", "policy", p.Name, "principal", e.PrincipalName)
				continue
			}
			if e.PrincipalAutoJoin && p.ProjectID != "" {
				// An auto-join group is every user: a project policy never names one (Q-AUTHZ-200).
				b.log.Error("authz: entry skipped, a project policy names an auto-join group", "policy", p.Name, "principal", e.PrincipalName)
				continue
			}
			acts, err := actionsFromStored(e.Actions)
			if err != nil {
				b.log.Error("authz: entry skipped", "policy", p.Name, "err", err)
				continue
			}
			if r.Class == repository.Virtual {
				acts &= virtualActions
			}
			if acts == 0 {
				continue
			}
			m := b.x.grants[r.ID]
			if m == nil {
				m = map[string][]grant{}
				b.x.grants[r.ID] = m
			}
			m[e.PrincipalID] = append(m[e.PrincipalID], grant{policy: p.Name, project: p.ProjectID, actions: acts, res: *byRule[key]})
			if e.PrincipalKind == dbCIMapping || e.PrincipalKind == dbGroup || e.PrincipalKind == dbServiceAcct {
				effective[e.PrincipalID] |= acts
			}
		}
	}
	b.addTexts(p, effective)
	b.x.policies++
}

// addTexts records the policy entries of CI mapping principals, groups and service accounts in the policy's text (ciTexts): the
// selectors as written, the actions the entry has on at least one covered repository.
func (b *builder) addTexts(p q.AuthzBuildPoliciesRow, effective map[string]ActionSet) {
	if len(effective) == 0 {
		return
	}
	nameOf := func(id int64) qname.Repo {
		if info := b.byID[id]; info != nil {
			return info.Name
		}
		return qname.Repo{}
	}
	var sels []string
	for _, r := range b.selectors[p.ID] {
		sel, err := selectorOfRow(r, b.contextOf(p.ProjectID))
		if err != nil {
			return
		}
		// The exchange answers its items in the grammar of its scope, an instance context
		// (R-CI-007): a project policy's selector gains its project, and its class, which an
		// instance context cannot spell, is named by the repositories it covers on this index.
		if t, ok := sel.instanceText(nameOf); ok {
			sels = append(sels, t)
			continue
		}
		if sel.kind == selClass {
			for _, info := range b.covered(sel, p.ProjectID) {
				sels = append(sels, info.Name.String())
			}
		}
	}
	for _, e := range b.entries[p.ID] {
		if acts := effective[e.PrincipalID]; acts != 0 {
			b.x.ciTexts[e.PrincipalID] = append(b.x.ciTexts[e.PrincipalID], textGrant{project: p.ProjectID, selectors: sels, actions: acts})
			delete(effective, e.PrincipalID)
		}
	}
}

// contextOf is the context the selectors of a policy are read in: the instance for a global policy, the
// project of a project policy (projectID is its ID).
func (b *builder) contextOf(projectID string) qname.Context {
	if pi := b.projectByID[projectID]; pi != nil {
		return projectContext(pi.key)
	}
	return instanceContext
}

// selectorOfRow reads a stored selector in the context of its policy.
func selectorOfRow(r q.AuthzBuildSelectorsRow, in qname.Context) (selector, error) {
	switch r.Kind {
	case selKey:
		return selector{kind: selKey, repoID: r.RepositoryID, project: in.Project, inProject: !in.Instance()}, nil
	case selPattern:
		sel, err := parseSelector(r.KeyPattern+formatSuffix(r.Format), in)
		if err != nil {
			return selector{}, err
		}
		return sel, nil
	case selClass:
		if r.RepoClass == "" {
			return selector{}, fmt.Errorf("class selector without a class")
		}
		return selector{kind: selClass, class: r.RepoClass, format: r.Format, project: in.Project, inProject: !in.Instance()}, nil
	}
	return selector{}, fmt.Errorf("unknown selector kind %q", r.Kind)
}

func formatSuffix(f string) string {
	if f == "" {
		return ""
	}
	return ":" + f
}

// repo returns the repository of a name, nil if the index does not know it.
func (x *Index) repo(name qname.Repo) *repoInfo { return x.repos[name] }

// grantsFor lists the grants of a principal on a repository.
func (x *Index) grantsFor(repoID int64, principalID string) []grant {
	return x.grants[repoID][principalID]
}

// RepositoryNames lists the names the index knows, sorted by project key and key.
func (x *Index) RepositoryNames() []qname.Repo {
	out := make([]qname.Repo, 0, len(x.repos))
	for k := range x.repos {
		out = append(out, k)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Project != out[j].Project {
			return out[i].Project < out[j].Project
		}
		return out[i].Key < out[j].Key
	})
	return out
}

// RepositoryFacts are what a listing shows of a repository the index knows: its name, class and format.
type RepositoryFacts struct {
	Name   qname.Repo
	Class  repository.Class
	Format string
}

// Repositories lists the repositories the index knows, the active ones, with their class and format, sorted by project key and
// key. The suggestions of the search field match them in memory and decide them on the same index (R-API-064, Q-API-273); the
// list is built per call, so a caller may keep it.
func (x *Index) Repositories() []RepositoryFacts {
	out := make([]RepositoryFacts, 0, len(x.repos))
	for _, name := range x.RepositoryNames() {
		r := x.repos[name]
		out = append(out, RepositoryFacts{Name: name, Class: r.Class, Format: r.Format})
	}
	return out
}

// principalIDs computes the principal set of a request (R-AUTHZ-002) as
// principal-table IDs.
func (x *Index) principalIDs(sub Subject) []string {
	if sub.Anonymous {
		return []string{AnonymousID}
	}
	out := make([]string, 0, len(sub.Groups)+2)
	add := func(id string) {
		if id != "" {
			out = append(out, id)
		}
	}
	switch kindOf(sub) {
	case kindBastion:
		return nil // a Bastion registration is no member of anything (R-BAS-004)
	case kindServiceAccount:
		add(sub.ID)
	case kindCI:
		for _, m := range sub.Mappings {
			add(x.ci[strings.TrimPrefix(m, "ci:")])
		}
	default:
		add(sub.ID)
	}
	for _, g := range sub.Groups {
		add(g.ID)
	}
	return out
}
