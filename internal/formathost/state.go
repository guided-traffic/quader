package formathost

import (
	"context"
	"slices"
	"sync"

	"github.com/guided-traffic/quader/internal/qname"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/properties"
	"github.com/guided-traffic/quader/internal/repository"
)

// requestState is what the host keeps for one request: the decisions that allowed a
// write, which the transaction of the write records (R-AUTHZ-029), and the spool
// files of the request, which the finish function of [Host.Begin] removes. It is the
// request's, not the host's: the host itself holds no request state (R-ARCH-032). It
// travels in the context of the request, so that a request derived from it
// ([formats.Request.Member]) shares it.
type requestState struct {
	// route and addressed are the route and the repository the request came in on.
	route     *formats.Route
	addressed qname.Repo

	mu      sync.Mutex
	allowed []allowedWrite
	// reads are the artifact reads the request was allowed on a route that is no Download: what it may be handed (handsOut).
	reads  []contentRead
	spools []*spooled
	// read is the first read the request was allowed that names a version: the version a download names where its item's path names
	// none (the tag a remote's manifest was fetched by, which is counted on the manifest's digest; R-OPS-054).
	read struct{ pkg, version string }
	// admitted is set once the storage quota admitted the request's upload (quota.go): the parts of one body (an npm publish's
	// attachments, a NuGet package and its manifest) are one upload and cost one admission.
	admitted bool
	// props are the properties of the header Quader-Properties, read and decided once (properties.go).
	props struct {
		done bool
		set  properties.Set
		err  error
	}
	// checked is the membership each shadowing check of the request read, by repository and normalized name (R-REPO-048):
	// the commit's auto claim hands it to the pre-commit step that confirms it (resolver.ShadowCheck, writer.AutoClaim).
	checked map[shadowKey]repository.ShadowBasis
}

// shadowKey is a name of a repository the request's shadowing check asked about.
type shadowKey struct {
	repo qname.Repo
	name string
}

// keyOf is the key of a name in a repository: the name as the format normalizes it, so a check and an auto claim that spell it
// differently meet.
func keyOf(repo repository.Repository, name string) shadowKey {
	if n, ok := catalog.Default().NormalizeName(repo.Format, name); ok {
		name = n
	}
	return shadowKey{repo: repo.Name, name: name}
}

