package authz

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"slices"
	"sort"
	"strconv"
	"time"

	"github.com/guided-traffic/quader/internal/qname"

	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/repository"
)

// Exposure rules (endpoints.md R-EP-012, R-EP-013). A rule admits content of one
// repository on one endpoint, narrowed by package, path, version and tag
// patterns. The rules are rows of endpoint_exposure_rule; the grant index holds
// them compiled, so the ceiling is decided from memory like every grant, and a
// rule change follows the bound, the stale wait and the epochs of a policy change
// (R-AUTHZ-028, R-AUTHZ-032).

// Exposure modes of an endpoint (R-EP-012); the values of server.endpoints.*.exposure.
const (
	ExposureModeAll   = "all"
	ExposureModeRules = "rules"
)

// The reasons of the exposure check (R-EP-016 check-exposure).
const (
	ExposureExposed         = "exposed"
	ExposureNoRule          = "no_rule"
	ExposureRuleDisabled    = "rule_disabled"
	ExposurePackageExcluded = "package_excluded"
	ExposurePathExcluded    = "path_excluded"
	ExposureVersionExcluded = "version_excluded"
	ExposureOutOfRange      = "out_of_range"
	ExposurePrerelease      = "prerelease"
	ExposureTagExcluded     = "tag_excluded"
)

// VersionLists is the versions dimension of a rule: include and exclude globs
// over the normalized version, and at most one range in the format's native
// syntax.
type VersionLists struct {
	Include []string `json:"include"`
	Exclude []string `json:"exclude"`
	Range   *string  `json:"range"`
}

// ExposureRuleInput is what a client writes (R-EP-012). Name and Repository are
// immutable once the rule exists.
type ExposureRuleInput struct {
	Name        string
	Description string
	Repository  string
	Enabled     bool
	Packages    PatternLists
	Paths       PatternLists
	Versions    VersionLists
	Prereleases bool
	Tags        PatternLists
}

// ExposureRule is a stored rule as the API returns it.
type ExposureRule struct {
	ExposureRuleInput
	// ID is the immutable identifier (UUIDv7); the API addresses a rule by
	// endpoint and name.
	ID       string
	Endpoint string
	// RepositoryID, Format and Class are the repository's, resolved by ID.
	RepositoryID int64
	Format       string
	Class        repository.Class
	Revision     int64
	CreatedAt    time.Time
	CreatedBy    string
	UpdatedAt    time.Time
	UpdatedBy    string
	// Inert is true when the endpoint is not configured: the rule is stored and
	// has no effect (H-58).
	Inert    bool
	Warnings []string
}

// ruleDims is the stored form of a rule's dimensions, one JSON column each.
type ruleDims struct {
	Packages    PatternLists
	Paths       PatternLists
	Versions    VersionLists
	Prereleases bool
	Tags        PatternLists
}

// compiledRule is a rule as the ceiling evaluates it.
type compiledRule struct {
	id, name string
	revision int64
	enabled  bool
	packages globSet
	paths    globSet
	versions globSet
	vrange   string
	// prereleases admits pre-releases; true for a rule of a format without the
	// versions dimension, which no rule of it can narrow (Q-EP-117).
	prereleases bool
	tags        globSet
	// constrainsVersions is true when the versions dimension or the pre-release
	// rule can refuse a version.
	constrainsVersions bool
}

// endpointExposure is the compiled exposure of one endpoint: the rules by the ID
// of the repository they belong to, each list ordered by rule name.
type endpointExposure struct {
	byRepo map[int64][]*compiledRule
	// enabled counts the enabled rules, for quader_exposure_rules.
	enabled int
}

func decodeLists(raw string) (PatternLists, error) {
	var l PatternLists
	if raw == "" {
		return l, nil
	}
	err := json.Unmarshal([]byte(raw), &l)
	return l, err
}

