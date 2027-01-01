package formathost

import (
	"cmp"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"hash"
	"net/http"
	"net/url"
	"slices"
	"sync"

	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/rowfilter"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/bastionmain"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/limits"
	"github.com/guided-traffic/quader/internal/packages"
	"github.com/guided-traffic/quader/internal/proxy"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/virtual"
)

// The bridge from the virtual engine (internal/virtual) to the Resolver a format meets
// (formats.Resolver, C-5). The engine knows no format and no request: this file turns a
// formats.Request into the caller and the descriptor it takes, the format's VirtualAdapter into
// its Merger, and the Host's item store and remote fetcher into its tiers.

// VirtualEngine is the part of *virtual.Resolver the bridge uses.
type VirtualEngine interface {
	Plan(ctx context.Context, c virtual.Caller, v repository.Repository, d virtual.Descriptor) (*virtual.Plan, error)
	Artifact(ctx context.Context, c virtual.Caller, p *virtual.Plan, t virtual.Tiers, w http.ResponseWriter) error
	Stored(ctx context.Context, p *virtual.Plan, t virtual.Tiers) (virtual.Hit, bool, error)
	Metadata(ctx context.Context, c virtual.Caller, p *virtual.Plan, m virtual.Merger) (*virtual.Merged, error)
	DeployTarget(v repository.Repository) (repository.Repository, error)
	RemoteRefused(ctx context.Context, remote repository.Repository, name string) (bool, error)
	ShadowCheck(ctx context.Context, c virtual.Caller, local repository.Repository, name, docPath string, origin repository.NameOrigin) (virtual.ShadowOutcome, error)
	KeepsAway(ctx context.Context, v *repository.Repository, member repository.Repository, term string) (bool, error)
	Resolved(repo qname.Repo, source string)
}

var _ VirtualEngine = (*virtual.Resolver)(nil)

// ReadSetKeyInfo is the purpose under which the key ring derives the key of a read set's fingerprint and of a format's sealed marks
// (KeyRing.Derive, R-ARCH-021).
const ReadSetKeyInfo = "quader read set v1"

// ReadSetKeySize is the size of that key.
const ReadSetKeySize = 32

// ReadSetKeys are the keys a read set's fingerprint is made with: secrets.DerivedKeys of the ring under ReadSetKeyInfo. The active one is
// used alone, since nothing made with it is stored.
type ReadSetKeys interface {
	Active() (id string, key []byte)
}

// NewResolver builds the Resolver a Host hands to formats over the virtual engine. scoper is the
// decision point as the unaudited read scope of a listing; nil makes ReadScope refuse. find
// finds a registered format; nil is formats.Lookup. readSets are the keys of the read sets'
// fingerprints; with nil no caller has a read set, so no filtered document is kept.
func NewResolver(engine VirtualEngine, scoper authz.ReadScoper, find func(id string) (formats.Format, bool), readSets ReadSetKeys) (formats.Resolver, error) {
	if engine == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "formathost: no virtual engine")
	}
	if find == nil {
		find = formats.Lookup
	}
	r := &resolver{e: engine, scoper: scoper, find: find, caps: formats.RemoteCapabilities}
	if readSets != nil {
		if _, key := readSets.Active(); len(key) > 0 {
			r.readSetMAC = func() hash.Hash { return hmac.New(sha256.New, key) }
		}
	}
	return r, nil
}

type resolver struct {
	e      VirtualEngine
	scoper authz.ReadScoper
	find   func(id string) (formats.Format, bool)
	// caps are the remote capabilities a format registered (formats.RemoteCapabilities).
	caps func(formats.ID) formats.RemoteCaps
	// readSetMAC begins an HMAC of a read set's fingerprint or a seal under the key it closes over; nil hands out no read set and seals
	// nothing.
	readSetMAC func() hash.Hash
}

var _ formats.Resolver = (*resolver)(nil)

// adapter returns the format of the request's repository and its virtual adapter.
func (r *resolver) adapter(rq *formats.Request) (formats.Format, formats.VirtualAdapter, error) {
	f, ok := r.find(rq.Repo.Format)
	if !ok || f.Virtual() == nil {
		return nil, nil, errs.E(errs.Internal, errs.CodeInternal, "The format of the repository has no virtual adapter.")
	}
	return f, f.Virtual(), nil
}

// format returns the format of the request's repository: the walk of an artifact's tiers needs no virtual adapter, which only a
// merge of documents does, so a format whose virtual repository serves stored files alone (one whose protocol is /files/) walks
// them without one.
func (r *resolver) format(rq *formats.Request) (formats.Format, error) {
	f, ok := r.find(rq.Repo.Format)
	if !ok {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "The format of the repository is not registered.")
	}
	return f, nil
}

