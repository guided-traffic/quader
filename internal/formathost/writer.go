package formathost

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/formats/scripttext"
	"github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/packages"
	"github.com/guided-traffic/quader/internal/repository"
)

// OwnershipWrite says what a write is for the ownership rule (R-AUTHZ-018): a
// publish adds a version, a change of a dist-tag does not, and a first version
// creates the package and so claims it. It is the format contract's value.
type OwnershipWrite = formats.OwnershipWrite

// OwnershipCheck is what the host asks the ownership rule inside the commit
// transaction of a request (C-14): the index and the subject the request decides
// on, the coordinate of the package, and the kind of write.
type OwnershipCheck struct {
	Index      *authz.Index
	Subject    authz.Subject
	Coordinate authz.Coordinate
	Write      OwnershipWrite
}

// Ownership is the seam to the package-ownership rule of the decision point
// (R-AUTHZ-018, R-AUTHZ-015 re-check at commit). The composition root binds an
// adapter over authz.Ownership.EnforceTx; this package declares the seam because
// the rule lands in a package of its own. An error is the refusal
// (403 package_owned_by_other_owner), and it rolls the transaction back.
//
// Until a binding exists, [PackageWriter.Claim] refuses every call: a publish that
// cannot be checked is not allowed (fail closed).
type Ownership interface {
	EnforceTx(ctx context.Context, tx meta.Tx, chk OwnershipCheck) error
	// Precheck is the early, read-only form for a writer that decides before it reads a body:
	// it locks and claims nothing, and the commit decides again (authz.Ownership.PrecheckWrite).
	Precheck(ctx context.Context, chk OwnershipCheck) error
}

// AutoClaimer is the seam to the namespace auto claim of R-REPO-023 (C-15): it
// claims the package name for the repository's owner in the publish transaction
// when a claim rule asks for it, and returns what it did, which the audit event
// of the publish records. origin says whose name it is (repository.NameOrigin). by is the caller of the request, the actor of the claim's
// own event; checked is the membership the request's shadowing check of the name read
// (R-REPO-048), which the publish's pre-commit step confirms. The composition root binds
// it over repository.Routing.AutoClaim. Unbound, AutoClaim refuses (fail closed).
type AutoClaimer interface {
	AutoClaimTx(ctx context.Context, tx meta.Tx, repo repository.Repository, name string, origin repository.NameOrigin, by repository.Caller, checked repository.ShadowBasis) (repository.AutoClaimResult, error)
}

// RemoteRefuser decides the remote refusal of R-REPO-023: a remote repository answers
// 404 for a name a global namespace claim covers, also when it is addressed directly.
// RemoteRefusals is the refusal for many names of one remote: what it needs from the
// database is read before it returns, and the function it returns decides in memory.
// The composition root binds repository.Routing. Unbound, the
// refusal does not apply (a replica without the routing has no claims).
type RemoteRefuser interface {
	RemoteRefused(ctx context.Context, remote repository.Repository, name string, via *repository.Repository) (bool, error)
	RemoteRefusals(ctx context.Context, remote repository.Repository, via *repository.Repository) (func(name string) bool, error)
}

// Signaler attaches a signal to the transaction, published after the commit
// (cluster.Signals implements it).
type Signaler interface {
	Notify(tx meta.Tx, area, payload string)
}

// writerDeps are what a package writer needs beyond the rows.
type writerDeps struct {
	own     Ownership
	auto    AutoClaimer
	signals Signaler
	// remove removes items in the transaction; set for the writer of Host.Write.
	remove ItemRemover
	// check decides every file a removal of the request takes; set for the writer of Host.Write.
	check func(ctx context.Context, files []string) error
	// order is the sort key and the pre-release answer of the writer's format (Q-API-429).
	order versionOrder
	// areas are the notification areas the writer's format declared.
	areas []string
	// guard decides the paths a hook cascades to for the request's subject; set for the writer of Host.Write.
	guard func(ctx context.Context, paths []string) error
}

