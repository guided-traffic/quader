package formathost

import (
	"context"
	"maps"
	"slices"

	"github.com/guided-traffic/quader/internal/qname"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/files"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/formats/versionkey"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/packages"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/servefacts"
)

// writerFor binds a package writer to tx for a format, and to rq when there is a
// request: it then writes to the request's repository only. A writer of no request
// is bound to no repository; use [Deps.writerForEvent] for a hook or a fill.
func (d Deps) writerFor(tx meta.Tx, rq *formats.Request, format string) (formats.PackageWriter, error) {
	var bound *formats.RepoRef
	if rq != nil {
		r := rq.RepoRef()
		bound = &r
	}
	return d.newWriter(tx, rq, bound, format)
}

// writerForEvent binds a package writer to tx for an event of the repository: it
// writes to that repository only, as the actor of no request (Q-ARCH-260).
func (d Deps) writerForEvent(tx meta.Tx, repo formats.RepoRef, format string) (formats.PackageWriter, error) {
	return d.newWriter(tx, nil, &repo, format)
}

// writerForCopy is writerForEvent's writer for a copy's target: the versions it inserts arrived by a copy, marked as an upstream's
// where upstream says so (storage.md Q-STOR-810). fetched says that the copy stores files a remote fetched (packages.Fetched).
func (d Deps) writerForCopy(tx meta.Tx, repo formats.RepoRef, format string, upstream, fetched bool) (formats.PackageWriter, error) {
	opts := []packages.Option{packages.Copying(upstream)}
	if fetched {
		opts = append(opts, packages.Fetched())
	}
	return d.newWriter(tx, nil, &repo, format, opts...)
}

// newWriter builds the writer. The writer may write properties below the format's
// PropertyPrefix only, notifies the areas the format declared, and attaches the
// signal of a package it raised (Q-ARCH-259).
func (d Deps) newWriter(tx meta.Tx, rq *formats.Request, bound *formats.RepoRef, format string, extra ...packages.Option) (formats.PackageWriter, error) {
	var desc formats.Descriptor
	order := orderOf(nil)
	if f, ok := d.lookup(format); ok {
		desc = f.Descriptor()
		order = orderOf(f)
	}
	opts := []packages.Option{packages.WithRaised(packageRaised(d.Signals))}
	if desc.VersionFetch == formats.FetchDocument {
		// A version of the format names its document's content: the list by content groups by it (api-and-ui.md Q-API-432, ADR-280).
		opts = append(opts, packages.WithDocuments())
	}
	pw, err := packages.NewWriter(tx, desc.PropertyPrefix, append(opts, extra...)...)
	if err != nil {
		return nil, err
	}
	return &writer{w: pw, tx: tx, req: rq, bound: bound, d: writerDeps{
		own: d.Ownership, auto: d.AutoClaim, signals: d.Signals, areas: desc.NotifyAreas, order: order,
	}}, nil
}

// versionOrder is what the writer stores of a version's place in its format's order (R-API-029, Q-API-429): the sort key of the
// format's view adapter and its answer whether the version is a pre-release, to which the writer adds the flag of the version's data a
// format declares (formats.NewVersion.Prerelease, Q-ARCH-1507). A format without a view adapter has no order of its
// versions and lists none: its key is that of a string that is no version, the version's bytes.
type versionOrder struct {
	key func(string) []byte
	pre func(string) bool
}

func orderOf(f formats.Format) versionOrder {
	o := versionOrder{key: func(v string) []byte { return versionkey.Of(nil, false, v) }, pre: func(string) bool { return false }}
	if f == nil {
		return o
	}
	if a := f.View(); a != nil {
		o.key, o.pre = a.SortKey, a.Prerelease
	}
	return o
}

func (d Deps) lookup(id string) (formats.Format, bool) {
	if d.Formats == nil {
		return formats.Lookup(id)
	}
	return d.Formats(id)
}

// Hooks turns the storage hooks of the item store into the calls of the format
// contract (R-ARCH-009, storage.md): it finds the format of the repository an event
// concerns, binds the package writer of the event's transaction, hands the format its
// data port, and calls OnCommit or OnItemsRemoved. A hook runs in the transaction of
// the change; an error rolls the change back.
type Hooks struct{ d Deps }

var _ items.Hooks = (*Hooks)(nil)

// NewHooks creates the hooks over the shared dependencies.
func NewHooks(d Deps) *Hooks { return &Hooks{d: d} }

