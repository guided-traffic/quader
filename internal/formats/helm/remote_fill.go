package helm

import (
	"cmp"
	"context"
	"encoding/json"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/chartarchive"
	"github.com/guided-traffic/quader/internal/formats/helm/chart"
	"github.com/guided-traffic/quader/internal/formats/helm/names"
	"github.com/guided-traffic/quader/internal/formats/helm/rows"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// A remote's archive is read once, as an upload reads it (R-HELM-013, Q-HELM-901):
//
//	fetched archive ─▶ spool ─▶ InspectFill: readChart's walk, before the last bytes reach the client
//	                              │ a chart named as its path ─▶ the version with its Chart.yaml's facts, README and values
//	                              └ anything else ─────────────▶ stored and served all the same: the index entry's facts,
//	                                                             chart_files.unreadable, and no copy takes it (copy.go)
//
// A provenance file is read at its fill under integrity.checksumPolicy require alone, where it is held to its archive's digest: the
// stored archive's, else the one the index announces (heldProvenance, Q-HELM-46060).

// filledChart is the payload of an archive's fill: its Chart.yaml, nil for an archive an upload would refuse, and the README and values
// with, for such an archive, why it was not read.
type filledChart struct {
	meta *chart.Metadata
	docs chartarchive.Docs
}

// InspectsFill implements [formats.FillInspector]: every chart archive, and every provenance file, which the checksum policy require
// holds to its archive's announced digest. With every other policy a provenance file is held to its archive when a copy brings it
// (Q-HELM-900): it may be fetched before its archive.
func (remoteAdapter) InspectsFill(p formats.Path) bool {
	_, _, ok := remoteFile(p.Path)
	return ok && !p.Folder
}

// StreamsFill implements [formats.FillStreamer]: the client that leads the fetch gets an archive while it arrives. A provenance file is
// small, and its refusal is an answer, not a cut transfer.
func (remoteAdapter) StreamsFill(p formats.Path) bool { return !isProvenance(p) }

// LeadsFill implements [formats.LeadFillInspector]: the archive is the version, its provenance file is not.
func (a remoteAdapter) LeadsFill(p formats.Path) bool { return a.InspectsFill(p) && !isProvenance(p) }

// BindsFill implements [formats.FillBinder]: a provenance file has no digest in the index and names its archive's, which the index
// announces (heldProvenance).
func (a remoteAdapter) BindsFill(p formats.Path) bool { return a.InspectsFill(p) && isProvenance(p) }

// isProvenance reports whether p is a provenance file of a remote.
func isProvenance(p formats.Path) bool {
	_, prov, ok := remoteFile(p.Path)
	return ok && prov
}

// InspectFill implements [formats.FillInspector]: the spooled archive read as an upload of it is, within the upload's limits and with
// its checks, the name and the version of the path among them. What an upload refuses is stored as it came: a remote serves what its
// upstream serves. A walk that did not end within the reader's time is such an archive too. A failure of the spool or of the fetch's
// context fails the fetch. A provenance file is read under the checksum policy require alone, and refused where it does not hold.
func (r remoteAdapter) InspectFill(ctx context.Context, rc formats.RemoteContext, p formats.Path, sp formats.Spooled) (*formats.Inspection, error) {
	a, prov, ok := remoteFile(p.Path)
	switch {
	case !ok:
		return nil, nil
	case prov:
		if rc.Reread || !requiresDigest(rc) {
			return nil, nil
		}
		return nil, heldProvenance(ctx, rc, a, sp)
	}
	fc := &filledChart{}
	files, err := walkChart(ctx, sp, untrusted.DefaultLimits().Tighten(r.f.Descriptor().Limits))
	if err != nil {
		return nil, err
	}
	fc.docs = chartarchive.DocsOf(files)
	if fc.meta, err = chartIn(files, a.file); err != nil || fc.meta.Name != a.name {
		fc.meta, fc.docs.Unreadable = nil, cmp.Or(fc.docs.Unreadable, chartarchive.UnreadableInvalid)
	}
	return &formats.Inspection{Package: a.name, Version: canonical(a.version), Payload: fc}, nil
}

// checksumRequire is the value of integrity.checksumPolicy that admits no file without a digest to hold it to.
const checksumRequire = "require"

// requiresDigest reports whether the remote's checksum policy is require (R-REPO-041), by the repository the engine decides the request by.
func requiresDigest(rc formats.RemoteContext) bool {
	if rc.Repo == nil {
		return false
	}
	s, ok := rc.Repo.Remote()
	return ok && s.Integrity.ChecksumPolicy == checksumRequire
}

// heldProvenance holds a fetched provenance file to the archive a as an upload's is held to it (foreignProvenance): it reads as one, and
// names the archive's file name and its SHA-256 (archiveSum, Q-HELM-46060). Anything else is 502 upstream_integrity_mismatch, and nothing
// is stored.
func heldProvenance(ctx context.Context, rc formats.RemoteContext, a archive, sp formats.Spooled) error {
	pf, err := readProvenance(sp)
	if err != nil {
		if e, ok := errs.As(err); ok && e.Code == errs.CodeInvalidProvenance {
			return provenanceNotHeld(e.Detail)
		}
		return err
	}
	sum, found, err := archiveSum(ctx, rc, a)
	switch {
	case err != nil:
		return err
	case !found:
		return provenanceNotHeld("The upstream's index names no SHA-256 for " + a.file + " any more.")
	}
	if why := foreignProvenance(pf, a.name, a.version, sum); why != "" {
		return provenanceNotHeld(why)
	}
	return nil
}

// archiveSum is the SHA-256 a provenance file of the archive a is held to: the stored archive's where the remote holds it, since a stored
// archive stays when the index names another digest later (R-REPO-041), else the one the stored index announces; found is false for none.
func archiveSum(ctx context.Context, rc formats.RemoteContext, a archive) (sum [32]byte, found bool, err error) {
	st, err := portOf(rc.Data)
	if err != nil {
		return sum, false, err
	}
	repo := rc.Repo.NumericID()
	if held, found, err := heldArchive(ctx, st, repo, a); err != nil || found {
		return held.SHA256, found, err
	}
	e, found, err := st.RemoteEntry(ctx, nil, repo, a.name, canonical(a.version))
	if err != nil || !found || e.Display != a.version || !e.HasDigest {
		return sum, false, err
	}
	return e.SHA256, true, nil
}

// heldArchive is the version row of an archive the remote repo holds live under the path's spelling; found is false for none.
func heldArchive(ctx context.Context, st Store, repo int64, a archive) (held rows.Version, found bool, err error) {
	held, found, err = st.Version(ctx, nil, repo, a.name, canonical(a.version))
	if err != nil || !found || held.State != rows.StateLive || held.Display != a.version {
		return rows.Version{}, false, err
	}
	return held, true, nil
}

// provenanceNotHeld is the refusal of a provenance file the policy require does not store.
func provenanceNotHeld(why string) error {
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamIntegrityMismatch,
		why+" The checksum policy of the remote is require, so the file was not stored.")
}