// writer implements formats.PackageWriter over the package rows of a transaction.
// req is the request it is bound to, nil for a writer of a fill or a job. bound is
// the repository the writer writes to: the request's, or the event's for a hook
// (Q-ARCH-260); nil binds none, which only a test or a caller that has not been
// moved to [Deps.writerForEvent] yet does.
type writer struct {
	w     *packages.Writer
	tx    meta.Tx
	d     writerDeps
	req   *formats.Request
	bound *formats.RepoRef
}

var _ formats.PackageWriter = (*writer)(nil)

// owns refuses a repository other than the one the writer is bound to: a format
// names its own repository only, and a write to another is a defect, not a request
// a client can cause.
func (w *writer) owns(repo formats.RepoRef) error {
	if w.bound == nil || w.bound.ID == repo.ID {
		return nil
	}
	return errs.E(errs.Internal, errs.CodeInternal, "A format wrote to a repository other than the one its request or event is bound to.",
		errs.WithCause(fmt.Errorf("repository %q (id %d) is not %q (id %d)", repo.Name, repo.ID, w.bound.Name, w.bound.ID)))
}

func (w *writer) EnsureLocked(ctx context.Context, repo formats.RepoRef, name, displayName string) (formats.PackageRef, bool, error) {
	if err := w.owns(repo); err != nil {
		return formats.PackageRef{}, false, err
	}
	ref, created, err := w.w.EnsureLocked(ctx, repo.ID, name, displayName)
	if err != nil {
		return formats.PackageRef{}, false, err
	}
	return packageRef(repo, ref), created, nil
}

func (w *writer) LockPackageOf(ctx context.Context, v formats.VersionID) (formats.PackageRef, bool, error) {
	ref, ok, err := w.w.LockPackageOf(ctx, int64(v))
	if err != nil || !ok {
		return formats.PackageRef{}, false, err
	}
	repo := formats.RepoRef{ID: ref.RepoID}
	if err := w.owns(repo); err != nil {
		return formats.PackageRef{}, false, err
	}
	if w.bound != nil {
		repo = *w.bound
	}
	return packageRef(repo, ref), true, nil
}

func packageRef(repo formats.RepoRef, r packages.Ref) formats.PackageRef {
	return formats.PackageRef{ID: formats.PackageID(r.ID), Repo: repo, Name: r.Name, RevSeq: formats.RevSeq(r.RevSeq)}
}

func pkgRef(p formats.PackageRef) packages.Ref {
	return packages.Ref{ID: int64(p.ID), RepoID: p.Repo.ID, Name: p.Name, RevSeq: int64(p.RevSeq)}
}

func (w *writer) Versions(ctx context.Context, pkg formats.PackageRef) ([]formats.VersionRow, error) {
	vs, err := w.w.Versions(ctx, pkgRef(pkg))
	if err != nil {
		return nil, err
	}
	return versionRows(vs), nil
}

func versionRows(vs []packages.Version) []formats.VersionRow {
	out := make([]formats.VersionRow, len(vs))
	for i, v := range vs {
		out[i] = formats.VersionRow{
			ID: formats.VersionID(v.ID), Version: v.Version, DisplayVersion: v.DisplayVersion, LeadItem: v.LeadItem,
			Attributes: v.Attributes, CreatedAt: v.CreatedAt, CreatedBy: v.CreatedBy, Upstream: v.Upstream,
		}
	}
	return out
}

func (w *writer) InsertVersion(ctx context.Context, pkg formats.PackageRef, v formats.NewVersion) (formats.VersionID, error) {
	nv := packages.NewVersion{
		Version: v.Version, DisplayVersion: v.DisplayVersion, Attributes: v.Attributes, CreatedBy: v.CreatedBy,
		SortKey: w.d.order.key(v.Version), Prerelease: w.d.order.pre(v.Version) || v.Prerelease, Unlisted: v.Unlisted,
	}
	if v.LeadItem != nil {
		nv.LeadItem = v.LeadItem.ID
	}
	id, err := w.w.InsertVersion(ctx, pkgRef(pkg), nv)
	return formats.VersionID(id), err
}

