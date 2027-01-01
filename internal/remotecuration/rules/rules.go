// Package rules is the delivery rules of a remote repository (remote-curation.md R-CUR-001 to R-CUR-006): the decision of R-CUR-001 on
// a compiled rule set, the rules' store and API service, the narrowing a write journals, and the record of a client's refusal.
//
// The compiled [Set] is what a replica's repository snapshot holds (R-CUR-006 "Propagation"): the repository model compiles it with
// the format's name rule, version canon and the one matcher of name patterns (Q-STOR-9) and hands it to every place that decides,
// so the decision reads no database (R-ARCH-027, Q-CUR-110). A nil *Set is a repository that delivers everything: a remote in mode
// allExceptBlocked without a rule, and every local and virtual repository, pay nothing (R-CUR-003).
package rules

import (
	"errors"
	"slices"
	"strconv"
	"strings"

	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/servefacts"
)

// Rule is one delivery rule as the store holds it (R-CUR-006): a subject and an effect. The subject's members are in their canonical
// forms: Pattern folded by the format's name rule, Name normalized, Version in the format's version canon. Range is the range of
// versions of a package's allow (R-CUR-026), its bounds in the version canon; it bounds nothing on any other rule.
type Rule struct {
	Kind    rc.RuleKind
	Pattern string
	Name    string
	Version string
	Effect  rc.Effect
	Range   rc.Range
}

// Subject is the rule's subject as the API and the events name it (R-CUR-006): the pattern of a section, the name of a package, and
// "<name>@<version>" of a version.
func (r Rule) Subject() string { return SubjectOf(r.Kind, r.Pattern, r.Name, r.Version) }

// SubjectOf is the subject of a rule of the kind with the members.
func SubjectOf(kind rc.RuleKind, pattern, name, version string) string {
	switch kind {
	case rc.KindSection:
		return pattern
	case rc.KindVersion:
		return name + "@" + version
	}
	return name
}

// Canon is what a rule set folds what it is asked with: the format's name rule and its version canon (R-CUR-006 "Canonical forms").
// A nil function leaves its input unchanged; a name or version the function refuses is compared as given, so it meets no rule that
// was stored in the canonical form and the mode decides it. Order is the format's order of versions, which a range of a package's allow
// is compared by (R-CUR-026, Q-CUR-221); nil for a format without one, whose set holds no range.
type Canon struct {
	Name    func(string) (string, bool)
	Version func(string) (string, bool)
	Order   rc.VersionOrder
	// Spelling returns the canonical spelling of a folded name and its other one, "" when it has one: the repository's
	// (repository.Repository.Spellings), nil for a repository whose names have one spelling. A package or version rule and a question
	// meet in the canonical spelling, and a section matches a name in either (formats/oci.md Q-OCI-279: on a Docker Hub remote `nginx`
	// is `library/nginx`).
	Spelling func(string) (canonical, other string)
	// Paths is true for a format without package names (remote-curation.md R-CUR-001, repositories-and-proxy.md Q-REPO-545): the
	// subject of every decision is a file's canonical path, a section's pattern is a path pattern of R-AUTHZ-005, and the set holds
	// sections alone ([Set.Path]).
	Paths bool
}

func (c Canon) name(s string) string {
	if c.Name != nil {
		if n, ok := c.Name(s); ok {
			s = n
		}
	}
	return c.canonical(s)
}

// canonical is the canonical spelling of a folded name.
func (c Canon) canonical(s string) string {
	if c.Spelling == nil || s == "" {
		return s
	}
	n, _ := c.Spelling(s)
	return n
}

// other is the other spelling of a folded name, "" for none.
func (c Canon) other(s string) string {
	if c.Spelling == nil || s == "" {
		return ""
	}
	_, o := c.Spelling(s)
	return o
}

func (c Canon) version(s string) string {
	if c.Version != nil && s != "" {
		if v, ok := c.Version(s); ok {
			return v
		}
	}
	return s
}

// Matcher matches a normalized name against one compiled section pattern; the repository model compiles it with the one matcher of
// name patterns (Q-STOR-9), which this package does not import.
type Matcher func(name string) bool