func decodeDims(packages, paths, versions string, prereleases bool, tags string) (ruleDims, error) {
	d := ruleDims{Prereleases: prereleases}
	var err error
	if d.Packages, err = decodeLists(packages); err != nil {
		return d, fmt.Errorf("packages: %w", err)
	}
	if d.Paths, err = decodeLists(paths); err != nil {
		return d, fmt.Errorf("paths: %w", err)
	}
	if versions != "" {
		if err = json.Unmarshal([]byte(versions), &d.Versions); err != nil {
			return d, fmt.Errorf("versions: %w", err)
		}
	}
	if d.Tags, err = decodeLists(tags); err != nil {
		return d, fmt.Errorf("distTags: %w", err)
	}
	return d, nil
}

// ruleFormat is what the compilation of a rule takes from its repository's format: the name rule (R-AUTHZ-005), the case fold of a
// format with lower-case paths (Q-AUTHZ-254) and whether its rules narrow versions.
type ruleFormat struct {
	names, pathFold catalog.Names
	versions        bool
}

// ruleFormatIn is the ruleFormat of a format of the catalog; a format the catalog does not know has none of the three.
func ruleFormatIn(reg *catalog.Registry, format string) ruleFormat {
	e, _ := reg.Lookup(format)
	return ruleFormat{names: e.Names, pathFold: pathFoldIn(reg, format), versions: e.Exposure.Versions}
}

// compileRule compiles the dimensions of one rule for its repository's format. A rule of a format without the versions dimension
// never refuses on a version (endpoints.md Q-EP-117): the format cannot narrow versions (a rule that would is refused with 422
// and the reason not_for_kind), so the stored default prereleases false constrains nothing there, and its rules expose what their
// packages and paths name, every version of it.
func compileRule(id, name string, revision int64, enabled bool, d ruleDims, f ruleFormat) (*compiledRule, error) {
	r := &compiledRule{id: id, name: name, revision: revision, enabled: enabled, prereleases: d.Prereleases || !f.versions}
	var err error
	if r.packages, err = compileSet(dimPackage, d.Packages.Include, d.Packages.Exclude, f.names); err != nil {
		return nil, fmt.Errorf("packages: %w", err)
	}
	if r.paths, err = compileSet(dimPath, d.Paths.Include, d.Paths.Exclude, f.pathFold); err != nil {
		return nil, fmt.Errorf("paths: %w", err)
	}
	// Versions and tags are names: the package-name glob without case folding.
	if r.versions, err = compileSet(dimPackage, d.Versions.Include, d.Versions.Exclude, nil); err != nil {
		return nil, fmt.Errorf("versions: %w", err)
	}
	if r.tags, err = compileSet(dimPackage, d.Tags.Include, d.Tags.Exclude, nil); err != nil {
		return nil, fmt.Errorf("distTags: %w", err)
	}
	if d.Versions.Range != nil {
		r.vrange = *d.Versions.Range
	}
	r.constrainsVersions = len(d.Versions.Include)+len(d.Versions.Exclude) > 0 || r.vrange != "" || !r.prereleases
	return r, nil
}

// buildExposure compiles the rule rows of a snapshot. A rule whose repository the
// index does not know (deleted since) is left out; a rule that does not compile
// passed validation when written, so this signals a corrupt row: it is logged and
// left out, which only hides content.
func buildExposure(rows []q.EndpointsExposureBuildRow, byID map[int64]*repoInfo, reg *catalog.Registry, log *slog.Logger) map[string]*endpointExposure {
	out := map[string]*endpointExposure{}
	for _, row := range rows {
		repo := byID[row.RepoID]
		if repo == nil {
			continue
		}
		d, err := decodeDims(row.Packages, row.Paths, row.Versions, row.Prereleases, row.DistTags)
		var cr *compiledRule
		if err == nil {
			cr, err = compileRule(row.ID, row.Name, row.Revision, row.Enabled, d, ruleFormatIn(reg, repo.Format))
		}
		if err != nil {
			log.Error("authz: exposure rule skipped, it does not compile", "endpoint", row.Endpoint, "rule", row.Name, "err", err)
			continue
		}
		ee := out[row.Endpoint]
		if ee == nil {
			ee = &endpointExposure{byRepo: map[int64][]*compiledRule{}}
			out[row.Endpoint] = ee
		}
		ee.byRepo[row.RepoID] = append(ee.byRepo[row.RepoID], cr)
		if cr.enabled {
			ee.enabled++
		}
	}
	for _, ee := range out {
		for _, rules := range ee.byRepo {
			sort.Slice(rules, func(i, j int) bool { return rules[i].name < rules[j].name })
		}
	}
	return out
}