func (w *writer) TrashOrDeleteVersion(ctx context.Context, v formats.VersionID, purge bool) error {
	return w.w.TrashOrDeleteVersion(ctx, int64(v), purge)
}

func (w *writer) KeepVersion(ctx context.Context, v formats.VersionID) (bool, error) {
	return w.w.KeepVersion(ctx, int64(v))
}

func (w *writer) SetDisplayName(ctx context.Context, repo formats.RepoRef, name, displayName string) (bool, error) {
	if err := w.owns(repo); err != nil {
		return false, err
	}
	return w.w.SetDisplayName(ctx, repo.ID, name, displayName)
}

func (w *writer) SetPackageAttributes(ctx context.Context, pkg formats.PackageRef, attrs json.RawMessage) error {
	return w.w.SetPackageAttributes(ctx, pkgRef(pkg), attrs)
}

func (w *writer) SetVersionAttributes(ctx context.Context, v formats.VersionID, attrs json.RawMessage) error {
	return w.w.SetVersionAttributes(ctx, int64(v), attrs)
}

func (w *writer) LinkItem(ctx context.Context, it formats.ItemRef, v formats.VersionID, lead bool) error {
	return w.w.LinkItem(ctx, it.ID, int64(v), lead)
}

func (w *writer) SetProperties(ctx context.Context, it formats.ItemRef, props map[string]string) error {
	return w.w.SetProperties(ctx, it.ID, props)
}

func (w *writer) SetScripts(ctx context.Context, it formats.ItemRef, read bool, list []scripttext.Script) error {
	return w.w.SetScripts(ctx, it.ID, read, list)
}

func (w *writer) BumpRevision(ctx context.Context, pkg formats.PackageRef) (formats.RevSeq, time.Time, error) {
	rev, at, err := w.w.BumpRevision(ctx, pkgRef(pkg))
	return formats.RevSeq(rev), at, err
}

// Claim decides ownership for the request this writer is bound to. A writer of no
// request - a fill, a job - decides none and refuses, as does a host with no
// ownership rule bound. What a publish links afterwards is a file of the repository's
// own: the version it joins is no upstream's any more (R-REPO-023).
func (w *writer) Claim(ctx context.Context, t formats.Target, ow formats.OwnershipWrite) error {
	if w.req == nil {
		return errs.E(errs.Internal, errs.CodeInternal, "Package ownership is decided for a request; this writer has none.")
	}
	if w.d.own == nil {
		return errs.E(errs.Internal, errs.CodeInternal, "Package ownership is not wired on this replica; the write is refused.")
	}
	if err := w.d.own.EnforceTx(ctx, w.tx, OwnershipCheck{
		Index: w.req.Index, Subject: w.req.Subject, Coordinate: coordinateOf(w.req, t, nil), Write: ow,
	}); err != nil {
		return err
	}
	if ow.Publish && w.w != nil {
		w.w.Publishes(normalizedName(w.req.Repo.Format, t.Package))
	}
	return nil
}

// normalizedName is a package name as the format normalizes it, the name itself where the rule refuses it.
func normalizedName(format, name string) string {
	if n, ok := catalog.Default().NormalizeName(format, name); ok {
		return n
	}
	return name
}

// AutoClaim applies the namespace auto claim of the request's repository, as the
// caller of the request, with the membership the request's shadowing check of the
// name read: the zero one when no check of the name ran, which the pre-commit step
// then confirms as a check that read no virtual repository (fail closed).
func (w *writer) AutoClaim(ctx context.Context, name string) (formats.AutoClaimResult, error) {
	if w.req == nil {
		return formats.AutoClaimResult{}, errs.E(errs.Internal, errs.CodeInternal, "The auto claim runs for a request; this writer has none.")
	}
	if w.d.auto == nil {
		return formats.AutoClaimResult{}, errs.E(errs.Internal, errs.CodeInternal, "The auto claim is not wired on this replica; the write is refused.")
	}
	by := repository.Caller{
		Actor: edge.ActorFrom(caller.PrincipalFrom(ctx)), Source: caller.SourceFrom(ctx), Endpoint: w.req.Subject.Endpoint,
	}
	st := stateOf(w.req)
	res, err := w.d.auto.AutoClaimTx(ctx, w.tx, *w.req.Repo, name, repository.OwnName, by, st.shadowBasis(*w.req.Repo, name))
	if err == nil {
		st.noteClaimed(*w.req.Repo, name, res.Created)
	}
	return res, err
}