func callerOf(rq *formats.Request) virtual.Caller {
	return virtual.Caller{Subject: rq.Subject, Index: rq.Index}
}

func (r *resolver) descriptorOf(rq *formats.Request, p formats.Path, info formats.PathInfo, variant string) virtual.Descriptor {
	d := virtual.Descriptor{
		Format: rq.Repo.Format, Path: p.Path, Kind: info.Kind.RequestKind(),
		Package: info.Package, Version: info.Version, RoutingName: info.RoutingName, Variant: variant,
		NameFiltered: info.NameFiltered,
	}
	return MemberDescriptors(r.find, *rq.Repo, p, d)
}

// MemberDescriptors completes the descriptor of a request to a virtual repository whose format's protocol is /files/, which takes
// members of every format (repositories-and-proxy.md Q-REPO-543), with the descriptor each member's format gives the path: each
// member is routed, decided and served as its own format decides a read of the path (formats/generic.md R-GENERIC-027). A member of
// a format whose protocol is another gives its stored files only (StoredOnly, Q-GENERIC-29). Any other request's descriptor is d.
// find is nil for formats.Lookup.
func MemberDescriptors(find func(id string) (formats.Format, bool), v repository.Repository, p formats.Path, d virtual.Descriptor) virtual.Descriptor {
	if find == nil {
		find = formats.Lookup
	}
	if f, ok := find(v.Format); !ok || v.Class != repository.Virtual || !repository.AnyFormatMembers(f.Descriptor().Facts) {
		return d
	}
	return virtual.ForMembers(d, v, func(format string) (virtual.Descriptor, bool) {
		f, ok := find(format)
		if !ok {
			return virtual.Descriptor{}, false
		}
		info := f.Classify(p)
		return virtual.Descriptor{
			Format: format, Path: p.Path, Kind: info.Kind.RequestKind(), Package: info.Package, Version: info.Version,
			RoutingName: info.RoutingName, Variant: d.Variant, StoredOnly: !repository.AnyFormatMembers(f.Descriptor().Facts),
		}, true
	})
}

func memberRef(m virtual.Member) formats.RepoRef {
	return formats.RepoRef{ID: m.ID, Name: m.Repo.Name, Class: m.Repo.Class, Format: formats.ID(m.Repo.Format)}
}

// Artifact implements [formats.Resolver].
func (r *resolver) Artifact(ctx context.Context, rq *formats.Request, p formats.Path, info formats.PathInfo, w http.ResponseWriter) error {
	f, err := r.format(rq)
	if err != nil {
		return err
	}
	if err := stateOf(rq).handsOut(rq.Repo.Name, p.Path, f.Classify); err != nil {
		return err
	}
	c := callerOf(rq)
	plan, err := r.e.Plan(ctx, c, *rq.Repo, r.descriptorOf(rq, p, info, ""))
	if err != nil {
		return err
	}
	return r.e.Artifact(ctx, c, plan, tiers{rq: rq, p: p, f: f, find: r.find}, w)
}

// Check implements [formats.Resolver]: the engine's walk of the stored tiers, whose first hit is checked as its download would be and not
// served (Q-SIG-241).
func (r *resolver) Check(ctx context.Context, rq *formats.Request, p formats.Path, info formats.PathInfo) error {
	f, err := r.format(rq)
	if err != nil {
		return err
	}
	c := callerOf(rq)
	plan, err := r.e.Plan(ctx, c, *rq.Repo, r.descriptorOf(rq, p, info, ""))
	if err != nil {
		return err
	}
	hit, ok, err := r.e.Stored(ctx, plan, tiers{rq: rq, p: p, f: f, find: r.find, check: true})
	if err != nil || !ok {
		return err
	}
	return hit(nil)
}

// Metadata implements [formats.Resolver].
func (r *resolver) Metadata(ctx context.Context, rq *formats.Request, p formats.Path, info formats.PathInfo, variant string) (*formats.Merged, error) {
	f, a, err := r.adapter(rq)
	if err != nil {
		return nil, err
	}
	c := callerOf(rq)
	plan, err := r.e.Plan(ctx, c, *rq.Repo, r.descriptorOf(rq, p, info, variant))
	if err != nil {
		return nil, err
	}
	caps := r.caps(f.Descriptor().ID)
	m, err := r.e.Metadata(ctx, c, plan, merger{rq: rq, p: p, f: f, a: a, fill: caps.Fill, lead: caps.FillLead})
	if err != nil {
		return nil, err
	}
	return &formats.Merged{Bytes: m.Bytes, MergeFingerprint: m.MergeFingerprint, Partial: m.Partial, CacheStatus: m.CacheStatus}, nil
}

