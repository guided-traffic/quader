package packages

import (
	"bytes"
	"context"
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/scripttext"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/packages/scripts"
	itemprops "github.com/guided-traffic/quader/internal/properties"
	"github.com/guided-traffic/quader/internal/storedtext"
)

// bumpsKey is the slot of meta.Tx.Value that holds the revisions this
// transaction raised, by package id. The slot belongs to one attempt of the
// transaction: a retry starts empty and raises again.
type bumpsKey struct{}

// bumps is the record of one attempt of a transaction: the revision each raised
// package holds, the package refs the writers came to know, which the signal of a
// raise names, and the versions marked as holding fetched files that nobody took yet
// (TakeMarkedFetched).
type bumps struct {
	rev    map[int64]int64
	refs   map[int64]Ref
	marked []int64
}

var _ meta.Rewindable = (*bumps)(nil)

// Checkpoint implements meta.Rewindable: a raise rolled back to a savepoint (a copy's refused unit, storage.md Q-STOR-763) is forgotten
// with it, so a later unit of the same package raises the revision again instead of taking one the database no longer holds (Q-STOR-776).
func (b *bumps) Checkpoint() func() {
	rev, refs, marked := maps.Clone(b.rev), maps.Clone(b.refs), slices.Clone(b.marked)
	return func() { b.rev, b.refs, b.marked = rev, refs, marked }
}

func bumpsOf(tx meta.Tx) *bumps {
	if b, ok := tx.Value(bumpsKey{}).(*bumps); ok {
		return b
	}
	b := &bumps{rev: map[int64]int64{}, refs: map[int64]Ref{}}
	tx.SetValue(bumpsKey{}, b)
	return b
}

// Holds reports whether a writer of the transaction holds the row of the package, by its lock or by a raise of its revision: no other
// transaction stores a version of the package until this one ends.
func Holds(tx meta.Tx, pkg int64) bool {
	b, ok := tx.Value(bumpsKey{}).(*bumps)
	if !ok {
		return false
	}
	_, locked := b.refs[pkg]
	_, raised := b.rev[pkg]
	return locked || raised
}

// TakeMarkedFetched returns the stored versions that the transaction's writers marked as holding fetched files (LinkItem of a Fetched
// writer) since the last call.
func TakeMarkedFetched(tx meta.Tx) []int64 {
	b, ok := tx.Value(bumpsKey{}).(*bumps)
	if !ok {
		return nil
	}
	marked := b.marked
	b.marked = nil
	return marked
}

// Raised is called once for every package whose revision a transaction raised, at the
// moment of the first raise, with the transaction the writer is bound to. The host
// attaches the signal that evicts merged metadata early to it, so no format repeats
// the call (Q-ARCH-259). An error fails the write.
type Raised func(ctx context.Context, tx meta.Tx, pkg Ref) error

// Option configures a [Writer].
type Option func(*Writer)

// WithRaised sets the function called when a package is raised.
func WithRaised(fn Raised) Option { return func(w *Writer) { w.raised = fn } }

// WithDocuments makes the writer store, with a version and whenever its lead item changes, the digest of its lead item's content
// (package_versions.document_sha256): the version names that content, as a format whose version is fetched as its document declares
// (formats.FetchDocument, OCI). The list by content groups versions by it (api-and-ui.md Q-API-432, ADR-280).
func WithDocuments() Option { return func(w *Writer) { w.documents = true } }

// Copying makes the writer a copy's: a version it inserts arrived in its repository by a copy, a promotion or a move
// (package_versions.arrived_by copy, storage.md Q-STOR-810). upstream marks such a version as an upstream's (Version.Upstream). Any
// other writer's version is a fetch in a remote repository and an upload in a local one, and carries no mark.
func Copying(upstream bool) Option {
	return func(w *Writer) { w.copying, w.upstream = true, upstream }
}

// Fetched says of a copy's writer that the files it stores came out of a remote repository under their version's name and number: the
// version they arrive in, a new one or one the repository holds, is matched against public advisories whatever a claim says, for as long as
// it is stored (package_versions.fetched, vulnerability-scanning.md R-VULN-010).
func Fetched() Option { return func(w *Writer) { w.fetched = true } }

