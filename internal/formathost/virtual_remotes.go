package formathost

import (
	"context"
	"time"

	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/proxy"
	"github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/servefacts"
	"github.com/guided-traffic/quader/internal/virtual"
)

// RemotesReader is the read-only part of the remote engine the virtual engine's seam uses: what the stored state of a
// remote member says, without contacting its upstream. *proxy.Engine and *proxy.View implement it.
type RemotesReader interface {
	Cached(ctx context.Context, rq proxy.Request) (items.Item, bool, error)
	EntryState(ctx context.Context, repoID int64, path string) (proxy.EntryState, error)
	StoredBelow(ctx context.Context, repoID int64, prefix string) (bool, error)
	Peek(ctx context.Context, rem proxy.Remote, path, variant string) (proxy.Peek, error)
	CachedArtifacts(ctx context.Context, repoID int64, prefix string) ([]string, error)
	StoredIndex(ctx context.Context, repoID int64, names []string) (path string, ok bool, err error)
	DocumentStates(ctx context.Context, rem proxy.Remote, paths []string) (map[string]proxy.DocumentState, error)
	MetadataValid(repoID int64, path string, at time.Time) bool
}

// RemotesEngine is the part of the remote engine the virtual engine's seam uses to fetch and probe on top of the
// reads; *proxy.Engine implements it.
type RemotesEngine interface {
	RemotesReader
	Metadata(ctx context.Context, rq proxy.Request) (*proxy.Document, error)
	Probe(ctx context.Context, rem proxy.Remote, path string, a proxy.Adapter) (proxy.ProbeResult, error)
}

var (
	_ RemotesEngine = (*proxy.Engine)(nil)
	_ RemotesReader = (*proxy.View)(nil)
)

// VirtualRemotesOptions configure [NewVirtualRemotes].
type VirtualRemotesOptions struct {
	// Engine is the remote engine of a replica that fills caches. Exactly one of Engine and View is set.
	Engine RemotesEngine
	// View is the read-only view of a replica that fills none (the role api, Q-ARCH-294): Metadata and Probe, which
	// would contact an upstream, answer Unavailable with the cause errs.ErrUpstreamElsewhere.
	View RemotesReader
	// Repos finds a remote repository by its id (the seam's EntryState names ids).
	Repos repository.Reader
	// Decider records the populate event of a fill made for a virtual request.
	Decider authz.Decider
	Deps    Deps
}

// NewVirtualRemotes binds the remote engine to the virtual engine's seam (virtual.Remotes,
// docs/developer/virtual.md "Binding the proxy engine"). Each call builds the engine's
// request for the member: the format's adapter, the caller's facts and a populate check
// that answers the MayFill the virtual engine decided with the decision point.
func NewVirtualRemotes(o VirtualRemotesOptions) (virtual.Remotes, error) {
	if (o.Engine == nil) == (o.View == nil) || o.Repos == nil || o.Decider == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "formathost: the virtual remotes need the remote engine or its read-only view, the repository reader and the decision point")
	}
	v := &vremotes{o: o, rd: o.View}
	if o.Engine != nil {
		v.rd = o.Engine
	}
	return v, nil
}

type vremotes struct {
	o VirtualRemotesOptions
	// rd reads the stored state: the engine's, or the view's.
	rd RemotesReader
}

// errReadOnly is the answer of Metadata and Probe on a replica whose remote engine is the read-only view: its cause says that another
// replica can ask (errs.IsUpstreamElsewhere).
func errReadOnly() error {
	return errs.E(errs.Unavailable, errs.CodeUnavailable, "This replica reads the state of the remote members and does not contact their upstreams.",
		errs.WithCause(errs.ErrUpstreamElsewhere))
}

var _ virtual.Remotes = (*vremotes)(nil)