// exposureItem is what one check of a rule looks at.
type exposureItem struct {
	pkg, path, version, tag string
	// altPkg and altPath are the other spelling of the package and of the path in it, "" for a package with one (repoInfo.otherSpelling,
	// formats/oci.md Q-OCI-279): a rule written for either spelling decides the item.
	altPkg, altPath string
	// orTyped: the item is also decided as if its package had the one spelling it is given in, and the better of the two decisions
	// counts: the item of a virtual repository some members of which know the package under one name and some under two.
	orTyped bool
}

// spelled is the item in the names of the repository r: with the other spelling of its package there. In a virtual repository, where no
// member is chosen yet, it is the item every member that takes part could decide (memberNames), so a rule admits what it admits for one
// of them.
func (it exposureItem) spelled(r *repoInfo) exposureItem {
	if r == nil {
		return it
	}
	if r.Class != repository.Virtual {
		it.altPkg, it.altPath = r.otherSpelling(it.pkg, it.path)
		return it
	}
	it.altPkg, it.altPath = respelled(r.via.spell, it.pkg, it.path)
	it.orTyped = r.via.plain && it.altPkg != ""
	return it
}

// typed is the item under the one spelling it is given in.
func (it exposureItem) typed() exposureItem {
	it.altPkg, it.altPath, it.orTyped = "", "", false
	return it
}

// stage numbers how far an item got through a rule; a higher stage is a better
// explanation of a refusal (R-EP-016 reasons).
const (
	stagePackage = iota + 1
	stagePath
	stageVersion
	stageRange
	stagePrerelease
	stageTag
	stageExposed
)

func reasonOfStage(s int) string {
	switch s {
	case stagePackage:
		return ExposurePackageExcluded
	case stagePath:
		return ExposurePathExcluded
	case stageVersion:
		return ExposureVersionExcluded
	case stageRange:
		return ExposureOutOfRange
	case stagePrerelease:
		return ExposurePrerelease
	case stageTag:
		return ExposureTagExcluded
	}
	return ExposureExposed
}

// evaluate runs one rule on an item as if the rule were enabled and returns the
// stage at which the item failed, or stageExposed. A repository-level item (no
// package, no path) passes every pattern: listed items are filtered per item
// (R-EP-012). A path of a format with package names that names no package is a
// path the format placed in no package: no rule can say which versions of what it
// would expose, so it is not exposed (fail closed, R-EP-014, Q-EP-59). An item
// with a version needs the format's versioning; without it the version cannot be
// judged and the rule refuses (fail closed).
func (r *compiledRule) evaluate(it exposureItem, v catalog.Versioning) int {
	if it.orTyped {
		// Two whole evaluations, so an exclude keeps its place in each.
		typed := r.evaluate(it.typed(), v)
		it.orTyped = false
		return max(typed, r.evaluate(it, v))
	}
	if it.pkg == "" && it.path == "" {
		return stageExposed
	}
	if it.pkg == "" && r.packages.names != nil {
		return stagePackage
	}
	if it.altPkg != "" && !r.packages.matchEither(it.pkg, it.altPkg) || it.altPkg == "" && !r.packages.match(it.pkg, it.pkg != "") {
		return stagePackage
	}
	// A package without a path fails a path set with any pattern (Q-AUTHZ-250): the view
	// and check-exposure ask about a package on its document's path (Q-AUTHZ-251), so an
	// item that still has none is one nothing shows to lie outside the excluded paths.
	if it.altPath != "" && !r.paths.matchEither(it.path, it.altPath) || it.altPath == "" && !r.paths.matchPath(it.path) {
		return stagePath
	}
	if it.version != "" {
		if !r.versions.match(it.version, true) {
			return stageVersion
		}
		if r.constrainsVersions && v == nil {
			return stageVersion
		}
		if r.vrange != "" && !v.InRange(it.version, r.vrange) {
			return stageRange
		}
		if !r.prereleases {
			if pre, ok := v.Prerelease(it.version); !ok || pre {
				return stagePrerelease
			}
		}
	}
	if it.tag != "" && !r.tags.match(it.tag, true) {
		return stageTag
	}
	return stageExposed
}

