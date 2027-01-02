package formathost

import (
	"context"
	"net/http"
	"net/url"
	"slices"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/files"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/packages"
	"github.com/guided-traffic/quader/internal/proxy"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/virtual"
)

var (
	_ items.CopyHooks     = (*Hooks)(nil)
	_ files.Copiers       = (*FilesSeam)(nil)
	_ files.CopyShadowing = (*FilesSeam)(nil)
	_ files.CopyFetching  = (*FilesSeam)(nil)
)

// VersionClosure implements [items.CopyHooks]: the closure the repository's format names (formats.VersionCopier, R-STOR-119); ok is
// false for a format without one, whose version is the items of its row. Another name or version is refused with 422
// rename_not_supported unless the format states Descriptor.CopyRenames (Q-STOR-771), so the format list's renames and the server agree.
func (h *Hooks) VersionClosure(ctx context.Context, repo items.RepoRef, v items.CopyVersionKey) ([]items.ClosurePath, bool, error) {
	f, ok := h.d.lookup(repo.Format)
	if !ok {
		return nil, false, nil
	}
	vc := formats.CapabilitiesOf(f).VersionCopier
	if vc == nil {
		return nil, false, nil
	}
	if (v.TargetPackage != v.Package || v.TargetVersion != v.Version) && !f.Descriptor().CopyRenames {
		return nil, true, errs.E(errs.Unprocessable, errs.CodeRenameNotSupported,
			"A version of this format is copied under its own name and version; the format cannot rename it.")
	}
	got, err := vc.VersionClosure(ctx, h.d.Bindings, refOf(repo), formats.CopyVersion{
		Package: v.Package, Version: v.Version, TargetPackage: v.TargetPackage, TargetVersion: v.TargetVersion,
		Path: v.Path, Target: refOf(v.Target),
	})
	if err != nil {
		return nil, true, err
	}
	out := make([]items.ClosurePath, len(got))
	for i, c := range got {
		out[i] = closurePath(c)
	}
	return out, true, nil
}

// OnItemsCopied implements [items.CopyHooks]: the target format's copier (formats.ItemsCopier, Q-STOR-741) with a package writer bound
// to the target, whose versions arrived by a copy (Q-STOR-810), and, through the copy's binding (files.CopyBinding), to the caller, so
// that ownership and the auto claim are decided as a publish decides them (Q-STOR-762), by the host itself where the copier did not ask
// (Q-STOR-861), and with the target's configuration, whose settings a publish applies (Q-NPM-101). Without a binding Claim and AutoClaim
// fail closed. A target without a copier keeps no rows of its own (generic) or was refused before the copy began. Then each file the copy
// linked, not one the target held with the same bytes, becomes the attestation work a commit of it writes (signatures.md Q-SIG-507).
func (h *Hooks) OnItemsCopied(ctx context.Context, tx meta.Tx, e items.CopiedEvent) error {
	f, ok := h.d.lookup(e.Target.Format)
	if !ok {
		return nil
	}
	if err := h.formatCopied(ctx, tx, f, e); err != nil {
		return err
	}
	var ids []int64
	for _, it := range e.Items {
		if !it.Unchanged && it.Target.ID != 0 {
			ids = append(ids, it.Target.ID)
		}
	}
	return h.attestationsArrived(ctx, tx, f, ids, false)
}