// request builds the engine's request for a call; the kind follows the format's
// classification of the path.
func (v *vremotes) request(ctx context.Context, rc virtual.RemoteCall) (proxy.Request, error) {
	rem, err := proxy.NewRemote(rc.Remote)
	if err != nil {
		return proxy.Request{}, errs.E(errs.Internal, errs.CodeInternal, "The member is not a usable remote repository.", errs.WithCause(err))
	}
	f, ok := v.o.Deps.lookup(rc.Remote.Format)
	if !ok || f.Remote() == nil {
		return proxy.Request{}, errs.E(errs.Internal, errs.CodeInternal, "The format has no remote adapter.")
	}
	info := f.Classify(formats.Path{Path: rc.Path})
	kind := proxy.Metadata
	if info.Kind.RequestKind() == formats.KindArtifact {
		kind = proxy.Artifact
	}
	repo := rc.Remote
	pkg := rc.Package
	if pkg == "" {
		pkg = info.Package
	}
	ref := formats.RepoRef{ID: rem.ID(), Name: repo.Name, Class: formats.Remote, Format: formats.ID(repo.Format)}
	return proxy.Request{
		Remote: rem, Path: rc.Path, Variant: rc.Variant, Kind: kind, Package: pkg,
		Adapter:      newAdapter(f, &repo, ref, v.o.Deps),
		AlwaysVerify: alwaysVerify(f, formats.Path{Path: rc.Path}),
		DigestFixed:  digestFixed(f, formats.Path{Path: rc.Path}),
		MaxBytes:     f.Descriptor().MaxDocumentBytes,
		Unit:         downloadUnitOf(f.Descriptor().DownloadUnit),
		Populate:     &callPopulate{d: v.o.Decider, rc: rc, info: info},
		Caller:       proxy.CallerFacts{Principal: rc.Subject.ID, Endpoint: rc.Endpoint, SpoolKey: spoolKey(ctx, rc.Subject)},
		Undelivered:  memberUndelivered(ctx, rc, pkg, info, kind),
	}, nil
}

// memberUndelivered is step 5a of a call to a remote member (R-CUR-003, R-CUR-004): the refusal of the member's delivery rules, which
// the walk counts as a miss of that member and goes on (Q-CUR-8); its text names the member. A member of a format without package names
// is decided by the path (R-CUR-001).
func memberUndelivered(ctx context.Context, rc virtual.RemoteCall, pkg string, info formats.PathInfo, kind proxy.Kind) error {
	set := rc.Remote.Delivery()
	if set == nil || rc.Subject.Kind == principal.KindSystem || pkg == "" && !set.ByPath() {
		return nil
	}
	rk := rules.KindDocument
	if kind == proxy.Artifact {
		rk = rules.KindArtifact
	}
	refusal := func(name, version string, why remotecuration.Reason) error {
		rf := &rules.Refusal{RepoID: rc.Remote.NumericID(), Repo: rc.Remote.Name, Name: name, Version: version, Reason: why, Kind: rk, Path: rc.Path}
		return rf.Err(httpserver.InfoFrom(ctx).Page)
	}
	if set.ByPath() {
		if d := set.Path(rc.Path); !d.Delivered {
			return refusal("", "", d.Reason)
		}
		return nil
	}
	// A file whose name does not carry the version its rules compare (a Debian pool file, an RPM package file) is decided here by the package
	// its name says alone; the member's own request decides it once the format's gate has read what names it (remote.go, R-DEB-036, R-RPM-016).
	ref := formats.RepoRef{ID: rc.Remote.NumericID(), Name: rc.Remote.Name, Class: formats.Remote, Format: formats.ID(rc.Remote.Format)}
	file := servefacts.FileSubject(serveKeyOf(ref, formats.Path{Path: rc.Path}), pkg, info.Version, info.Unnamed, info.VersionInRow, formats.ServeFacts{})
	version, d, _ := set.DecideFile(file, false)
	if file.ByName {
		d = set.Package(pkg)
	}
	if d.Delivered {
		return nil
	}
	n, ver := set.Fold(pkg, version)
	return refusal(n, ver, d.Reason)
}

// Cached implements [virtual.Remotes]. The member's delivery rules answer first: what they refuse is refused whether it is stored or
// not (Q-REPO-2271).
func (v *vremotes) Cached(ctx context.Context, rc virtual.RemoteCall) (bool, error) {
	rq, err := v.request(ctx, rc)
	if err != nil {
		return false, err
	}
	if rq.Undelivered != nil {
		return false, rq.Undelivered
	}
	if rq.Kind == proxy.Artifact {
		_, ok, err := v.rd.Cached(ctx, rq)
		if proxy.IsLost(err) {
			return false, nil // the explanation: the cache does not serve it (Q-REPO-205)
		}
		return ok, err
	}
	st, err := v.rd.EntryState(ctx, rq.Remote.ID(), rc.Path)
	return st.Stored, err // a document the upstream deleted is still served (R-REPO-029, Q-REPO-494)
}

