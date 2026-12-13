package oci

import (
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"testing"
	"time"
)

// The decision of the untagged-manifest retention over one image name's graph (formats/oci.md R-OCI-018), on a manual clock: what a
// tag reaches, what is marked and cleared, which roots go and which stay for a pull within the window. No database, no bytes.

var (
	t0     = time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	window = 90 * 24 * time.Hour
	long   = t0.Add(-100 * 24 * time.Hour) // longer ago than the window
	recent = t0.Add(-10 * 24 * time.Hour)  // within the window
)

func dig(s string) [32]byte { return sha256.Sum256([]byte(s)) }

// graph builds a name's graph: manifests with their mark and last use, the lists of the indexes and the tags.
type graph struct{ g nameGraph }

func newGraph() *graph {
	return &graph{nameGraph{Manifests: map[[32]byte]graphManifest{}, Lists: map[[32]byte][][32]byte{}, Tags: map[string][32]byte{}}}
}

func (b *graph) manifest(name string, marked, used time.Time) [32]byte {
	d := dig(name)
	b.g.Manifests[d] = graphManifest{UnreachableSince: marked, LastUse: used}
	return d
}

func (b *graph) referrer(name string, subject [32]byte, marked, used time.Time) [32]byte {
	d := b.manifest(name, marked, used)
	m := b.g.Manifests[d]
	m.Subject = &subject
	b.g.Manifests[d] = m
	return d
}

func (b *graph) lists(index [32]byte, children ...[32]byte) {
	b.g.Lists[index] = append(b.g.Lists[index], children...)
}
func (b *graph) tag(tag string, d [32]byte) { b.g.Tags[tag] = d }

func has(set [][32]byte, d [32]byte) bool { return slices.Contains(set, d) }

func TestR_OCI_018_ATagAnIndexAReferrerAndAnAttachmentTagReachTheirManifests(t *testing.T) {
	b := newGraph()
	idx := b.manifest("index", time.Time{}, recent)
	amd, arm := b.manifest("amd64", time.Time{}, recent), b.manifest("arm64", time.Time{}, recent)
	b.lists(idx, amd, arm)
	b.tag("1.0", idx)
	sig := b.referrer("signature", idx, time.Time{}, recent)
	cosign := b.manifest("cosign signature", time.Time{}, recent)
	b.tag("sha256-"+hex.EncodeToString(idx[:])+".sig", cosign)
	loose := b.manifest("loose", time.Time{}, recent)
	onlyAttached := b.manifest("attached to nothing stored", time.Time{}, recent)
	other := dig("a subject this name does not hold")
	b.tag("sha256-"+hex.EncodeToString(other[:]), onlyAttached)

	r := b.g.reachable()
	for _, d := range [][32]byte{idx, amd, arm, sig, cosign} {
		if !r[d] {
			t.Errorf("%x is not reachable", d[:4])
		}
	}
	if r[loose] || r[onlyAttached] {
		t.Error("an untagged manifest, or one only an attachment tag names, is reachable: an attachment tag keeps nothing alive by itself")
	}
	p := b.g.planUntagged(t0, window)
	if len(p.Mark) != 2 || !has(p.Mark, loose) || !has(p.Mark, onlyAttached) || p.Unreachable != 2 || len(p.Remove) != 0 {
		t.Fatalf("plan %+v: want the two unreachable ones marked, nothing removed (a mark set now is not due)", p)
	}
}

func TestR_OCI_018_ATagPushedAgainClearsTheMark(t *testing.T) {
	b := newGraph()
	d := b.manifest("retagged", long, long)
	b.tag("latest", d)
	p := b.g.planUntagged(t0, window)
	if !has(p.Clear, d) || len(p.Mark) != 0 || len(p.Remove) != 0 {
		t.Fatalf("plan %+v: want the mark cleared and nothing removed", p)
	}
}

func TestR_OCI_018_AManifestGoesWhenItsMarkAndItsLastUseAreBothOlderThanTheWindow(t *testing.T) {
	b := newGraph()
	due := b.manifest("untagged long ago, never pulled since", long, long)
	pulled := b.manifest("untagged long ago, pulled by digest last week", long, recent)
	fresh := b.manifest("untagged last week", recent, long)
	edge := b.manifest("untagged exactly the window ago", t0.Add(-window), t0.Add(-window))
	p := b.g.planUntagged(t0, window)
	if !slices.Equal(sorted(p.Remove), sorted([][32]byte{due, edge})) || p.Below[due] != 1 {
		t.Fatalf("remove %v below %v: want the due one and the one at the window's edge", p.Remove, p.Below)
	}
	if p.Kept != 1 || has(p.Remove, pulled) || has(p.Remove, fresh) {
		t.Fatalf("plan %+v: want the pulled one kept (counted) and the fresh one waiting (not counted)", p)
	}
}