func (h *Hooks) formatCopied(ctx context.Context, tx meta.Tx, f formats.Format, e items.CopiedEvent) error {
	c := formats.CapabilitiesOf(f).ItemsCopier
	if c == nil {
		return nil
	}
	upstreams := e.Version.IsUpstreams(e.Source.Class, e.SourceVersion != nil && e.SourceVersion.Upstream)
	stores := slices.ContainsFunc(e.Items, func(it items.CopiedItem) bool { return !it.Unchanged })
	// A copy that changed nothing leaves a version of the target's own its own: its bytes are the target's already.
	fetched := stores && e.Version.IsUpstreams(e.Source.Class, e.SourceVersion != nil && e.SourceVersion.Fetched)
	pw, err := h.d.writerForCopy(tx, refOf(e.Target), e.Target.Format, upstreams, fetched)
	if err != nil {
		return err
	}
	bound, ok := pw.(*writer)
	if !ok {
		return errs.E(errs.Internal, errs.CodeInternal, "The writer of a copy's target is not the host's; the copy is refused.")
	}
	w := &copyWriter{writer: bound, unread: h.d.unreadKey(e.Source.Format), marks: bound.w.ItemsWithProperty, held: bound.w.Held}
	var config []byte
	if b, ok := e.Binding.(*files.CopyBinding); ok && b != nil {
		w.b, config = b, b.Target.Config
	}
	switch {
	case e.Version == nil:
	case upstreams:
		w.fetched = w.normalized(e.Version.TargetPackage)
	case stores:
		bound.w.Publishes(w.normalized(e.Version.TargetPackage))
	}
	ev := formats.CopyEvent{
		Source: refOf(e.Source), Target: refOf(e.Target), Actor: e.Actor, TargetConfig: config, Data: h.d.Bindings.Get(f.Descriptor().ID),
	}
	if e.Note != nil {
		ev.Note = func(n formats.CopyNote) { e.Note(items.CopyNote{Code: n.Code, Text: n.Text}) }
	}
	if v := e.Version; v != nil {
		ev.Package, ev.Version, ev.TargetPackage, ev.TargetVersion = v.Package, v.Version, v.TargetPackage, v.TargetVersion
	}
	if r := e.SourceVersion; r != nil {
		pkg := formats.PackageRef{ID: formats.PackageID(r.PackageID), Repo: ev.Source, Name: r.Package}
		ev.SourcePackage = formats.PackageRow{Ref: pkg, DisplayName: r.PackageDis, Attributes: r.PackageAttributes}
		ev.SourceVersion = formats.VersionRow{
			ID: formats.VersionID(r.ID), Version: r.Version, DisplayVersion: r.Display, LeadItem: r.LeadItem,
			Attributes: r.Attributes, CreatedAt: r.CreatedAt, CreatedBy: r.CreatedBy, Upstream: r.Upstream,
		}
	}
	ev.Items = make([]formats.CopiedItem, len(e.Items))
	for i, it := range e.Items {
		ev.Items[i] = formats.CopiedItem{
			Source: itemRef(it.Source), Target: itemRef(it.Target), Version: formats.VersionID(it.Version),
			SHA256: it.SHA256, Size: it.Size, Unchanged: it.Unchanged, Replaced: it.Replaced, Read: it.Read,
		}
	}
	return w.copied(ctx, tx, c, ev)
}

// unreadKey is the property a remote of the format marks a stored file with that its own read refused (formats.PropertyUnread), "" for a
// format without a property namespace.
func (d Deps) unreadKey(format string) string {
	f, ok := d.lookup(format)
	if !ok {
		return ""
	}
	return unreadKeyOf(f)
}

// unreadKeyOf is the key of the mark a remote of f leaves at a file it could not read: a commit hook's, or a job's as npm's.
func unreadKeyOf(f formats.Format) string {
	if f.Descriptor().PropertyPrefix == "" {
		return ""
	}
	return f.Descriptor().PropertyPrefix + formats.PropertyUnread
}

// refuseUnread refuses a unit out of a remote repository that holds a file the remote's own read found an upload would refuse (R-STOR-019,
// Q-STOR-2210): the first marked item of the unit, with the catalogue's sentence of the mark's code. No byte is read. A unit out of a
// local repository is not asked: its files passed an upload or a copy.
func (w *copyWriter) refuseUnread(ctx context.Context, e formats.CopyEvent) error {
	if e.Source.Class != formats.Remote || w.unread == "" {
		return nil
	}
	ids := make([]int64, 0, len(e.Items))
	for _, it := range e.Items {
		if it.Source.ID != 0 {
			ids = append(ids, it.Source.ID)
		}
	}
	marks, err := w.marks(ctx, w.unread, ids)
	if err != nil {
		return err
	}
	for _, it := range e.Items {
		if code, ok := marks[it.Source.ID]; ok {
			return untrusted.UploadWouldBeRefused(it.Source.Path, code)
		}
	}
	return nil
}

