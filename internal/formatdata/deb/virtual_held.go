package deb

import (
	"compress/gzip"
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/formats/deb/index"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// What a virtual repository keeps of a remote member after the member's upstream dropped a package (R-DEB-025, Q-REPO-494): the paragraph
// its previous generation listed, while the member still holds the file. The paragraph is the upstream's own, as the previous build
// merged it, so the digests the client checks are the ones the cached file was verified against when it was fetched (R-DEB-022); a
// build carries it from generation to generation, and the record of each generation names the files it holds, so that a file that
// leaves the cache changes the inputs and the next build drops its paragraph (stillHeld).

// mergeHeld writes, after the members' current paragraphs of one index, the paragraphs of the previous generation's index at path
// (dists/<suite>/<component>/binary-<arch>/Packages.gz) that a remote member of this build still holds and no member lists now, and adds
// the files it kept to m.held, by member key.
func (m *suiteMerge) mergeHeld(ctx context.Context, path string, w index.ParagraphSink, seen *index.Seen) error {
	remotes := map[string]VirtualMember{}
	for _, p := range m.parts {
		if p.local == nil {
			remotes[p.m.Key] = p.m
		}
	}
	if len(remotes) == 0 || m.x.Local == nil {
		return nil
	}
	rc, found, err := m.x.Local.Open(ctx, m.vr.Ref, path)
	if err != nil || !found {
		return err
	}
	defer func() { _ = rc.Close() }()
	zr, err := gzip.NewReader(rc)
	if err != nil {
		return fmt.Errorf("deb: the previous index %s is not a gzip stream: %w", path, err)
	}
	keep := func(member, name, version string) bool {
		mem, ok := remotes[member]
		return ok && m.keeps(ctx, mem, name, version)
	}
	holds := func(batch []index.HeldCandidate) ([]bool, error) {
		out := make([]bool, len(batch))
		byMember := map[string][]int{}
		for i, c := range batch {
			byMember[c.Member] = append(byMember[c.Member], i)
		}
		for key, at := range byMember {
			files := make([]rows.HeldFile, len(at))
			for j, i := range at {
				files[j] = batch[i].File
			}
			live, err := m.x.Store.HeldLive(ctx, remotes[key].ID, files)
			if err != nil {
				return nil, err
			}
			for j, i := range at {
				out[i] = live[j]
			}
		}
		return out, nil
	}
	got, err := index.MergeHeld(ctx, w, seen, untrusted.Limit(zr, maxIndexRead), keep, holds)
	if err != nil {
		return err
	}
	for key, fs := range got {
		m.held[key] = append(m.held[key], fs...)
	}
	return nil
}

// stillHeld puts into the record of each member of this build the files the previous generation held for it that the member still holds,
// so that the inputs differ from the previous build's when one left the cache. A member whose upstream identity changed holds nothing
// of the other archive.
func (x *Indexer) stillHeld(ctx context.Context, vr VirtualRepo, prev virtualInputs, members map[string]memberRecord) error {
	for _, m := range vr.Members {
		rec, ok := members[m.Key]
		old, had := prev.Members[m.Key]
		if !ok || !had || len(old.Held) == 0 || old.Identity != rec.Identity {
			continue
		}
		live, err := x.Store.HeldLive(ctx, m.ID, old.Held)
		if err != nil {
			return err
		}
		var still []rows.HeldFile
		for i, f := range old.Held {
			if live[i] {
				still = append(still, f)
			}
		}
		rec.Held = still
		members[m.Key] = rec
	}
	return nil
}

// sortedHeld sorts the files by path and drops the second listing of a file (an architecture's index and binary-all name an `all` package
// alike).
func sortedHeld(fs []rows.HeldFile) []rows.HeldFile {
	if len(fs) == 0 {
		return nil
	}
	out := slices.Clone(fs)
	slices.SortFunc(out, func(a, b rows.HeldFile) int {
		if c := strings.Compare(a.Path, b.Path); c != 0 {
			return c
		}
		return strings.Compare(a.SHA256, b.SHA256)
	})
	return slices.Compact(out)
}