// Plan implements [formats.Resolver]: the engine's plan, without the engine's types.
func (r *resolver) Plan(ctx context.Context, rq *formats.Request, p formats.Path, info formats.PathInfo) (*formats.VirtualPlan, error) {
	if rq.Repo.Class == repository.Remote {
		return r.planRemote(ctx, rq, cmp.Or(info.Package, info.RoutingName))
	}
	plan, err := r.e.Plan(ctx, callerOf(rq), *rq.Repo, r.descriptorOf(rq, p, info, ""))
	if err != nil {
		return nil, err
	}
	out := &formats.VirtualPlan{Admitted: plan.Admitted, Members: make([]formats.PlannedMember, 0, len(plan.Members)), NotFound: plan.NotFoundMessage()}
	for _, m := range plan.Members {
		tier := formats.TierRemote
		if m.Local() {
			tier = formats.TierLocal
		}
		out.Members = append(out.Members, formats.PlannedMember{Member: memberRef(m), Tier: tier, Position: m.Position, MayFill: m.MayFill})
	}
	return out, nil
}

// planRemote is the plan of a remote repository: itself, and no repository for a name a global claim covers. A request made for a member asks
// no claim: only the resolution of its virtual repository knows its pin rules (R-REPO-023).
func (r *resolver) planRemote(ctx context.Context, rq *formats.Request, name string) (*formats.VirtualPlan, error) {
	out := &formats.VirtualPlan{Admitted: true}
	if name != "" && rq.Addressed() == rq.Repo.Name {
		if refused, err := r.e.RemoteRefused(ctx, *rq.Repo, name); err != nil || refused {
			return out, err
		}
	}
	out.Members = []formats.PlannedMember{{Member: rq.RepoRef(), Tier: formats.TierRemote}}
	return out, nil
}

// KeepsAway implements [formats.Resolver]. The member is looked up among the members of the
// request's virtual repository, or is the request's own repository; a repository the request has
// nothing to do with is refused, so a format cannot probe the claims of another one.
func (r *resolver) KeepsAway(ctx context.Context, rq *formats.Request, member formats.RepoRef, term string) (bool, error) {
	var via *repository.Repository
	target := *rq.Repo
	if rq.Repo.Class == repository.Virtual {
		via = rq.Repo
		found := false
		for _, m := range rq.Repo.Members() {
			if m.Name == member.Name {
				target, found = m, true
				break
			}
		}
		if !found {
			return false, errs.E(errs.Internal, errs.CodeInternal, "The repository is not a member of the request's virtual repository.")
		}
	} else if member.Name != rq.Repo.Name {
		return false, errs.E(errs.Internal, errs.CodeInternal, "The repository is not the request's repository.")
	}
	return r.e.KeepsAway(ctx, via, target, term)
}

// ReadScope implements [formats.Resolver]: the decision point's unaudited read scope, with every
// row decided as a read through the repository the client addressed (rq.Addressed()). A virtual
// repository's search reads its members' rows under the virtual repository's exposure and the
// lift of a token scope that names it, as its documents do (Q-EP-11, Q-AUTHZ-163, Q-AUTHZ-168).
func (r *resolver) ReadScope(ctx context.Context, rq *formats.Request, repos []qname.Repo) (formats.ReadScope, error) {
	if r.scoper == nil {
		return nil, errNoResolver()
	}
	rs, err := r.scoper.ReadScopeOn(ctx, rq.Index, rq.Subject, rq.Addressed(), repos)
	if err != nil {
		return nil, err
	}
	return readScope{rs: rs, ctx: ctx, notes: bastionmain.NotesPackages(ctx), mac: r.readSetMAC, names: func(repo qname.Repo) (string, catalog.Names, bool) {
		return r.namesOf(rq, repo)
	}}, nil
}

// namesOf is the format of the request's repository or of a member of it with its name rule, nil for a format without one; ok is false
// for any other repository.
func (r *resolver) namesOf(rq *formats.Request, repo qname.Repo) (format string, names catalog.Names, ok bool) {
	if rq.Repo.Name == repo {
		format = rq.Repo.Format
	} else if i := slices.IndexFunc(rq.Repo.Members(), func(m repository.Repository) bool { return m.Name == repo }); i >= 0 {
		format = rq.Repo.Members()[i].Format
	}
	f, ok := r.find(format)
	if !ok {
		return "", nil, false
	}
	return format, f.Descriptor().Names, true
}