// OnCommit implements [items.Hooks]. A repository whose format is not registered, or
// that an old job queued without one, has no hook.
func (h *Hooks) OnCommit(ctx context.Context, tx meta.Tx, e items.CommitEvent) error {
	f, ok := h.d.lookup(e.Repo.Format)
	if !ok {
		return nil
	}
	var rq *formats.Request
	ev := formats.CommitEvent{
		Origin: origin(e.Origin), Repo: refOf(e.Repo), Item: itemRef(e.Item), Path: formats.Path{Path: e.Item.Path},
		Size: e.Digests.Size, Digests: digestsOf(e.Digests), Verified: verifiedOf(e.Verified), UpstreamURL: e.UpstreamURL, Payload: e.Payload,
		Actor: e.Actor, Replaced: e.Replaced, ReplacedSHA256: e.ReplacedSHA256, Replay: e.Replay, Data: h.d.Bindings.Get(f.Descriptor().ID),
	}
	if e.Lead.ID != 0 {
		ev.Lead = itemRef(e.Lead)
	}
	if cp, ok := e.Payload.(*commitPayload); ok {
		rq, ev.Inspection, ev.Payload = cp.req, cp.inspection, cp.payload
	}
	bound := refOf(e.Repo)
	w, err := h.d.newWriter(tx, rq, &bound, e.Repo.Format)
	if err != nil {
		return err
	}
	ev.Packages = w
	if err := f.OnCommit(ctx, tx, ev); err != nil {
		return err
	}
	return h.signaturesOf(ctx, tx, f, e, ev)
}

// signaturesOf records what the commit carries (signatures.md R-SIG-010, R-SIG-011): the origin of an upload, the signatures the
// format's detector names, and the signatures that waited for this content as their subject, their object, or a blob their object is read
// with (an OCI signature manifest's layer, formats.SignatureCarriers). A file Quader derived is its own writing: it carries no signature
// of a publisher and records no origin (Q-SIG-31, Q-SIG-47).
func (h *Hooks) signaturesOf(ctx context.Context, tx meta.Tx, f formats.Format, e items.CommitEvent, ev formats.CommitEvent) error {
	if e.By == SigningActor {
		// Quader's own write of an attestation's referrer (signatures.md R-SIG-054): Quader checks no signature it made itself, records
		// no origin and attests nothing of it.
		return nil
	}
	if err := h.attestationOf(ctx, tx, f, e); err != nil {
		return err
	}
	if h.d.Signatures == nil {
		return nil
	}
	if !e.Generated {
		if e.Origin == items.OriginUpload {
			if err := h.d.recordOrigin(ctx, tx, e.Item.ID, e.By.Kind, e.By.Name, e.By.TokenID); err != nil {
				return err
			}
		}
		if e.Content != nil {
			sev := formats.SignatureEvent{
				Origin: ev.Origin, Repo: ev.Repo, Item: ev.Item, Lead: ev.Lead, Path: ev.Path, MediaType: e.MediaType, Digests: ev.Digests,
				Content: e.Content,
			}
			if err := h.d.recordSignatures(ctx, tx, f, sev, !e.Replaced); err != nil {
				return err
			}
		}
	}
	var carriers [][32]byte
	if sc := formats.CapabilitiesOf(f).SignatureCarriers; sc != nil {
		var err error
		if carriers, err = sc.Carriers(ctx, tx, ev); err != nil {
			return err
		}
	}
	_, err := h.d.Signatures.BlobArrived(ctx, tx, e.Digests.SHA256, carriers)
	return err
}

// attestationOf tells the job signing of a committed item that its format may attest (signatures.md R-SIG-053): every file a client or a
// fill stores in a format that declares what it attests. Which of them is a subject is the format's to say when the job signs, since
// some formats can tell only from rows written in this very transaction (an image's manifest and the indexes that list it).
func (h *Hooks) attestationOf(ctx context.Context, tx meta.Tx, f formats.Format, e items.CommitEvent) error {
	if h.d.Attestations == nil || e.Generated || e.Item.ID == 0 || !attests(f) {
		return nil
	}
	return h.d.Attestations.Committed(ctx, tx, e.Repo.ID, e.Item.ID, e.Origin == items.OriginFill)
}

// attests reports whether a format declares what it attests (signatures.md R-SIG-044).
func attests(f formats.Format) bool {
	sa := f.Signatures()
	return sa != nil && sa.Declaration().Attests != ""
}