// Compiler compiles a folded section pattern, a name pattern or, with paths, a path pattern (Canon.Paths); its error names what is
// wrong with the pattern.
type Compiler func(pattern string, paths bool) (Matcher, error)

// section is a compiled section rule.
type section struct {
	pattern string
	effect  rc.Effect
	match   Matcher
}

// matches reports whether the section's pattern matches the name or its other spelling (other, "" for none).
func (sec *section) matches(name, other string) bool {
	return sec.match(name) || other != "" && sec.match(other)
}

// versionRule is one version rule of a package as the set holds it.
type versionRule struct {
	version string
	effect  rc.Effect
}

// pkgRules is what a rule set holds of one package name: its package rule and its version rules, sorted by version. A sorted slice and
// not a map (Q-CUR-207): the first version rule of a package would allocate a map's header and its first group of eight slots, about
// 300 bytes, where the slice holds the one rule in 32.
type pkgRules struct {
	effect rc.Effect // "" without a package rule
	// rng is the range of versions of the package's allow, nil without one (R-CUR-026): a pointer, so a package without a range pays
	// eight bytes for it.
	rng      *rc.Range
	versions []versionRule
	// allows is true when a version rule of the package allows: the package's decision then delivers (R-CUR-001).
	allows bool
	// versionAllows and versionBlocks count the version rules by effect (VersionRuleCounts).
	versionAllows, versionBlocks int32
}

// version is the effect of the package's rule of the version; ok is false without one.
func (p *pkgRules) version(v string) (rc.Effect, bool) {
	i, ok := slices.BinarySearchFunc(p.versions, v, func(r versionRule, v string) int { return strings.Compare(r.version, v) })
	if !ok {
		return "", false
	}
	return p.versions[i].effect, true
}

// Set is the compiled rule set of one remote repository and its mode, immutable once built (R-CUR-006): a map of names to the package
// rule and the version rules, and the section patterns compiled. Its memory is measured in R-CUR-006.
type Set struct {
	mode     rc.Mode
	revision int64
	canon    Canon
	// paths is Canon.Paths: the set decides a file's path (Set.Path).
	paths    bool
	pkgs     map[string]*pkgRules
	sections []section
	rules    int
	// allows and blocks count the package and version rules by effect; the sections are len(sections).
	allows, blocks int
	// nameBlocks counts the package and section rules that block: what protects a name from the upstream (HasBlock).
	nameBlocks int
}

// errPackageOnPaths is a package or version rule of a format without package names (R-CUR-001, Q-REPO-545): the store cannot have
// written it.
var errPackageOnPaths = errors.New("rules: a format without package names holds section rules alone")

// Compile builds the set of a repository in the mode from its rules. It returns nil, a set that delivers everything and costs nothing,
// for the mode allExceptBlocked without a rule (R-CUR-003). A section whose pattern does not compile, a range the store cannot have
// written (on another rule than a package's allow, in a format without an order, or with a bound the format does not rank), and a
// package or version rule of a format without package names (Canon.Paths) are an error, and the repository model then loads the
// repository disabled (fail closed).
func Compile(mode rc.Mode, revision int64, list []Rule, compile Compiler, canon Canon) (*Set, error) {
	if !mode.Valid() {
		mode = rc.AllExceptBlocked
	}
	if mode == rc.AllExceptBlocked && len(list) == 0 {
		return nil, nil
	}
	s := &Set{mode: mode, revision: revision, canon: canon, paths: canon.Paths, pkgs: map[string]*pkgRules{}, rules: len(list)}
	for _, r := range list {
		if r.Kind != rc.KindPackage && r.Range.Set() {
			return nil, errRangeOnRule
		}
		if canon.Paths && r.Kind != rc.KindSection {
			return nil, errPackageOnPaths
		}
		switch r.Kind {
		case rc.KindSection:
			m, err := compile(r.Pattern, canon.Paths)
			if err != nil {
				return nil, err
			}
			s.sections = append(s.sections, section{pattern: r.Pattern, effect: r.Effect, match: m})
			if r.Effect == rc.Block {
				s.nameBlocks++
			}
			continue
		case rc.KindPackage:
			p := s.pkg(canon.canonical(r.Name))
			p.effect = r.Effect
			if r.Effect == rc.Block {
				s.nameBlocks++
			}
			if r.Range.Set() {
				rng, err := canon.compileRange(r)
				if err != nil {
					return nil, err
				}
				p.rng = rng
			}
		case rc.KindVersion:
			p := s.pkg(canon.canonical(r.Name))
			p.versions = append(p.versions, versionRule{version: r.Version, effect: r.Effect})
			if r.Effect == rc.Allow {
				p.allows = true
				p.versionAllows++
			} else {
				p.versionBlocks++
			}
		default:
			continue
		}
		if r.Effect == rc.Allow {
			s.allows++
		} else {
			s.blocks++
		}
	}
	for _, p := range s.pkgs {
		if len(p.versions) > 1 {
			slices.SortFunc(p.versions, func(a, b versionRule) int { return strings.Compare(a.version, b.version) })
		}
		// The appends' spare capacity goes: the set lives until the repository's next change.
		p.versions = slices.Clip(p.versions)
	}
	return s, nil
}

