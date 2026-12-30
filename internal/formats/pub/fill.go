package pub

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/pub/archive"
	"github.com/guided-traffic/quader/internal/formats/pub/names"
	"github.com/guided-traffic/quader/internal/formats/pub/pubver"
	"github.com/guided-traffic/quader/internal/formats/pub/rows"
	"github.com/guided-traffic/quader/internal/workmem"
)

// What a remote records of an archive it stores (R-PUB-015, R-PUB-016, Q-PUB-33): the archive read as a publish reads it (InspectFill),
// then in the fill's transaction the version with the archive as its lead and the search's attributes of its pubspec, the dependencies,
// the archive's properties, and the version's row with its pubspec, the README, CHANGELOG and license kept of it, the stored archive's
// SHA-256 and the time and the retraction its listing names, so that the screens, the search, the dependents, the held versions of the
// listing and the cleanup rules see a remote's archives as a local's. An archive nothing
// held to a SHA-256, as its listing named none, carries the property pub.unchecked. An archive read to its end whose pubspec.yaml alone
// Quader does not take gets the minimal row of its listing's facts (Q-PUB-44): its name and version from the path, the listing's pubspec
// (which the attributes and the dependencies are read from), the SHA-256 and the publish time, no texts and no fact the archive alone
// gives, and the property pub.unread with the reader's code. Any other archive the reader refuses is not stored (Q-PUB-62). No event is
// recorded and nothing is claimed: no one in Quader published anything.
//
//	archive fill ─▶ InspectFill: the stored listing's facts, which OnCommit takes while the listing is the same one (R-ARCH-019)
//	                 archive.Read, the pubspec names the path's package and version ─▶ OnCommit: the package, the version,
//	                                                                    the properties, the row, the stored listing's facts mirrored
//	                 the pubspec alone is not one Quader takes ─▶ OnCommit: the same, the row of the stored listing's entry, pub.unread
//	                 another package or version, a broken rule, a crossed bound ─▶ 502, nothing stored

// propUnchecked marks a remote's archive that nothing held to a checksum before it was stored (R-PUB-016); propUnread one whose pubspec
// Quader did not read, with the code of the refusal (Q-PUB-44).
const (
	propUnchecked = "pub.unchecked"
	propUnread    = "pub." + formats.PropertyUnread
)

// remoteStore is what a remote reads and writes through the data port beyond a local's (Store).
type remoteStore interface {
	// StoredListing reads the upstream listing a remote stores at path, outside every transaction, whole and verified against its digest;
	// found is false when none is stored or it is larger than limit. sum is what ListingDigest answers for it.
	StoredListing(ctx context.Context, repoID int64, path string, limit int64) (doc []byte, sum [32]byte, found bool, err error)
	// ListingDigest is the digest of the listing a remote stores at path, in tx: zero when it is not stored. The listing's row stays held
	// until tx ends, against its next fill: call it before the package's row is locked (architecture.md Q-ARCH-150140).
	ListingDigest(ctx context.Context, tx formats.Tx, repoID int64, path string) ([32]byte, error)
	// MirrorListing writes what an upstream's listing says into the rows of the package name of the fold (names.Fold), where the remote
	// holds it in that spelling, in tx: the discontinuation, and the retraction of each version it names. A package the remote holds no
	// row of is left alone.
	MirrorListing(ctx context.Context, tx formats.Tx, repoID int64, fold, name string, l rows.Listed) error
}

// filledArchive travels from InspectFill to OnCommit as the inspection's payload: the archive read, or, for one whose pubspec Quader does
// not take, the version of its path and the code of the pubspec's refusal.
type filledArchive struct {
	a      archive.Archive
	v      pubver.Version
	unread string
	// listing is what the listing the remote stores says of the version and of the package.
	listing formats.DocumentRead[listingFacts]
}