// noteShadowCheck remembers the membership the first shadowing check of a name read; a later check of the same name in the request
// read the same rows or newer ones, and the commit confirms the first.
func (st *requestState) noteShadowCheck(repo repository.Repository, name string, basis repository.ShadowBasis) {
	if st == nil {
		return
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	k := keyOf(repo, name)
	if _, ok := st.checked[k]; ok {
		return
	}
	if st.checked == nil {
		st.checked = map[shadowKey]repository.ShadowBasis{}
	}
	st.checked[k] = basis
}

// shadowBasis is the membership the request's shadowing check of a name read, the zero one when none ran.
func (st *requestState) shadowBasis(repo repository.Repository, name string) repository.ShadowBasis {
	if st == nil {
		return repository.ShadowBasis{}
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.checked[keyOf(repo, name)]
}

// noteRead remembers the first allowed read of a version.
func (st *requestState) noteRead(pkg, version string) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.read.version == "" {
		st.read.pkg, st.read.version = pkg, version
	}
}

// readVersion is the version the request was allowed to read, "" for none.
func (st *requestState) readVersion() string {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.read.version
}

// contentRead is an allowed read that was asked as an artifact.
type contentRead struct {
	repo      qname.Repo
	path, pkg string
}

type allowedWrite struct {
	c authz.Coordinate
	d authz.Decision
}

type stateKey struct{}

// Begin implements [formats.Host]: it gives the request its state and returns the
// function that releases what the request holds, its spool files, on every path.
func (h *Host) Begin(rq *formats.Request) func() {
	st := &requestState{route: rq.Route}
	if rq.Repo != nil {
		st.addressed = rq.Repo.Name
	}
	rq.Request = rq.WithContext(context.WithValue(rq.Context(), stateKey{}, st))
	return st.finish
}

func (st *requestState) finish() {
	st.mu.Lock()
	sp := st.spools
	st.spools = nil
	st.mu.Unlock()
	for _, s := range sp {
		s.close()
	}
}

func stateOf(rq *formats.Request) *requestState {
	if rq == nil || rq.Request == nil {
		return nil
	}
	return stateIn(rq.Context())
}

// stateIn is the state of the request a context belongs to, nil for a job's or a pass's.
func stateIn(ctx context.Context) *requestState {
	st, _ := ctx.Value(stateKey{}).(*requestState)
	return st
}

// allowRead remembers an allowed read of a request that must have asked for the content it is handed (handsOut).
func (st *requestState) allowRead(c authz.Coordinate) {
	if c.Kind != authz.KindArtifact || st.route == nil || st.route.Kind == formats.Download {
		return
	}
	r := contentRead{repo: c.Repository, path: c.Path, pkg: c.Package}
	st.mu.Lock()
	defer st.mu.Unlock()
	if !slices.Contains(st.reads, r) {
		st.reads = append(st.reads, r)
	}
}

// handsOut holds what a request is handed to its decisions (Q-ARCH-149870), as decided holds a commit: the content at path of the
// repository holder, whose format's Classify is classify, leaves the host on a reading route that is no Download only if the request holds an allowed read asked as an
// artifact on the path, or on the package the format places the path in, of the holder or of the repository the client addressed. A
// route that hands out content without one is a defect of the format and answers an internal error, unless the route declares that it
// reads content as a document. It reads the request's state alone, no query; a context of no request (a job, a pass) is not held.
func (st *requestState) handsOut(holder qname.Repo, path string, classify func(formats.Path) formats.PathInfo) error {
	if st == nil || !formats.NeedsArtifactRead(st.route, path, classify) {
		return nil
	}
	pkg := classify(formats.Path{Path: path}).Package
	st.mu.Lock()
	defer st.mu.Unlock()
	if slices.ContainsFunc(st.reads, func(r contentRead) bool {
		return (r.repo == holder || r.repo == st.addressed) && (r.path == path || pkg != "" && r.pkg == pkg)
	}) {
		return nil
	}
	return errs.E(errs.Internal, errs.CodeInternal, "The format serves "+path+" and asked for no permission to read it.")
}

// handsOutItem is handsOut for a stored item.
func (h *Host) handsOutItem(st *requestState, it formats.Item) error {
	return st.handsOut(it.Ref.Repo.Name, it.Ref.Path, h.classifier(string(it.Ref.Repo.Format)))
}

// allow remembers an allowed write decision; one coordinate is recorded once.
func (st *requestState) allow(c authz.Coordinate, d authz.Decision) {
	st.mu.Lock()
	defer st.mu.Unlock()
	for _, a := range st.allowed {
		if sameCoordinate(a.c, c) {
			return
		}
	}
	st.allowed = append(st.allowed, allowedWrite{c: c, d: d})
}

func sameCoordinate(a, b authz.Coordinate) bool {
	if a.Repository != b.Repository || a.Path != b.Path || a.Package != b.Package || a.Version != b.Version || len(a.Actions) != len(b.Actions) {
		return false
	}
	for i := range a.Actions {
		if a.Actions[i] != b.Actions[i] {
			return false
		}
	}
	return true
}

// covers returns the allowed deploy decision of the request that covers a commit at path in repo (Q-ARCH-1580), as the coordinate that is
// stored: the decision on that very path, else one on the same package, as the format's Classify places the path (info), whose coordinate
// then names the path and its version. ok is false when the request holds neither.
func (st *requestState) covers(repo qname.Repo, path string, info formats.PathInfo) (authz.Coordinate, bool) {
	st.mu.Lock()
	defer st.mu.Unlock()
	var same authz.Coordinate
	found := false
	for _, a := range st.allowed {
		switch {
		case a.c.Repository != repo || !slices.Contains(a.c.Actions, authz.Deploy):
		case path != "" && a.c.Path == path:
			return a.c, true
		case !found && info.Package != "" && a.c.Package == info.Package:
			same, found = a.c, true
			same.Path, same.Version = path, info.Version
		}
	}
	return same, found
}

// decided holds a commit to the decisions of its request, before the transaction opens: every path it writes, the lead's and each
// companion's, is covered by an allowed deploy decision, else the commit is a defect of the format and answers an internal error
// (Q-ARCH-1580); the request's properties, which it returns, are allowed on the lead's package and path (Q-ARCH-1581); and each of these
// decisions holds on the index of this moment (recheck).
func (h *Host) decided(ctx context.Context, rq *formats.Request, st *requestState, c formats.Commit) (properties.Set, error) {
	f, known := h.o.lookup(rq.Repo.Format)
	covered := func(p formats.Path) (authz.Coordinate, error) {
		var info formats.PathInfo
		if known {
			info = f.Classify(p)
		}
		at, ok := st.covers(rq.Repo.Name, p.Path, info)
		if !ok {
			return at, errs.E(errs.Internal, errs.CodeInternal, "The format commits "+p.Path+" and asked for no permission to write it.")
		}
		return at, nil
	}
	lead, err := covered(c.Path)
	if err != nil {
		return nil, err
	}
	for _, cc := range c.Companions {
		if _, err := covered(cc.Path); err != nil {
			return nil, err
		}
	}
	props, err := h.deployProperties(ctx, rq, st)
	if err != nil {
		return nil, err
	}
	if len(props) > 0 {
		if err := h.annotates(ctx, rq, st, lead); err != nil {
			return nil, err
		}
	}
	return props, h.recheck(ctx, rq)
}

func (st *requestState) track(s *spooled) {
	st.mu.Lock()
	st.spools = append(st.spools, s)
	st.mu.Unlock()
}

// recheck is the commit-time re-check of R-AUTHZ-015 for a format's write: every
// write decision the request was allowed is decided again on the index of this
// moment, before the transaction of the write opens (a stale index makes a
// decision wait, R-ARCH-019), and the request decides on that index from then on,
// so the ownership check and the auto claim inside the transaction see it too. A
// body may have taken minutes; a grant removed meanwhile stops the write, as it
// stops a deploy through /files/ (Q-ARCH-225), and so does a token revoked, a
// session ended or a principal disabled: the request's credential is
// authenticated again first (Options.Credentials, Q-AUTH-612), and a group left
// meanwhile, because the request takes the subject with the groups of now. A refusal is the
// decision's error or the 401 of the credential; the decisions recorded in the
// transaction are the new ones. A request that holds no allowed write decision on
// its repository writes nothing (Q-ARCH-1580): the format did not ask, which is an
// internal error and never a write; annotate alone is no such decision.
func (h *Host) recheck(ctx context.Context, rq *formats.Request) error {
	st := stateOf(rq)
	if st == nil {
		return errs.E(errs.Internal, errs.CodeInternal, "The request was not prepared by the format dispatcher.")
	}
	st.mu.Lock()
	allowed := append([]allowedWrite(nil), st.allowed...)
	st.mu.Unlock()
	if !slices.ContainsFunc(allowed, func(a allowedWrite) bool { return a.c.Repository == rq.Repo.Name && writes(a.c.Actions) }) {
		return errs.E(errs.Internal, errs.CodeInternal, "The format writes to "+rq.Repo.Name.String()+" and asked for no permission to write there.")
	}
	if h.o.Credentials != nil {
		// The request decides on the subject with the groups its principal holds now from here on, the ownership check in the
		// transaction included (R-AUTHZ-002).
		sub, err := h.o.Credentials.Reauthenticate(ctx, rq.Subject)
		if err != nil {
			return err
		}
		rq.Subject = sub
	}
	var keys []qname.Repo
	for _, a := range allowed {
		if !slices.Contains(keys, a.c.Repository) {
			keys = append(keys, a.c.Repository)
		}
	}
	idx, err := h.o.Decider.Begin(ctx, rq.Subject, keys...)
	if err != nil {
		return err
	}
	for i, a := range allowed {
		d := h.o.Decider.DecideOn(ctx, idx, rq.Subject, a.c)
		if !d.Allowed() {
			return d.Err()
		}
		allowed[i].d = d
	}
	st.mu.Lock()
	for _, a := range allowed {
		for j := range st.allowed {
			if sameCoordinate(st.allowed[j].c, a.c) {
				st.allowed[j].d = a.d
			}
		}
	}
	st.mu.Unlock()
	rq.Index = idx
	return nil
}

// record writes the allowed write decisions of the request into the transaction
// of the change. A request the host did not prepare is a defect: it fails the
// write instead of losing the audit of an allowed change.
func (st *requestState) record(ctx context.Context, tx meta.Tx, d authz.Decider, sub authz.Subject) error {
	if st == nil {
		return errs.E(errs.Internal, errs.CodeInternal, "The request was not prepared by the format dispatcher.")
	}
	st.mu.Lock()
	allowed := append([]allowedWrite(nil), st.allowed...)
	st.mu.Unlock()
	for _, a := range allowed {
		if err := d.RecordAllowed(ctx, tx, sub, a.c, a.d); err != nil {
			return err
		}
	}
	return nil
}