// copied refuses a unit with a file its remote could not read (refuseUnread), runs the target's copier and decides what the copier did
// not (Q-STOR-861). A version's unit that brought or replaced a file in the target is a write of the target's package, also where the
// copier only linked the file to a version the target holds: its ownership is decided (R-AUTHZ-018) as a further publish's, a copier that
// stores a name's first version claims it itself. A version that is no upstream's makes a name the target held only as an upstream's
// versions its own, which a copier does not see: the namespace auto claim is asked for it (R-REPO-023). The questions come after the
// copier, under the lock of the package row, and a refusal is the unit's: the savepoint takes back what the copy linked. A copy that
// changed nothing asks nothing, as a repeated publish.
func (w *copyWriter) copied(ctx context.Context, tx formats.Tx, c formats.ItemsCopier, e formats.CopyEvent) error {
	e.Packages = w
	if err := w.refuseUnread(ctx, e); err != nil {
		return err
	}
	name := w.normalized(e.TargetPackage)
	i := slices.IndexFunc(e.Items, func(it formats.CopiedItem) bool { return !it.Unchanged })
	stores, copies := e.Version != "" && i >= 0, false
	if stores && w.fetched == "" && w.b != nil {
		var err error
		if copies, err = w.holdsOnlyCopies(ctx, e.Target.ID, name); err != nil {
			return err
		}
	}
	if err := c.OnItemsCopied(ctx, tx, e); err != nil {
		return err
	}
	if !stores {
		return nil
	}
	if !w.claimed[name] {
		if err := w.Claim(ctx, formats.Target{
			Package: name, Version: e.TargetVersion, Path: e.Items[i].Target.Path, Actions: []formats.Action{formats.ActionDeploy},
		}, formats.OwnershipWrite{Publish: true}); err != nil {
			return err
		}
	}
	if !copies || w.autoClaimed[name] {
		return nil
	}
	_, err := w.AutoClaim(ctx, name)
	return err
}

// holdsOnlyCopies reports whether the target holds the name and only as versions of an upstream's, read under the package row's lock.
func (w *copyWriter) holdsOnlyCopies(ctx context.Context, repo int64, name string) (bool, error) {
	held, err := w.held(ctx, repo, name)
	return len(held) > 0 && formats.OwnVersions(versionRows(held)) == 0, err
}

// CopyFacts implements [files.Copiers]: what the repository's format says about a copy into it and out of it.
func (s *FilesSeam) CopyFacts(repo repository.Repository) files.CopyFacts {
	f, ok := s.d.lookup(repo.Format)
	if !ok {
		return files.CopyFacts{}
	}
	d := f.Descriptor()
	caps := formats.CapabilitiesOf(f)
	sa := f.Signatures()
	return files.CopyFacts{
		Known: true, Files: d.ServedAtFiles(), PackageNames: d.PackageNames, Copier: caps.ItemsCopier != nil, NoCopy: d.NoCopy,
		Claims: d.PinsAndClaims, ReadToSign: sa != nil && sa.Declaration().ReadToSign,
	}
}

// copyWriter is the target's writer of a copy, bound to the caller of the copy instead of a request (Q-STOR-762): Claim decides the
// package ownership of R-AUTHZ-018 on the caller's index and subject, AutoClaim makes the namespace auto claim of R-REPO-023 as the
// caller, with the membership the copy's shadowing check of the name read. Every other method is the writer's, and without a binding
// these two as well, which fail closed.
type copyWriter struct {
	*writer
	b *files.CopyBinding
	// claimed are the packages a Claim passed for, by normalized name (copied).
	claimed map[string]bool
	// autoClaimed are the packages the auto claim was asked for, by normalized name (copied).
	autoClaimed map[string]bool
	// unread is the property that marks a file of the source its remote could not read, and marks reads it of a list of items
	// (refuseUnread).
	unread string
	marks  func(ctx context.Context, key string, items []int64) (map[int64]string, error)
	// held locks a package of a repository and reads its live versions (holdsOnlyCopies).
	held func(ctx context.Context, repo int64, name string) ([]packages.Version, error)
	// fetched is the normalized name of a unit that is an upstream's version (items.CopyVersion.IsUpstreams), "" for every other: AutoClaim
	// leaves it unclaimed.
	fetched string
}

// normalized is a package name as the target's format normalizes it, the name itself where the rule refuses it.
func (w *copyWriter) normalized(name string) string {
	if w.b == nil {
		return name
	}
	return normalizedName(w.b.Target.Format, name)
}

