package oci

import (
	"encoding/hex"
	"regexp"
	"slices"
	"strings"
	"time"
)

// The retention of untagged manifests (formats/oci.md R-OCI-018, R-OCI-019): the decision over the manifest graph of one image name,
// without the database, so that it is tested with a manual clock alone. The sweep reads the graph under the name's package lock
// (sweep_untagged.go), asks this file what is reachable and what goes, and writes the marks and the removals.

// attachmentTag is the grammar of an attachment tag (signatures.md R-SIG-024): the referrers tag `sha256-<hex of the subject>` and
// cosign's `.sig`, `.att` and `.sbom` after it. Such a tag keeps nothing alive by itself: it follows its subject.
var attachmentTag = regexp.MustCompile(`^sha256-([0-9a-f]{64})(\.(sig|att|sbom))?$`)

// graphManifest is a manifest of the name as the retention sees it.
type graphManifest struct {
	// Subject is the manifest's subject (a referrer's), nil for none.
	Subject *[32]byte
	// UnreachableSince is the mark of the sweep, zero while it is not set.
	UnreachableSince time.Time
	// LastUse is the later of the manifest item's creation and its last pull by digest.
	LastUse time.Time
}

// nameGraph is the manifest graph of one image name.
type nameGraph struct {
	Manifests map[[32]byte]graphManifest
	// Lists holds, per manifest, the manifests it lists (an index's children).
	Lists map[[32]byte][][32]byte
	// Tags holds the live tag items, attachment tags included, by tag, with the digest each holds.
	Tags map[string][32]byte
	// Trashed are the tag items in the trash, attachment tags included, and Held the manifests whose item is in the trash. Both reach
	// what they name as a live tag and a tagged manifest do, until their entry leaves the trash (storage.md Q-STOR-744): a restore finds
	// the image whole.
	Trashed []trashedTag
	Held    map[[32]byte]bool
}

// trashedTag is a tag item in the trash with the digest of the manifest it holds; a live tag of the same name may stand beside it.
type trashedTag struct {
	Tag    string
	Digest [32]byte
}

// tags calls fn for every tag of the name, the live ones and those in the trash.
func (g nameGraph) tags(fn func(tag string, d [32]byte)) {
	for tag, d := range g.Tags {
		fn(tag, d)
	}
	for _, t := range g.Trashed {
		fn(t.Tag, t.Digest)
	}
}

// reachable is the set of manifests a tag reaches (R-OCI-018): a manifest a tag other than an attachment tag names, live or in the
// trash, a manifest in the trash, every manifest an index of that set lists, every referrer whose subject is in the set, and the
// manifests the attachment tags of a digest in the set name, each to any depth.
func (g nameGraph) reachable() map[[32]byte]bool {
	referrers := g.referrers()
	attached := g.attached()
	seen := map[[32]byte]bool{}
	var queue [][32]byte
	visit := func(d [32]byte) {
		if _, ok := g.Manifests[d]; ok && !seen[d] {
			seen[d] = true
			queue = append(queue, d)
		}
	}
	g.tags(func(tag string, d [32]byte) {
		if !attachmentTag.MatchString(tag) {
			visit(d)
		}
	})
	for d := range g.Held {
		visit(d)
	}
	for len(queue) > 0 {
		d := queue[0]
		queue = queue[1:]
		for _, c := range g.Lists[d] {
			visit(c)
		}
		for _, r := range referrers[d] {
			visit(r)
		}
		for _, a := range attached[d] {
			visit(a)
		}
	}
	return seen
}

// referrers is the inverse of the subjects: per subject, the manifests whose subject it is.
func (g nameGraph) referrers() map[[32]byte][][32]byte {
	out := map[[32]byte][][32]byte{}
	for d, m := range g.Manifests {
		if m.Subject != nil {
			out[*m.Subject] = append(out[*m.Subject], d)
		}
	}
	return out
}