// Metadata implements [virtual.Remotes].
func (v *vremotes) Metadata(ctx context.Context, rc virtual.RemoteCall) (*virtual.RemoteDoc, error) {
	if v.o.Engine == nil {
		return nil, errReadOnly()
	}
	rq, err := v.request(ctx, rc)
	if err != nil {
		return nil, err
	}
	rq.Kind = proxy.Metadata
	if proxy.AttemptLogOf(ctx) == nil {
		ctx = proxy.WithAttemptLog(ctx) // for why a stale document was not renewed
	}
	d, err := v.o.Engine.Metadata(ctx, rq)
	if err != nil {
		return nil, err
	}
	if d.Status.Negative {
		return nil, errs.E(errs.NotFound, errs.CodeNotFound, "The member does not know the package.")
	}
	doc := &virtual.RemoteDoc{
		Digest: d.Digest, Bytes: d.Bytes, ExpiresAt: d.ExpiresAt, Stale: d.Stale, Gone: d.GoneUpstream(), Fetched: !d.Status.Hit,
	}
	if err := proxy.AttemptLogOf(ctx).Unrenewed(); doc.Stale && err != nil {
		doc.Why, doc.RetryAfter = whyOf(proxy.WhyOf(err)), errs.RetryAfterOf(err)
	}
	return doc, nil
}

// EntryState implements [virtual.Remotes]. A package document that the member's format declares a folder (formats.FolderDocument,
// Ollama's "<name>/_tags") is stored when an entry below it is, a tag the remote fetched (ADR-581).
func (v *vremotes) EntryState(ctx context.Context, repoID int64, path string) (virtual.EntryState, error) {
	st, err := v.rd.EntryState(ctx, repoID, path)
	if err != nil {
		return virtual.EntryState{}, err
	}
	out := virtual.EntryState{Stored: st.Stored}
	repo, ok, err := v.byID(ctx, repoID)
	if err != nil || !ok {
		return out, err
	}
	if !out.Stored {
		if out.Stored, err = v.storedBelow(ctx, repo, repoID, path); err != nil {
			return out, err
		}
	}
	rem, err := proxy.NewRemote(repo)
	if err != nil {
		return out, nil //nolint:nilerr // a repository without usable settings has no negative entry or circuit to report
	}
	p, err := v.rd.Peek(ctx, rem, path, "")
	if err != nil {
		return out, err
	}
	out.Negative, out.Offline, out.CircuitOpenFor = p.Negative, p.Offline, p.CircuitOpenFor
	return out, nil
}

// storedBelow reports whether the remote stores an entry below path, where its format declares path a folder document; false for a
// format whose documents are stored at their own paths, which reads nothing.
func (v *vremotes) storedBelow(ctx context.Context, repo repository.Repository, repoID int64, path string) (bool, error) {
	f, ok := v.o.Deps.lookup(repo.Format)
	if !ok {
		return false, nil
	}
	folder := formats.CapabilitiesOf(f).Remote.Folder
	if folder == nil {
		return false, nil
	}
	prefix, ok := folder.DocumentEntries(formats.Path{Path: path})
	if !ok {
		return false, nil
	}
	return v.rd.StoredBelow(ctx, repoID, prefix)
}

// byID finds a repository by its row id.
func (v *vremotes) byID(ctx context.Context, id int64) (repository.Repository, bool, error) {
	all, err := v.o.Repos.List(ctx)
	if err != nil {
		return repository.Repository{}, false, err
	}
	for _, r := range all {
		if repoRef(r).ID == id {
			return r, true, nil
		}
	}
	return repository.Repository{}, false, nil
}