func (s *Set) pkg(name string) *pkgRules {
	p := s.pkgs[name]
	if p == nil {
		p = &pkgRules{}
		s.pkgs[name] = p
	}
	return p
}

// Mode is the repository's delivery mode; allExceptBlocked for a nil set.
func (s *Set) Mode() rc.Mode {
	if s == nil {
		return rc.AllExceptBlocked
	}
	return s.mode
}

// Revision is the revision of the rule set (repositories.delivery_rules_revision), which the key and the validator of a filtered
// document carry (R-CUR-003); 0 for a nil set.
func (s *Set) Revision() int64 {
	if s == nil {
		return 0
	}
	return s.revision
}

// Len is the number of rules of the set.
func (s *Set) Len() int {
	if s == nil {
		return 0
	}
	return s.rules
}

// Restricts reports whether the set can refuse anything: false for a nil set.
func (s *Set) Restricts() bool { return s != nil }

// ByPath reports whether the set decides a file's path (Canon.Paths: a format without package names, R-CUR-001); false for a nil set.
func (s *Set) ByPath() bool { return s != nil && s.paths }

// Path is the decision of R-CUR-001 for a file of a format without package names: among the sections whose path pattern matches the
// canonical path a block wins, and without one the mode decides. A nil set delivers everything.
func (s *Set) Path(path string) rc.Decision {
	if s == nil {
		return rc.Delivered()
	}
	if d, ok := s.sectionDecision(path); ok {
		return d
	}
	return s.modeDecision()
}

// Fingerprint names the set in a rendition's key and validator (R-CUR-003): "" for a nil set, so that a document of a repository that
// delivers everything is keyed as before, and otherwise the mode and the revision.
func (s *Set) Fingerprint() string {
	if s == nil {
		return ""
	}
	return "d" + string(s.mode[0]) + strconv.FormatInt(s.revision, 10)
}

// Fold returns the name and the version in the forms the set compares: the format's normalized name and its version canon.
func (s *Set) Fold(name, version string) (string, string) {
	if s == nil {
		return name, version
	}
	return s.canon.name(name), s.canon.version(version)
}

// VersionRuleCounts is the number of the package's version rules that allow and that block: the package's switch asks whether they are
// kept when it is turned (R-CUR-024). Zero for a nil set.
func (s *Set) VersionRuleCounts(name string) (allow, block int) {
	if s == nil {
		return 0, 0
	}
	if p := s.pkgs[s.canon.name(name)]; p != nil {
		return int(p.versionAllows), int(p.versionBlocks)
	}
	return 0, 0
}

// VersionDecides reports whether the decision of the package depends on its version: a version rule of it, or a range of versions on
// its allow (R-CUR-026). A file whose version is not known is decided by the package alone only when it does not (R-DEB-036).
func (s *Set) VersionDecides(name string) bool {
	if s == nil {
		return false
	}
	p := s.pkgs[s.canon.name(name)]
	return p != nil && (len(p.versions) > 0 || p.rng != nil)
}