// commitFill records an archive or a provenance file a remote stored (R-HELM-013), so that the screens and the cleanup rules see a
// remote's versions as a local's and its index lists a stored version as stored: the chart's package row, the version with the archive
// as its lead, with the facts of the archive's Chart.yaml as its attributes and the rows of the runtime and the dependencies they declare
// (R-HELM-022, as an upload's), the archive's properties, the version's row with the stored archive's digest, its README and values, and
// the repository's revision raised last. An archive an upload would refuse gets the facts fillFacts takes from
// the index (Q-HELM-901). A provenance file joins its version when the remote holds the archive, as an upload's does (R-HELM-023), and the
// archive takes the one stored before it along (joinStoredProvenance). A remote claims nothing: a remote's chart is no publish.
func (f *Format) commitFill(ctx context.Context, tx formats.Tx, c formats.CommitEvent) error {
	a, prov, ok := remoteFile(c.Path.Path)
	if !ok {
		return errs.E(errs.Conflict, errs.CodeConflict, "A Helm remote stores chart archives and their provenance files only.")
	}
	st, err := portOf(c.Data)
	if err != nil {
		return err
	}
	ver := canonical(a.version)
	// The package row lock first and the revision row last, in every hook: no two transactions wait on each other in a circle.
	pkg, _, err := c.Packages.EnsureLocked(ctx, c.Repo, a.name, a.name)
	if err != nil {
		return err
	}
	live, err := c.Packages.Versions(ctx, pkg)
	if err != nil {
		return err
	}
	var held *formats.VersionRow
	for i := range live {
		if live[i].Version == ver {
			held = &live[i]
			break
		}
	}
	if prov {
		if held == nil {
			return nil
		}
		return c.Packages.LinkItem(ctx, c.Item, held.ID, false)
	}
	facts, err := fillFacts(ctx, st, tx, c, a)
	if err != nil {
		return err
	}
	var id formats.VersionID
	if held != nil {
		id = held.ID
		if err := c.Packages.LinkItem(ctx, c.Item, id, held.LeadItem == 0); err != nil {
			return err
		}
		err = c.Packages.SetVersionAttributes(ctx, id, facts.version)
	} else {
		id, err = c.Packages.InsertVersion(ctx, pkg, formats.NewVersion{
			Version: ver, DisplayVersion: a.version, LeadItem: &c.Item, Attributes: facts.version, CreatedBy: c.Actor,
		})
	}
	if err != nil {
		return err
	}
	if err := joinStoredProvenance(ctx, tx, st, c, id); err != nil {
		return err
	}
	// The runtime and the dependencies the version declares, as an upload writes them (R-HELM-022, api-and-ui.md R-API-086).
	if err := st.PutVersionFacts(ctx, tx, int64(id), facts.version); err != nil {
		return err
	}
	if _, _, err := c.Packages.BumpRevision(ctx, pkg); err != nil {
		return err
	}
	if err := c.Packages.SetProperties(ctx, c.Item, properties(facts.meta)); err != nil {
		return err
	}
	rev, err := st.RaiseRevision(ctx, tx, c.Repo.ID)
	if err != nil {
		return err
	}
	return st.PutVersion(ctx, tx, rows.Version{
		RepoID: c.Repo.ID, Name: a.name, Folded: names.Fold(a.name), Version: ver, Display: a.version, SHA256: sum32(c.Digests.SHA256),
		Size: c.Size, Chart: facts.index, State: rows.StateLive, UploadedAt: rev.ChangedAt, Files: facts.files,
	})
}

