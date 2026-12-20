package ollama

import (
	"context"
	"slices"
	"sort"

	"github.com/guided-traffic/quader/internal/formats"
)

var _ formats.MoveKeeper = (*Format)(nil)

// KeptByMove implements formats.MoveKeeper (storage.md Q-STOR-778): of a moved tag's closure, the items the source keeps because a tag or
// a manifest the move leaves there still names them. A manifest (a list's child is stored as a blob of the name, Q-OLL-8) stays while a
// tag the move does not take points at it or a manifest it does not take names it; a blob stays while such a manifest names it, as the
// removal hook's refusal reads a holder (OnItemsRemoved). What stays keeps what it names in turn, so the answer is the fixed point. The
// rest goes with the reason move: a tag whose layers another tag shares moves its manifest and its own layers, and a tag whose manifest
// another tag names moves alone.
func (f *Format) KeptByMove(ctx context.Context, tx formats.Tx, ports formats.DataPorts, repo formats.RepoRef, paths []string) ([]string, error) {
	if repo.Class != formats.Local {
		return nil, nil
	}
	st, err := hostPort(ports)
	if err != nil {
		return nil, err
	}
	groups := map[string]*movedName{}
	for _, p := range paths {
		name, kind, tail, ok := splitLayout(p)
		if !ok {
			continue
		}
		g := groups[name]
		if g == nil {
			g = &movedName{tags: map[string]string{}, digests: map[[32]byte]string{}, kept: map[string]bool{}}
			groups[name] = g
		}
		switch kind {
		case dirTags:
			g.tags[tail] = p
		case dirManifests, dirBlobs:
			if d, ok := ParseDigest(tail); ok {
				g.digests[d] = p
			}
		}
	}
	var kept []string
	for name, g := range groups {
		if err := g.keep(ctx, tx, st, repo.ID, name); err != nil {
			return nil, err
		}
		for p := range g.kept {
			kept = append(kept, p)
		}
	}
	sort.Strings(kept)
	return kept, nil
}

// movedName is what a move takes below one name, each item by its path (manifests and blobs by digest), and the paths it keeps.
type movedName struct {
	tags    map[string]string
	digests map[[32]byte]string
	kept    map[string]bool
}

// keep keeps items until nothing more stays.
func (g *movedName) keep(ctx context.Context, tx formats.Tx, st Store, repoID int64, name string) error {
	set := make(map[[32]byte]bool, len(g.digests))
	for d := range g.digests {
		set[d] = true
	}
	order := sortedDigests(set)
	refs, err := st.ReferencedByAny(ctx, tx, repoID, name, order)
	if err != nil {
		return err
	}
	manifests, err := st.ManifestsAmong(ctx, tx, repoID, name, order)
	if err != nil {
		return err
	}
	for changed := true; changed; {
		changed = false
		for _, d := range order {
			p := g.digests[d]
			if g.kept[p] {
				continue
			}
			stays := g.heldElsewhere(d, refs[d])
			if !stays && slices.Contains(manifests, d) { // only a manifest has tags
				if stays, err = g.taggedElsewhere(ctx, tx, st, repoID, name, d); err != nil {
					return err
				}
			}
			if stays {
				g.kept[p], changed = true, true
			}
		}
	}
	return nil
}

// taggedElsewhere reports whether a tag the move does not take points at the manifest d.
func (g *movedName) taggedElsewhere(ctx context.Context, tx formats.Tx, st Store, repoID int64, name string, d [32]byte) (bool, error) {
	tags, err := st.TagsPointingAt(ctx, tx, repoID, name, d)
	if err != nil {
		return false, err
	}
	for _, t := range tags {
		if p, ok := g.tags[t]; !ok || g.kept[p] {
			return true, nil
		}
	}
	return false, nil
}

// heldElsewhere reports whether a manifest the move does not take is among those that name d.
func (g *movedName) heldElsewhere(d [32]byte, refs [][32]byte) bool {
	for _, r := range refs {
		if r == d {
			continue
		}
		if p, ok := g.digests[r]; !ok || g.kept[p] {
			return true
		}
	}
	return false
}