// itemOf is the item a coordinate is decided on, in the names of the repository r (repoInfo.namesIn). A path without a package of a format that cuts its documents
// to the endpoint's view (catalog.Exposure.Documents: an RPM root's metadata, its keys) is decided on the repository, as a
// coordinate of the repository is: an enabled rule of it exposes the path, and the document lists what the rules expose
// (endpoints.md Q-EP-115). So is a path the format answers for the repository as a whole, which names nothing it holds
// (catalog.Exposure.RepositoryPaths: Go's relayed checksum database, Q-EP-118). Any other path without a package of a format with
// package names is hidden by every rule.
func itemOf(c Coordinate, r *repoInfo, f catalog.Exposure) exposureItem {
	if c.Package == "" && (f.Documents || f.RepositoryPaths != nil && f.RepositoryPaths(c.Path)) {
		return exposureItem{}
	}
	return exposureItem{pkg: c.Package, path: c.Path, version: c.Version}.spelled(r)
}

// admits reports whether at least one enabled rule of the list admits the item:
// rules add up like grants, and an exclude wins inside a rule only (R-EP-012).
func admitsItem(rules []*compiledRule, it exposureItem, v catalog.Versioning) bool {
	for _, r := range rules {
		if r.enabled && r.evaluate(it, v) == stageExposed {
			return true
		}
	}
	return false
}

// explainItem says why an item is exposed or hidden: the first rule by name that
// exposes it, else rule_disabled when a disabled rule would, else the reason of
// the rule that came furthest (the first by name among equals), else no_rule.
func explainItem(rules []*compiledRule, it exposureItem, v catalog.Versioning) (exposed bool, rule, reason string) {
	if len(rules) == 0 {
		return false, "", ExposureNoRule
	}
	best, disabled := 0, false
	for _, r := range rules {
		s := r.evaluate(it, v)
		if s == stageExposed {
			if r.enabled {
				return true, r.name, ExposureExposed
			}
			disabled = true
			continue
		}
		if s > best {
			best = s
		}
	}
	if disabled {
		return false, "", ExposureRuleDisabled
	}
	return false, "", reasonOfStage(best)
}

// explainAt names the rule that exposes the item on the endpoint and why it is exposed or hidden, as the exposure check of the
// endpoints operations names it (explainItem): mode all exposes everything, a write on an endpoint with rules is read-only, an
// unknown repository and a format that is not exposable have no rule.
func (ec *ExposureCeiling) explainAt(x *Index, endpoint string, c Coordinate, a Action) (rule, reason string) {
	if ec.Mode(endpoint) == ExposureModeAll {
		return "", ExposureExposed
	}
	if a != Read {
		return "", ""
	}
	addressed := c.Addressed
	if addressed.IsZero() {
		addressed = c.Repository
	}
	r := x.repo(addressed)
	if r == nil {
		return "", ExposureNoRule
	}
	f := ec.exposure(r.Format)
	var rules []*compiledRule
	if ee := x.exposure[endpoint]; ee != nil && f.Exposable {
		rules = ee.byRepo[r.ID]
	}
	_, rule, reason = explainItem(rules, itemOf(c, r.namesIn(x.repo(c.Repository)), f), f.Versioning)
	return rule, reason
}