// listingFacts are what a commit takes of a stored listing: the entry of the archive's version, in for one it names, and the marks of every
// version, nil for a listing that names none.
type listingFacts struct {
	entry upstreamEntry
	in    bool
	marks *rows.Listed
}

// InspectsFill implements [formats.FillInspector]: every archive a remote fetches.
func (remoteAdapter) InspectsFill(p formats.Path) bool {
	_, _, ok := parseArchivePath(p.Path)
	return ok && !p.Folder
}

// InspectFill implements [formats.FillInspector] (R-PUB-004, Q-PUB-33): the archive read within the format's bounds after the engine held
// it to its listing's archive_sha256. An archive whose pubspec names another package than its path, or a version that is not equal to the
// path's under pub's equality (pubver.Equal, Q-PUB-60), is 502 upstream_package_mismatch and is not stored. The version is recorded as
// the path spells it, which is the listing's spelling: the pubspec of 0.0.1 may say 0.0.01, and the listing's facts and the served
// listing find a version by the listing's text. An archive that breaks a rule or crosses a bound is refused (refusedArchive): the reader
// stops there, so what follows is not known (Q-PUB-62). One read to its end whose pubspec.yaml alone Quader does not take, past its
// bound, no YAML of pub's or with a name or a version pub refuses, is stored as it came with the minimal row of its listing (Q-PUB-44).
func (a remoteAdapter) InspectFill(ctx context.Context, rc formats.RemoteContext, p formats.Path, sp formats.Spooled) (*formats.Inspection, error) {
	name, version, ok := parseArchivePath(p.Path)
	if !ok || p.Folder {
		return nil, nil
	}
	asked, err := pubver.Parse(version)
	if err != nil {
		return nil, err
	}
	body, err := sp.Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = body.Close() }()
	ar, err := archive.Read(ctx, body, a.f.limits())
	if err != nil && !errors.Is(err, archive.ErrPubspec) {
		return nil, refusedArchive(p.Path, err)
	}
	var v pubver.Version
	if err == nil {
		v, err = identity(ar.Pubspec)
	}
	if err != nil {
		e, ok := errs.As(err)
		if !ok {
			return nil, err
		}
		return &formats.Inspection{Package: name, Version: version, Payload: &filledArchive{
			v: asked, unread: e.Code, listing: storedFacts(ctx, rc, name, version),
		}}, nil
	}
	if ar.Pubspec.Name != name || !pubver.Equal(v, asked) {
		return nil, errs.E(errs.UpstreamFailed, errs.CodeUpstreamPackageMismatch,
			"The upstream's archive at "+p.Path+" is the archive of "+ar.Pubspec.Name+" "+ar.Pubspec.Version+"; it is not stored.")
	}
	ar.Pubspec.Version = version // the listing's spelling; the pubspec's JSON, which the row keeps, stays as written
	return &formats.Inspection{Package: name, Version: version, Properties: properties(ar.Pubspec), Payload: &filledArchive{
		a: ar, v: asked, listing: storedFacts(ctx, rc, name, version),
	}}, nil
}

// refusedArchive is the 502 of an upstream's archive the reader refuses: content_refused for a rule, upstream_item_too_large for a bound,
// both classed as Quader's own refusal, which no further attempt changes (Q-PUB-63, R-UI-299). The reader's error stays the cause. The end
// of the context, the memory guard's refusal and a failure of the spool pass through.
func refusedArchive(at string, err error) error {
	e, ok := errs.As(err)
	if !ok || e.Kind != errs.Unprocessable && e.Kind != errs.TooLarge {
		return err
	}
	code := errs.CodeContentRefused
	if crossedBound(err) {
		code = errs.CodeUpstreamItemTooLarge
	}
	return errs.E(errs.UpstreamFailed, code, "Quader refused the upstream's archive at "+at+"; it is not stored. "+e.Detail, errs.WithCause(err))
}