// DeleteItems removes the files at the canonical paths of a repository in this
// transaction, as the actor of the request this writer is bound to (R-STOR-018): a
// person's protocol delete, which goes to the trash can of a local repository
// while it is enabled (storage.md Q-STOR-745).
func (w *writer) DeleteItems(ctx context.Context, repo formats.RepoRef, paths ...string) error {
	if w.req == nil || w.d.remove == nil {
		return errs.E(errs.Internal, errs.CodeInternal, "Items are removed for a request through Host.Write; this writer cannot.")
	}
	if err := w.owns(repo); err != nil {
		return err
	}
	if w.d.guard != nil {
		ctx = items.WithCascadeGuard(ctx, w.d.guard)
	}
	return w.d.remove.RemoveIn(ctx, w.tx, items.RemoveSpec{
		Repo:  items.RepoRef{ID: repo.ID, Name: repo.Name, Class: string(repo.Class), Format: string(repo.Format)},
		Paths: paths, Actor: edge.ActorFrom(caller.PrincipalFrom(ctx)), Source: caller.SourceFrom(ctx), Endpoint: w.req.Subject.Endpoint,
		Check: w.d.check, Trash: true,
	})
}

// Notify attaches a signal of an area the writer's format declared in
// Descriptor.NotifyAreas; the signal is published after the commit and a rollback
// sends none (R-ARCH-018). Any other area is a defect of the format. One
// (area, payload) pair is attached once per transaction, so a signal the writer
// raised for a package is not repeated by a format that names it again.
func (w *writer) Notify(area string, payload any) error {
	if !slices.Contains(w.d.areas, area) {
		return errs.E(errs.Internal, errs.CodeInternal, "The format did not declare the notification area "+area+".")
	}
	s, ok := payload.(string)
	if !ok {
		raw, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		s = string(raw)
	}
	notifyOnce(w.d.signals, w.tx, area, s)
	return nil
}

type notifiedKey struct{}

// notified are the signals a transaction attached, by area and payload. They rewind with a savepoint (meta.Rewindable), as the notes
// the signals wrote do, so a signal of a copy's refused unit does not keep a later unit's same signal from being attached (storage.md
// Q-STOR-776).
type notified map[[2]string]bool

var _ meta.Rewindable = notified(nil)

// Checkpoint implements meta.Rewindable.
func (n notified) Checkpoint() func() {
	saved := maps.Clone(n)
	return func() {
		clear(n)
		maps.Copy(n, saved)
	}
}

// notifyOnce attaches a signal to the transaction unless the same one is already
// attached. A replica without signals loses the wake-up; consumers validate their
// entries by revision.
func notifyOnce(sig Signaler, tx meta.Tx, area, payload string) {
	if sig == nil {
		return
	}
	seen, _ := tx.Value(notifiedKey{}).(notified)
	if seen == nil {
		seen = notified{}
		tx.SetValue(notifiedKey{}, seen)
	}
	k := [2]string{area, payload}
	if seen[k] {
		return
	}
	seen[k] = true
	sig.Notify(tx, area, payload)
}

// packageRaised is the function the package writer calls when a transaction raises a
// package: it attaches the early-eviction signal of the package once (Q-ARCH-259).
func packageRaised(sig Signaler) packages.Raised {
	return func(_ context.Context, tx meta.Tx, pkg packages.Ref) error {
		notifyOnce(sig, tx, catalog.MetadataChangedArea, catalog.PackageChanged(pkg.RepoID, pkg.Name))
		return nil
	}
}
