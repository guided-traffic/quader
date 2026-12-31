package authz

import (
	"context"

	"github.com/guided-traffic/quader/internal/qname"

	"github.com/guided-traffic/quader/internal/repository"
)

// The read scope of a repository for a listing that aggregates versions across
// repositories (R-API-029, R-EP-014). A listing that counts versions must filter the
// rows before it counts, in the query that counts them, so the decision point tells
// the query which repositories need no per-row decision at all and decides the rows
// of the others one by one.

// ReadShape is how a subject's read of the packages of one repository is decided.
type ReadShape int

const (
	// ReadNone: no package of the repository can be read. A repository the index
	// does not know, a virtual repository (it holds no package rows; its content
	// is decided on its members), one the subject has no read grant on, and one read
	// through an endpoint with exposure rules that has no enabled rule for it.
	ReadNone ReadShape = iota
	// ReadAll: every package and every version of the repository can be read. The
	// subject holds an unrestricted read grant or content:bypass, the token scope
	// does not narrow it and the endpoint exposes everything.
	ReadAll
	// ReadRows: the decision depends on the package, the version, or both: a grant
	// narrowed by package or path patterns, a token scope that lists elements, or an
	// endpoint with exposure rules. [ReadScoper.MayReadOn] decides each row.
	ReadRows
)

// String names the shape for logs and test failures.
func (s ReadShape) String() string {
	switch s {
	case ReadAll:
		return "all"
	case ReadRows:
		return "rows"
	}
	return "none"
}

// ReadScoper is the form of the decision point a listing of packages uses. The
// engine implements it next to [Decider]; it is a separate interface so that a
// decider that cannot answer it (a test double) need not.
type ReadScoper interface {
	// ReadScopeOn classifies repository keys for a subject on the request's index
	// and returns the scope that decides single rows. addressed is the repository the
	// client named when the keys are members a virtual repository resolves through: every
	// row is then decided as a read through it (Coordinate.Addressed), so the exposure of
	// the addressed repository and the lift of a token scope that names it apply
	// (R-AUTHZ-009 rule 2, Q-EP-11, Q-AUTHZ-163, Q-AUTHZ-168), and a key the addressed
	// repository does not reach, or reaches first through a nested virtual repository whose
	// gate refuses the subject (Q-AUTHZ-25210), is ReadNone. "" decides each repository on its own, as a
	// listing across repositories does. An error is a refusal to decide (503, 412).
	ReadScopeOn(ctx context.Context, idx *Index, sub Subject, addressed qname.Repo, keys []qname.Repo) (ReadScope, error)
}

// ReadScope answers the two questions of a listing for one subject and one index.
type ReadScope interface {
	// Shape is the classification of a repository key; a key that was not asked
	// for is ReadNone.
	Shape(key qname.Repo) ReadShape
	// MayRead decides the read of one version of one package of a repository: the
	// decision of [Decider.DecideOn] for a read, without the audit event and the
	// denial counters, because the caller asked about rows it lists and no client
	// requested a refused resource. version may be empty for a package-level
	// question. A package and each of its versions are decided on the package
	// document's path (Q-AUTHZ-250, Q-AUTHZ-255); only an endpoint's exposure rules
	// tell one version from another.
	MayRead(repo qname.Repo, pkg, version string) bool
	// MayReadWiki decides the read of the wiki of one package (and version) of a repository, the question form of
	// [Decider.WikiReadableOn] for the rows of a management answer that carries a wiki member (R-AUTHZ-034, R-API-058).
	// It never allows what MayRead refuses: a caller who reads the wiki reads the artifacts.
	MayReadWiki(repo qname.Repo, pkg, version string) bool
}

// PathReader is the optional property of a [ReadScope] that decides the read of one file of a version by its canonical path: the
// decision of [Decider.DecideOn] for a read of that path, without the audit event and the denial counters. A management answer that
// carries what a format read from a file's content asks it (an OCI image's configuration from its config blob, formats/oci.md
// R-OCI-040), so that the answer shows that content to a caller the protocol serves the file to, and to no other. A scope that does not
// implement it answers no.
type PathReader interface {
	MayReadPath(repo qname.Repo, pkg, version, path string) bool
}