// crossedBound says that a bound is under the refusal of archive.Read, which answers pub_invalid_archive for a rule and a bound alike.
func crossedBound(err error) bool {
	for e, ok := errs.As(err); ok; e, ok = errs.As(e.Err) {
		if e.Kind == errs.TooLarge {
			return true
		}
	}
	return false
}

// commitFill records an archive a remote stored. An archive of a name the remote holds in another spelling records nothing: an upstream
// serves one spelling per name, so it is an archive of a name the upstream renamed. An archive whose pubspec Quader does not read and whose
// version the stored listing no longer names records nothing either: without the listing's pubspec it has no row to write (a listing
// refreshed between the gate and the commit).
func (f *Format) commitFill(ctx context.Context, tx formats.Tx, c formats.CommitEvent) error {
	if c.Inspection == nil {
		return nil
	}
	fa, ok := c.Inspection.Payload.(*filledArchive)
	if !ok {
		return nil
	}
	st, err := portOf(c.Data)
	if err != nil {
		return err
	}
	name, version := c.Inspection.Package, c.Inspection.Version
	// The listing's row before the package's, as the listing's own fill takes them: that fill waits for this one and then finds the version.
	up, err := fa.listing.Of(st.ListingDigest(ctx, tx, c.Repo.ID, listingPath(name)))
	if err != nil || fa.unread != "" && !up.in {
		return err
	}
	// The package row lock, then the fold's row, in the order of a publish.
	pkg, _, err := c.Packages.EnsureLocked(ctx, c.Repo, name, name)
	if err != nil {
		return err
	}
	if held, err := st.LockPackage(ctx, tx, c.Repo.ID, names.Fold(name), name); err != nil || held != name {
		return err
	}
	listed := up.entry
	live, err := c.Packages.Versions(ctx, pkg)
	if err != nil {
		return err
	}
	// The pubspec the row keeps: the archive's, or for one Quader does not read the listing's (Q-PUB-44), which the search's attributes and
	// the dependencies are read from too.
	spec := fa.a.Pubspec.JSON
	if fa.unread != "" {
		spec = listed.pubspec
	}
	id, err := joinFilled(ctx, c, pkg, live, version, spec)
	if err != nil {
		return err
	}
	if err := st.PutVersionFacts(ctx, tx, int64(id), spec); err != nil {
		return err
	}
	_, at, err := c.Packages.BumpRevision(ctx, pkg)
	if err != nil {
		return err
	}
	row := rows.Version{
		RepoID: c.Repo.ID, Fold: names.Fold(name), Name: name, Version: version, Canonical: fa.v.Canonical(), SortKey: pubver.Key(version),
		Size: c.Size, Pubspec: spec, State: rows.StateLive, PublishedAt: at,
	}
	props := map[string]string{"pub.name": name, "pub.version": version}
	if fa.unread != "" {
		// The listing's facts alone (Q-PUB-44): the pubspec dart pub reads, no text and no constraint of the archive.
		props[propUnread] = fa.unread
	} else {
		row.SDK, row.Flutter = fa.a.Pubspec.SDK, fa.a.Pubspec.Flutter
		row.Readme, row.Changelog, row.License = text(fa.a.Readme), text(fa.a.Changelog), text(fa.a.License)
		props = properties(fa.a.Pubspec)
	}
	if !heldToListing(c) {
		props[propUnchecked] = "true"
	}
	if err := c.Packages.SetProperties(ctx, c.Item, props); err != nil {
		return err
	}
	copy(row.SHA256[:], c.Digests.SHA256)
	switch {
	case up.in && !listed.published.IsZero():
		row.PublishedAt = listed.published
	case c.Reread:
		if row.PublishedAt, err = storedSince(ctx, st, tx, row, at); err != nil {
			return err
		}
	}
	if err := st.PutVersion(ctx, tx, row); err != nil {
		return err
	}
	if up.marks == nil {
		return nil
	}
	return st.MirrorListing(ctx, tx, c.Repo.ID, names.Fold(name), name, *up.marks)
}