// Writer writes the package rows inside one transaction. Writers made for the same
// transaction share the record of which revisions were raised, so a revision is
// raised once per package per transaction however many writers (a hook of the
// item store, a format's own write) touch it.
type Writer struct {
	tx     meta.Tx
	qs     *q.Queries
	prefix string
	raised Raised
	// documents says that a version names its lead item's content (WithDocuments).
	documents bool
	// copying says that the writer is a copy's, and upstream that the version it brings is an upstream's (Copying).
	copying, upstream bool
	// fetched says that the copy brings files a remote fetched (Fetched).
	fetched bool
	// own are the packages the writer stores files of the repository's own in, by normalized name (Publishes).
	own map[string]bool
}

// NewWriter binds a writer to tx. propertyPrefix is the namespace SetProperties
// may write below ("npm."); "" refuses every property write.
func NewWriter(tx meta.Tx, propertyPrefix string, opts ...Option) (*Writer, error) {
	qs, err := queries(tx)
	if err != nil {
		return nil, err
	}
	w := &Writer{tx: tx, qs: qs, prefix: propertyPrefix}
	for _, o := range opts {
		o(w)
	}
	return w, nil
}

// known records the ref of a package the writer was handed or created.
func (w *Writer) known(pkg Ref) { bumpsOf(w.tx).refs[pkg.ID] = pkg }

// signalRaise tells the host that the transaction raised the package for the first
// time. The ref is the one a writer call carried, else the row's own.
func (w *Writer) signalRaise(ctx context.Context, id int64) error {
	if w.raised == nil {
		return nil
	}
	b := bumpsOf(w.tx)
	ref, ok := b.refs[id]
	if !ok {
		rows, err := w.qs.GetPackageRef(ctx, id)
		if err != nil {
			return err
		}
		if len(rows) != 1 {
			return errs.E(errs.Internal, errs.CodeInternal, "packages: the package row vanished under its lock")
		}
		ref = Ref{ID: rows[0].ID, RepoID: rows[0].RepoID, Name: rows[0].Name}
		b.refs[id] = ref
	}
	return w.raised(ctx, w.tx, ref)
}

// bump raises the revision of a package once per transaction and returns the
// revision this transaction owns.
func (w *Writer) bump(ctx context.Context, pkg int64) (rev int64, at time.Time, fresh bool, err error) {
	b := bumpsOf(w.tx)
	if rev, ok := b.rev[pkg]; ok {
		r, err := w.qs.ReadPackageRevision(ctx, pkg)
		if err != nil {
			return 0, time.Time{}, false, err
		}
		return rev, r.At.Time, false, nil
	}
	r, err := w.qs.BumpPackageRevision(ctx, pkg)
	if err != nil {
		return 0, time.Time{}, false, err
	}
	b.rev[pkg] = r.RevSeq
	if err := w.signalRaise(ctx, pkg); err != nil {
		return 0, time.Time{}, false, err
	}
	return r.RevSeq, r.At.Time, true, nil
}

func (w *Writer) touch(ctx context.Context, pkg int64) error {
	_, _, _, err := w.bump(ctx, pkg)
	return err
}

// EnsureLocked locks the package row of (repository, normalized name) FOR UPDATE
// and inserts it when it is missing. A package this call creates starts at
// revision 1, which counts as this transaction's raise; one that exists is not
// raised by being locked.
func (w *Writer) EnsureLocked(ctx context.Context, repoID int64, name, displayName string) (Ref, bool, error) {
	created, err := Insert(ctx, w.qs, repoID, name, displayName)
	if err != nil {
		return Ref{}, false, err
	}
	rows, err := w.qs.LockPackage(ctx, q.LockPackageParams{RepoID: repoID, Name: name})
	if err != nil {
		return Ref{}, false, err
	}
	if len(rows) != 1 {
		return Ref{}, false, errs.E(errs.Internal, errs.CodeInternal, "packages: the package row vanished under its lock")
	}
	r := rows[0]
	ref := Ref{ID: r.ID, RepoID: r.RepoID, Name: r.Name, RevSeq: r.RevSeq}
	w.known(ref)
	if created {
		bumpsOf(w.tx).rev[r.ID] = r.RevSeq
		if err := w.signalRaise(ctx, r.ID); err != nil {
			return Ref{}, false, err
		}
	}
	return ref, created, nil
}