// VersionIndependent is the optional property of a [ReadScope] that a listing of findings uses to decide a package once and not
// once per version (H-488, V-7b of R-VULN-028): when it reports true, MayRead(repo, pkg, v) gives the same answer for every
// version v of the package, so MayRead(repo, pkg, "") stands for all of them. A scope that does not implement it, or reports
// false, is decided one version at a time. It is true when no input of the decision looks at the version: the endpoint exposes
// everything (an exposure rule reads versions, R-EP-018). A grant, a token scope and a CI contribution decide a version on its
// package's path (Q-AUTHZ-255).
type VersionIndependent interface {
	VersionIndependent() bool
}

var (
	_ ReadScoper         = (*Engine)(nil)
	_ VersionIndependent = (*readScope)(nil)
	_ PathReader         = (*readScope)(nil)
)

type readScope struct {
	e   *Engine
	idx *Index
	sub Subject
	// addressed is the repository the client named, "" for a listing that decides
	// each repository on its own.
	addressed qname.Repo
	shapes    map[qname.Repo]ReadShape
	// st is what the decision derives from the subject, once for the scope: a listing decides up to hundreds of thousands
	// of rows (the findings of R-VULN-019), and deriving the principal set and the capabilities for each would cost more
	// than the decision. It is immutable, so concurrent MayRead calls share it. Nil when the scope reads nothing.
	st *evalState
	// read is the action list of every decision of the scope; evaluate only reads it.
	read []Action
	// versionFree is [VersionIndependent]: the endpoint's ceiling admits every coordinate.
	versionFree bool
}

// VersionIndependent implements [VersionIndependent].
func (s *readScope) VersionIndependent() bool { return s.versionFree }

func (s *readScope) Shape(key qname.Repo) ReadShape { return s.shapes[key] }

func (s *readScope) MayRead(repo qname.Repo, pkg, version string) bool {
	if !s.idx.addressedReaches(s.addressed, repo) {
		return false
	}
	// A row stands for the package's document: it is decided on that document's path, so a path pattern hides from a
	// listing what it hides from the protocol (Q-AUTHZ-250), and a version as its package (Q-AUTHZ-255).
	c := Coordinate{Repository: repo, Package: pkg, Version: version, Kind: KindMetadata, Actions: s.read, Addressed: s.addressed}
	return s.e.evaluateWith(s.idx, s.sub, s.st, s.e.atPackage(s.idx, c)).Outcome == Allow
}

// MayReadPath implements [PathReader]: the read of the artifact at the path, decided as the protocol decides it.
func (s *readScope) MayReadPath(repo qname.Repo, pkg, version, path string) bool {
	if path == "" || !s.idx.addressedReaches(s.addressed, repo) {
		return false
	}
	c := Coordinate{Repository: repo, Package: pkg, Version: version, Kind: KindArtifact, Path: path, Actions: s.read, Addressed: s.addressed}
	return s.e.evaluateWith(s.idx, s.sub, s.st, c).Outcome == Allow
}

// MayReadWiki implements [ReadScope]: MayRead on the coordinate with the part wiki.
func (s *readScope) MayReadWiki(repo qname.Repo, pkg, version string) bool {
	if !s.idx.addressedReaches(s.addressed, repo) {
		return false
	}
	c := Coordinate{Repository: repo, Package: pkg, Version: version, Kind: KindMetadata, Actions: s.read, Addressed: s.addressed, Part: PartWiki}
	return s.e.evaluateWith(s.idx, s.sub, s.st, s.e.atPackage(s.idx, c)).Outcome == Allow
}

// ReadScopeOn implements [ReadScoper].
func (e *Engine) ReadScopeOn(_ context.Context, idx *Index, sub Subject, addressed qname.Repo, keys []qname.Repo) (ReadScope, error) {
	allEndpoint := e.exposesEverything(sub.Endpoint)
	rs := &readScope{
		e: e, idx: idx, sub: sub, addressed: addressed, shapes: make(map[qname.Repo]ReadShape, len(keys)), read: []Action{Read},
		versionFree: allEndpoint,
	}
	st := e.newEvalState(idx, sub)
	rs.st = st
	for _, k := range keys {
		if !idx.addressedReaches(addressed, k) || (!addressed.IsZero() && !idx.distributes(sub.Bastion, addressed)) {
			// Through a Bastion the addressed repository must be distributed as well (R-AUTHZ-043): none of its members reads then.
			rs.shapes[k] = ReadNone
			continue
		}
		if rs.nestedGateShut(k) {
			// MayRead refuses every row at the gate (R-AUTHZ-009 rule 2).
			rs.shapes[k] = ReadNone
			continue
		}
		if !fixedSubject(sub) && !e.exposesSome(idx, sub.Endpoint, addressed, k) {
			// The ceiling refuses every row (R-EP-012); a fixed rule is decided before it.
			rs.shapes[k] = ReadNone
			continue
		}
		rs.shapes[k] = e.readShape(st, sub, idx.repo(k), allEndpoint)
	}
	return rs, nil
}