// DecideFile is the decision of a file of the repository (R-CUR-003 points 1 and 2) by its subject (servefacts.FileSubject). While the
// version is not known the file is decided by its package alone. final says that what the caller read is all it will read: unknown then
// reports a file no rule can be held against, which the caller refuses with [FileUnknown] (R-DEB-036): one of a package decided by its
// version, or one nothing names the package of while the mode delivers what no rule blocks. Where the mode delivers only what is allowed,
// such a file is not. version is the version decided, "" for the package's decision; a file of no package is decided by no rule.
//
// Of a file nothing names but its name (Subject.ByName) only the last caller decides: refused with the package its name says where the
// rules refuse that package whole, else unknown, whatever the mode (R-RPM-016).
func (s *Set) DecideFile(f servefacts.Subject, final bool) (version string, d rc.Decision, unknown bool) {
	if s != nil && f.ByName {
		d, unknown = s.byName(f.Package, final)
		return "", d, unknown
	}
	final = final && f.Read
	switch {
	case s == nil || f.Package == "" && (!f.Unnamed || !final):
		return "", rc.Delivered(), false
	case f.Package == "":
		d = s.modeDecision()
		return "", d, d.Delivered
	case !f.Known && final && s.VersionDecides(f.Package):
		return "", rc.Decision{}, true
	case !f.Known || f.Version == "":
		return "", s.Package(f.Package), false
	}
	return f.Version, s.Decide(f.Package, f.Version), false
}

// byName is DecideFile of a file nothing names but its name, which says the package pkg ("" for none).
func (s *Set) byName(pkg string, final bool) (d rc.Decision, unknown bool) {
	if !final {
		return rc.Delivered(), false
	}
	if pkg != "" {
		if d = s.Package(pkg); !d.Delivered {
			return d, false
		}
	}
	return rc.Decision{}, true
}

// Counts is the number of the set's package and version rules that allow and that block, and of its sections (R-CUR-025's summary).
func (s *Set) Counts() (allow, block, sections int) {
	if s == nil {
		return 0, 0, 0
	}
	return s.allows, s.blocks, len(s.sections)
}

// Decide is the decision of R-CUR-001 for one version of a package, steps 1 to 3: the narrowest kind that matches decides, a block
// wins at equal width, and without a matching rule the mode decides. A package's allow with a range delivers only the versions inside
// it (R-CUR-026). name and version are folded by the format's rules first.
func (s *Set) Decide(name, version string) rc.Decision {
	if s == nil {
		return rc.Delivered()
	}
	name, version = s.canon.name(name), s.canon.version(version)
	if p := s.pkgs[name]; p != nil && version != "" {
		if e, ok := p.version(version); ok {
			return decided(rc.KindVersion, SubjectOf(rc.KindVersion, "", name, version), e)
		}
	}
	return s.inherited(name, version)
}

// Inherited is what a version of the package inherits (R-CUR-024): the decision of R-CUR-001 without the version's own rule: the package
// level's, and outside the range of the package's allow not delivered (R-CUR-026). A version's switch writes a rule only where it
// departs from it, so a version outside the range, or a tag that is no version, is switched on by a version rule of its own (Q-CUR-223).
func (s *Set) Inherited(name, version string) rc.Decision {
	if s == nil {
		return rc.Delivered()
	}
	return s.inherited(s.canon.name(name), s.canon.version(version))
}

// inherited is Inherited of a folded name and version.
func (s *Set) inherited(name, version string) rc.Decision {
	if p := s.pkgs[name]; !s.inRange(p, version) {
		return outside(name, p.rng)
	}
	return s.level(name)
}

// Level is the decision of the package level (R-CUR-024): the package's rule, else the sections, else the mode. A version's own rule
// does not move it, unlike [Set.Package]; the package's switch shows it.
func (s *Set) Level(name string) rc.Decision {
	if s == nil {
		return rc.Delivered()
	}
	return s.level(s.canon.name(name))
}

// LevelInherited is what the package level inherits (R-CUR-024): the sections, else the mode, without the package's own rule.
func (s *Set) LevelInherited(name string) rc.Decision {
	if s == nil {
		return rc.Delivered()
	}
	if d, ok := s.sectionDecision(s.canon.name(name)); ok {
		return d
	}
	return s.modeDecision()
}

