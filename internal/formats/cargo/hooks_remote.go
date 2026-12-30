package cargo

import (
	"bytes"
	"context"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cargo/crate"
	"github.com/guided-traffic/quader/internal/formats/cargo/index"
	"github.com/guided-traffic/quader/internal/formats/cargo/names"
	"github.com/guided-traffic/quader/internal/formats/cargo/rows"
	"github.com/guided-traffic/quader/internal/formats/cargo/semver"
	"github.com/guided-traffic/quader/internal/formats/catalog"
)

// What a remote records of what it stores (R-CARGO-015, R-CARGO-016, Q-CARGO-47): the row of a version whose .crate it stored, with the
// line as it came, so that the screens, the cleanup rules and the held lines see a remote's versions as a local's; and the upstream's
// later changes of that line, its yank above all, recorded on the row at each fill of the index file. No event is recorded: no one in
// Quader changed anything.
//
//	.crate fill (OnCommit)    ─▶ what InspectFill read of the .crate and of the stored index file, its line (remote_fill.go)
//	                              ─▶ another index file is stored by now: the fill is inspected again (formats.DocumentRead)
//	                              ─▶ the package, the version, the properties, the row
//	index file fill (OnFill)  ─▶ every live row whose line the file now lists otherwise ─▶ its line and its yanked, the revision

// commitFill records a .crate a remote stored: the crate's package row (its spelling the line's), the version as published with the
// .crate as its lead file, the facts the line and the .crate tell and the rows of its dependencies (R-API-086), the .crate's properties, and
// the version's row with the line, its yanked and the README. The line is the one the stored index file lists, which BeforeArtifact read the
// .crate's cksum from; a file that no longer lists it, or lists it with another cksum than the stored bytes were held to (the upstream dropped or
// replaced the version between the two), refuses the fill with 502, and the next request reads the file again. A remote claims nothing: a remote's crate is no publish.
func (f *Format) commitFill(ctx context.Context, tx formats.Tx, c formats.CommitEvent) error {
	name, v, ok := names.ParseCratePath(c.Path.Path)
	if !ok {
		return nil
	}
	st, err := portOf(c.Data)
	if err != nil {
		return err
	}
	if c.Reread {
		return rereadFill(ctx, tx, st, c, names.Canonical(name), semver.Canon(v))
	}
	fc := filled(c)
	// The index file's row before the crate's, as the file's own fill takes them: that fill waits for this one and then finds the version
	// (recordLines).
	l, err := fc.line.Of(st.IndexDigest(ctx, tx, c.Repo.ID, names.IndexPath(name)))
	if err != nil {
		return err
	}
	switch {
	case l == nil:
		return errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream's index file no longer lists "+name+" "+v+".")
	case len(c.Verified.SHA256) > 0 && !bytes.Equal(l.cksum[:], c.Verified.SHA256):
		return errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream's index file changed the checksum of "+name+" "+v+
			" after the file was checked; it is fetched again.")
	}
	pkg, _, err := c.Packages.EnsureLocked(ctx, c.Repo, names.Canonical(name), name)
	if err != nil {
		return err
	}
	row := rows.Version{
		RepoID: c.Repo.ID, Canonical: names.Canonical(name), Name: l.name, VersionCanon: l.versionCanon, Version: l.vers, Cksum: l.cksum,
		Line: l.stored(), Yanked: l.yanked, State: rows.StateLive,
	}
	props, err := describeFilled(&row, fc)
	if err != nil {
		return err
	}
	id, err := joinFilled(ctx, c, pkg, row)
	if err != nil {
		return err
	}
	if err := st.PutVersionFacts(ctx, tx, int64(id), row.Line); err != nil {
		return err
	}
	if err := c.Packages.SetProperties(ctx, c.Item, props); err != nil {
		return err
	}
	if err := st.PutVersion(ctx, tx, row); err != nil {
		return err
	}
	_, _, err = c.Packages.BumpRevision(ctx, pkg)
	return err
}

// describeFilled gives the row of a remote's .crate its facts and README from its line and what the fill read, and returns the .crate's
// properties.
func describeFilled(row *rows.Version, fc *filledCrate) (props map[string]string, err error) {
	parsed, err := index.ParseLine(row.Line)
	if err != nil {
		return nil, err
	}
	row.Facts, row.Readme, err = fc.facts(rows.Facts{Name: row.Name, Version: row.Version, RustVersion: parsed.RustVersion, Links: parsed.Links})
	props = properties(crate.Manifest{Name: row.Name, Version: row.Version, RustVersion: parsed.RustVersion, Links: parsed.Links})
	if fc.unread != "" {
		props[propUnread] = fc.unread
	}
	return props, err
}

// joinFilled links the .crate to the live version of its row, or creates the version with the .crate as its lead and the row's facts as its
// attributes; it returns the version.
func joinFilled(ctx context.Context, c formats.CommitEvent, pkg formats.PackageRef, row rows.Version) (formats.VersionID, error) {
	live, err := c.Packages.Versions(ctx, pkg)
	if err != nil {
		return 0, err
	}
	for _, r := range live {
		if semver.Canon(r.Version) == row.VersionCanon {
			if err := c.Packages.LinkItem(ctx, c.Item, r.ID, r.LeadItem == 0); err != nil {
				return 0, err
			}
			return r.ID, c.Packages.SetVersionAttributes(ctx, r.ID, row.Facts)
		}
	}
	return c.Packages.InsertVersion(ctx, pkg, formats.NewVersion{
		Version: row.Version, DisplayVersion: row.Version, LeadItem: &c.Item, Attributes: row.Facts, CreatedBy: c.Actor,
	})
}