// nestedGateShut reports whether the gate of a nested virtual repository between the addressed one and the key refuses every row of the
// key, asked with the kind MayRead asks (Engine.nestedGateShut). A subject that a fixed rule decides meets no gate.
func (s *readScope) nestedGateShut(key qname.Repo) bool {
	if fixedSubject(s.sub) {
		return false
	}
	_, shut := s.e.nestedGateShut(s.idx, s.st, s.addressed, key, KindMetadata)
	return shut
}

// addressedReaches reports whether a read of the repository key may be decided as a
// read through the addressed repository: no addressed repository, the repository
// itself, or a virtual repository that resolves through the key (Index.reaches). Any
// other pair is no read the client asked for, so a listing gets nothing of it
// (Q-AUTHZ-168).
func (idx *Index) addressedReaches(addressed, key qname.Repo) bool {
	if addressed.IsZero() || addressed == key {
		return true
	}
	v := idx.repo(addressed)
	return v != nil && v.Class == repository.Virtual && idx.reaches(v, key)
}

// exposesEverything reports whether the ceiling of the endpoint admits every
// coordinate: no ceiling at all, no endpoint, or an endpoint in mode all. A ceiling
// of another kind is not known to be so and is treated as narrowing.
func (e *Engine) exposesEverything(endpoint string) bool {
	switch c := e.o.Ceiling.(type) {
	case nil:
		return true
	case NoCeiling:
		return true
	case *ExposureCeiling:
		return endpoint == "" || c.Mode(endpoint) == ExposureModeAll
	}
	return false
}

// exposesSome reports whether the ceiling of the endpoint may admit a read of the key through the addressed repository, the key itself for
// none: false on an endpoint with exposure rules where no enabled rule is on the addressed repository. A ceiling of another kind may.
func (e *Engine) exposesSome(idx *Index, endpoint string, addressed, key qname.Repo) bool {
	ec, ok := e.o.Ceiling.(*ExposureCeiling)
	if !ok || endpoint == "" || ec.Mode(endpoint) == ExposureModeAll {
		return true
	}
	if addressed.IsZero() {
		addressed = key
	}
	return ec.ruleOn(idx, endpoint, idx.repo(addressed))
}

// HolderTeller is the optional property of a [Decider] that says whether a document that names the repository holding a file, and that
// cannot be worded otherwise because Quader signed it, may answer a read through another repository (signatures.md R-SIG-054). A decider
// that does not implement it tells no holder.
type HolderTeller interface {
	// TellsHolder reports whether an answer to the subject's read of addressed may name holder: always where [Subject.Shown] names it, and
	// on an endpoint with exposure rules where an enabled rule of the endpoint is on holder too, which the endpoint then shows by its name
	// (R-EP-018).
	TellsHolder(idx *Index, sub Subject, addressed, holder qname.Repo) bool
}

var _ HolderTeller = (*Engine)(nil)

// TellsHolder implements [HolderTeller]. A decision point without the exposure rules of the subject's endpoint tells no holder (fail closed).
func (e *Engine) TellsHolder(idx *Index, sub Subject, addressed, holder qname.Repo) bool {
	if sub.Shown(addressed, holder) == holder {
		return true
	}
	ec, ok := e.o.Ceiling.(*ExposureCeiling)
	return ok && ec.ruleOn(idx, sub.Endpoint, idx.repo(holder))
}

// readShape is the classification of one repository. It follows evaluate for a
// package-level read: the grants of the subject's principal set, its project role,
// content:bypass, the token scope and the ceiling. It never answers ReadAll where evaluate would
// refuse some row, and never ReadNone where it would allow one. The gates of the nested virtual repositories a listing reaches the
// repository through, and an endpoint without a rule for it, are no part of the repository: ReadScopeOn states them before it asks.
func (e *Engine) readShape(st *evalState, sub Subject, r *repoInfo, allEndpoint bool) ReadShape {
	return e.readShapeOf(st, sub, r, allEndpoint, PartArtifacts)
}

