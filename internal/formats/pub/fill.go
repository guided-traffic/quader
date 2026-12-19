package pub

import (
	"bytes"
	"context"
	"crypto/sha256"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/pub/archive"
	"github.com/guided-traffic/quader/internal/formats/pub/names"
	"github.com/guided-traffic/quader/internal/formats/pub/pubver"
	"github.com/guided-traffic/quader/internal/formats/pub/rows"
)

// What a remote records of an archive it stores (R-PUB-015, R-PUB-016, Q-PUB-33): the archive read as a publish reads it (InspectFill),
// then in the fill's transaction the version with the archive as its lead, the archive's properties, and the version's row with its
// pubspec, the README, CHANGELOG and license kept of it, the stored archive's SHA-256 and the time and the retraction its listing names,
// so that the screens, the held versions of the listing and the cleanup rules see a remote's archives as a local's. An archive nothing
// held to a SHA-256, as its listing named none, carries the property pub.unchecked. No event is recorded and nothing is claimed: no one
// in Quader published anything.
//
//	archive fill ─▶ InspectFill: archive.Read, the path its pubspec's ─▶ OnCommit: the package, the version, the properties, the row,
//	                                                                    the stored listing's facts mirrored

// propUnchecked marks a remote's archive that nothing held to a checksum before it was stored (R-PUB-016).
const propUnchecked = "pub.unchecked"

// remoteStore is what a remote reads and writes through the data port beyond a local's (Store).
type remoteStore interface {
	// StoredListing reads the upstream listing a remote stores at path, in tx, whole and verified against its digest; found is false
	// when none is stored or it is larger than limit.
	StoredListing(ctx context.Context, tx formats.Tx, repoID int64, path string, limit int64) (doc []byte, found bool, err error)
	// MirrorListing writes what an upstream's listing says into the rows of the package name of the fold (names.Fold), where the remote
	// holds it in that spelling, in tx: the discontinuation, and the retraction of each version it names. A package the remote holds no
	// row of is left alone.
	MirrorListing(ctx context.Context, tx formats.Tx, repoID int64, fold, name string, l rows.Listed) error
}

// filledArchive travels from InspectFill to OnCommit as the inspection's payload.
type filledArchive struct {
	a archive.Archive
	v pubver.Version
}

// InspectsFill implements [formats.FillInspector]: every archive a remote fetches.
func (remoteAdapter) InspectsFill(p formats.Path) bool {
	_, _, ok := parseArchivePath(p.Path)
	return ok && !p.Folder
}

// InspectFill implements [formats.FillInspector] (R-PUB-004, Q-PUB-33): the archive read within the format's bounds after the engine held
// it to its listing's archive_sha256. An archive whose pubspec names another package or version than its path is 502
// upstream_package_mismatch and is not stored. One Quader does not read, beyond a bound or a rule of R-PUB-004, is stored as it came
// without a row (Q-PUB-41): the checksum held it, and the client reads it as the upstream serves it.
func (a remoteAdapter) InspectFill(ctx context.Context, _ formats.RemoteContext, p formats.Path, sp formats.Spooled) (*formats.Inspection, error) {
	if !a.InspectsFill(p) {
		return nil, nil
	}
	body, err := sp.Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = body.Close() }()
	ar, err := archive.Read(ctx, body, a.f.limits())
	var v pubver.Version
	if err == nil {
		v, err = identity(ar.Pubspec)
	}
	if err != nil {
		if e, ok := errs.As(err); ok && (e.Kind == errs.Unprocessable || e.Kind == errs.Invalid || e.Kind == errs.TooLarge) {
			return nil, nil
		}
		return nil, err
	}
	if want := archivePath(ar.Pubspec.Name, ar.Pubspec.Version); want != p.Path {
		return nil, errs.E(errs.UpstreamFailed, errs.CodeUpstreamPackageMismatch,
			"The upstream's archive at "+p.Path+" is the archive of "+ar.Pubspec.Name+" "+ar.Pubspec.Version+"; it is not stored.")
	}
	return &formats.Inspection{
		Package: ar.Pubspec.Name, Version: ar.Pubspec.Version, Properties: properties(ar.Pubspec), Payload: &filledArchive{a: ar, v: v},
	}, nil
}

