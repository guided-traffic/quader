package hex

import (
	"context"
	"strconv"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/hex/rows"
	"github.com/guided-traffic/quader/internal/formats/hex/tarball"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// What a remote records of a file it fetches (R-HEX-017): the engine held a tarball to the outer checksum of the verified Package; the
// tarball is then read within R-HEX-005's bounds and its inner checksum held to the release's, and in the fill's transaction the release's
// row takes the item, the metadata the screens show and the README. No event is recorded and nothing is claimed: no one in Quader
// published anything.

// filledTarball travels from InspectFill to OnCommit as the inspection's payload.
type filledTarball struct{ release rows.Release }

// InspectsFill implements [formats.FillInspector]: every tarball a remote fetches.
func (remoteAdapter) InspectsFill(p formats.Path) bool {
	k, _ := upstreamKind(p)
	return k == fileTarball
}

// InspectFill implements [formats.FillInspector]: the tarball read as the client reads it (tarball.ReadPublished, Q-HEX-73). One that does
// not read, or whose inner checksum, name or version is not the release's, is 502 and not stored; one past a bound carries the bound.
func (remoteAdapter) InspectFill(ctx context.Context, rc formats.RemoteContext, p formats.Path, sp formats.Spooled) (*formats.Inspection, error) {
	l := parsePath(p.Path)
	st, err := portOf(rc.Data)
	if err != nil {
		return nil, err
	}
	listed, found, err := st.Release(ctx, nil, rc.Repo.NumericID(), l.name, l.version)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, relisted(l.name, l.version)
	}
	body, err := sp.Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = body.Close() }()
	tb, err := tarball.ReadPublished(ctx, body, limits(untrusted.Limits{}))
	if err != nil {
		return nil, unreadTarball(p.Path, err)
	}
	md := &tb.Metadata
	switch {
	case tb.InnerChecksum != listed.InnerChecksum:
		return nil, otherTarball(p.Path, "its inner checksum is not the one the upstream's signed package lists")
	case md.Name != "" && md.Name != l.name, md.Version != "" && md.Version != l.version:
		return nil, otherTarball(p.Path, "its metadata names "+strconv.Quote(short(md.Name))+" "+strconv.Quote(short(md.Version)))
	}
	md.Name, md.Version = l.name, l.version // older tarballs name neither
	r, err := releaseRow(tb)
	if err != nil {
		return nil, err
	}
	r.Meta = plainMeta(r.Meta)
	r.Readme.Name = plainText(r.Readme.Name)
	return &formats.Inspection{Package: l.name, Version: l.version, Payload: &filledTarball{release: r}}, nil
}

// plainMeta is the metadata with its texts as a row can hold them: an old tarball's may hold anything, and no text of it decides anything.
// An app that is no application's name is left out (R-HEX-003).
func plainMeta(m rows.Meta) rows.Meta {
	m.App, m.Description, m.Elixir = appName(m.App), plainText(m.Description), plainText(m.Elixir)
	for i := range m.Licenses {
		m.Licenses[i] = plainText(m.Licenses[i])
	}
	for i := range m.BuildTools {
		m.BuildTools[i] = plainText(m.BuildTools[i])
	}
	for i := range m.Links {
		m.Links[i] = rows.Link{Name: plainText(m.Links[i].Name), URL: plainText(m.Links[i].URL)}
	}
	return m
}

// unreadTarball is the 502 of a tarball of the upstream Quader does not read: past a bound with the bound's mark, else naming the rule. A
// failure that is not the tarball's passes through.
func unreadTarball(path string, err error) error {
	e, ok := errs.As(err)
	switch {
	case ok && e.Kind == errs.TooLarge:
		return errs.E(errs.UpstreamFailed, errs.CodeUpstreamItemTooLarge, "Quader refused the upstream's "+path+": "+e.Detail+" It was not "+
			"stored.", errs.WithCause(err))
	case ok && e.Kind == errs.Unprocessable:
		return errs.E(errs.UpstreamFailed, errs.CodeUpstreamPackageMismatch, "The upstream's "+path+" is not a tarball Quader reads, so it was "+
			"not stored: "+e.Detail, errs.WithCause(err))
	}
	return err
}

// otherTarball is the 502 of a tarball that is not the release's.
func otherTarball(path, why string) error {
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamPackageMismatch, "The upstream's "+path+" is another tarball than its registry lists: "+
		why+". It was not stored.")
}