// attestationsArrived tells the job signing of the files a restore brought back or a copy linked, in a format that attests something
// (signatures.md R-SIG-053, Q-SIG-507): the work a commit of them writes, written at once instead of left to discovery.
func (h *Hooks) attestationsArrived(ctx context.Context, tx meta.Tx, f formats.Format, ids []int64, restored bool) error {
	if h.d.Attestations == nil || len(ids) == 0 || !attests(f) {
		return nil
	}
	if restored {
		return h.d.Attestations.Restored(ctx, tx, ids)
	}
	return h.d.Attestations.Copied(ctx, tx, ids)
}

// systemRemoval is the actor of a cascade of a removal that had no request: a retention run, the purge of the trash, a job.
var systemRemoval = audit.Actor{Kind: "system", Name: "removal"}

// cascade is [formats.ItemsEvent.Cascade] of a removal event: it removes in tx, as the actor of the removal or as the system, and
// follows the removal's reason (Q-STOR-744, ADR-481): a trash's cascade goes to the trash in the removal's operation, a permanent
// removal's ("delete", "move") removes for good with that reason. A purge's cascade purges what the purged operation holds at the paths,
// which the trashed item took along into it, and never the live files at those paths (Q-STOR-760).
func (h *Hooks) cascade(tx meta.Tx, e items.RemovedEvent) func(context.Context, ...string) error {
	return func(ctx context.Context, paths ...string) error {
		var rm ItemRemover
		if h.d.Remover != nil {
			rm = h.d.Remover()
		}
		if rm == nil {
			return errs.E(errs.Internal, errs.CodeInternal, "This host cannot remove items from a storage hook.")
		}
		if g := items.CascadeGuardFrom(ctx); g != nil {
			if err := g(ctx, paths); err != nil {
				return err
			}
		}
		by := e.By
		if by == (audit.Actor{}) {
			by = systemRemoval
		}
		spec := items.RemoveSpec{Repo: e.Repo, Paths: paths, Actor: by, Source: e.Source, InScope: e.InScope, Operation: e.Operation, Replay: e.Replay}
		if e.Operation == "" || e.Reason == items.ReasonPurge {
			spec.Reason = e.Reason
		}
		return rm.RemoveIn(ctx, tx, spec)
	}
}

// OnItemsRemoved implements [items.Hooks].
func (h *Hooks) OnItemsRemoved(ctx context.Context, tx meta.Tx, e items.RemovedEvent) error {
	f, ok := h.d.lookup(e.Repo.Format)
	if !ok {
		return nil
	}
	w, err := h.d.writerForEvent(tx, refOf(e.Repo), e.Repo.Format)
	if err != nil {
		return err
	}
	ev := formats.ItemsEvent{Repo: refOf(e.Repo), Reason: e.Reason, Replay: e.Replay, Actor: e.Actor, Packages: w, Data: h.d.Bindings.Get(f.Descriptor().ID)}
	ev.Cascade = h.cascade(tx, e)
	ev.InScope, ev.Held = e.InScope, e.Held
	ev.InTrash = func(ctx context.Context, v formats.VersionID) (bool, error) { return e.InTrash(ctx, int64(v)) }
	ev.Items = make([]formats.RemovedItem, len(e.Items))
	for i, r := range e.Items {
		ev.Items[i] = formats.RemovedItem{Item: itemRef(r.Item), Version: formats.VersionID(r.Version), SHA256: slices.Clone(r.Digest[:])}
	}
	return f.OnItemsRemoved(ctx, tx, ev)
}

var _ items.Restorer = (*Hooks)(nil)

// OnItemsRestored implements [items.Restorer]: the format's optional restore hook (formats.ItemsRestorer, storage.md R-STOR-023) with
// the reason "restore", in the restoring transaction, then the claim of the name ([Hooks.claimRestored]) and the attestation work of the
// restored files (Q-SIG-507). A format without a restore hook keeps no state for a restored file.
func (h *Hooks) OnItemsRestored(ctx context.Context, tx meta.Tx, e items.RestoredEvent) error {
	f, ok := h.d.lookup(e.Repo.Format)
	if !ok {
		return nil
	}
	if err := h.formatRestored(ctx, tx, f, e); err != nil {
		return err
	}
	if err := h.claimRestored(ctx, tx, e); err != nil {
		return err
	}
	ids := make([]int64, len(e.Items))
	for i, it := range e.Items {
		ids[i] = it.Item.ID
	}
	return h.attestationsArrived(ctx, tx, f, ids, true)
}