// Claim implements [formats.PackageWriter]: the ownership check and claim of a write into the copy's target, as a publish's.
func (w *copyWriter) Claim(ctx context.Context, t formats.Target, ow formats.OwnershipWrite) error {
	if w.b == nil {
		return w.writer.Claim(ctx, t, ow)
	}
	if w.d.own == nil {
		return errs.E(errs.Internal, errs.CodeInternal, "Package ownership is not wired on this replica; the write is refused.")
	}
	repo := w.b.Target
	if err := w.d.own.EnforceTx(ctx, w.tx, OwnershipCheck{
		Index: w.b.Index, Subject: w.b.Subject, Write: ow,
		Coordinate: authz.Coordinate{
			Repository: repo.Name, Class: repo.Class, Format: repo.Format, Kind: authz.KindWrite,
			Path: t.Path, Package: t.Package, Version: t.Version, Actions: t.Actions, Addressed: repo.Name, Part: t.Part,
		},
	}); err != nil {
		return err
	}
	if w.claimed == nil {
		w.claimed = map[string]bool{}
	}
	w.claimed[w.normalized(t.Package)] = true
	return nil
}

// AutoClaim implements [formats.PackageWriter]: the auto claim of the copy's target as the caller, confirmed at the commit against the
// membership the copy's check of the name read (the zero one when the check asked nothing, which the step confirms as a check that
// read no virtual repository: fail closed). The name of a version a remote fetched is not the target's own, and the routing claims
// none for it (items.CopyVersion.IsUpstreams); any other name the copier hands in is claimed as a publish's.
func (w *copyWriter) AutoClaim(ctx context.Context, name string) (formats.AutoClaimResult, error) {
	if w.b == nil {
		return w.writer.AutoClaim(ctx, name)
	}
	if w.d.auto == nil {
		return formats.AutoClaimResult{}, errs.E(errs.Internal, errs.CodeInternal, "The auto claim is not wired on this replica; the write is refused.")
	}
	repo := w.b.Target
	by := repository.Caller{Actor: w.b.Actor, Source: w.b.Source, Endpoint: w.b.Subject.Endpoint}
	norm, origin := w.normalized(name), repository.OwnName
	if w.fetched != "" && norm == w.fetched {
		origin = repository.FetchedName
	}
	if w.autoClaimed == nil {
		w.autoClaimed = map[string]bool{}
	}
	w.autoClaimed[norm] = true
	res, err := w.d.auto.AutoClaimTx(ctx, w.tx, repo, name, origin, by, w.b.Bases[norm])
	if err == nil && w.b.Claimed != nil {
		w.b.Claimed[norm] = res.Created
	}
	return res, err
}

// CopyShadowCheck implements [files.CopyShadowing]: the shadowing check a publish of the target's format runs (resolver.shadowCheck,
// R-REPO-048), for the caller of a copy (Q-STOR-761) or of a restore from the trash (R-STOR-023) and the path it stores (Q-STOR-8240);
// origin says whose version the copy brings. A replica without the virtual engine cannot check and refuses the copy; one that contacts no
// upstream answers errs.UpstreamElsewhere for a name only an upstream can answer.
func (s *FilesSeam) CopyShadowCheck(ctx context.Context, target repository.Repository, idx *authz.Index, sub authz.Subject, name, path string, origin repository.NameOrigin) (files.ShadowResult, error) {
	return s.shadowCheck(ctx, target, virtual.Caller{Subject: sub, Index: idx, Publish: path}, name, origin)
}

// CopyOutShadowCheck implements [files.CopyShadowing]: CopyShadowCheck for a copy out of source, which a remote repository's own version
// is not checked against (Q-REPO-233980).
func (s *FilesSeam) CopyOutShadowCheck(ctx context.Context, source, target repository.Repository, idx *authz.Index, sub authz.Subject, name, path string, origin repository.NameOrigin) (files.ShadowResult, error) {
	c := virtual.Caller{Subject: sub, Index: idx, Publish: path}
	if source.Class == repository.Remote {
		c.CopiedFrom = source.NumericID()
	}
	return s.shadowCheck(ctx, target, c, name, origin)
}