// DropUnused removes those of the packages that hold no version, live or in the trash can. The caller's transaction made their rows
// (EnsureLocked's created), so no other transaction has seen them.
func DropUnused(ctx context.Context, tx meta.Tx, ids []int64) error {
	qs, err := queries(tx)
	if err != nil {
		return err
	}
	return qs.DropUnusedPackages(ctx, ids)
}

// LockPackageOf locks the package row of a version; ok is false for a version that does not exist.
func (w *Writer) LockPackageOf(ctx context.Context, version int64) (ref Ref, ok bool, err error) {
	rows, err := w.qs.LockPackageOfVersion(ctx, version)
	if err != nil || len(rows) == 0 {
		return Ref{}, false, err
	}
	ref = Ref{ID: rows[0].ID, RepoID: rows[0].RepoID, Name: rows[0].Name, RevSeq: rows[0].RevSeq}
	w.known(ref)
	return ref, true, nil
}

// Held locks the package row of (repository, normalized name) and lists its live versions; a name without a row holds none, and no row
// is made for it.
func (w *Writer) Held(ctx context.Context, repoID int64, name string) ([]Version, error) {
	rows, err := w.qs.LockPackage(ctx, q.LockPackageParams{RepoID: repoID, Name: name})
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return w.Versions(ctx, Ref{ID: rows[0].ID, RepoID: repoID, Name: name})
}

// Versions lists the live versions of a package.
func (w *Writer) Versions(ctx context.Context, pkg Ref) ([]Version, error) {
	rows, err := w.qs.ListLiveVersions(ctx, pkg.ID)
	if err != nil {
		return nil, err
	}
	out := make([]Version, len(rows))
	for i, r := range rows {
		out[i] = Version{
			ID: r.ID, Version: r.Version, DisplayVersion: r.DisplayVersion, LeadItem: r.LeadItemID,
			Attributes: r.Attributes, CreatedAt: r.CreatedAt.Time, CreatedBy: r.CreatedBy, Upstream: r.Upstream,
		}
	}
	return out, nil
}

// InsertVersion adds a version of a package and links its lead item. A live
// version of the same name is a conflict.
func (w *Writer) InsertVersion(ctx context.Context, pkg Ref, v NewVersion) (int64, error) {
	attrs, err := attributes(v.Attributes)
	if err != nil {
		return 0, err
	}
	if v.DisplayVersion == "" {
		v.DisplayVersion = v.Version
	}
	if len(v.SortKey) == 0 {
		return 0, errs.E(errs.Internal, errs.CodeInternal, "packages: a version without its sort key")
	}
	ids, err := w.qs.InsertPackageVersion(ctx, q.InsertPackageVersionParams{
		PackageID: pkg.ID, Version: v.Version, DisplayVersion: v.DisplayVersion, LeadItemID: v.LeadItem,
		Attributes: attrs, CreatedBy: v.CreatedBy, SortKey: v.SortKey, Prerelease: v.Prerelease, Document: w.documents,
		Copied: w.copying, Upstream: w.upstream, Fetched: w.fetched || w.upstream, Unlisted: v.Unlisted,
	})
	if err != nil {
		return 0, err
	}
	if len(ids) != 1 {
		return 0, errs.E(errs.Conflict, errs.CodeAlreadyExists, "The version already exists.")
	}
	if v.LeadItem != 0 {
		if _, err := w.qs.LinkItemToVersion(ctx, q.LinkItemToVersionParams{ItemID: v.LeadItem, VersionID: ids[0]}); err != nil {
			return 0, err
		}
	}
	return ids[0], w.touch(ctx, pkg.ID)
}