// claimRestored makes the auto claim of a restored unit's package name as a first publish's, for the restore's caller, in every format
// (R-REPO-023): the routing claims a name that is the repository's own, and confirms at the commit what the shadowing check read. What it
// answers refuses no restore; a name the format's rule or a claim's length refuses skips the unit with its code, as it refuses a publish. A
// backup's replay claims nothing: its journal holds the claims.
func (h *Hooks) claimRestored(ctx context.Context, tx meta.Tx, e items.RestoredEvent) error {
	if e.Claim == nil || e.Replay {
		return nil
	}
	if h.d.AutoClaim == nil {
		return errs.E(errs.Internal, errs.CodeInternal, "The auto claim is not wired on this replica; the restore is refused.")
	}
	by := repository.Caller{Actor: e.By, Source: e.Source, Endpoint: e.Endpoint}
	res, err := h.d.AutoClaim.AutoClaimTx(ctx, tx, e.Claim.Repo, e.Claim.Package, e.Claim.Origin, by, e.Claim.Basis)
	e.Claim.Created = res.Created
	return err
}

func (h *Hooks) formatRestored(ctx context.Context, tx meta.Tx, f formats.Format, e items.RestoredEvent) error {
	r := formats.CapabilitiesOf(f).ItemsRestorer
	if r == nil {
		return nil
	}
	w, err := h.d.writerForEvent(tx, refOf(e.Repo), e.Repo.Format)
	if err != nil {
		return err
	}
	ev := formats.ItemsEvent{Repo: refOf(e.Repo), Reason: "restore", Replay: e.Replay, Actor: e.Actor, Packages: w, Data: h.d.Bindings.Get(f.Descriptor().ID)}
	ev.Items = make([]formats.RemovedItem, len(e.Items))
	for i, it := range e.Items {
		ev.Items[i] = formats.RemovedItem{Item: itemRef(it.Item), Version: formats.VersionID(it.Version), SHA256: slices.Clone(it.Digest[:])}
	}
	return r.OnItemsRestored(ctx, tx, ev)
}

// RecordStored writes the row a stored manifest says (oci.Format.RecordStored, ollama.Format.RecordStored).
type RecordStored func(ctx context.Context, repo formats.RepoRef, path string, data any,
	read func(ctx context.Context, path string, limit int64) (body []byte, mediaType string, found bool, err error),
	write func(ctx context.Context, fn func(formats.Tx, formats.PackageWriter) error) error,
) error

// RecordStored hands record a live manifest whose row is lost, with the format's data port (formats/oci.md Q-OCI-362). The bytes are checked
// against the item's digest while they are read (storage.md R-STOR-013), and the row is written with the writer of a hook, of no request.
func (h *Hooks) RecordStored(ctx context.Context, db meta.Runner, store *items.Store, record RecordStored, repo items.RepoRef, path string) error {
	ref := refOf(repo)
	return record(ctx, ref, path, h.d.Bindings.Get(formats.ID(repo.Format)), func(ctx context.Context, path string, limit int64) ([]byte, string, bool, error) {
		it, found, err := store.Live(ctx, repo, path)
		if err != nil || !found || it.Kind != "file" {
			return nil, "", false, err
		}
		r, err := store.Open(ctx, it, nil)
		if err != nil {
			return nil, "", false, err
		}
		defer func() { _ = r.Close() }()
		body, err := untrusted.ReadAll(r, limit)
		return body, it.MediaType, err == nil, err
	}, func(ctx context.Context, fn func(formats.Tx, formats.PackageWriter) error) error {
		return db.InTx(ctx, func(tx meta.Tx) error {
			w, err := h.d.writerForEvent(tx, ref, repo.Format)
			if err != nil {
				return err
			}
			return fn(tx, w)
		})
	})
}