func TestR_OCI_018_AnUntaggedIndexGoesWithItsChildrenAndReferrersOnlyWhenAllAreDue(t *testing.T) {
	b := newGraph()
	idx := b.manifest("old index", long, long)
	amd, arm := b.manifest("old amd64", long, long), b.manifest("old arm64", long, long)
	b.lists(idx, amd, arm)
	sig := b.referrer("signature of the old index", idx, long, long)
	p := b.g.planUntagged(t0, window)
	if !slices.Equal(p.Remove, [][32]byte{idx}) || p.Below[idx] != 4 {
		t.Fatalf("plan %+v: want the index alone as the root, its removal taking four manifests", p)
	}
	if has(p.Remove, sig) || has(p.Remove, amd) {
		t.Fatal("a child or a referrer is asked for on its own: it goes with its root through the hook's cascade")
	}

	// A node pulled one platform by digest last week: the whole image stays.
	b.g.Manifests[arm] = graphManifest{UnreachableSince: long, LastUse: recent}
	p = b.g.planUntagged(t0, window)
	if len(p.Remove) != 0 || p.Kept != 1 {
		t.Fatalf("plan %+v: want the index kept for its child's pull", p)
	}
}

func TestR_OCI_018_AReferrerWhoseSubjectIsNotStoredIsARootOfItsOwn(t *testing.T) {
	b := newGraph()
	orphan := b.referrer("signature of an image never pushed here", dig("absent"), long, long)
	p := b.g.planUntagged(t0, window)
	if !slices.Equal(p.Remove, [][32]byte{orphan}) {
		t.Fatalf("plan %+v", p)
	}
}

func TestR_OCI_018_AChildATaggedIndexListsStaysWhenAnUntaggedIndexListingItGoes(t *testing.T) {
	b := newGraph()
	shared := b.manifest("shared platform manifest", time.Time{}, long)
	tagged := b.manifest("tagged index", time.Time{}, long)
	b.lists(tagged, shared)
	b.tag("2.0", tagged)
	old := b.manifest("old index", long, long)
	b.lists(old, shared)
	p := b.g.planUntagged(t0, window)
	if !slices.Equal(p.Remove, [][32]byte{old}) || p.Below[old] != 1 {
		t.Fatalf("plan %+v: want the old index alone, the shared child reachable", p)
	}
}

func sorted(ds [][32]byte) [][32]byte {
	out := slices.Clone(ds)
	slices.SortFunc(out, func(a, b [32]byte) int { return slices.Compare(a[:], b[:]) })
	return out
}

// TestR_OCI_018_WhatTheTrashHoldsReachesItsManifests: a tag in the trash reaches its manifest and that manifest's children as a live tag
// does, and a manifest in the trash is a root of its own, so the sweep neither marks nor removes what a restore must find whole (storage.md
// Q-STOR-744); an attachment tag in the trash is no root, as a live one is none.
func TestR_OCI_018_WhatTheTrashHoldsReachesItsManifests(t *testing.T) {
	b := newGraph()
	idx := b.manifest("index", time.Time{}, recent)
	child := b.manifest("child", time.Time{}, recent)
	b.lists(idx, child)
	b.g.Trashed = append(b.g.Trashed, trashedTag{Tag: "1.0", Digest: idx})
	held := b.manifest("in the trash", long, long)
	b.g.Held = map[[32]byte]bool{held: true}
	cosign, gone := b.manifest("cosign signature of nothing kept", time.Time{}, recent), dig("gone")
	b.g.Trashed = append(b.g.Trashed, trashedTag{Tag: "sha256-" + hex.EncodeToString(gone[:]) + ".sig", Digest: cosign})
	loose := b.manifest("loose", time.Time{}, recent)
	got := b.g.reachable()
	for _, d := range [][32]byte{idx, child, held} {
		if !got[d] {
			t.Errorf("%x is not reachable", d[:4])
		}
	}
	for _, d := range [][32]byte{cosign, loose} {
		if got[d] {
			t.Errorf("%x is reachable", d[:4])
		}
	}
}