// readScope converts the decision point's shapes to the contract's. On a recognized Bastion request (notes) each MayRead row is
// noted in the record of the request's context as a decision of the response's package (R-BAS-081); an ordinary listing pays
// nothing per row.
type readScope struct {
	rs    authz.ReadScope
	ctx   context.Context
	notes bool
	// mac makes the read sets' fingerprints and seals (resolver.readSetMAC); a format holds the read set, so nothing in it is the key's bytes,
	// which a print of the value would show. names finds a repository's format and its name rule (resolver.namesOf).
	mac   func() hash.Hash
	names func(repo qname.Repo) (string, catalog.Names, bool)
}

func (s readScope) Shape(repo qname.Repo) formats.ReadShape {
	switch s.rs.Shape(repo) {
	case authz.ReadAll:
		return formats.ReadAll
	case authz.ReadRows:
		return formats.ReadRows
	}
	return formats.ReadNone
}

// CompileRows implements [formats.ReadScope]: the decision point's compiled row decision (authz.RowCompiler, Q-API-489).
func (s readScope) CompileRows(repo qname.Repo) (rowfilter.Repo, bool) {
	if rc, ok := s.rs.(authz.RowCompiler); ok {
		return rc.CompileRows(repo)
	}
	return rowfilter.Repo{}, false
}

func (s readScope) MayRead(repo qname.Repo, pkg, version string) bool {
	return s.note(pkg, s.rs.MayRead(repo, pkg, version))
}

// note records a row's decision on a recognized Bastion request and returns it.
func (s readScope) note(pkg string, ok bool) bool {
	if s.notes {
		bastionmain.NotePackage(s.ctx, pkg)
		if !ok {
			bastionmain.NoteUnknown(s.ctx) // a row hidden from the caller: a 404 of the request is never absent (R-BAS-013)
		}
	}
	return ok
}

// ReadSet implements [formats.ReadScope]: the compiled row decision as a value (Q-ARCH-80570). It is the one place that makes a fingerprint,
// and makes none without a key.
func (s readScope) ReadSet(repo qname.Repo) (formats.ReadSet, bool) {
	if s.mac == nil {
		return nil, false
	}
	filter, ok := s.CompileRows(repo)
	if !ok {
		return nil, false
	}
	format, names, ok := s.names(repo)
	if !ok {
		return nil, false
	}
	return readSet{scope: s, repo: repo, format: format, filter: filter, names: names, evaluator: sync.OnceValue(filter.Evaluator)}, true
}

// Seal implements [formats.ReadScope]: an HMAC over the text under the key of the read sets' fingerprints, whose input begins with a prefix of
// its own, so neither is ever the other (Q-ARCH-88660).
func (s readScope) Seal(text string) (string, bool) {
	if s.mac == nil {
		return "", false
	}
	m := s.mac()
	m.Write([]byte("read marks 1\x00" + text))
	return hex.EncodeToString(m.Sum(nil)), true
}

// readSet is a caller's read of one repository: what it answers is the evaluation of filter and nothing else, so two of one fingerprint
// answer alike. The expressions are compiled at the first name: an answer that needs the fingerprint alone compiles none.
type readSet struct {
	scope     readScope
	repo      qname.Repo
	format    string
	filter    rowfilter.Repo
	names     catalog.Names
	evaluator func() *rowfilter.Evaluator
}

// Fingerprint is an HMAC under the installation's key over the repository, its format, whose name rule Reads folds a name by, and the
// digest of the filter: the same on every replica of one key ring, and another once the ring's active key is another.
func (r readSet) Fingerprint() string {
	if r.scope.notes {
		bastionmain.NotePackage(r.scope.ctx, "") // a document kept under the fingerprint draws on every name (R-BAS-081)
	}
	m := r.scope.mac()
	for _, s := range []string{"read set 1", r.repo.String(), r.format} {
		m.Write([]byte(s))
		m.Write([]byte{0})
	}
	sum := r.filter.Fingerprint()
	m.Write(sum[:])
	return hex.EncodeToString(m.Sum(nil))
}

// Reads evaluates the filter on the name as the format stores it, the form the filter is stated over and MayRead folds a name to; a
// string the format takes for no name is compared as it is, as MayRead compares it.
func (r readSet) Reads(name string) bool {
	stored := name
	if r.names != nil {
		if n, ok := r.names.Normalize(name); ok {
			stored = n
		}
	}
	return r.scope.note(name, name != "" && r.evaluator().Allows(stored, ""))
}

