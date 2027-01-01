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
	"github.com/guided-traffic/quader/internal/virtual"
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
	// reads are the reads the request was allowed on a route that is no Download: what it may be handed (handsOut), and what a download it
	// is answered is counted by (countsDownload).
	reads  []authz.Coordinate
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
	// front is the package the request's write puts in front of a remote repository's, by the check that let it pass on manage, and
	// claimed the names whose automatic claim its transaction creates: what the answer tells the writer (tellInFront).
	front struct {
		name shadowKey
		f    *repository.InFront
	}
	claimed map[shadowKey]bool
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

// noteInFront remembers what the writer is told where the check of the name let the write pass in front of a remote repository's package
// (Q-REPO-219780); the first name of a request stands.
func (st *requestState) noteInFront(repo repository.Repository, name string, out virtual.ShadowOutcome) {
	if st == nil || !out.Proceed || len(out.Shadowed) == 0 {
		return
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.front.f == nil {
		st.front.name, st.front.f = keyOf(repo, name), inFrontOf(repo, out)
	}
}

// inFrontOf is what an outcome that passed tells the writer, without the claim, which the transaction decides; nil where the write stands
// in front of nothing.
func inFrontOf(repo repository.Repository, out virtual.ShadowOutcome) *repository.InFront {
	if !out.Proceed || len(out.Shadowed) == 0 {
		return nil
	}
	return &repository.InFront{Repository: repo.Name.String(), Pairs: append([]repository.InFrontPair{}, out.InFront...), More: out.InFrontMore}
}

// noteClaimed remembers whether the transaction creates the automatic claim of a name; the last attempt of the transaction stands.
func (st *requestState) noteClaimed(repo repository.Repository, name string, created bool) {
	if st == nil {
		return
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.claimed == nil {
		st.claimed = map[shadowKey]bool{}
	}
	st.claimed[keyOf(repo, name)] = created
}

// tellInFront hands what noteInFront remembered to the answer of the request, once a write of it is committed.
func (st *requestState) tellInFront(rq *formats.Request) {
	if st == nil {
		return
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.front.f == nil {
		return
	}
	f := *st.front.f
	f.Claimed = st.claimed[st.front.name]
	repository.TellInFront(rq.Context(), f)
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

// allowRead remembers an allowed read of a request on a route that is no Download (requestState.reads).
func (st *requestState) allowRead(c authz.Coordinate) {
	if st.route == nil || st.route.Kind == formats.Download {
		return
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	if n := len(st.reads); n > 0 && sameCoordinate(st.reads[n-1], c) && st.reads[n-1].Kind == c.Kind && st.reads[n-1].Part == c.Part {
		return
	}
	st.reads = append(st.reads, c)
}

// readOf is the read the request was allowed that answers for the item at path: the last one of the path, else the last one of all (the
// tag a remote's manifest was asked by, which is counted on the manifest's digest). ok is false for a request that was allowed none.
func (st *requestState) readOf(path string) (c authz.Coordinate, ok bool) {
	st.mu.Lock()
	defer st.mu.Unlock()
	for _, r := range slices.Backward(st.reads) {
		if r.Path == path {
			return r, true
		}
	}
	if n := len(st.reads); n > 0 {
		return st.reads[n-1], true
	}
	return authz.Coordinate{}, false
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
	if slices.ContainsFunc(st.reads, func(r authz.Coordinate) bool {
		return r.Kind == authz.KindArtifact && (r.Repository == holder || r.Repository == st.addressed) && (r.Path == path || pkg != "" && r.Package == pkg)
	}) {
		return nil
	}
	return errs.E(errs.Internal, errs.CodeInternal, "The format serves "+path+" and asked for no permission to read it.")
}

// countsDownload reports whether an answer with the item at path counts as a download (storage.md R-STOR-015): the caller may download
// it. A Download route decided that. On another route, which can answer a document to a caller who reads metadata alone, it is the read
// the request was allowed, asked again as an artifact's: only the kind differs, so no other caller loses a count. It is a question in
// memory, without an audit event; a context of no request (a job, a pass) and a request without a decision keep the count.
func (h *Host) countsDownload(ctx context.Context, rq *formats.Request, path string) bool {
	st := stateOf(rq)
	if st == nil || st.route == nil || st.route.Kind == formats.Download {
		return true
	}
	c, ok := st.readOf(path)
	if !ok || c.Kind == authz.KindArtifact {
		return true
	}
	c.Kind = authz.KindArtifact
	same := func(string) (string, string) { return c.Package, c.Version }
	allowed, err := h.o.Decider.PathsAllowedOn(ctx, rq.Index, rq.Subject, c, authz.Read, []string{c.Path}, same)
	return err != nil || len(allowed) != 1 || allowed[0]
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