// shadowCheck runs the check of CopyShadowCheck and of CopyOutShadowCheck for the caller c.
func (s *FilesSeam) shadowCheck(ctx context.Context, target repository.Repository, c virtual.Caller, name string, origin repository.NameOrigin) (files.ShadowResult, error) {
	unwired := errs.E(errs.Internal, errs.CodeInternal, "The shadowing check of a copy is not wired on this replica; the copy is refused.")
	h, err := s.host()
	if err != nil {
		return files.ShadowResult{}, err
	}
	if h == nil {
		return files.ShadowResult{}, unwired
	}
	r, ok := h.Resolver().(*resolver)
	if !ok {
		return files.ShadowResult{}, unwired
	}
	_, out, err := r.shadowCheck(ctx, c, target, name, origin)
	switch {
	case err != nil:
		return files.ShadowResult{}, err
	case out.Unasked:
		return files.ShadowResult{}, out.Err(name)
	}
	res := files.ShadowResult{Proceed: out.Proceed, Refusal: out.Err(name), Undetermined: out.Proceed && out.Undetermined, Basis: out.Basis, InFront: inFrontOf(target, out)}
	for _, x := range out.Shadowed {
		res.Shadowed = append(res.Shadowed, items.ShadowPair{Virtual: x.Virtual.Name.String(), Remote: x.Remote.Name.String()})
	}
	return res, nil
}

// KeptByMove implements [items.CopyHooks]: the source format's answer (formats.MoveKeeper, Q-STOR-778) of what a move leaves in the
// source because something there still names it; none for a format without one, whose whole closure the move removes.
func (h *Hooks) KeptByMove(ctx context.Context, tx meta.Tx, repo items.RepoRef, paths []string) ([]string, error) {
	f, ok := h.d.lookup(repo.Format)
	if !ok {
		return nil, nil
	}
	mk := formats.CapabilitiesOf(f).MoveKeeper
	if mk == nil {
		return nil, nil
	}
	return mk.KeptByMove(ctx, tx, h.d.Bindings, refOf(repo), paths)
}

// CopyFetches implements [files.CopyFetching]: what the source's format fetches through a remote before a copy of the version takes its
// files (formats.CopyFetcher, Q-STOR-808); none for a format without it.
func (s *FilesSeam) CopyFetches(ctx context.Context, source repository.Repository, paths []string) ([]files.CopyWant, error) {
	f, ok := s.d.lookup(source.Format)
	if !ok {
		return nil, nil
	}
	cf := formats.CapabilitiesOf(f).CopyFetcher
	if cf == nil {
		return nil, nil
	}
	got, err := cf.CopyFetches(ctx, s.d.Bindings, repoRef(source), paths)
	if err != nil {
		return nil, err
	}
	out := make([]files.CopyWant, len(got))
	for i, w := range got {
		out[i] = files.CopyWant{Path: w.Path, Optional: w.Optional, Listing: w.Listing}
	}
	return out, nil
}

// AsksUpstream implements [files.CopyFetching]: whether the process's host has a remote engine (Host.AsksUpstream). A host that cannot be
// built is an error, which the caller asks again (Q-ARCH-312).
func (s *FilesSeam) AsksUpstream() (bool, error) {
	h, err := s.host()
	if err != nil {
		return false, err
	}
	a, ok := h.(interface{ AsksUpstream() bool })
	if !ok {
		return false, errs.E(errs.Internal, errs.CodeInternal, "The format host is not wired on this replica; the copy cannot tell what it may fetch.")
	}
	return a.AsksUpstream(), nil
}