// Probe implements [virtual.Remotes]. A name the member's delivery rules do not deliver is not served, and its upstream is not asked
// (R-CUR-002): the decision a client's read of the path meets (step 5a), taken without the caller, since what the member delivers does
// not depend on who publishes. It is not [repository.Routing]'s KeepsAway, which also holds the stem of a blocked prefix, a name the
// member may deliver (Q-REPO-1440).
func (v *vremotes) Probe(ctx context.Context, rc virtual.RemoteCall) (virtual.ProbeResult, error) {
	// Without the subject: the member's rules let a system subject pass.
	rq, err := v.request(ctx, virtual.RemoteCall{
		Remote: rc.Remote, Addressed: rc.Addressed, Path: rc.Path, Variant: rc.Variant, Package: rc.Package, Endpoint: rc.Endpoint, MayFill: rc.MayFill,
	})
	if err != nil {
		return virtual.ProbeResult{}, err
	}
	if rq.Undelivered != nil {
		return virtual.ProbeResult{Outcome: virtual.NotServed}, nil //nolint:nilerr // the member's refusal is the answer: it does not serve the name
	}
	if v.o.Engine == nil {
		return virtual.ProbeResult{}, errReadOnly()
	}
	res, err := v.o.Engine.Probe(ctx, rq.Remote, rc.Path, rq.Adapter)
	if err != nil {
		return virtual.ProbeResult{}, err
	}
	out := virtual.ProbeResult{RetryAfter: res.RetryAfter, Refused: res.Refused, Why: whyOf(res.Why)}
	switch res.Outcome {
	case proxy.Served:
		out.Outcome = virtual.Served
	case proxy.NotServed:
		out.Outcome = virtual.NotServed
	default:
		out.Outcome = virtual.Undetermined
	}
	return out, nil
}

// whyOf is the engine's reason of an undetermined probe as the virtual engine names it.
func whyOf(w proxy.ProbeWhy) virtual.Why {
	switch w {
	case proxy.WhyLate:
		return virtual.WhyLate
	case proxy.WhyFailed:
		return virtual.WhyFailed
	}
	return virtual.WhyUnknown
}

// StoredIndex implements [virtual.Remotes].
func (v *vremotes) StoredIndex(ctx context.Context, repoID int64, names []string) (string, bool, error) {
	return v.rd.StoredIndex(ctx, repoID, names)
}

// IndexStates implements [virtual.Remotes].
func (v *vremotes) IndexStates(ctx context.Context, remote repository.Repository, paths []string) (map[string]virtual.IndexState, error) {
	rem, err := proxy.NewRemote(remote)
	if err != nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "The member is not a usable remote repository.", errs.WithCause(err))
	}
	states, err := v.rd.DocumentStates(ctx, rem, paths)
	if err != nil {
		return nil, err
	}
	out := make(map[string]virtual.IndexState, len(states))
	for p, st := range states {
		out[p] = virtual.IndexState(st)
	}
	return out, nil
}

// IndexValid implements [virtual.Remotes].
func (v *vremotes) IndexValid(repoID int64, path string, at time.Time) bool {
	return v.rd.MetadataValid(repoID, path, at)
}

// CachedArtifacts implements [virtual.Remotes].
func (v *vremotes) CachedArtifacts(ctx context.Context, repoID int64, prefix string) ([]string, error) {
	return v.rd.CachedArtifacts(ctx, repoID, prefix)
}

// callPopulate is the populate check of a call made for a virtual request: the virtual
// engine decided MayFill with MemberUsable (R-AUTHZ-015); this answers it and records the
// allowed populate when the call fetches.
type callPopulate struct {
	d    authz.Decider
	rc   virtual.RemoteCall
	info formats.PathInfo
}

var _ proxy.Populate = (*callPopulate)(nil)

func (p *callPopulate) May(context.Context) bool { return p.rc.MayFill }

// Deny is the refusal of a member that may not be filled: the virtual engine counts it
// as a miss (R-AUTHZ-008).
func (p *callPopulate) Deny(context.Context) error {
	return errs.E(errs.Forbidden, errs.CodePopulateNotPermitted, "The caller may read the member but not bring new content into its cache.")
}

func (p *callPopulate) Record(ctx context.Context, tx meta.Tx) error {
	c := authz.Coordinate{
		Repository: p.rc.Remote.Name, Class: repository.Remote, Format: p.rc.Remote.Format, Kind: authz.KindWrite,
		Path: p.rc.Path, Package: p.info.Package, Version: p.info.Version, Addressed: p.rc.Addressed.Name,
		Actions: []formats.Action{formats.ActionRead},
	}
	reason := authz.ReasonAllowGrant
	if p.rc.Subject.Kind == mirrorSubject.Kind && p.rc.Subject.Name == mirrorSubject.Name {
		reason = authz.ReasonShadowCheck // the index fill of the shadowing check (nameIndexes)
	}
	return p.d.RecordAllowed(ctx, tx, p.rc.Subject, c, authz.Decision{
		Outcome: authz.Allow, Reason: reason, Target: p.rc.Remote.Name.String(), AskedBy: p.rc.AskedBy,
	})
}

func (p *callPopulate) Endpoint() (string, bool) {
	return p.rc.Subject.Endpoint, p.rc.Subject.CacheFill
}
