package oci

import (
	"context"
	"sort"

	"github.com/guided-traffic/quader/internal/formats"
)

var _ formats.MoveKeeper = (*Format)(nil)

// KeptByMove implements formats.MoveKeeper (storage.md Q-STOR-778): of a moved tag's closure, the items the source keeps because a tag or
// a manifest the move leaves there still names them. A manifest stays while a tag the move does not take points at it or a live manifest
// it does not take lists it; a blob stays while such a manifest names it; a manifest that stays keeps its attachment tags and its
// referrers, which hang on it (signatures.md R-SIG-025). A referrer the move leaves out, Quader's receipt (VersionClosure), goes with its
// manifest and keeps nothing (followers). What stays keeps what it names in turn, so the answer is the fixed point. The
// rest goes with the reason move, which the removal hook then takes without a refusal: a tag whose layers another tag shares moves its
// manifest and its own layers, and a tag whose manifest another tag names moves alone.
func (f *Format) KeptByMove(ctx context.Context, tx formats.Tx, ports formats.DataPorts, repo formats.RepoRef, paths []string) ([]string, error) {
	if repo.Class != formats.Local {
		return nil, nil
	}
	st, err := portOf(ports.FormatData(ID))
	if err != nil {
		return nil, err
	}
	groups := map[string]*movedName{}
	for _, p := range paths {
		name, kind, tail, ok := splitLayout(p)
		if !ok || !ValidName(name) {
			continue
		}
		g := groups[name]
		if g == nil {
			g = &movedName{tags: map[string]string{}, manifests: map[[32]byte]string{}, blobs: map[[32]byte]string{}, kept: map[string]bool{}}
			groups[name] = g
		}
		switch kind {
		case dirTags:
			g.tags[tail] = p
		case dirManifests:
			if d, ok := digestFromText(tail); ok {
				g.manifests[d] = p
			}
		case dirBlobs:
			if d, ok := digestFromText(tail); ok {
				g.blobs[d] = p
			}
		}
	}
	var kept []string
	for name, g := range groups {
		k := &moveKeep{ctx: ctx, tx: tx, st: st, repoID: repo.ID, name: name, movedName: g}
		if err := k.run(); err != nil {
			return nil, err
		}
		for p := range g.kept {
			kept = append(kept, p)
		}
	}
	sort.Strings(kept)
	return kept, nil
}

// movedName is what a move takes below one image name, each item by its path, and the paths it keeps.
type movedName struct {
	tags      map[string]string
	manifests map[[32]byte]string
	blobs     map[[32]byte]string
	kept      map[string]bool
}

// moveKeep decides what a move keeps of one name.
type moveKeep struct {
	*movedName
	ctx    context.Context
	tx     formats.Tx
	st     Store
	repoID int64
	name   string
	// follow are the referrers the move does not name and the removal of their subject takes along (followers), with that subject.
	follow map[[32]byte][32]byte
}

// run keeps items until nothing more stays.
func (k *moveKeep) run() error {
	manifests := make(map[[32]byte]bool, len(k.manifests))
	for d := range k.manifests {
		manifests[d] = true
	}
	var err error
	if k.follow, err = followers(k.ctx, k.tx, k.st, k.repoID, k.name, manifests); err != nil {
		return err
	}
	for changed := true; changed; {
		changed = false
		for _, d := range sortedPathKeys(k.manifests) {
			p := k.manifests[d]
			if k.kept[p] {
				continue
			}
			stays, err := k.taggedElsewhere(d)
			if err == nil && !stays {
				stays, err = k.heldElsewhere(d)
			}
			if err != nil {
				return err
			}
			if stays {
				k.kept[p], changed = true, true
				if err := k.keepAttached(d); err != nil {
					return err
				}
			}
		}
		for _, d := range sortedPathKeys(k.blobs) {
			p := k.blobs[d]
			if k.kept[p] {
				continue
			}
			stays, err := k.heldElsewhere(d)
			if err != nil {
				return err
			}
			if stays {
				k.kept[p], changed = true, true
			}
		}
	}
	return nil
}

// moving reports whether the source loses the manifest d: the move takes it, or it follows a manifest the move takes.
func (k *moveKeep) moving(d [32]byte) bool {
	if subject, ok := k.follow[d]; ok {
		d = subject
	}
	p, ok := k.manifests[d]
	return ok && !k.kept[p]
}

// taggedElsewhere reports whether a tag the move does not take points at the manifest d.
func (k *moveKeep) taggedElsewhere(d [32]byte) (bool, error) {
	tags, err := k.st.TagsPointingAt(k.ctx, k.tx, k.repoID, k.name, d)
	if err != nil {
		return false, err
	}
	for _, t := range tags {
		if p, ok := k.tags[t]; !ok || k.kept[p] {
			return true, nil
		}
	}
	return false, nil
}

// heldElsewhere reports whether a live manifest the move does not take names d, as the removal hook's refusal reads it (liveHolders).
func (k *moveKeep) heldElsewhere(d [32]byte) (bool, error) {
	refs, err := k.st.ReferencedBy(k.ctx, k.tx, k.repoID, k.name, d)
	if err != nil {
		return false, err
	}
	var held [][32]byte
	for _, r := range refs {
		if r != d && !k.moving(r) {
			held = append(held, r)
		}
	}
	held, err = liveHolders(k.ctx, k.tx, k.st, k.repoID, k.name, held)
	return len(held) > 0, err
}

// keepAttached keeps what hangs on a manifest that stays: its attachment tags and its referrers among what the move takes.
func (k *moveKeep) keepAttached(d [32]byte) error {
	for _, p := range attachmentTagPaths(k.name, d) {
		_, _, tag, _ := splitLayout(p)
		if tp, ok := k.tags[tag]; ok {
			k.kept[tp] = true
		}
	}
	referrers, err := k.st.SubjectManifests(k.ctx, k.tx, k.repoID, k.name, d)
	if err != nil {
		return err
	}
	for _, r := range referrers {
		if rp, ok := k.manifests[r]; ok && !k.kept[rp] {
			k.kept[rp] = true
			if err := k.keepAttached(r); err != nil {
				return err
			}
		}
	}
	return nil
}

// sortedPathKeys are the digests of a map in their order, so the passes run alike every time.
func sortedPathKeys(m map[[32]byte]string) [][32]byte {
	set := make(map[[32]byte]bool, len(m))
	for d := range m {
		set[d] = true
	}
	return sortedDigests(set)
}
