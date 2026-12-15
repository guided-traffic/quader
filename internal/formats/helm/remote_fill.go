package helm

import (
	"context"
	"encoding/json"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/helm/chart"
	"github.com/guided-traffic/quader/internal/formats/helm/names"
	"github.com/guided-traffic/quader/internal/formats/helm/rows"
)

// commitFill records an archive or a provenance file a remote stored (R-HELM-013), so that the screens and the cleanup rules see a
// remote's versions as a local's and its index lists a stored version as stored: the chart's package row, the version with the archive
// as its lead, named as the entry writes it and with the entry's chart fields as its attributes and the rows of the runtime and the
// dependencies they declare (R-HELM-022, as an upload's), the archive's properties, the version's row with the stored archive's digest,
// the repository's revision raised last, and the job that reads the archive's README and values (Q-HELM-42). An archive whose entry the
// index no longer holds (it was dropped between the fill of the index and the archive's) keeps the name and the version its file name
// tells. A provenance file joins its version when the remote holds the archive, as an upload's does (R-HELM-023), and is kept beside it
// otherwise. A remote claims nothing: a remote's chart is no publish.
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
	facts, meta, err := fillFacts(ctx, st, tx, c.Repo.ID, a)
	if err != nil {
		return err
	}
	if held != nil {
		err = c.Packages.LinkItem(ctx, c.Item, held.ID, held.LeadItem == 0)
	} else {
		var id formats.VersionID
		id, err = c.Packages.InsertVersion(ctx, pkg, formats.NewVersion{
			Version: ver, DisplayVersion: a.version, LeadItem: &c.Item, Attributes: facts, CreatedBy: c.Actor,
		})
		if err == nil {
			// The runtime and the dependencies the entry declares, as an upload writes them (R-HELM-022, api-and-ui.md R-API-086).
			err = st.PutVersionFacts(ctx, tx, int64(id), facts)
		}
	}
	if err != nil {
		return err
	}
	if _, _, err := c.Packages.BumpRevision(ctx, pkg); err != nil {
		return err
	}
	if err := c.Packages.SetProperties(ctx, c.Item, properties(meta)); err != nil {
		return err
	}
	rev, err := st.RaiseRevision(ctx, tx, c.Repo.ID)
	if err != nil {
		return err
	}
	if err := st.PutVersion(ctx, tx, rows.Version{
		RepoID: c.Repo.ID, Name: a.name, Folded: names.Fold(a.name), Version: ver, Display: a.version, SHA256: sum32(c.Digests.SHA256),
		Size: c.Size, Chart: facts, State: rows.StateLive, UploadedAt: rev.ChangedAt,
	}); err != nil {
		return err
	}
	// The README and values are read from the stored archive by the job this queues, outside the fill (Q-HELM-42).
	return st.QueueDescribe(ctx, tx, c.Repo.ID, a.name, ver)
}

// fillFacts are the chart fields of a stored archive's version: its entry's in the upstream's index, or the name and the version its
// file name tells when the index holds none of that spelling.
func fillFacts(ctx context.Context, st Store, tx formats.Tx, repoID int64, a archive) ([]byte, *chart.Metadata, error) {
	e, found, err := st.RemoteEntry(ctx, tx, repoID, a.name, canonical(a.version))
	if err != nil {
		return nil, nil, err
	}
	m := &chart.Metadata{APIVersion: chart.APIVersionV1, Name: a.name, Version: a.version}
	if found && e.Display == a.version {
		var read chart.Metadata
		if json.Unmarshal(e.Chart, &read) == nil && read.Name == a.name {
			return e.Chart, &read, nil
		}
	}
	facts, err := json.Marshal(m)
	return facts, m, err
}