// TrashOrDeleteVersion trashes a version, or deletes its row when purge is set. One that lies in the trash already stays there as it is: a
// purge asks for that when another trashed file of the version is left (storage.md Q-STOR-858).
func (w *Writer) TrashOrDeleteVersion(ctx context.Context, version int64, purge bool) error {
	var (
		pkgs []int64
		err  error
	)
	if purge {
		pkgs, err = w.qs.DeletePackageVersion(ctx, version)
	} else {
		pkgs, err = w.qs.TrashPackageVersion(ctx, version)
	}
	if err != nil {
		return err
	}
	if len(pkgs) != 1 {
		return errs.E(errs.NotFound, errs.CodeNotFound, "The version does not exist.")
	}
	return w.touch(ctx, pkgs[0])
}

// KeepVersion reports whether a version one of whose files was removed holds a live file still. One that does and lost its lead with the
// removed file gets the first of them by path as its lead.
func (w *Writer) KeepVersion(ctx context.Context, version int64) (bool, error) {
	first, err := w.qs.FirstLiveFileOfVersion(ctx, version)
	if err != nil || len(first) == 0 {
		return false, err
	}
	if first[0].Led {
		return true, nil
	}
	pkgs, err := w.qs.SetLeadItem(ctx, q.SetLeadItemParams{ItemID: first[0].ID, VersionID: version, Document: w.documents})
	if err != nil {
		return false, err
	}
	for _, p := range pkgs {
		if err := w.touch(ctx, p); err != nil {
			return false, err
		}
	}
	return true, nil
}

// SetDisplayName gives an existing package of the repository another display name and raises its revision; changed is false for a
// package that does not exist or has the name already (ansible.md R-ANS-056: a role's owner and name arrive after its package).
func (w *Writer) SetDisplayName(ctx context.Context, repoID int64, name, displayName string) (bool, error) {
	if displayName == "" {
		return false, nil
	}
	_, displayFold, words := Folds(name, displayName)
	ids, err := w.qs.SetPackageDisplayName(ctx, q.SetPackageDisplayNameParams{
		RepoID: repoID, Name: name, DisplayName: displayName, DisplayFold: displayFold, SearchWords: words,
	})
	if err != nil || len(ids) == 0 {
		return false, err
	}
	return true, w.touch(ctx, ids[0])
}

// SetPackageAttributes replaces the attributes of a package.
func (w *Writer) SetPackageAttributes(ctx context.Context, pkg Ref, attrs json.RawMessage) error {
	a, err := attributes(attrs)
	if err != nil {
		return err
	}
	if _, err := w.qs.SetPackageAttributes(ctx, q.SetPackageAttributesParams{ID: pkg.ID, Attributes: a}); err != nil {
		return err
	}
	return w.touch(ctx, pkg.ID)
}

// SetVersionAttributes replaces the attributes of a version.
func (w *Writer) SetVersionAttributes(ctx context.Context, version int64, attrs json.RawMessage) error {
	a, err := attributes(attrs)
	if err != nil {
		return err
	}
	pkgs, err := w.qs.SetPackageVersionAttributes(ctx, q.SetPackageVersionAttributesParams{ID: version, Attributes: a})
	if err != nil {
		return err
	}
	if len(pkgs) != 1 {
		return errs.E(errs.NotFound, errs.CodeNotFound, "The version does not exist.")
	}
	return w.touch(ctx, pkgs[0])
}

// Publishes says that the writer stores files of the repository's own in the package of the normalized name: a version an item is linked
// to afterwards is no upstream's any more (Version.Upstream). A signature or a generated file is none, and its writer says nothing.
func (w *Writer) Publishes(name string) {
	if w.own == nil {
		w.own = map[string]bool{}
	}
	w.own[name] = true
}

// LinkItem attaches a live item to a version of its repository; lead makes it the
// version's lead item. It ends the upstream mark of the version of a package the
// writer Publishes in, and marks the version as one that holds fetched files when the
// writer brings them (Fetched).
func (w *Writer) LinkItem(ctx context.Context, item, version int64, lead bool) error {
	linked, err := w.qs.LinkItemToVersion(ctx, q.LinkItemToVersionParams{ItemID: item, VersionID: version})
	if err != nil {
		return err
	}
	if len(linked) != 1 {
		return errs.E(errs.NotFound, errs.CodeNotFound, "The item or the version does not exist in the repository.")
	}
	if linked[0].Upstream && w.own[linked[0].Name] {
		if err := w.qs.EndUpstreamVersion(ctx, version); err != nil {
			return err
		}
	}
	if w.fetched && !linked[0].Fetched {
		if err := w.qs.MarkVersionFetched(ctx, version); err != nil {
			return err
		}
		b := bumpsOf(w.tx)
		b.marked = append(b.marked, version)
	}
	if lead {
		if _, err := w.qs.SetLeadItem(ctx, q.SetLeadItemParams{ItemID: item, VersionID: version, Document: w.documents}); err != nil {
			return err
		}
	}
	return w.touch(ctx, linked[0].PackageID)
}