// joinStoredProvenance links the provenance file a client asked for before the archive to the archive's version: a copy takes the files of
// the version, and a removal of the archive takes them along. The package's lock orders the two fills, so one of them sees the other's file.
func joinStoredProvenance(ctx context.Context, tx formats.Tx, st Store, c formats.CommitEvent, id formats.VersionID) error {
	path := c.Path.Path + suffixProvenance
	item, found, err := st.StoredFile(ctx, tx, c.Repo.ID, path)
	if err != nil || !found {
		return err
	}
	return c.Packages.LinkItem(ctx, formats.ItemRef{ID: item, Repo: c.Repo, Path: path}, id, false)
}

// filledFacts are what a stored archive's version states: version its attributes, index what the remote's index writes of it, the same
// facts with the upstream's deprecation, as the platform's deprecation of a local version stands there alone (Q-HELM-32).
type filledFacts struct {
	meta           *chart.Metadata
	version, index []byte
	files          []byte
}

// fillFacts are the facts of a stored archive's version: its own Chart.yaml's, with `deprecated: true` in the index where the upstream's
// entry says so (another Quader's platform deprecation stands only there). An archive an upload would refuse has those of its entry in the
// upstream's index, or the name and the version its file name tells where the index holds none of that spelling.
func fillFacts(ctx context.Context, st Store, tx formats.Tx, c formats.CommitEvent, a archive) (filledFacts, error) {
	e, found, err := st.RemoteEntry(ctx, tx, c.Repo.ID, a.name, canonical(a.version))
	if err != nil {
		return filledFacts{}, err
	}
	var entry *chart.Metadata
	if found && e.Display == a.version {
		var read chart.Metadata
		if json.Unmarshal(e.Chart, &read) == nil && read.Name == a.name {
			entry = &read
		}
	}
	out := filledFacts{meta: cmp.Or(entry, &chart.Metadata{APIVersion: chart.APIVersionV1, Name: a.name, Version: a.version})}
	if c.Inspection != nil {
		if fc, ok := c.Inspection.Payload.(*filledChart); ok {
			out.meta, out.files = cmp.Or(fc.meta, out.meta), fc.docs.JSON()
		}
	}
	if out.version, err = json.Marshal(out.meta); err != nil {
		return filledFacts{}, err
	}
	out.index = out.version
	if entry != nil && entry.Deprecated && !out.meta.Deprecated {
		m := *out.meta
		m.Deprecated = true
		out.index, err = json.Marshal(&m)
	}
	return out, err
}