// ModeDecides reports whether the mode decides the package level (R-CUR-025): no package rule and no section matches the name, so a
// change of the mode changes what such a package delivers. True for a nil set.
func (s *Set) ModeDecides(name string) bool {
	if s == nil {
		return true
	}
	name = s.canon.name(name)
	if p := s.pkgs[name]; p != nil && p.effect != "" {
		return false
	}
	_, ok := s.sectionDecision(name)
	return !ok
}

// level is the package level of a folded name: a package's allow names its range (R-CUR-026).
func (s *Set) level(name string) rc.Decision {
	if p := s.pkgs[name]; p != nil && p.effect != "" {
		d := decided(rc.KindPackage, name, p.effect)
		if p.effect == rc.Allow {
			d.By.Range = p.rng
		}
		return d
	}
	if d, ok := s.sectionDecision(name); ok {
		return d
	}
	return s.modeDecision()
}

// Package is the package's decision of R-CUR-001, for a request that names no version (a package document, a version or tag list):
// delivered when the package level (a package rule, else the sections, else the mode) allows, or when a version rule of the package
// allows. A package that is not delivered is refused whole; a delivered one has its documents filtered to the delivered versions.
func (s *Set) Package(name string) rc.Decision {
	if s == nil {
		return rc.Delivered()
	}
	name = s.canon.name(name)
	level := s.level(name)
	p := s.pkgs[name]
	if level.Delivered || p == nil || !p.allows {
		return level
	}
	// Any allowing version rule makes the package delivered; the subject names the least of them (the versions are sorted), so the
	// answer does not depend on the order the rules were read in.
	best := ""
	for _, r := range p.versions {
		if r.effect == rc.Allow {
			best = r.version
			break
		}
	}
	return decided(rc.KindVersion, SubjectOf(rc.KindVersion, "", name, best), rc.Allow)
}

// sectionDecision is step 1 and 2 for the sections: among the sections whose pattern matches the name, a block wins; ok is false when
// none matches.
func (s *Set) sectionDecision(name string) (rc.Decision, bool) {
	var allow *section
	other := s.canon.other(name)
	for i := range s.sections {
		sec := &s.sections[i]
		if !sec.matches(name, other) {
			continue
		}
		if sec.effect == rc.Block {
			return decided(rc.KindSection, sec.pattern, rc.Block), true
		}
		if allow == nil {
			allow = sec
		}
	}
	if allow != nil {
		return decided(rc.KindSection, allow.pattern, rc.Allow), true
	}
	return rc.Decision{}, false
}

// modeDecision is step 3.
func (s *Set) modeDecision() rc.Decision {
	if s.mode == rc.OnlyAllowed {
		return rc.Decision{Reason: rc.ReasonNotAllowed, By: rc.DecidedBy{Mode: rc.OnlyAllowed}}
	}
	return rc.Delivered()
}

func decided(kind rc.RuleKind, subject string, e rc.Effect) rc.Decision {
	d := rc.Decision{Delivered: e == rc.Allow, By: rc.DecidedBy{Kind: kind, Subject: subject, Effect: e}}
	if !d.Delivered {
		d.Reason = rc.ReasonBlocked
	}
	return d
}

// Names lists the names of the package and version rules of the set that allow, sorted: what the mirror's names method takes in mode
// onlyAllowed, so an allow list is mirrored by naming it (R-CUR-017).
func (s *Set) Names() []string {
	if s == nil {
		return nil
	}
	var out []string
	for n, p := range s.pkgs {
		if p.effect == rc.Allow || p.allows {
			out = append(out, n)
		}
	}
	slices.Sort(out)
	return out
}