// commitFill records an archive a remote stored. An archive InspectFill did not read records nothing, and so does one of a name the
// remote holds in another spelling: an upstream serves one spelling per name, so it is an archive of a name the upstream renamed.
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
	name, version := fa.a.Pubspec.Name, fa.a.Pubspec.Version
	// The package row lock first, then the fold's row, in the order of a publish.
	pkg, _, err := c.Packages.EnsureLocked(ctx, c.Repo, name, name)
	if err != nil {
		return err
	}
	if held, err := st.LockPackage(ctx, tx, c.Repo.ID, names.Fold(name), name); err != nil || held != name {
		return err
	}
	live, err := c.Packages.Versions(ctx, pkg)
	if err != nil {
		return err
	}
	if err := joinFilled(ctx, c, pkg, live, version); err != nil {
		return err
	}
	_, at, err := c.Packages.BumpRevision(ctx, pkg)
	if err != nil {
		return err
	}
	props := properties(fa.a.Pubspec)
	if !heldToListing(c) {
		props[propUnchecked] = "true"
	}
	if err := c.Packages.SetProperties(ctx, c.Item, props); err != nil {
		return err
	}
	row := rows.Version{
		RepoID: c.Repo.ID, Fold: names.Fold(name), Name: name, Version: version, Canonical: fa.v.Canonical(), SortKey: pubver.Key(version),
		Size: c.Size, Pubspec: fa.a.Pubspec.JSON, SDK: fa.a.Pubspec.SDK, Flutter: fa.a.Pubspec.Flutter, Readme: text(fa.a.Readme),
		Changelog: text(fa.a.Changelog), License: text(fa.a.License), State: rows.StateLive, PublishedAt: at,
	}
	copy(row.SHA256[:], c.Digests.SHA256)
	up, err := storedListing(ctx, st, tx, c.Repo.ID, name)
	if err != nil {
		return err
	}
	if e, ok := up.entry(version); ok && !e.published.IsZero() {
		row.PublishedAt = e.published
	}
	if err := st.PutVersion(ctx, tx, row); err != nil {
		return err
	}
	if len(up.entries) == 0 {
		return nil
	}
	return st.MirrorListing(ctx, tx, c.Repo.ID, names.Fold(name), name, up.listed())
}

// joinFilled links the archive to the live version of its string, or creates the version with the archive as its lead.
func joinFilled(ctx context.Context, c formats.CommitEvent, pkg formats.PackageRef, live []formats.VersionRow, version string) error {
	for _, v := range live {
		if v.Version == version {
			return c.Packages.LinkItem(ctx, c.Item, v.ID, v.LeadItem == 0)
		}
	}
	_, err := c.Packages.InsertVersion(ctx, pkg, formats.NewVersion{Version: version, DisplayVersion: version, LeadItem: &c.Item, CreatedBy: c.Actor})
	return err
}

// heldToListing says that the engine held this fill to the archive_sha256 its listing announced (BeforeArtifact, ChecksumAlwaysVerified):
// the SHA-256 it verified is the stored one's. It reads the check the fill passed (CommitEvent.Verified), never the stored listing, which
// another request may have refreshed since the gate read it.
func heldToListing(c formats.CommitEvent) bool {
	return len(c.Verified.SHA256) == sha256.Size && bytes.Equal(c.Verified.SHA256, c.Digests.SHA256)
}

// storedListing reads the upstream listing the remote stores of name in tx: an empty one where none is stored or it does not read, which
// names no version.
func storedListing(ctx context.Context, st Store, tx formats.Tx, repoID int64, name string) (*upstreamListing, error) {
	doc, found, err := st.StoredListing(ctx, tx, repoID, listingPath(name), MaxDocumentBytes)
	if err != nil || !found {
		return &upstreamListing{name: name}, err
	}
	up, err := readUpstreamListing(doc, name)
	if err != nil {
		return &upstreamListing{name: name}, nil //nolint:nilerr // a stored listing that does not read names no version; the archive is recorded without its facts
	}
	return up, nil
}
