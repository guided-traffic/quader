package deb

import (
	"compress/gzip"
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/formats/deb/index"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	"github.com/guided-traffic/quader/internal/formats/membertag"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// What a virtual repository keeps of a remote member after the member's upstream dropped a package (R-DEB-025, Q-REPO-494): the paragraph
// its previous generation listed, while the member still holds the file. The paragraph is the upstream's own, as the previous build
// merged it, so the digests the client checks are the ones the cached file was verified against when it was fetched (R-DEB-022); a
// build carries it from generation to generation, and the record of each generation names the files it holds, so that a file that
// leaves the cache changes the inputs and the next build drops its paragraph (stillHeld).

// mergeHeld writes, after the members' current paragraphs of one index, the paragraphs of the previous generation's index
// (dists/<suite>/<component>/binary-<arch>/Packages.gz) that a remote member of this build still holds and no member lists now, and adds
// the files it kept to m.held, by the member's full name. The member records the suite and component for them, by which the check of names
// counts them (Q-DEB-105270). A paragraph names its member by the tag of its path members/<member tag>/. v, the cached-only index of the
// same merge or nil, takes them too (Q-DEB-148).
func (m *suiteMerge) mergeHeld(ctx context.Context, comp, arch string, w index.ParagraphSink, seen *index.Seen, v *index.Variant) error {
	remotes := map[string]VirtualMember{}
	for _, p := range m.parts {
		if p.local == nil {
			remotes[membertag.Of(p.m.ID)] = p.m
		}
	}
	if len(remotes) == 0 || m.x.Local == nil {
		return nil
	}
	path := "dists/" + m.suite + "/" + comp + "/binary-" + arch + "/Packages.gz"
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
		for tag, at := range byMember {
			files := make([]rows.HeldFile, len(at))
			for j, i := range at {
				files[j] = batch[i].File
			}
			live, err := m.x.Store.HeldLive(ctx, remotes[tag].ID, files)
			if err != nil {
				return nil, err
			}
			for j, i := range at {
				out[i] = live[j]
			}
		}
		return out, nil
	}
	got, err := index.MergeHeld(ctx, w, seen, untrusted.Limit(zr, maxIndexRead), keep, holds, v)
	if err != nil {
		return err
	}
	for tag, fs := range got {
		name := remotes[tag].Name
		if err := m.x.Store.RecordHeld(ctx, remotes[tag].ID, m.suite, comp, fs); err != nil {
			return err
		}
		m.held[name] = append(m.held[name], fs...)
	}
	return nil
}

// recordedPage is how many recorded files of a member mergeRecorded reads at once: the light rows of one page are all it holds of them.
const recordedPage = 1000

// mergeRecorded writes, after the previous generation's held paragraphs, the paragraph of every package file a remote member of this
// build holds that an index of this suite and component listed when the member cached it (deb_remote_coordinates, R-DEB-025, Q-DEB-13)
// and that no member lists now, when the member's delivery rules, patterns and claims admit it, and adds the files it kept to m.held. It
// is how a virtual repository created, or a member added, after the upstream dropped a package lists what the member still holds: no
// generation of its own listed it. The index of an architecture asks for the files of that architecture and of all (Q-DEB-110). v, the
// cached-only index of the same merge or nil, takes them too, by its own set of what it kept (Q-DEB-148): a recorded file is cached.
func (m *suiteMerge) mergeRecorded(ctx context.Context, comp, arch string, w index.ParagraphSink, seen *index.Seen, v *index.Variant) error {
	archs := []string{arch}
	if arch != index.All {
		archs = append(archs, index.All)
	}
	for _, p := range m.parts {
		if p.local != nil {
			continue
		}
		for after := int64(0); ; {
			if err := ctx.Err(); err != nil {
				return err
			}
			page, err := m.x.Store.RecordedCandidates(ctx, p.m.ID, m.suite, comp, archs, after, recordedPage)
			if err != nil {
				return err
			}
			var want []int64
			for _, c := range page {
				after = c.ItemID
				if (!seen.Has(c.Package, c.Version, c.Architecture) || v != nil && !v.Seen.Has(c.Package, c.Version, c.Architecture)) && m.keeps(ctx, p.m, c.Package, c.Version) {
					want = append(want, c.ItemID)
				}
			}
			if m.err != nil {
				return m.err
			}
			if len(want) > 0 {
				files, err := m.x.Store.RecordedFiles(ctx, p.m.ID, want)
				if err != nil {
					return err
				}
				kept, err := index.MergeRecorded(w, seen, membertag.Of(p.m.ID), files, v)
				if err != nil {
					return err
				}
				m.held[p.m.Name] = append(m.held[p.m.Name], kept...)
			}
			if len(page) < recordedPage {
				break
			}
		}
	}
	return nil
}

// stillHeld puts into the record of each member of this build the files the previous generation held for it that the member still holds,
// so that the inputs differ from the previous build's when one left the cache. A member whose upstream identity changed holds nothing
// of the other archive.
func (x *Indexer) stillHeld(ctx context.Context, vr VirtualRepo, prev virtualInputs, curr *virtualInputs) error {
	for _, m := range vr.Members {
		rec, ok := curr.record(m)
		old, had := prev.record(m)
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
		curr.put(m, rec)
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