// ItemsWithProperty returns the value of the property key of each of the items that carries it, by item: a read of any namespace, which a
// copy asks of its source's items (storage.md R-STOR-019).
func (w *Writer) ItemsWithProperty(ctx context.Context, key string, items []int64) (map[int64]string, error) {
	rs, err := w.qs.ItemsWithProperty(ctx, q.ItemsWithPropertyParams{ItemIds: items, Key: key})
	if err != nil {
		return nil, err
	}
	out := make(map[int64]string, len(rs))
	for _, r := range rs {
		out[r.ItemID] = r.Value
	}
	return out, nil
}

// SetProperties replaces the properties of an item below the writer's namespace
// prefix; a key outside it is refused, a value longer than a property's is cut. The
// package the item belongs to, if any, changes with them.
func (w *Writer) SetProperties(ctx context.Context, item int64, props map[string]string) error {
	if w.prefix == "" {
		return errs.E(errs.Internal, errs.CodeInternal, "packages: this writer has no property namespace")
	}
	for k := range props {
		if !strings.HasPrefix(k, w.prefix) {
			return errs.E(errs.Internal, errs.CodeInternal, "packages: the property "+k+" is outside the namespace "+w.prefix)
		}
	}
	if err := w.qs.DeleteItemProperties(ctx, q.DeleteItemPropertiesParams{ItemID: item, Prefix: w.prefix}); err != nil {
		return err
	}
	if len(props) > 0 {
		doc, err := properties(props)
		if err != nil {
			return err
		}
		if err := w.qs.InsertItemProperties(ctx, q.InsertItemPropertiesParams{ItemID: item, Props: doc}); err != nil {
			return err
		}
	}
	pkgs, err := w.qs.GetItemPackage(ctx, item)
	if err != nil {
		return err
	}
	for _, p := range pkgs {
		if err := w.touch(ctx, p); err != nil {
			return err
		}
	}
	return nil
}

// SetScripts replaces what is known of the scripts of a package file the transaction stored (R-UI-221): read is false for a file that
// could not be read to the end of them.
func (w *Writer) SetScripts(ctx context.Context, item int64, read bool, list []scripttext.Script) error {
	return scripts.Put(ctx, w.qs, item, nil, read, list)
}

// BumpRevision raises the revision of the package (once per transaction) and
// returns it with the database clock read after the row lock. It is for a change
// that writes only the format's own side rows; every call above already raised it.
func (w *Writer) BumpRevision(ctx context.Context, pkg Ref) (rev int64, at time.Time, err error) {
	rev, at, _, err = w.bump(ctx, pkg.ID)
	return rev, at, err
}

// attributes validates a JSON object and returns it as text, cleaned of what the database refuses (Q-ARCH-1596); nothing is an empty
// object.
func attributes(raw json.RawMessage) (string, error) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		return "{}", nil
	}
	if raw[0] != '{' || !json.Valid(raw) {
		return "", errs.E(errs.Internal, errs.CodeInternal, "packages: attributes are a JSON object")
	}
	return string(storedtext.JSON(raw)), nil
}

// properties is the properties of an item as the JSON object the statement takes, cleaned as attributes are. A value is cut at the longest
// one the table holds: a property is shown and searched, and the file keeps the whole text (storage.md R-STOR-020).
func properties(props map[string]string) (string, error) {
	held := make(map[string]string, len(props))
	for k, v := range props {
		held[k] = storedtext.Cut(v, itemprops.MaxValueLength)
	}
	raw, err := json.Marshal(held)
	if err != nil {
		return "", err
	}
	return string(storedtext.JSON(raw)), nil
}