// OnDocumentsRemoved is the format's [formats.DocumentRowsDropper] for the metadata entries the task remote-cache-cleanup removed, or an
// update of a setting of the format's UpstreamEvidence or of a name server's upstream address dropped (evidence, repositories-and-proxy.md
// R-REPO-011), in the transaction that removed them (storage.md R-STOR-045, Q-STOR-787): paths and variants are the entries', in the same order, none for an evidence drop of a
// remote that stored no document. A repository whose format is not registered, or whose remote adapter writes no row of a document, has
// nothing to drop.
func (h *Hooks) OnDocumentsRemoved(ctx context.Context, tx meta.Tx, repo items.RepoRef, paths, variants []string, evidence bool) error {
	f, ok := h.d.lookup(repo.Format)
	if !ok {
		return nil
	}
	rd := formats.CapabilitiesOf(f).Remote.Rows
	if rd == nil || len(paths) == 0 && !evidence {
		return nil
	}
	if len(variants) != len(paths) {
		return errs.E(errs.Internal, errs.CodeInternal, "The removed documents name a variant per path.")
	}
	w, err := h.d.writerForEvent(tx, refOf(repo), repo.Format)
	if err != nil {
		return err
	}
	docs := make([]formats.RemovedDocument, len(paths))
	for i, p := range paths {
		docs[i] = formats.RemovedDocument{Path: formats.Path{Path: p}, Variant: variants[i]}
	}
	return rd.DropDocumentRows(ctx, tx, formats.RemovedDocuments{
		Repo: refOf(repo), Documents: docs, Packages: w, Data: h.d.Bindings.Get(f.Descriptor().ID), Evidence: evidence,
	})
}

var _ items.Linker = (*Hooks)(nil)

// PointsAt implements [items.Linker] (formats.ItemLinker, architecture.md Q-ARCH-1533).
func (h *Hooks) PointsAt(repo items.RepoRef, e items.EntryFile) (items.PointedFile, bool) {
	l := h.linker(repo)
	if l == nil {
		return items.PointedFile{}, false
	}
	to, ok := l.PointsAt(formats.NamedFile(e))
	return items.PointedFile{EntryFile: items.EntryFile(to.NamedFile), Twin: to.Twin, MediaType: to.MediaType}, ok
}

// NamedBy implements [items.Linker].
func (h *Hooks) NamedBy(ctx context.Context, tx meta.Tx, repo items.RepoRef, files []items.EntryFile) ([]items.EntryFile, error) {
	l := h.linker(repo)
	if l == nil {
		return nil, nil
	}
	in := make([]formats.NamedFile, len(files))
	for i, f := range files {
		in[i] = formats.NamedFile(f)
	}
	named, err := l.NamedBy(ctx, tx, h.d.Bindings.Get(formats.ID(repo.Format)), refOf(repo), in)
	out := make([]items.EntryFile, len(named))
	for i, f := range named {
		out[i] = items.EntryFile(f)
	}
	return out, err
}

func (h *Hooks) linker(repo items.RepoRef) formats.ItemLinker {
	f, ok := h.d.lookup(repo.Format)
	if !ok {
		return nil
	}
	return formats.CapabilitiesOf(f).ItemLinker
}

// LockRemoval implements [items.RemovalLocker].
func (h *Hooks) LockRemoval(ctx context.Context, tx meta.Tx, repo items.RepoRef, paths []string) error {
	if _, ok := h.d.lookup(repo.Format); !ok {
		return nil
	}
	l := formats.CapabilitiesFor(formats.ID(repo.Format)).RemovalLocker
	if l == nil {
		return nil
	}
	w, err := h.d.writerForEvent(tx, refOf(repo), repo.Format)
	if err != nil {
		return err
	}
	return l.LockRemoval(ctx, tx, w, refOf(repo), paths)
}

var _ items.PackagesLocker = (*Hooks)(nil)

// LockPackages implements [items.PackagesLocker]: the format takes the package rows of an act of several packages, and settle removes those
// it made that hold no version once the act is done (storage.md R-STOR-019).
func (h *Hooks) LockPackages(ctx context.Context, tx meta.Tx, repo items.RepoRef, paths []string) (func(context.Context) error, error) {
	f, ok := h.d.lookup(repo.Format)
	if !ok {
		return nil, nil
	}
	l := formats.CapabilitiesOf(f).PackagesLocker
	if l == nil {
		return nil, nil
	}
	w, err := h.d.writerForEvent(tx, refOf(repo), repo.Format)
	if err != nil {
		return nil, err
	}
	noting := &notingWriter{PackageWriter: w}
	if err := l.LockPackages(ctx, tx, noting, refOf(repo), paths); err != nil {
		return nil, err
	}
	if len(noting.made) == 0 {
		return nil, nil
	}
	return func(ctx context.Context) error { return packages.DropUnused(ctx, tx, noting.made) }, nil
}

// notingWriter notes the package rows EnsureLocked made.
type notingWriter struct {
	formats.PackageWriter
	made []int64
}