// attached is, per subject digest, the manifests its attachment tags name.
func (g nameGraph) attached() map[[32]byte][][32]byte {
	out := map[[32]byte][][32]byte{}
	g.tags(func(tag string, d [32]byte) {
		m := attachmentTag.FindStringSubmatch(tag)
		if m == nil {
			return
		}
		var subject [32]byte
		if _, err := hex.Decode(subject[:], []byte(m[1])); err != nil {
			return
		}
		out[subject] = append(out[subject], d)
	})
	return out
}

// untaggedPlan is what the retention decides for one image name at one time.
type untaggedPlan struct {
	// Mark are the unreachable manifests without a mark; Clear the reachable ones with one.
	Mark, Clear [][32]byte
	// Remove are the manifests whose removal the sweep asks the item store for, in digest order: the roots of the unreachable set (no
	// manifest of the name lists them, they follow no subject the name holds) whose every unreachable manifest below them is due. The
	// storage hook's cascade takes the rest (R-OCI-018): an index's children nothing else names, the referrers, the attachment tags.
	Remove [][32]byte
	// Below holds, per root in Remove, the number of unreachable manifests its removal is expected to take, itself included.
	Below map[[32]byte]int
	// Kept are the roots marked for longer than the window that stay because a manifest below them was pulled by digest, or created,
	// within the window.
	Kept int
	// Unreachable is the number of manifests no tag reaches, marked or not.
	Unreachable int
}

// planUntagged decides for the graph at now with the window: the marks to set and clear, the roots to remove and the roots kept. A
// manifest is due when its mark and its last use are both at least the window before now; a manifest marked by this run is not due.
func (g nameGraph) planUntagged(now time.Time, window time.Duration) untaggedPlan {
	reach := g.reachable()
	cut := now.Add(-window)
	p := untaggedPlan{Below: map[[32]byte]int{}}
	unreachable := map[[32]byte]bool{}
	for d, m := range g.Manifests {
		switch {
		case reach[d] && !m.UnreachableSince.IsZero():
			p.Clear = append(p.Clear, d)
		case !reach[d]:
			unreachable[d] = true
			if m.UnreachableSince.IsZero() {
				p.Mark = append(p.Mark, d)
			}
		}
	}
	p.Unreachable = len(unreachable)
	due := func(d [32]byte) bool {
		m := g.Manifests[d]
		return !m.UnreachableSince.IsZero() && !m.UnreachableSince.After(cut) && !m.LastUse.After(cut)
	}
	referrers, attached := g.referrers(), g.attached()
	// Below a manifest: what it lists, its referrers and what its attachment tags name, among the unreachable ones.
	below := func(d [32]byte) [][32]byte {
		var out [][32]byte
		for _, set := range [][][32]byte{g.Lists[d], referrers[d], attached[d]} {
			for _, c := range set {
				if unreachable[c] {
					out = append(out, c)
				}
			}
		}
		return out
	}
	// A root is no manifest's child and follows no subject the name holds: it goes on its own, the others go with it.
	follows := map[[32]byte]bool{}
	for d := range g.Manifests {
		for _, c := range below(d) {
			follows[c] = true
		}
	}
	for d := range unreachable {
		if follows[d] {
			continue
		}
		closure, allDue := map[[32]byte]bool{d: true}, true
		stack := [][32]byte{d}
		for len(stack) > 0 {
			x := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if !due(x) {
				allDue = false
			}
			for _, c := range below(x) {
				if !closure[c] {
					closure[c] = true
					stack = append(stack, c)
				}
			}
		}
		switch {
		case allDue:
			p.Remove = append(p.Remove, d)
			p.Below[d] = len(closure)
		case !g.Manifests[d].UnreachableSince.IsZero() && !g.Manifests[d].UnreachableSince.After(cut):
			p.Kept++
		}
	}
	for _, s := range [][][32]byte{p.Mark, p.Clear, p.Remove} {
		slices.SortFunc(s, func(a, b [32]byte) int { return strings.Compare(string(a[:]), string(b[:])) })
	}
	return p
}