// DeployTarget implements [formats.Resolver].
func (r *resolver) DeployTarget(_ context.Context, rq *formats.Request) (*repository.Repository, error) {
	t, err := r.e.DeployTarget(*rq.Repo)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

// ShadowCheck implements [formats.Resolver]: the check for the local repository the write goes to,
// which is the deploy target when the request was addressed to a virtual repository. A format
// without package names has nothing to shadow. An outcome that does not proceed carries the
// refusal to answer. What a format publishes is the repository's own version of the name.
// Resolved counts a resolution a format walked itself through the request's virtual repository; a request to another class counts
// nothing.
func (r *resolver) Resolved(rq *formats.Request, source formats.ResolutionSource) {
	if rq == nil || rq.Repo == nil || rq.Repo.Class != repository.Virtual {
		return
	}
	r.e.Resolved(rq.Repo.Name, string(source))
}

func (r *resolver) ShadowCheck(ctx context.Context, rq *formats.Request, name string) (formats.ShadowOutcome, error) {
	c := callerOf(rq)
	c.Publish = rq.Path.Path
	local, out, err := r.shadowCheck(ctx, c, *rq.Repo, name, repository.OwnName)
	if err != nil {
		return formats.ShadowOutcome{}, err
	}
	stateOf(rq).noteShadowCheck(local, name, out.Basis)
	stateOf(rq).noteInFront(local, name, out)
	res := formats.ShadowOutcome{
		Proceed: out.Proceed, Code: out.Code, RetryAfter: out.RetryAfter, Undetermined: out.Undetermined, Refusal: out.Err(name),
	}
	for _, x := range out.Shadowed {
		res.Shadowed = append(res.Shadowed, formats.ShadowPair{Virtual: x.Virtual.Name.String(), Remote: x.Remote.Name.String()})
	}
	return res, nil
}

// shadowCheck is the shadowing check of R-REPO-048 for a write of the package name into repo, for the caller c: a publish's
// (ShadowCheck) and a copy's (FilesSeam.CopyShadowCheck, Q-STOR-761) alike, origin saying whose version arrives. It returns the local repository the write goes to (the
// deploy target of a virtual repository) and the engine's outcome; a format without package names has nothing to shadow.
func (r *resolver) shadowCheck(ctx context.Context, c virtual.Caller, repo repository.Repository, name string, origin repository.NameOrigin) (repository.Repository, virtual.ShadowOutcome, error) {
	f, ok := r.find(repo.Format)
	if !ok {
		return repo, virtual.ShadowOutcome{}, errs.E(errs.Internal, errs.CodeInternal, "The format of the repository is not registered.")
	}
	local := repo
	var err error
	if local.Class == repository.Virtual {
		if local, err = r.e.DeployTarget(local); err != nil {
			return repo, virtual.ShadowOutcome{}, err
		}
	}
	doc, has := f.PackageDocumentPath(name)
	if !has && r.caps(formats.ID(repo.Format)).Names == nil {
		return local, virtual.ShadowOutcome{Proceed: true}, nil
	}
	c.AskedBy = c.Subject.AskedBy(httpserver.RequestID(ctx)) // no ID in a job
	// A format without a package document and with a NameServer is checked per pair of the exposure set in the scope of the
	// virtual repository (an empty document path, R-REPO-048, Q-REPO-270).
	out, err := r.e.ShadowCheck(ctx, c, local, name, doc.Path, origin)
	return local, out, err
}

// tiers are the tiers of an artifact over the Host: a local member's item store, a remote member's
// cache and its request path. A member's calls run on a copy of the request addressed to the member,
// which is how the Host computes the populate right (R-AUTHZ-008) and finds the repository.
type tiers struct {
	rq *formats.Request
	p  formats.Path
	f  formats.Format
	// find looks up the format of a member of another format (a virtual repository whose protocol is /files/, Q-REPO-543).
	find func(id string) (formats.Format, bool)
	// check makes a hit decide the checks of the item's download instead of serving it (resolver.Check).
	check bool
}

var _ virtual.Tiers = tiers{}

// forMember is the request made for a member of the addressed virtual repository: the Addressed
// of its decisions stays the repository the client named (Q-AUTHZ-165, Q-ARCH-252).
func (t tiers) forMember(m virtual.Member) (*formats.Request, error) {
	return t.rq.Member(&m.Repo)
}

// ownFormat reports whether the member is decided with the format of the virtual repository: d is the descriptor the engine hands
// for the member, the member's own format's in a virtual repository that takes members of every format (Q-REPO-543).
func (t tiers) ownFormat(d virtual.Descriptor) bool {
	return d.Format == "" || d.Format == t.rq.Repo.Format
}

// formatOf is the format a member is decided with: the virtual repository's, or the member's own when it is of another format.
// ok is false for a format the replica does not know.
func (t tiers) formatOf(d virtual.Descriptor) (formats.Format, bool) {
	if t.ownFormat(d) || t.find == nil {
		return t.f, true
	}
	return t.find(d.Format)
}

// servedBy is the request a member's stored item is checked and served with: the request of the virtual repository, or for a member
// of another format the request made for the member, so that the item store asks the member's format (its ServeCheck, its unit of a
// download) as a read addressed to the member would; the decisions stay the addressed repository's (Q-AUTHZ-165).
func (t tiers) servedBy(m virtual.Member, d virtual.Descriptor) (*formats.Request, error) {
	if t.ownFormat(d) {
		return t.rq, nil
	}
	return t.forMember(m)
}

func (t tiers) serve(ctx context.Context, m virtual.Member, d virtual.Descriptor, it formats.Item) (virtual.Hit, error) {
	rq, err := t.servedBy(m, d)
	if err != nil {
		return nil, err
	}
	if t.check {
		return func(http.ResponseWriter) error { return t.rq.Host.Items().Check(ctx, rq, it) }, nil
	}
	return func(w http.ResponseWriter) error {
		t.through(ctx, m)
		return t.rq.Host.Items().Serve(ctx, rq, w, it, formats.ServeStored)
	}, nil
}

// through records, for the usage store, that a member of the project upstream serves a request of a virtual repository of
// another project: the usage row names the virtual repository beside the repository that served (usage-and-limits.md
// R-LIM-027, Q-LIM-63). Any other member is recorded by the item store alone, as before. The returned function puts back the
// repository recorded before, for a fetch that found nothing.
func (t tiers) through(ctx context.Context, m virtual.Member) (undo func()) {
	if m.Repo.Upstream == nil || m.Repo.Name.Project == t.rq.Repo.Name.Project {
		return func() {}
	}
	charge := limits.FromContext(ctx)
	before := charge.ServedRepo()
	charge.ServedThrough(m.ID, t.rq.RepoRef().ID)
	return func() { charge.Served(before) }
}

// servable asks the member's format whether it serves the stored item of a member: a refusal that is a
// missing resource (a tombstoned or withdrawn version) is a miss of the tier, so that the walk goes
// on to the next member that has the file (R-REPO-019, R-NPM-047). Any other refusal ends it. A member
// of a format the replica does not know serves nothing.
func (t tiers) servable(ctx context.Context, d virtual.Descriptor, it formats.Item) (bool, error) {
	f, known := t.formatOf(d)
	if !known {
		return false, nil
	}
	err := f.ServeCheck(ctx, t.rq.Host, it.Ref.Repo, it.Ref, formats.ServeStored)
	if e, ok := errs.As(err); ok && e.Kind == errs.NotFound {
		return false, nil
	}
	return err == nil, err
}

// hit is a member's stored item once its format serves it: no hit for a withheld item (servable).
func (t tiers) hit(ctx context.Context, m virtual.Member, d virtual.Descriptor, it formats.Item) (virtual.Hit, bool, error) {
	if ok, err := t.servable(ctx, d, it); !ok || err != nil {
		return nil, false, err
	}
	h, err := t.serve(ctx, m, d, it)
	return h, err == nil, err
}

func (t tiers) Local(ctx context.Context, m virtual.Member, d virtual.Descriptor) (virtual.Hit, bool, error) {
	it, ok, err := t.rq.Host.Items().Stat(ctx, memberRef(m), t.p)
	if err != nil || !ok || it.Folder {
		return nil, false, err
	}
	return t.hit(ctx, m, d, it)
}

// RemoteCached looks the artifact up in a remote member's cache. What the member's delivery rules refuse is refused before the cache is
// read, so that a caller who may not fill it gets one answer whether the file is stored or not (R-CUR-004, Q-REPO-2271).
func (t tiers) RemoteCached(ctx context.Context, m virtual.Member, d virtual.Descriptor) (virtual.Hit, bool, error) {
	member, err := t.forMember(m)
	if err != nil {
		return nil, false, err
	}
	f, known := t.formatOf(d)
	if !known {
		return nil, false, nil // a member of a format the replica does not know serves nothing
	}
	if err := undelivered(member, t.p, f.Classify(t.p), proxy.Artifact); err != nil {
		return nil, false, err
	}
	it, ok, err := t.rq.Host.Remote().Cached(ctx, member, t.p)
	if err != nil {
		return nil, false, err
	}
	if !ok {
		return nil, false, formats.UndeliveredUnstored(ctx, member, t.p, f.Classify(t.p))
	}
	// The format's gate applies to a cached artifact as well, on the rows read with the item: what the cache holds is served
	// whatever the upstream deleted since (R-REPO-029, Q-REPO-494), unless a format's switch refuses it (npm's
	// serveRemovedVersions false, which revalidates a stale document first, R-NPM-026).
	facts, err := t.rq.Host.Remote().GateWith(ctx, member, t.p, it.Ref.Facts)
	if err != nil {
		return nil, false, err
	}
	if facts.Refreshed {
		// The gate asked the upstream after the lookup: read the artifact again, with its facts, before serving it.
		if it, ok, err = t.rq.Host.Remote().Cached(ctx, member, t.p); err != nil || !ok {
			return nil, false, err
		}
	} else {
		it.Ref.Facts = facts // the serve check below decides on the facts the gate used
	}
	return t.hit(ctx, m, d, it)
}

// RemoteFetch fills the artifact from a remote member's upstream through the remote engine. A member whose format's protocol is /files/
// is filled by that format's route as a read of the member at /files/ would be (formats/generic.md R-GENERIC-027, Q-GENERIC-46): the
// format's own answer to its upstream (a name that moves, a checksum file, the probe of a HEAD) stays the member's.
func (t tiers) RemoteFetch(ctx context.Context, m virtual.Member, d virtual.Descriptor, w http.ResponseWriter) (bool, error) {
	member, err := t.forMember(m)
	if err != nil {
		return false, err
	}
	undo := t.through(ctx, m)
	if route, ok := t.filesRoute(d, member); ok {
		err = route.Handler(ctx, member, w)
	} else {
		err = t.rq.Host.Remote().Artifact(ctx, member, t.p, formats.Digests{}, w)
	}
	if err != nil {
		undo()
	}
	return err == nil, err
}

// filesRoute is the route of the member's format that serves its remote repository's read of the path at /files/, set on the member's
// request; ok is false for a member of a format whose protocol is another, which the remote engine fills directly.
func (t tiers) filesRoute(d virtual.Descriptor, member *formats.Request) (*formats.Route, bool) {
	f, known := t.formatOf(d)
	if !known || !f.Descriptor().ServedAtFiles() {
		return nil, false
	}
	escaped := (&url.URL{Path: t.p.Path}).EscapedPath()
	route, params, err := f.Match(t.rq.Method, escaped)
	if err != nil || route == nil || !route.ServesClass(member.Repo.Class) {
		return nil, false
	}
	member.Route, member.Params, member.Path, member.Escaped = route, params, t.p, escaped
	return route, true
}

// merger is the format's part of a merge for one request.
type merger struct {
	rq *formats.Request
	p  formats.Path
	f  formats.Format
	a  formats.VirtualAdapter
	// fill is the format's fill hook, nil for a format without one; lead names the hooked artifacts that are lead files, nil for a hook
	// whose every artifact is one.
	fill formats.FillInspector
	lead formats.LeadFillInspector
}

var _ virtual.Merger = merger{}

func (m merger) Strategy(virtual.Descriptor) virtual.Strategy {
	switch m.a.Strategy(m.p) {
	case formats.Merge:
		return virtual.Merge
	}
	return virtual.FirstMatch
}

func (m merger) LocalDocument(ctx context.Context, mem virtual.Member, d virtual.Descriptor) ([]byte, int64, bool, error) {
	doc, rev, found, err := m.a.LocalDocument(ctx, m.rq, memberRef(mem), m.p, d.Variant)
	return doc, int64(rev), found, err
}

// Merge hands the parts to the format's merge and names the members it left out by the engine's members, so that the engine
// makes the merge partial (R-REPO-020). A member the format names that is no part fails the merge: the format left out what the
// engine did not hand it.
func (m merger) Merge(ctx context.Context, _ virtual.Descriptor, parts []virtual.Part) (virtual.MergeResult, error) {
	docs := make([]formats.MemberDocument, len(parts))
	byID := make(map[int64]virtual.Member, len(parts))
	for i, p := range parts {
		docs[i] = formats.MemberDocument{
			Member: memberRef(p.Member), Tier: formats.Tier(p.Tier), Position: p.Member.Position,
			Revision: formats.Revision{RevSeq: formats.RevSeq(p.Revision.RevSeq), Digest: p.Revision.Digest},
			Doc:      p.Doc, CachedVersions: p.CachedVersions, Restricted: p.Restricted, Stale: p.Stale,
		}
		byID[p.Member.ID] = p.Member
	}
	res, err := m.a.Merge(ctx, m.rq, m.p, docs)
	if err != nil {
		return virtual.MergeResult{}, err
	}
	out := virtual.MergeResult{Doc: res.Doc}
	for _, l := range res.LeftOut {
		mem, ok := byID[l.Member.ID]
		if !ok {
			return virtual.MergeResult{}, errs.E(errs.Internal, errs.CodeInternal, "The format left a member out of a merge that took no part in it.")
		}
		out.LeftOut = append(out.LeftOut, virtual.LeftOut{Member: mem, Cause: l.Cause, Held: l.Held})
	}
	return out, nil
}

// ArtifactPrefix is the prefix of the cached artifacts of a package, which the format's virtual
// adapter names: the bridge knows no layout of any format (WP3.0l).
func (m merger) ArtifactPrefix(d virtual.Descriptor) string {
	if d.Package == "" {
		return ""
	}
	return m.a.ArtifactPrefix(d.Package)
}

// CachedVersion names the version a cached artifact path belongs to, by the format's own
// classification. A version counts as cached only when the artifact that records it is: for a
// format whose remote adapter inspects what it fetches (FillInspector), the artifact it inspects,
// whose fill records the version (NuGet's .nupkg), and of those the lead file where the hook reads
// others as well (LeadFillInspector: Maven's POM, not its main JAR). Another file of the version (a
// .nuspec, a symbol package, a JAR without its POM) is no package the second tier can serve in its
// place, so a caller who may not fill would be shown a version whose package it cannot download
// (R-AUTHZ-008).
func (m merger) CachedVersion(p string) string {
	c, err := repository.CleanPath(p)
	if err != nil {
		return ""
	}
	info := m.f.Classify(c)
	if info.Kind != formats.Content {
		return ""
	}
	if m.fill != nil && (!m.fill.InspectsFill(c) || m.lead != nil && !m.lead.LeadsFill(c)) {
		return ""
	}
	return info.Version
}

// NewVirtualLocals reads local members for the virtual engine over the package rows and the item
// store: the revision check of the merged-metadata cache, the explanation's "does the member hold
// it" and the first condition of the shadowing check.
func NewVirtualLocals(pkgs *packages.Store, it ItemOps) virtual.Locals {
	return virtualLocals{pkgs: pkgs, items: it}
}

type virtualLocals struct {
	pkgs  *packages.Store
	items ItemOps
}

func (l virtualLocals) RevSeqs(ctx context.Context, ids []int64, name string) (map[int64]int64, error) {
	return l.pkgs.RevSeqs(ctx, ids, name)
}

func (l virtualLocals) Holds(ctx context.Context, m repository.Repository, d virtual.Descriptor) (bool, error) {
	if d.Kind == formats.KindMetadata && d.Package != "" {
		held, _, err := l.HoldsVersion(ctx, m, d.Package)
		return held, err
	}
	it, found, err := l.items.Live(ctx, items.RepoOf(m), d.Path)
	return found && it.Kind != items.KindFolder, err
}

func (l virtualLocals) HoldsVersion(ctx context.Context, m repository.Repository, name string) (held, own bool, err error) {
	id := items.RepoOf(m).ID
	vs, _, err := l.pkgs.Versions(ctx, id, name)
	return len(vs) > 0, formats.OwnVersions(versionRows(vs)) > 0, err
}

func (l virtualLocals) FirstFiles(ctx context.Context, m repository.Repository, names []string) (map[string]string, error) {
	return l.pkgs.FirstFiles(ctx, items.RepoOf(m).ID, names)
}

// ShadowSpellings is the Spellings of the virtual engine (virtual.Options): the further paths of a package document that a remote
// member's upstream may hold under another spelling of the name (formats.DocumentSpeller, ADR-701); none for a format without them.
func ShadowSpellings(format, docPath string) []string {
	sp := formats.RemoteCapabilities(formats.ID(format)).Spellings
	if sp == nil {
		return nil
	}
	var out []string
	for _, p := range sp.DocumentSpellings(formats.Path{Path: docPath}) {
		out = append(out, p.Path)
	}
	return out
}

// FixedVersions is the FixedVersions of the virtual engine (virtual.Options): what the format declares (catalog.Facts.VersionsFixed), false
// for one that is not registered. cat is nil for the process registry.
func FixedVersions(cat *catalog.Registry) func(format string) bool {
	return func(format string) bool {
		e, ok := catalog.Or(cat).Lookup(format)
		return ok && e.VersionsFixed
	}
}

// ShadowDocuments is the Documents of the virtual engine (virtual.Options) for the shadowing check of a configuration change
// (R-REPO-048, Q-REPO-502), the same decision ShadowCheck makes for a publish: the format's package document of a name, or "" for a
// format whose remote members answer by a name server; ok is false for a format with neither. find is nil for formats.Lookup.
func ShadowDocuments(find func(id string) (formats.Format, bool)) func(format, name string) (string, bool) {
	if find == nil {
		find = formats.Lookup
	}
	return func(format, name string) (string, bool) {
		f, ok := find(format)
		if !ok {
			return "", false
		}
		if doc, has := f.PackageDocumentPath(name); has {
			return doc.Path, true
		}
		return "", formats.RemoteCapabilities(formats.ID(format)).Names != nil
	}
}
