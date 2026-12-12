package ollama

import (
	"context"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/ollama/rows"
)

// Deletion and restore (R-OLL-020, Q-OLL-35): R-OCI-033 with the format's names. A removal that drops a manifest's row journals
// ollama.manifest.deleted (recordDeleted, from the removal hook). A restore brings the snapshot's models back, and the journal's replay
// withholds each one deleted after it: it writes a mark in ollama_tombstones and deletes nothing (internal/formatdata/ollama). The serve
// check below refuses what a mark withholds, a push of a withheld digest is refused (refuseWithheld), and `quader admin ollama reinstate`
// removes the mark.

// recordDeleted writes ollama.manifest.deleted for a manifest whose row the removal dropped; deleted is the number of items the cascade
// removes for it. An event into the trash drops no row and never reaches here.
func (c *cascader) recordDeleted(d [32]byte, deleted int) error {
	return c.st.RecordManifestDeleted(c.ctx, c.tx, rows.ManifestDeleted{
		RepoID: c.e.Repo.ID, RepoKey: c.e.Repo.Name.String(), Name: c.name, Digest: d, Deleted: deleted, Actor: c.e.Actor,
	})
}

// ServeCheck runs before the core serves a stored item on any route: the format's own, /files/, a virtual repository over a local one, a
// mount that links a blob into another name. In a local repository a manifest or a tag item that holds a withheld manifest is the 404
// MANIFEST_UNKNOWN of a manifest that is not there, and a blob of a name with a mark is served only while a manifest of the name that is
// not withheld names it (as a config, a layer or a list's child), otherwise the 404 BLOB_UNKNOWN: a withheld model's config and layers go
// with it, a blob a kept model shares stays.
//
// A name without a mark costs nothing: the data port answers from the replica's memory (NameWithheld), so the blob reads of a pull run no
// statement of their own (R-ARCH-027). While the replica has not read its set of such names the check asks the rows, so nothing is served
// that the rows refuse. A remote's cache has no mark: its rows go with the cache entry.
func (f *Format) ServeCheck(ctx context.Context, h formats.Host, repo formats.RepoRef, it formats.ItemRef, _ formats.ServeMode) error {
	if repo.Class != formats.Local {
		return nil
	}
	name, kind, tail, ok := splitLayout(it.Path)
	if !ok || tail == "" {
		return nil
	}
	st, err := hostPort(h)
	if err != nil {
		return err
	}
	if withheld, known := st.NameWithheld(repo.ID, name); known && !withheld {
		return nil
	}
	switch kind {
	case dirManifests, dirTags:
		withheld, err := st.ItemWithheld(ctx, repo.ID, name, it.Path)
		if err != nil {
			return err
		}
		if withheld {
			return errManifestUnknown()
		}
	case dirBlobs:
		d, ok := ParseDigest(tail)
		if !ok {
			return errBlobUnknown()
		}
		served, err := st.BlobServed(ctx, repo.ID, name, d)
		if err != nil {
			return err
		}
		if !served {
			return errBlobUnknown()
		}
	}
	return nil
}

// refuseWithheld refuses the push of a manifest whose digest a mark of the name withholds, and of a list that names a withheld child:
// 409 DENIED until an administrator reinstates it. The same bytes come back only through the command, which checks they are stored.
func refuseWithheld(ctx context.Context, st Store, repoID int64, name string, m *Manifest) error {
	ds := [][32]byte{m.Sum}
	for _, c := range m.Children {
		ds = append(ds, c.Sum)
	}
	withheld, err := st.WithheldAmong(ctx, nil, repoID, name, ds)
	if err != nil || len(withheld) == 0 {
		return err
	}
	return errs.E(errs.Conflict, errs.CodeConflict, "The manifest "+DigestText(withheld[0])+" of "+name+
		" was deleted and is withheld after a restore; an administrator reinstates it before it is pushed again.")
}