func (w *notingWriter) EnsureLocked(ctx context.Context, repo formats.RepoRef, name, displayName string) (formats.PackageRef, bool, error) {
	ref, created, err := w.PackageWriter.EnsureLocked(ctx, repo, name, displayName)
	if created {
		w.made = append(w.made, int64(ref.ID))
	}
	return ref, created, err
}

func origin(o items.Origin) formats.Origin {
	if o == items.OriginFill {
		return formats.OriginFill
	}
	return formats.OriginUpload
}

// FilesSeam implements files.Formats over the registry: the generic layer asks the
// format of a repository to classify a path and to check an item before it is served.
type FilesSeam struct {
	host func() (formats.Host, error)
	d    Deps
	// lockers locks the package rows an ownership question is asked under, lockerOf outside of tests.
	lockers func(tx meta.Tx, prefix string) (packageLocker, error)
}

var _ files.Formats = (*FilesSeam)(nil)

// NewFilesSeam creates the seam. host returns the Host a ServeCheck reads through; it
// is asked when a request needs it, because the Host is built after the generic
// layer, which holds this seam.
func NewFilesSeam(host func() (formats.Host, error), d Deps) *FilesSeam {
	return &FilesSeam{host: host, d: d, lockers: lockerOf}
}

// Classify implements [files.Formats].
func (s *FilesSeam) Classify(repo repository.Repository, p repository.Cleaned) files.PathClass {
	f, ok := s.d.lookup(repo.Format)
	if !ok {
		return files.PathClass{}
	}
	info := f.Classify(p)
	return files.PathClass{
		Kind: info.Kind.RequestKind(), Package: info.Package, Version: info.Version, VersionInRow: info.VersionInRow,
		RoutingName: info.RoutingName, ByName: f.Descriptor().PatternSubject == formats.SubjectName,
	}
}

// RawDeploy implements [files.Formats]: /files/ deploys into a repository whose
// format has /files/ as its protocol. A format with a protocol of its own builds
// its documents from what that protocol receives, so a raw file or folder beside
// them would be content no document lists, or a path that blocks the protocol's
// next write; the files service takes nothing into its repositories (R-STOR-007,
// R-API-025, Q-ARCH-223). A format that publishes a file deployed through /files/
// itself (formats.RawDeployer, formats/npm.md R-NPM-036) gets that deploy from the
// files handler before the service is asked; the service is then reached only by
// the UI's content routes, and the refusal names both ways in. A format this
// replica does not know takes nothing either.
func (s *FilesSeam) RawDeploy(repo repository.Repository) error {
	f, ok := s.d.lookup(repo.Format)
	if ok && f.Descriptor().ServedAtFiles() {
		return nil
	}
	way, here := "the protocol of its format "+repo.Format, "/files/ does not deploy into it"
	if ok {
		d := f.Descriptor()
		way = "the " + d.DisplayName + " protocol under " + qname.ProtocolBase(d.ProtocolBasePath, repo.Name)
		if formats.CapabilitiesFor(d.ID).RawDeployer != nil {
			way += " and a package's deploy under /files/" + repo.Name.String() + "/"
			here = "this route does not deploy into it"
		}
	}
	return errs.E(errs.Conflict, errs.CodeConflict,
		"The repository "+repo.Name.String()+" takes content only through "+way+"; "+here+".")
}

// ChecksumSidecars implements [files.Formats]: the catalogue fact of the repository's format (storage.md R-STOR-010); a format this
// replica does not know answers none.
func (s *FilesSeam) ChecksumSidecars(repo repository.Repository) bool {
	f, ok := s.d.lookup(repo.Format)
	return ok && f.Descriptor().ChecksumSidecars
}

// CheckRemoval implements [files.Formats]: the ownership of R-AUTHZ-018 for every
// package the removed files belong to, under the package row lock and in the
// transaction of the removal, as the format's own routes ask it (npm's unpublish,
// Q-AUTHZ-161). The first refusal is the removal's. A package row the question made holds no version and goes again at once.
func (s *FilesSeam) CheckRemoval(ctx context.Context, tx meta.Tx, rm files.Removal) error {
	settle, err := s.askOwners(ctx, tx, rm, authz.Delete, func(_ []string, refusal *errs.Error) error { return refusal })
	if err != nil || settle == nil {
		return err
	}
	return settle(ctx)
}