// storedSince is when the live version of row was recorded, which a second read of its archive does not change (CommitEvent.Reread); at for
// one without a row.
func storedSince(ctx context.Context, st Store, tx formats.Tx, row rows.Version, at time.Time) (time.Time, error) {
	held, err := st.Versions(ctx, tx, row.RepoID, row.Fold)
	if err != nil {
		return at, err
	}
	for _, v := range held {
		if v.State == rows.StateLive && v.Canonical == row.Canonical {
			return v.PublishedAt, nil
		}
	}
	return at, nil
}

// joinFilled links the archive to the live version of its string, or creates the version with the archive as its lead and the search's
// attributes of its pubspec; it returns the version. A second read of the version's lead (CommitEvent.Reread) writes its attributes again: the
// first one's were the listing's.
func joinFilled(ctx context.Context, c formats.CommitEvent, pkg formats.PackageRef, live []formats.VersionRow, version string, spec []byte) (formats.VersionID, error) {
	for _, v := range live {
		if v.Version != version {
			continue
		}
		if err := c.Packages.LinkItem(ctx, c.Item, v.ID, v.LeadItem == 0); err != nil || !c.Reread || v.LeadItem != c.Item.ID {
			return v.ID, err
		}
		return v.ID, c.Packages.SetVersionAttributes(ctx, v.ID, versionAttributes(spec))
	}
	return c.Packages.InsertVersion(ctx, pkg, formats.NewVersion{
		Version: version, DisplayVersion: version, LeadItem: &c.Item, Attributes: versionAttributes(spec), CreatedBy: c.Actor,
	})
}

// heldToListing says that the engine held this fill to the archive_sha256 its listing announced (BeforeArtifact, ChecksumAlwaysVerified):
// the SHA-256 it verified is the stored one's. It reads the check the fill passed (CommitEvent.Verified), never the stored listing, which
// another request may have refreshed since the gate read it.
func heldToListing(c formats.CommitEvent) bool {
	return len(c.Verified.SHA256) == sha256.Size && bytes.Equal(c.Verified.SHA256, c.Digests.SHA256)
}

// storedFacts reads what the listing the remote stores of name says of version.
func storedFacts(ctx context.Context, rc formats.RemoteContext, name, version string) (read formats.DocumentRead[listingFacts]) {
	if rc.PassesThrough {
		return read
	}
	st, err := portOf(rc.Data)
	if err != nil {
		read.Err = err
		return read
	}
	m := readMeter(ctx)
	defer m.Release()
	up, sum, err := storedListing(ctx, m, st, rc.Repo.NumericID(), name)
	read.SHA256, read.Err = sum, err
	if err != nil {
		return read
	}
	e, in := up.entry(version)
	e.pubspec = bytes.Clone(e.pubspec) // the entry, not the listing it lies in, waits for the commit
	read.Value.entry, read.Value.in = e, in
	if len(up.entries) > 0 {
		marks := up.listed()
		read.Value.marks = &marks
	}
	return read
}

// storedListing reads the upstream listing the remote stores of name, charged to m, and its digest: an empty one where none is stored or it
// does not read, which names no version.
func storedListing(ctx context.Context, m *workmem.Meter, st Store, repoID int64, name string) (*upstreamListing, [32]byte, error) {
	doc, sum, found, err := st.StoredListing(ctx, repoID, listingPath(name), MaxDocumentBytes)
	if err != nil || !found {
		return &upstreamListing{name: name}, sum, err
	}
	up, err := readUpstreamListing(m, doc, name)
	if e, ok := errs.As(err); ok && e.Kind == errs.UpstreamFailed {
		return &upstreamListing{name: name}, sum, nil // it names no version; the archive is recorded without its facts
	}
	return up, sum, err // the memory guard's refusal, not the document's
}