// fingerprint is the exposure fingerprint of R-EP-018: SHA-256 over the mode and
// the ID, revision and enabled flag of every rule of the endpoint for the
// addressed repository, in ID order; "" for an endpoint that does not restrict
// (mode all), so every such endpoint keys one rendition, as formats.EndpointFacts
// says.
func fingerprint(mode string, rules []*compiledRule) string {
	if mode != ExposureModeRules {
		return ""
	}
	h := sha256.New()
	h.Write([]byte(mode))
	ids := make([]*compiledRule, len(rules))
	copy(ids, rules)
	sort.Slice(ids, func(i, j int) bool { return ids[i].id < ids[j].id })
	for _, r := range ids {
		h.Write([]byte("\n" + r.id + ":" + strconv.FormatInt(r.revision, 10) + ":" + strconv.FormatBool(r.enabled)))
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil))
}

// ExposureCeiling is the endpoint exposure of R-EP-013 over the compiled rules of
// the index: endpoints in mode all admit everything; an endpoint in mode rules
// admits reads that an enabled rule of the addressed repository admits and no
// write (Q-EP-9). An endpoint name the configuration does not hold is treated as
// mode rules (fail closed); a coordinate without an endpoint (a job, a command)
// has no ceiling. What a format lets a rule narrow is the format's catalog entry
// ([catalog.Exposure]); a format the catalog does not know is not exposable.
type ExposureCeiling struct {
	modes map[string]string
	reg   *catalog.Registry
}

// NewExposureCeiling builds the ceiling from the configured endpoints' modes
// (name to "all" or "rules") and the format catalog; nil reg means
// catalog.Default.
func NewExposureCeiling(modes map[string]string, reg *catalog.Registry) *ExposureCeiling {
	m := make(map[string]string, len(modes))
	for k, v := range modes {
		m[k] = v
	}
	return &ExposureCeiling{modes: m, reg: catalog.Or(reg)}
}

// exposure returns what rules may narrow for a format; the zero value (not
// exposable) for a format the catalog does not know.
func (e *ExposureCeiling) exposure(format string) catalog.Exposure {
	en, _ := e.reg.Lookup(format)
	return en.Exposure
}

// names returns the name rule of a format, nil when it has none.
func (e *ExposureCeiling) names(format string) catalog.Names { return namesIn(e.reg, format) }

// Mode returns the exposure mode of an endpoint; an endpoint the configuration
// does not hold is mode rules.
func (e *ExposureCeiling) Mode(endpoint string) string {
	if m, ok := e.modes[endpoint]; ok && m == ExposureModeAll {
		return ExposureModeAll
	}
	return ExposureModeRules
}