// rereadFill records what a second read of a stored .crate found (CommitEvent.Reread, storage.md Q-STOR-8750): the facts and the README of its
// version, with the line the row keeps. The upstream may list the version no longer, so its index file is not read.
func rereadFill(ctx context.Context, tx formats.Tx, st Store, c formats.CommitEvent, canonical, versionCanon string) error {
	pkg, _, err := c.Packages.EnsureLocked(ctx, c.Repo, canonical, canonical)
	if err != nil {
		return err
	}
	row, found, err := st.Version(ctx, tx, c.Repo.ID, canonical, versionCanon)
	if err != nil {
		return err
	}
	if !found || row.State != rows.StateLive {
		return errs.E(errs.UpstreamFailed, errs.CodeUpstreamPackageMismatch, "The stored file "+c.Path.Path+" is no version the remote holds.")
	}
	props, err := describeFilled(&row, filled(c))
	if err != nil {
		return err
	}
	if _, err := joinFilled(ctx, c, pkg, row); err != nil {
		return err
	}
	if err := c.Packages.SetProperties(ctx, c.Item, props); err != nil {
		return err
	}
	return st.SetRemoteFacts(ctx, tx, c.Repo.ID, canonical, versionCanon, row.Facts, row.Readme)
}

// OnFill keeps the engine's order of fetches, records an index file's changed lines on the versions the remote holds (recordLines)
// and tells the merges of virtual repositories that the crate's file changed (R-REPO-020). A file older than the stored one, which the
// engine keeps, changes no row. config.json describes no crate.
func (remoteAdapter) OnFill(ctx context.Context, tx formats.Tx, ev formats.FillEvent) (formats.FillDecision, error) {
	fill, ok := ev.Prepared.Data.(indexFill)
	if !ok || ev.Packages == nil {
		return formats.FillByFetchTime, nil
	}
	if ev.StoredAt.IsZero() || !ev.StoredAt.After(ev.FetchedAt) {
		st, err := portOf(ev.Data)
		if err != nil {
			return formats.FillByFetchTime, err
		}
		if err := recordLines(ctx, tx, st, ev.Packages, ev.Repo, fill); err != nil {
			return formats.FillByFetchTime, err
		}
	}
	return formats.FillByFetchTime, ev.Packages.Notify(catalog.MetadataChangedArea, catalog.PackageChanged(ev.Repo.ID, fill.canonical))
}

// recordLines records the lines a fetched index file gives the versions the remote holds of its spelling (R-CARGO-016): a held version
// the file lists otherwise than its row (a yank or an unyank upstream, above all) takes the file's line and its yanked, in the file's
// fill transaction under the crate's lock, so that the screens mark the yank and a held line keeps the last one recorded. A version
// the file no longer lists keeps its row. A crate the remote holds nothing of has no row to change, and its package row is not
// created. A change raises the crate's revision, as a yank does.
func recordLines(ctx context.Context, tx formats.Tx, st Store, pw formats.PackageWriter, repo formats.RepoRef, fill indexFill) error {
	held, err := heldLines(ctx, tx, st, repo.ID, fill)
	if err != nil || len(held) == 0 {
		return err
	}
	byCanon := make(map[string]upstreamLine, len(fill.lines))
	for _, l := range fill.lines {
		if _, seen := byCanon[l.versionCanon]; !seen {
			byCanon[l.versionCanon] = l
		}
	}
	pkg, _, err := pw.EnsureLocked(ctx, repo, fill.canonical, held[0].Name)
	if err != nil {
		return err
	}
	held, err = heldLines(ctx, tx, st, repo.ID, fill) // again under the lock: a .crate stored meanwhile is held now
	if err != nil {
		return err
	}
	var changes []rows.RemoteLine
	for _, h := range held {
		vc := semver.Canon(h.Version)
		if l, ok := byCanon[vc]; ok && !bytes.Equal(l.raw, bytes.TrimSuffix(h.Line, []byte("\n"))) {
			changes = append(changes, rows.RemoteLine{VersionCanon: vc, Line: l.stored(), Yanked: l.yanked})
		}
	}
	if len(changes) == 0 {
		return nil
	}
	changed, err := st.SetRemoteLines(ctx, tx, repo.ID, fill.canonical, changes)
	if err != nil || !changed {
		return err
	}
	_, _, err = pw.BumpRevision(ctx, pkg)
	return err
}

// heldLines are the live rows of the crate whose spelling is the file's.
func heldLines(ctx context.Context, tx formats.Tx, st Store, repoID int64, fill indexFill) ([]rows.Line, error) {
	all, err := st.Lines(ctx, tx, repoID, fill.canonical)
	if err != nil {
		return nil, err
	}
	out := all[:0]
	for _, l := range all {
		if strings.ToLower(l.Name) == fill.lname {
			out = append(out, l)
		}
	}
	return out, nil
}
