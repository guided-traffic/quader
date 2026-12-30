package pypi

import (
	"context"
	"crypto/sha256"
	"encoding/json"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/pypi/dist"
	"github.com/guided-traffic/quader/internal/formats/pypi/rows"
)

// commitFill records a file a remote stored (R-PYPI-013), so that the screens, the scans and the cleanup rules see a remote's versions as
// a local's: the project row, the version of the file's canonical form with the file linked (its first file leads it, names it as the
// file name spells it and gives it its facts), the file's properties, and the file's row, which the remote's project list reads
// (Q-PYPI-14) and its page keeps when the upstream no longer lists the file (Q-REPO-494). The facts come from the core metadata the fill
// read (remote_fill.go): the version's attributes and its rows of the runtime and the dependencies, as an upload's (facts.go,
// R-PYPI-021, R-PYPI-023); a file it read none of has only the name and the version its file name tells, and pypi.unread with the code of the refusal. A version the file creates
// takes the yank the stored page lists for the file (recordFileYank, Q-PYPI-63). A wheel's core metadata is no fetch of its version
// (R-PYPI-008) and changes no row. A remote claims nothing: a remote's project is no publish. The fill of a distribution file queues the
// background fetch of its provenance (R-PYPI-029).
func (f *Format) commitFill(ctx context.Context, tx formats.Tx, c formats.CommitEvent) error {
	d, ok := fileOf(c.Path.Path)
	if !ok {
		return nil
	}
	st, err := portOf(c.Data)
	if err != nil {
		return err
	}
	// The file's provenance is fetched in the background (R-PYPI-029, signatures.md R-SIG-026): the job reads the stored page and asks
	// only for a provenance its entry names, so a file without one costs no upstream request. A file stored anew after an eviction is
	// fetched again, and a gate waits for that run, not an earlier one.
	// The second read of a stored file asks the upstream for nothing (CommitEvent.Reread).
	if !c.Reread {
		var subject [32]byte
		copy(subject[:], c.Digests.SHA256)
		if err := st.EnqueueSignatureFetchAgain(ctx, tx, c.Repo.ID, c.Path.Path+suffixProvenance, subject); err != nil {
			return err
		}
	}
	meta, unread := inspected(c)
	// The page's row before the project's, as the page's own fill takes them: that fill waits for this one and then finds the version.
	page, err := st.HoldPageDigest(ctx, tx, c.Repo.ID, pagePath(d.Project).Path)
	if err != nil {
		return err
	}
	pkg, _, err := c.Packages.EnsureLocked(ctx, c.Repo, d.Project, d.Project)
	if err != nil {
		return err
	}
	live, err := c.Packages.Versions(ctx, pkg)
	if err != nil {
		return err
	}
	linked := false
	for _, v := range live {
		if v.Version == d.Version.Canonical() {
			if err := c.Packages.LinkItem(ctx, c.Item, v.ID, v.LeadItem == 0); err != nil {
				return err
			}
			if err := rereadFacts(ctx, tx, st, c, v, meta); err != nil {
				return err
			}
			linked = true
			break
		}
	}
	if !linked {
		nv := formats.NewVersion{Version: d.Version.Canonical(), DisplayVersion: d.Version.String(), LeadItem: &c.Item, CreatedBy: c.Actor}
		var facts versionAttributes
		if meta != nil {
			facts = attributesOf(*meta)
			if nv.Attributes, err = json.Marshal(facts); err != nil {
				return err
			}
		}
		id, err := c.Packages.InsertVersion(ctx, pkg, nv)
		if err != nil {
			return err
		}
		// The runtime and the dependencies the version declares, as an upload's first file writes them (R-PYPI-023).
		if meta != nil {
			if err := st.PutVersionFacts(ctx, tx, int64(id), facts.RequiresPython, facts.RequiresDist); err != nil {
				return err
			}
		}
		// The page's fill found no version to mark (Q-PYPI-63).
		if err := recordFileYank(ctx, tx, st, c, page, id); err != nil {
			return err
		}
	}
	if _, _, err := c.Packages.BumpRevision(ctx, pkg); err != nil {
		return err
	}
	props := map[string]string{"pypi.name": d.Project, "pypi.version": d.Version.String()}
	if meta != nil {
		props = properties(*meta)
	}
	if unread != "" {
		props[propUnread] = unread
	}
	if err := c.Packages.SetProperties(ctx, c.Item, props); err != nil {
		return err
	}
	row := rows.File{
		RepoID: c.Repo.ID, Project: d.Project, Filename: pathBase(c.Path.Path), Version: d.Version.Canonical(), Kind: rows.KindSdist,
		SHA256: sum32(c.Digests.SHA256), Size: c.Size, State: rows.StateLive,
	}
	if d.Kind == dist.Wheel {
		row.Kind = rows.KindWheel
	}
	if meta != nil {
		row.RequiresPython = meta.RequiresPython
		if d.Kind == dist.Wheel {
			sum := sha256.Sum256(meta.Raw)
			row.CoreMetadata = &sum
		}
	}
	return st.PutFile(ctx, tx, row)
}

// rereadFacts gives the version v the facts of its first file once a second read took the file (CommitEvent.Reread): what the insert of the
// version writes when the first read takes it.
func rereadFacts(ctx context.Context, tx formats.Tx, st Store, c formats.CommitEvent, v formats.VersionRow, meta *dist.Metadata) error {
	if !c.Reread || meta == nil || v.LeadItem != c.Item.ID {
		return nil
	}
	facts := attributesOf(*meta)
	attrs, err := json.Marshal(facts)
	if err != nil {
		return err
	}
	if err := c.Packages.SetVersionAttributes(ctx, v.ID, attrs); err != nil {
		return err
	}
	return st.PutVersionFacts(ctx, tx, int64(v.ID), facts.RequiresPython, facts.RequiresDist)
}