// Endpoints lists the configured endpoints, sorted: the label values of the
// exposure metrics.
func (e *ExposureCeiling) Endpoints() []string {
	out := make([]string, 0, len(e.modes))
	for k := range e.modes {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// ruleOn reports whether an enabled rule of the endpoint is on the repository, whatever it admits: the endpoint then shows the repository
// by its name. False for a repository the index does not know and for one of a format that is not exposable.
func (e *ExposureCeiling) ruleOn(x *Index, endpoint string, r *repoInfo) bool {
	ee := x.exposure[endpoint]
	return r != nil && ee != nil && e.exposure(r.Format).Exposable &&
		slices.ContainsFunc(ee.byRepo[r.ID], func(rule *compiledRule) bool { return rule.enabled })
}

// Admits implements [Ceiling].
func (e *ExposureCeiling) Admits(x *Index, endpoint string, c Coordinate, a Action) CeilingVerdict {
	if endpoint == "" || e.Mode(endpoint) == ExposureModeAll {
		return CeilingAdmits
	}
	if a != Read {
		return CeilingReadOnly
	}
	addressed := c.Addressed
	if addressed.IsZero() {
		addressed = c.Repository
	}
	r := x.repo(addressed)
	if r == nil {
		return CeilingHidesRead
	}
	var rules []*compiledRule
	if ee := x.exposure[endpoint]; ee != nil {
		rules = ee.byRepo[r.ID]
	}
	return admitsRead(rules, r.namesIn(x.repo(c.Repository)), e.exposure(r.Format), c)
}

// admitsRead decides a read of the coordinate on the rules of the addressed repository of an endpoint with rules, read in the names of the
// repository r the decision is about (repoInfo.namesIn): a format that is not exposable hides it, else an enabled rule that admits its
// item (itemOf) exposes it. [ExposureCeiling.Admits] and
// [RepositoryExposure.Admits] decide with it, so the format contract's kit cannot admit what the decision point hides.
func admitsRead(rules []*compiledRule, r *repoInfo, f catalog.Exposure, c Coordinate) CeilingVerdict {
	if f.Exposable && admitsItem(rules, itemOf(c, r, f), f.Versioning) {
		return CeilingAdmits
	}
	return CeilingHidesRead
}

// ExposureFingerprint returns the exposure fingerprint of an endpoint and an
// addressed repository from the index, without a query (R-EP-018): "" in mode all.
func (e *ExposureCeiling) ExposureFingerprint(x *Index, endpoint string, repoKey qname.Repo) string {
	mode := e.Mode(endpoint)
	if mode == ExposureModeAll {
		return ""
	}
	var rules []*compiledRule
	if r := x.repo(repoKey); r != nil {
		if ee := x.exposure[endpoint]; ee != nil {
			rules = ee.byRepo[r.ID]
		}
	}
	return fingerprint(mode, rules)
}

// ExposureView is what one endpoint exposes of one addressed repository, read from
// the compiled rules of one index: the view a format filters a document with
// (R-EP-018, formats.ExposureView). It answers from memory, like the ceiling, and
// with the same matching, so a version a filtered document lists is one the ceiling
// lets the same caller download. The zero value exposes nothing.
type ExposureView struct {
	rules []*compiledRule
	v     catalog.Versioning
	// doc is the path of a package's document in the repository's format: the view decides a
	// package, its versions and its tags on it, as the ceiling decides the protocol's document
	// and a listing row (Q-AUTHZ-251). Nil: no path, which a rule with path patterns refuses.
	doc func(name string) string
	// repo is the addressed repository the rules are of, nil for none; names is the repository in whose names the view decides, repo or a
	// member of it (ForMember), and find the repository of a name, nil for one the view does not know.
	repo, names *repoInfo
	find        func(qname.Repo) *repoInfo
	// holder is the repository whose content the view is asked about, repo or the member of ForMember, and ruleOn whether an enabled rule
	// of the endpoint is on a repository; nil answers no.
	holder *repoInfo
	ruleOn func(*repoInfo) bool
}

// ForMember is the view of the same rules in the names of a member of the repository, which the documents of the member are filtered with
// (R-EP-018, formats/oci.md Q-OCI-29060): on a remote of Docker Hub `nginx` and `library/nginx` are one image, in every other member two. The
// rules and so the exposure fingerprint are the same. For the repository itself it is the view as it is, and for a repository the view does
// not know one that exposes nothing.
func (v *ExposureView) ForMember(member qname.Repo) *ExposureView {
	if v == nil || v.repo == nil || member == v.repo.Name {
		return v
	}
	r := v.find(member)
	if r == nil {
		return &ExposureView{}
	}
	m := *v
	m.names, m.holder = v.repo.namesIn(r), r
	return &m
}

// TellsHolder reports whether an enabled rule of the endpoint is on the repository whose content the view is asked about, the addressed
// one or the member of ForMember: only there does a document Quader signed, which names that repository, answer a read through another one
// (R-EP-018, signatures.md R-SIG-054). The zero view tells none.
func (v *ExposureView) TellsHolder() bool {
	return v != nil && v.holder != nil && v.ruleOn != nil && v.ruleOn(v.holder)
}

// item is the item of a package of the view, on its document's path and with its other spelling.
func (v *ExposureView) item(name string) exposureItem {
	return exposureItem{pkg: name, path: v.docPath(name)}.spelled(v.names)
}

// docPath is the path the view decides a package on.
func (v *ExposureView) docPath(name string) string {
	if v.doc == nil {
		return ""
	}
	return v.doc(name)
}

// View returns the exposure of an endpoint for an addressed repository on the index
// the request decides on, or nil when the endpoint does not restrict: no endpoint (a
// job, a command) or mode all. A repository the index does not know, one of a
// format that is not exposable and one without an enabled rule get a view that
// exposes nothing (fail closed). The view and ExposureFingerprint read the same
// index, so a document is never filtered by other rules than its validator names.
func (e *ExposureCeiling) View(x *Index, endpoint string, repoKey qname.Repo) *ExposureView {
	if endpoint == "" || e.Mode(endpoint) == ExposureModeAll {
		return nil
	}
	r := x.repo(repoKey)
	if r == nil {
		return &ExposureView{}
	}
	var rules []*compiledRule
	if ee := x.exposure[endpoint]; ee != nil {
		rules = ee.byRepo[r.ID]
	}
	return viewOf(e.reg, rules, r, x.repo, func(m *repoInfo) bool { return e.ruleOn(x, endpoint, m) })
}

// viewOf is the view the rules of the addressed repository r give it: none for a format that is not exposable. find knows its members,
// and ruleOn says whether a rule of the endpoint is on one of them. [ExposureCeiling.View] and [RepositoryExposure.View] build it.
func viewOf(reg *catalog.Registry, rules []*compiledRule, r *repoInfo, find func(qname.Repo) *repoInfo, ruleOn func(*repoInfo) bool) *ExposureView {
	en, _ := reg.Lookup(r.Format)
	f := en.Exposure
	if !f.Exposable {
		return &ExposureView{}
	}
	format := r.Format
	return &ExposureView{
		rules: rules, v: f.Versioning, repo: r, names: r, find: find, holder: r, ruleOn: ruleOn,
		doc: func(name string) string { return documentPathIn(reg, format, name) },
	}
}

// Package reports whether a rule admits the package: a document of it may be served,
// with its versions filtered. The package is decided on its document's path.
func (v *ExposureView) Package(name string) bool {
	return admitsItem(v.rules, v.item(name), v.v)
}

// Version reports whether a version of the package is exposed: on the package's document path, where the version's
// entry is listed, and by the rules' versions dimension. Path patterns name packages, never a version (Q-AUTHZ-255).
func (v *ExposureView) Version(name, version string) bool {
	it := v.item(name)
	it.version = version
	return admitsItem(v.rules, it, v.v)
}

// Tag reports whether a tag stays in a filtered document: a rule that admits the
// package admits the tag name, and the version the tag points to is exposed
// (R-EP-012). A format that re-points a tag (npm's latest) does not ask.
func (v *ExposureView) Tag(name, tag, version string) bool {
	it := v.item(name)
	it.tag = tag
	return admitsItem(v.rules, it, v.v) && v.Version(name, version)
}

// exposedRules counts the enabled rules of an endpoint in the index, for the
// gauge quader_exposure_rules.
func (x *Index) exposedRules(endpoint string) int {
	if ee := x.exposure[endpoint]; ee != nil {
		return ee.enabled
	}
	return 0
}
