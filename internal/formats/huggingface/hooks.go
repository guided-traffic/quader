package huggingface

import (
	"context"
	"encoding/json"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
)

// OnCommit records a file a remote stored (R-HF-002): the model is the package, the commit the version, and every file of the commit
// is an item of that version. The first file of a commit raises the version, with the file as its lead item; every further one joins
// it. Nothing else is committed: a Hugging Face repository takes no upload.
func (Format) OnCommit(ctx context.Context, _ formats.Tx, c formats.CommitEvent) error {
	if c.Origin != formats.OriginFill {
		return errs.E(errs.Conflict, errs.CodeConflict, "A Hugging Face repository takes no uploads.")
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
	attrs, err := json.Marshal(versionAttributes{Kind: "commit"})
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

// versionAttributes are the attributes of a stored commit.
type versionAttributes struct {
	Kind string `json:"kind"`
}