// CopyFetch implements [files.CopyFetching]: a GET of the stored path, where the format serves it (formats.DownloadPather), as the copy's caller
// (Q-STOR-808), so that the route's read decision, the populate decision, the delivery rules, the format's gate and the remote engine
// with its limits decide it as they decide a client's read; the body goes nowhere. A listing is read at the path it names. The file is
// found exactly when the remote holds it afterwards, as an item or as a document it stores for a while (Q-STOR-36070), whatever the read answered (Q-STOR-21870), and the source's own gates judge it then; the upstream's 404 is found false; for
// anything else the unit is refused with what the format says the copy lacks and the failure classified here ([copyFetchRefused],
// Q-STOR-21860). A replica that contacts no upstream calls no route and answers
// errs.UpstreamElsewhere. The caller's charge, if any, travels in ctx.
func (s *FilesSeam) CopyFetch(ctx context.Context, source repository.Repository, idx *authz.Index, sub authz.Subject, want files.CopyWant) (bool, error) {
	path := want.Path
	f, ok := s.d.lookup(source.Format)
	cf := formats.CapabilitiesOf(f).CopyFetcher
	h, err := s.host()
	switch {
	case !ok || cf == nil:
		return false, errs.E(errs.Internal, errs.CodeInternal, "The format of "+source.Name.String()+" fetches nothing for a copy.")
	case err != nil:
		return false, err
	case h == nil:
		return false, errs.E(errs.Internal, errs.CodeInternal, "The format host is not wired on this replica; the copy cannot fetch "+path+".")
	}
	if asks, err := s.AsksUpstream(); err != nil || !asks {
		if err == nil {
			err = errs.UpstreamElsewhere()
		}
		return false, err
	}
	at := path
	if dp := formats.CapabilitiesOf(f).DownloadPather; dp != nil && !want.Listing {
		var ok bool
		if at, ok = dp.DownloadPath(path); !ok {
			return false, errs.E(errs.Internal, errs.CodeInternal, "The format "+source.Format+" serves "+path+" at no route.")
		}
	}
	escaped := (&url.URL{Path: at}).EscapedPath()
	route, params, err := f.Match(http.MethodGet, escaped)
	if err != nil || route == nil || route.Handler == nil || !route.ServesClass(source.Class) { // a constant answer has no handler and stores nothing
		return false, errs.E(errs.Internal, errs.CodeInternal, "No route of the format "+source.Format+" reads "+path+".")
	}
	base := "/api/" + source.Format + "/{project}/{key}/"
	if e, ok := catalog.Default().Lookup(source.Format); ok && e.ProtocolBasePath != "" {
		base = e.ProtocolBasePath
	}
	hr, err := http.NewRequestWithContext(ctx, http.MethodGet, qname.ProtocolBase(base, source.Name)+escaped, nil)
	if err != nil {
		return false, errs.E(errs.Internal, errs.CodeInternal, "", errs.WithCause(err))
	}
	repo := source
	rq := &formats.Request{
		Request: hr, Repo: &repo, Route: route, Params: params, Path: formats.Path{Path: at}, Escaped: escaped,
		Subject: sub, Index: idx, Host: h, Log: s.d.log(),
	}
	defer h.Begin(rq)()
	err = readForCopy(rq)
	if ctx.Err() != nil {
		return false, ctx.Err() // nobody waits for an answer, or the job's time is over: nothing is said of the file
	}
	if errs.IsAbsent(err) {
		return false, nil // the engine asked the upstream, or remembers its answer: neither has the file
	}
	stored, cachedErr := remoteHolds(rq.Context(), h.Remote(), rq, formats.Path{Path: path})
	switch {
	case stored:
		return true, nil
	case cachedErr != nil && (err == nil || errs.IsUpstreamNotFound(err)):
		err = cachedErr // the read says nothing of what the remote holds
	case err == nil:
		err = notKept(source, proxy.AttemptLogOf(rq.Context()).Unstored())
	case errs.IsUpstreamNotFound(err):
		return false, nil
	}
	return false, s.copyFetchRefused(rq.Context(), source, cf, path, err)
}

// remoteHolds reports whether the remote holds the path, as an item or as a stored document.
func remoteHolds(ctx context.Context, r formats.RemoteFetcher, rq *formats.Request, p formats.Path) (bool, error) {
	if _, stored, err := r.Cached(ctx, rq, p); err != nil || stored {
		return stored, err
	}
	st, err := r.EntryState(ctx, rq, p)
	return st.Stored, err
}

// discard is the response of a copy's fetch: the remote stores the body, and the copy reads it from the remote's item afterwards.
type discard struct {
	h      http.Header
	status int
}

func (d *discard) Header() http.Header         { return d.h }
func (d *discard) Write(b []byte) (int, error) { return len(b), nil }
func (d *discard) WriteHeader(code int)        { d.status = code }
