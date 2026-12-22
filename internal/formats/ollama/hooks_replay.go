package ollama

import (
	"github.com/guided-traffic/quader/internal/formats/ollama/rows"
)

// The removal a backup's replay repeats (ItemsEvent.Replay, R-OLL-020, Q-OLL-78). The journal names every file the source's removal took, its
// cascade included, so nothing is refused and nothing below a removed file is looked for. What the restored database still holds and names a
// removed file goes with it; then what the owner decided for OCI images (Q-OCI-278) holds for models: a withheld model takes the config and the
// layers no served manifest of the name names.

// served are the paths a manifest is served at, by digest: its own item, and the blob it is while a live list names it as a child. The
// bytes of a model that lie under _blobs without such a list are a blob like any other and serve no model.
func (c *cascader) served(ds [][32]byte) (map[[32]byte][]string, error) {
	if len(ds) == 0 {
		return nil, nil
	}
	children, err := liveChildren(c.ctx, c.tx, c.st, c.e.Repo.ID, c.name, ds)
	if err != nil {
		return nil, err
	}
	at := make(map[[32]byte][]string, len(ds))
	var paths []string
	for _, d := range ds {
		at[d] = []string{ManifestPath(c.name, DigestText(d))}
	}
	for _, d := range children {
		at[d] = append(at[d], BlobPath(c.name, DigestText(d)))
	}
	for _, p := range at {
		paths = append(paths, p...)
	}
	live, err := c.st.ExistingItems(c.ctx, c.tx, c.e.Repo.ID, paths)
	if err != nil {
		return nil, err
	}
	for d, paths := range at {
		at[d] = nil
		for _, p := range paths {
			if _, ok := live[p]; ok {
				at[d] = append(at[d], p)
			}
		}
	}
	return at, nil
}

// replayed completes the event: the tags of a removed manifest and the served manifests that name a removed blob go, then the layers they
// and the removed models leave unnamed. The trash keeps the rows.
func (c *cascader) replayed() error {
	manifests, blobs := sortedDigests(c.g.manifests), sortedDigests(c.g.blobs)
	for _, d := range manifests {
		tags, err := c.st.TagsPointingAt(c.ctx, c.tx, c.e.Repo.ID, c.name, d)
		if err != nil {
			return err
		}
		for _, t := range tags {
			c.add(TagPath(c.name, t))
		}
	}
	if err := c.readHolders(blobs); err != nil {
		return err
	}
	holding := map[[32]byte]bool{}
	for _, b := range blobs {
		for _, r := range c.refs[b] {
			holding[r] = true
		}
	}
	served, err := c.served(sortedDigests(holding))
	if err != nil {
		return err
	}
	for _, paths := range served {
		c.paths = append(c.paths, paths...)
	}
	if err := c.run(); err != nil {
		return err
	}
	return c.withholdLayers(manifests, blobs)
}

// withholdLayers takes the config and the layers of the models this event took that no served manifest names, and records each model
// that left the name.
func (c *cascader) withholdLayers(manifests, blobs [][32]byte) error {
	models, err := c.st.ManifestsAmong(c.ctx, c.tx, c.e.Repo.ID, c.name, append(manifests, blobs...))
	if err != nil {
		return err
	}
	stays, err := c.served(models)
	if err != nil {
		return err
	}
	c.paths = nil
	loose := map[[32]byte]bool{}
	var gone [][32]byte
	for _, d := range models {
		if len(stays[d]) > 0 {
			continue
		}
		gone = append(gone, d)
		refs, err := c.st.References(c.ctx, c.tx, c.e.Repo.ID, c.name, d)
		if err != nil {
			return err
		}
		for _, r := range refs {
			if r.Kind == rows.KindBlob && !c.g.blobs[r.Target] {
				loose[r.Target] = true
			}
		}
	}
	targets := sortedDigests(loose)
	if err := c.readHolders(targets); err != nil {
		return err
	}
	holding := map[[32]byte]bool{}
	for _, t := range targets {
		for _, r := range c.refs[t] {
			holding[r] = true
		}
	}
	served, err := c.served(sortedDigests(holding))
	if err != nil {
		return err
	}
	for _, t := range targets {
		held := false
		for _, r := range c.refs[t] {
			held = held || len(served[r]) > 0
		}
		if !held {
			c.add(BlobPath(c.name, DigestText(t)))
		}
	}
	for _, d := range gone {
		if err := c.recordDeleted(d, len(c.paths)); err != nil {
			return err
		}
	}
	return c.run()
}