// CheckRestore implements [files.Formats]: the ownership of R-AUTHZ-018 for every package the restored files belong to (R-STOR-023), asked
// as [FilesSeam.CheckRemoval] asks it. A refused package is the answer for its files alone; only an error that is no refusal fails.
func (s *FilesSeam) CheckRestore(ctx context.Context, tx meta.Tx, rm files.Removal) (items.CheckedOwners, error) {
	out := items.CheckedOwners{Refused: map[string]*errs.Error{}}
	settle, err := s.askOwners(ctx, tx, rm, authz.Deploy, func(paths []string, refusal *errs.Error) error {
		for _, p := range paths {
			out.Refused[p] = refusal
		}
		return nil
	})
	if err != nil {
		return items.CheckedOwners{}, err
	}
	out.Settle = settle
	return out, nil
}

// packageLocker takes the package row an ownership question is asked under, and removes those it made that hold no version
// ([packages.DropUnused]).
type packageLocker interface {
	EnsureLocked(ctx context.Context, repoID int64, name, displayName string) (packages.Ref, bool, error)
	DropUnused(ctx context.Context, ids []int64) error
}

// txLocker is the packageLocker of a transaction.
type txLocker struct {
	*packages.Writer
	tx meta.Tx
}

func (l txLocker) DropUnused(ctx context.Context, ids []int64) error {
	return packages.DropUnused(ctx, l.tx, ids)
}

func lockerOf(tx meta.Tx, prefix string) (packageLocker, error) {
	w, err := packages.NewWriter(tx, prefix)
	if err != nil {
		return nil, err
	}
	return txLocker{w, tx}, nil
}

// askOwners asks the ownership rule about a change of every package the files of rm belong to, once per package and under its row, and
// hands each refusal to refused with the files of the package; an error refused returns ends the questions. Ownership is checked in a
// local repository of a format with package names; a file the format places in no package asks nothing. An act that needs the question and
// cannot have it asked (no ownership rule bound on this replica, no index of a request) is refused. settle removes the package rows the
// questions made that hold no version; nil when they made none.
func (s *FilesSeam) askOwners(ctx context.Context, tx meta.Tx, rm files.Removal, a authz.Action, refused func(paths []string, refusal *errs.Error) error) (settle func(context.Context) error, err error) {
	if rm.Repo.Class != repository.Local {
		return nil, nil
	}
	f, ok := s.d.lookup(rm.Repo.Format)
	if !ok || !f.Descriptor().PackageNames {
		return nil, nil
	}
	of := map[string][]string{}
	for _, p := range rm.Files {
		if n := f.Classify(formats.Path{Path: p}).Package; n != "" {
			of[n] = append(of[n], p)
		}
	}
	switch {
	case len(of) == 0:
		return nil, nil
	case s.d.Ownership == nil:
		return nil, errs.E(errs.Internal, errs.CodeInternal, "Package ownership is not wired on this replica; the change is refused.")
	case rm.Index == nil:
		return nil, errs.E(errs.Internal, errs.CodeInternal, "Package ownership is decided for a request; this change has none.")
	}
	pw, err := s.lockers(tx, f.Descriptor().PropertyPrefix)
	if err != nil {
		return nil, err
	}
	ref := repoRef(rm.Repo)
	var made []int64
	// One lock order for every removal and restore, so two acts on overlapping packages wait for each other instead of deadlocking.
	for _, n := range slices.Sorted(maps.Keys(of)) {
		pkg, created, err := pw.EnsureLocked(ctx, ref.ID, n, n)
		if err != nil {
			return nil, err
		}
		if created {
			made = append(made, pkg.ID)
		}
		err = s.d.Ownership.EnforceTx(ctx, tx, OwnershipCheck{
			Index: rm.Index, Subject: rm.Subject,
			Coordinate: authz.Coordinate{
				Repository: rm.Repo.Name, Class: rm.Repo.Class, Format: rm.Repo.Format, Kind: authz.KindWrite,
				Package: n, Actions: []authz.Action{a},
			},
		})
		if e, ok := errs.As(err); ok && e.Kind == errs.Forbidden {
			err = refused(of[n], e)
		}
		if err != nil {
			return nil, err
		}
	}
	if len(made) == 0 {
		return nil, nil
	}
	return func(ctx context.Context) error { return pw.DropUnused(ctx, made) }, nil
}

// ServeCheck implements [files.Formats]: the format's check, for the stored marks only
// (ServeStored): /files/ never contacts an upstream.
func (s *FilesSeam) ServeCheck(ctx context.Context, repo repository.Repository, it items.Item) error {
	f, ok := s.d.lookup(repo.Format)
	if !ok {
		return nil
	}
	h, err := s.host()
	if err != nil {
		return err
	}
	ref := repoRef(repo)
	return f.ServeCheck(ctx, h, ref, formats.ItemRef{ID: it.ID, Repo: ref, Path: it.Path, Facts: it.Facts}, formats.ServeStored)
}

