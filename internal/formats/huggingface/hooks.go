package huggingface

import (
	"context"
	"encoding/json"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cachedversions"
)

// OnCommit records a file a remote stored (R-HF-002), or a file of a local commit (R-HF-020, onLocalCommit): the model is the package,
// the commit the version, and every file of the commit is an item of that version. The first file of a remote's commit raises the
// version, with the file as its lead item and the commit's origin as its attributes (the ref it was stored through and its date,
// R-HF-014), which the file's inspection read from the documents the remote stores; every further one joins it. A remote takes nothing but its fills.
func (Format) OnCommit(ctx context.Context, tx formats.Tx, c formats.CommitEvent) error {
	if c.Repo.Class == formats.Local {
		return onLocalCommit(ctx, tx, c)
	}
	if c.Origin != formats.OriginFill {
		return errs.E(errs.Conflict, errs.CodeConflict, "A remote Hugging Face repository takes no uploads.")
	}
	s, ok := parseStored(c.Path.Path)
	if !ok || s.kind != kindFile {
		return nil
	}
	pkg, _, err := c.Packages.EnsureLocked(ctx, c.Repo, s.id, s.id)
	if err != nil {
		return err
	}
	live, err := c.Packages.Versions(ctx, pkg)
	if err != nil {
		return err
	}
	for _, v := range live {
		if v.Version == s.commit {
			return c.Packages.LinkItem(ctx, c.Item, v.ID, false)
		}
	}
	st, ok := c.Data.(Store)
	if !ok || st == nil {
		return errs.E(errs.Internal, errs.CodeInternal, "huggingface: no data port is bound")
	}
	var ff *filledFile
	if c.Inspection != nil {
		ff, _ = c.Inspection.Payload.(*filledFile)
	}
	if ff == nil {
		return errs.DocumentChanged() // the inspection found the commit's version, which is gone since: it reads the documents now
	}
	from, err := ff.origin.Of(st.RepoDocumentsDigest(ctx, tx, c.Repo.ID, InfoPath(s.id), originDocument(s)))
	if err != nil {
		return err
	}
	attrs, err := json.Marshal(from)
	if err != nil {
		return err
	}
	if _, err := c.Packages.InsertVersion(ctx, pkg, formats.NewVersion{
		Version: s.commit, DisplayVersion: s.commit, LeadItem: &c.Item, Attributes: attrs, CreatedBy: c.Actor,
	}); err != nil {
		return err
	}
	_, _, err = c.Packages.BumpRevision(ctx, pkg)
	return err
}

// versionAttributes are the attributes of a stored commit: its kind, the ref it was stored through ("" for a commit a client named by
// its hash) and its date as the upstream gives it (RFC 3339, "" where no stored model info carried one).
type versionAttributes struct {
	Kind        string `json:"kind"`
	StoredAs    string `json:"storedAs,omitempty"`
	CommittedAt string `json:"committedAt,omitempty"`
	// Root is the first commit of a local model the commit descends from (Q-HF-80): a model created again has another.
	Root string `json:"root,omitempty"`
	// Names are the branches and tags that named a local commit when it went to the trash, written there and taken back with its restore
	// (R-HF-036, keepNames): a model created again under the ID takes a name of the same spelling meanwhile, and the row with it.
	Names []trashedName `json:"names,omitempty"`
}

// trashedName is a branch or a tag of a commit in the trash.
type trashedName struct {
	Name    string `json:"name"`
	Kind    string `json:"kind"`
	Message string `json:"message,omitempty"`
}

// OnItemsRemoved removes the commits of a local repository whose files a removal took (R-HF-036, onLocalItemsRemoved). A commit a remote
// stored leaves the lists with its last cached file, and the next fetch of a file of it brings it back (R-HF-014).
func (f Format) OnItemsRemoved(ctx context.Context, tx formats.Tx, e formats.ItemsEvent) error {
	switch e.Repo.Class {
	case formats.Local:
		return onLocalItemsRemoved(ctx, tx, e)
	case formats.Remote:
		return cachedversions.Settle(ctx, e, f.Classify)
	}
	return nil
}