// relisted is the 503 of a file whose release changed at the upstream while it was fetched: the next request reads the package again.
func relisted(name, version string) error {
	return errs.E(errs.Unavailable, errs.CodeUnavailable, "The upstream changed "+short(name)+" "+short(version)+" while it was fetched; try "+
		"again.", errs.WithRetryAfter(time.Second))
}

// commitFill records a file a remote stored, in the transaction that stores it: a tarball becomes its release's version with the row's
// item, metadata and README, its dependencies and the documentation stored before it; a documentation joins its release.
func (f *Format) commitFill(ctx context.Context, tx formats.Tx, c formats.CommitEvent) error {
	st, err := portOf(c.Data)
	if err != nil {
		return err
	}
	l := parsePath(c.Path.Path)
	if l.kind == kindDocs {
		return commitFilledDocs(ctx, tx, st, c, l)
	}
	if c.Inspection == nil {
		return errs.E(errs.Internal, errs.CodeInternal, "hex: a tarball was stored uninspected")
	}
	fill, ok := c.Inspection.Payload.(*filledTarball)
	if !ok {
		return errs.E(errs.Internal, errs.CodeInternal, "hex: a tarball was stored uninspected")
	}
	r := fill.release
	r.RepoID, r.ItemID = c.Repo.ID, c.Item.ID
	// The package row lock first, in the order of a publish.
	pkg, _, err := c.Packages.EnsureLocked(ctx, c.Repo, r.Name, r.Name)
	if err != nil {
		return err
	}
	held, err := st.HoldRelease(ctx, tx, r)
	switch {
	case err != nil:
		return err
	case !held:
		return relisted(r.Name, r.Version)
	}
	live, err := c.Packages.Versions(ctx, pkg)
	if err != nil {
		return err
	}
	ver, err := joinFilled(ctx, c, pkg, live, r.Version)
	if err != nil {
		return err
	}
	if err := st.PutDependencies(ctx, tx, int64(ver)); err != nil {
		return err
	}
	if err := joinHeldDocs(ctx, tx, st, c, r.Name, r.Version, ver); err != nil {
		return err
	}
	_, _, err = c.Packages.BumpRevision(ctx, pkg)
	return err
}

// joinFilled links the tarball to the live version of its string, or creates the version with the tarball as its lead.
func joinFilled(ctx context.Context, c formats.CommitEvent, pkg formats.PackageRef, live []formats.VersionRow, version string) (formats.VersionID, error) {
	for _, v := range live {
		if v.Version == version {
			return v.ID, c.Packages.LinkItem(ctx, c.Item, v.ID, v.LeadItem == 0)
		}
	}
	return c.Packages.InsertVersion(ctx, pkg, formats.NewVersion{Version: version, DisplayVersion: version, LeadItem: &c.Item, CreatedBy: c.Actor})
}

// joinHeldDocs links the documentation the remote stored before the tarball to the tarball's version (R-HEX-013): a client may fetch the
// one without the other.
func joinHeldDocs(ctx context.Context, tx formats.Tx, st Store, c formats.CommitEvent, name, version string, ver formats.VersionID) error {
	r, found, err := st.Release(ctx, tx, c.Repo.ID, name, version)
	if err != nil || !found || r.DocsItem == 0 {
		return err
	}
	return c.Packages.LinkItem(ctx, formats.ItemRef{ID: r.DocsItem, Repo: c.Repo, Path: DocsPath(name, version)}, ver, false)
}

// commitFilledDocs records the documentation a remote stored (R-HEX-013, R-HEX-017): under the package's lock, which every writer of the
// package takes first, the release's row names it, and it joins the release's version when the remote holds the tarball.
func commitFilledDocs(ctx context.Context, tx formats.Tx, st Store, c formats.CommitEvent, l location) error {
	pkg, _, err := c.Packages.EnsureLocked(ctx, c.Repo, l.name, l.name)
	if err != nil {
		return err
	}
	listed, err := st.SetDocs(ctx, tx, c.Repo.ID, l.name, l.version, c.Item.ID)
	switch {
	case err != nil:
		return err
	case !listed:
		return relisted(l.name, l.version)
	}
	live, err := c.Packages.Versions(ctx, pkg)
	if err != nil {
		return err
	}
	for _, v := range live {
		if v.Version == l.version {
			return c.Packages.LinkItem(ctx, c.Item, v.ID, false)
		}
	}
	return nil
}