// ImageManifest implements [files.Formats]: the format's own answer (formats.ImageScanned); no path of another format holds an image's
// manifest.
func (s *FilesSeam) ImageManifest(repo repository.Repository, path string) (string, bool) {
	f, ok := s.d.lookup(repo.Format)
	if !ok {
		return "", false
	}
	i := formats.CapabilitiesOf(f).ImageScanned
	if i == nil {
		return "", false
	}
	return i.ImageManifest(formats.Path{Path: path})
}

// Unexposed implements [files.Formats]: what the format itself answers for its stored paths (formats.PathExposer: content under a digest no
// exposed version reaches, Q-EP-119, an RPM by its row's version, R-RPM-029), and for any other format a stored file whose path names no version ([hiddenPaths], Q-EP-78360).
func (s *FilesSeam) Unexposed(ctx context.Context, repo repository.Repository, x files.Exposure, paths []string) ([]bool, error) {
	f, ok := s.d.lookup(repo.Format)
	if !ok || x.View == nil {
		return nil, nil
	}
	p := formats.CapabilitiesOf(f).PathExposer
	if p == nil {
		return hiddenPaths(f, repo, x, paths), nil
	}
	h, err := s.host()
	if err != nil {
		return nil, err
	}
	return p.Unexposed(ctx, h, formats.ExposureQuery{
		Repo: repoRef(repo), Addressed: x.Addressed, Endpoint: x.Endpoint, Fingerprint: x.Fingerprint, View: x.View,
	}, paths)
}

// hiddenPaths says for each path of a file whether the rules of the exposure hide it where the format cuts versions (Q-EP-78360): a path
// that names no version is a document of many, which the protocol cuts before it answers and the raw view would show whole. An answer for the
// repository as a whole names none. The file of a version that only its row names (formats.PathInfo.VersionInRow) goes by that version
// (files.Exposure.RowVersions). A path whose version the rules spell otherwise is asked in their spelling, since the decision point
// took it as the path writes it. nil hides nothing: the format cuts no versions, or an endpoint exposes the addressed repository whole.
func hiddenPaths(f formats.Format, repo repository.Repository, x files.Exposure, paths []string) []bool {
	a := f.Exposure()
	if a == nil {
		return nil
	}
	dim, class := a.Dimensions(), repo.Class
	if x.Addressed != repo.Name {
		class = repository.Virtual // its rules decide what its members store
	}
	if _, whole := dim.Whole[class]; whole || !dim.Versions {
		return nil
	}
	canon := dim.VersionCanon
	if canon == nil {
		canon = f.Descriptor().VersionCanon
	}
	out := make([]bool, len(paths))
	for i, path := range paths {
		info := f.Classify(formats.Path{Path: path})
		version := info.Version
		if info.VersionInRow {
			version = x.RowVersions[path]
		}
		if version == "" {
			out[i] = dim.RepositoryPaths == nil || !dim.RepositoryPaths(path)
			continue
		}
		asked := version
		if canon != nil {
			if v, ok := canon.Canonical(version); ok {
				asked = v
			}
		}
		if info.VersionInRow || asked != version {
			out[i] = !x.View.Version(info.Package, asked)
		}
	}
	return out
}

// DeliverySubject implements [files.Formats]: what the delivery rules decide a stored file by, read from the facts of its lookup where
// the file's name does not carry it (servefacts.FileSubject, R-DEB-036) or from the version its row names (formats.PathInfo.VersionInRow).
func (s *FilesSeam) DeliverySubject(repo repository.Repository, path, pkg string, facts servefacts.Facts) servefacts.Subject {
	f, ok := s.d.lookup(repo.Format)
	if !ok {
		return servefacts.Subject{Package: pkg}
	}
	p := formats.Path{Path: path}
	info := f.Classify(p)
	return servefacts.FileSubject(serveKeyOf(repoRef(repo), p), pkg, info.Version, info.Unnamed, info.VersionInRow, facts)
}

// ServeFactsKey implements [files.Formats]: the rows the format's ServeCheck decides on for a path, read by the item lookup.
func (s *FilesSeam) ServeFactsKey(repo repository.Repository, path string) servefacts.Key {
	return serveKeyOf(repoRef(repo), formats.Path{Path: path})
}