// BlockedNames lists the set's rules that block a name whole (R-CUR-001): the names of the packages whose package rule blocks and the
// patterns of the sections that block, each sorted and in the set's canonical forms; none for a nil set. A version rule blocks no name and
// is not listed. A listed package may still be delivered by a version rule that allows ([Set.Package]), and a listed section may cover a
// name a package's allow delivers: the caller that names them to a client decides with [Set.Package] and [Set.Names] (formats/vsx.md
// R-VSX-023, Q-ARCH-1464).
func (s *Set) BlockedNames() (packages, sections []string) {
	if s == nil {
		return nil, nil
	}
	for n, p := range s.pkgs {
		if p.effect == rc.Block {
			packages = append(packages, n)
		}
	}
	for _, sec := range s.sections {
		if sec.effect == rc.Block {
			sections = append(sections, sec.pattern)
		}
	}
	slices.Sort(packages)
	slices.Sort(sections)
	return packages, slices.Compact(sections)
}

// AllowedSections lists the patterns of the set's sections that allow, sorted and in the set's canonical forms; none for a nil set. It is
// what a remote's client setup reads of the folders the remote delivers ([formats.SetupRepo], formats/generic.md Q-GENERIC-41860).
func (s *Set) AllowedSections() []string {
	if s == nil {
		return nil
	}
	var out []string
	for _, sec := range s.sections {
		if sec.effect == rc.Allow {
			out = append(out, sec.pattern)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// HasBlock reports whether a package or section rule of the set blocks: whether the set can protect a name from the upstream at all
// (remote-curation.md Q-CUR-279); a version rule protects no name. False for a nil set.
func (s *Set) HasBlock() bool { return s != nil && s.nameBlocks > 0 }

// Blocks reports whether a package rule or a section rule with the effect block matches the term, folded by the format's name rule:
// the half of the search guard that also protects the stem of a blocked prefix (R-NUGET-016, `contoso.` of `contoso.*`).
func (s *Set) Blocks(term string) bool {
	if s == nil || term == "" {
		return false
	}
	t := s.canon.name(term)
	if p := s.pkgs[t]; p != nil && p.effect == rc.Block {
		return true
	}
	other := s.canon.other(t)
	for _, sec := range s.sections {
		if sec.effect == rc.Block && sec.matches(t, other) {
			return true
		}
	}
	return false
}

// KeepsAway reports whether a free-text search term must not be sent to the upstream (R-CUR-002 "The search guard", R-NUGET-016): a
// section or package rule with the effect block matches it, or, in mode onlyAllowed, no allowing section pattern or package name
// covers it. term is folded by the format's name rule.
func (s *Set) KeepsAway(term string) bool {
	if s == nil || term == "" {
		return false
	}
	t := s.canon.name(term)
	if s.Blocks(t) {
		return true
	}
	covered := false
	other := s.canon.other(t)
	for _, sec := range s.sections {
		if sec.matches(t, other) {
			covered = true
		}
	}
	if s.mode != rc.OnlyAllowed {
		return false
	}
	if p := s.pkgs[t]; p != nil && (p.effect == rc.Allow || p.allows) {
		return false
	}
	return !covered
}

// AllowedBelow is what the rules that allow say of the packages whose names start with prefix, which ends in "/": the names a package rule, a
// version rule or a section without a wildcard gives, sorted, and whether a section's pattern can allow others, read generously by what
// stands before its first wildcard. A format whose upstream is asked for a package by another name than the rules' (Ansible's role,
// formats/ansible.md R-ANS-020) learns from it which it may ask for in mode onlyAllowed. It walks the rules: one call per request.
func (s *Set) AllowedBelow(prefix string) (names []string, others bool) {
	if s == nil {
		return nil, false
	}
	for _, sec := range s.sections {
		if sec.effect != rc.Allow {
			continue
		}
		wild := strings.IndexAny(sec.pattern, `*?\`)
		switch {
		case wild < 0:
			if strings.HasPrefix(sec.pattern, prefix) {
				names = append(names, sec.pattern)
			}
		case strings.HasPrefix(sec.pattern[:wild], prefix) || strings.HasPrefix(prefix, sec.pattern[:wild]):
			others = others || strings.Contains(sec.pattern, "/") || strings.Contains(sec.pattern, "**")
		}
	}
	for name, p := range s.pkgs {
		if (p.effect == rc.Allow || p.allows) && strings.HasPrefix(name, prefix) {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return slices.Compact(names), others
}
