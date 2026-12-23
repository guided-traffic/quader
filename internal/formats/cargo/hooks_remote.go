package cargo

import (
	"bytes"
	"context"
	"encoding/json"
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
//	.crate fill (OnCommit)    ─▶ the stored index file's line ─▶ the package, the version, the properties, the row
//	index file fill (OnFill)  ─▶ every live row whose line the file now lists otherwise ─▶ its line and its yanked, the revision

// commitFill records a .crate a remote stored: the crate's package row (its spelling the line's), the version as published with the
// .crate as its lead file, the facts the line tells and the rows of its dependencies (R-API-086), the .crate's properties, and the version's row with the line and its yanked. The
// line is the one the stored index file lists, which BeforeArtifact read the .crate's cksum from; a file that no longer lists it (the
// upstream dropped the version between the two) refuses the fill with 502, and the next request reads the file again. A remote claims
// nothing: a remote's crate is no publish.
func (f *Format) commitFill(ctx context.Context, tx formats.Tx, c formats.CommitEvent) error {
	name, v, ok := names.ParseCratePath(c.Path.Path)
	if !ok {
		return nil
	}
	st, err := portOf(c.Data)
	if err != nil {
		return err
	}
	doc, found, err := st.StoredIndex(ctx, tx, c.Repo.ID, names.IndexPath(name), MaxDocumentBytes)
	if err != nil {
		return err
	}
	var l upstreamLine
	if found {
		if l, found, err = findLine(doc, name, v); err != nil {
			return err
		}
	}
	if !found {
		return errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream's index file no longer lists "+name+" "+v+".")
	}
	line := l.stored()
	parsed, err := index.ParseLine(line)
	if err != nil {
		return err
	}
	canonical := names.Canonical(name)
	facts, err := json.Marshal(rows.Facts{Name: l.name, Version: l.vers, RustVersion: parsed.RustVersion, Links: parsed.Links})
	if err != nil {
		return err
	}
	pkg, _, err := c.Packages.EnsureLocked(ctx, c.Repo, canonical, l.name)
	if err != nil {
		return err
	}
	live, err := c.Packages.Versions(ctx, pkg)
	if err != nil {
		return err
	}
	var id formats.VersionID
	for _, r := range live {
		if semver.Canon(r.Version) == l.versionCanon {
			if err := c.Packages.LinkItem(ctx, c.Item, r.ID, r.LeadItem == 0); err != nil {
				return err
			}
			id = r.ID
			break
		}
	}
	if id == 0 {
		if id, err = c.Packages.InsertVersion(ctx, pkg, formats.NewVersion{
			Version: l.vers, DisplayVersion: l.vers, LeadItem: &c.Item, Attributes: facts, CreatedBy: c.Actor,
		}); err != nil {
			return err
		}
	}
	if err := st.PutVersionFacts(ctx, tx, int64(id), line); err != nil {
		return err
	}
	props := properties(crate.Manifest{Name: l.name, Version: l.vers, RustVersion: parsed.RustVersion, Links: parsed.Links})
	if err := c.Packages.SetProperties(ctx, c.Item, props); err != nil {
		return err
	}
	row := rows.Version{
		RepoID: c.Repo.ID, Canonical: canonical, Name: l.name, VersionCanon: l.versionCanon, Version: l.vers, Cksum: l.cksum,
		Line: line, Yanked: l.yanked, Facts: facts, State: rows.StateLive,
	}
	if err := st.PutVersion(ctx, tx, row); err != nil {
		return err
	}
	_, _, err = c.Packages.BumpRevision(ctx, pkg)
	return err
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