// fixedShape is the shape of a subject that a fixed rule decides, false for every other: the link subject reads one file of one
// repository (link.go), some rows of that repository and nothing elsewhere; the certificate subject every package of a repository it
// may read, or none (certificate.go).
func fixedShape(sub Subject, r *repoInfo, allEndpoint bool, part Part) (ReadShape, bool) {
	switch {
	case isLink(sub):
		if part == PartArtifacts && sub.Link != nil && sub.Link.Repo == r.Name && r.Class == repository.Local {
			return ReadRows, true
		}
		return ReadNone, true
	case !isCertificate(sub):
		return ReadNone, false
	case !certificateReads(r, Read, part):
		return ReadNone, true
	case allEndpoint:
		return ReadAll, true
	}
	return ReadRows, true
}

// readShapeOf is readShape for a part of the repository (R-AUTHZ-034): the artifacts, or the wiki, whose level may differ from
// theirs. A grant, a role, the repository's account and content:bypass read both parts alike; only the level that reads is the
// part's own (leveledBy), so the wiki's shape is ReadAll exactly where every package's wiki read is allowed.
func (e *Engine) readShapeOf(st *evalState, sub Subject, r *repoInfo, allEndpoint bool, part Part) ReadShape {
	if r == nil || r.Class == repository.Virtual || !r.distributedThrough(sub.Bastion) {
		// A repository the subject's Bastion does not distribute reads nothing through it (R-AUTHZ-043).
		return ReadNone
	}
	if shape, fixed := fixedShape(sub, r, allEndpoint, part); fixed {
		return shape
	}
	scoped := sub.Scope != nil && !sub.Scope.Inherit
	level := r.artifacts
	if part == PartWiki {
		level = r.wiki
	}
	// A level reads every package of the repository (R-AUTHZ-035 rule 4, rule 7): public for every subject and without a scope,
	// internal for an internal subject within a scope that does not narrow.
	levelAll, levelAny := false, false
	switch {
	case level == LevelPublic:
		levelAll, levelAny = true, true
	case level == LevelInternal && sub.Internal():
		levelAll, levelAny = !scoped, true
	}
	// On an unlisted repository a level reads files by their paths and no listing or package row (unlistedReads, R-GENERIC-018): it
	// reads something, never every row.
	levelAll = levelAll && !r.unlisted
	if levelAll && allEndpoint {
		return ReadAll
	}
	if st.bypass || st.metadata {
		// content:metadata-read (Q-AUTHZ-172) lists every package like content:bypass;
		// a row it may not read (a token scope, an exposure rule) is decided by MayRead
		// as a metadata read, which never admits an artifact.
		return rowsUnless(allEndpoint && !scoped)
	}
	unrestricted, any := false, false
	if st.isCI {
		any, unrestricted = e.ciReadShape(st.ci, st.idx, r)
	}
	for _, p := range st.pset {
		if st.isCI {
			break // a CI subject's grants are its contributions (R-AUTHZ-014)
		}
		for _, g := range st.idx.grantsFor(r.ID, p) {
			if !g.actions.Has(Read) {
				continue
			}
			any = true
			if g.res.unrestrictedPackages() {
				unrestricted = true
			}
		}
	}
	if !st.isCI && roleActions(st.roleIn(r.proj), r).Has(Read) {
		// A project role reads every package of every repository of its project (R-AUTHZ-026).
		any, unrestricted = true, true
	}
	if g, ok := st.idx.accountGrantOf(st.sub, r.ID); ok && g.actions.Has(Read) {
		// A repository's service account reads every package of its repository (R-AUTHZ-039).
		any, unrestricted = true, true
	}
	any = any || levelAny
	switch {
	case !any:
		return ReadNone
	case unrestricted && allEndpoint && !scoped:
		return ReadAll
	}
	return ReadRows
}

func rowsUnless(all bool) ReadShape {
	if all {
		return ReadAll
	}
	return ReadRows
}

// unrestrictedPackages reports whether a grant's resource set admits every package
// of the repository: no package pattern and no path pattern at all. A row is decided
// on the path of its package document (atPackage), which a path include or exclude
// may leave out (Q-AUTHZ-250).
func (r resourceSet) unrestrictedPackages() bool {
	return len(r.packages.include) == 0 && len(r.packages.exclude) == 0 && len(r.paths.include) == 0 && len(r.paths.exclude) == 0
}
