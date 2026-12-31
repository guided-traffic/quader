package oci

import (
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/oci/rows"
)

// TestR_OCI_057_RangeGrammar: a range is comparators with a version of the tag order, joined by single spaces, at most 256 bytes.
func TestR_OCI_057_RangeGrammar(t *testing.T) {
	x := newExposure()
	for _, ok := range []string{">=1.25 <1.27", "=1.0", ">v2", "<=3.1.4-rc1", ">1 <2 >=1.5", strings.TrimSpace(strings.Repeat(">=1.0 ", 42))} {
		if err := x.ValidateRange(ok); err != nil {
			t.Errorf("%q refused: %v", ok, err)
		}
	}
	for _, bad := range []string{
		"", " ", ">=1.25  <1.27", ">=1.25 ", "1.25", ">=latest", "~1.2", "^1.2", ">= 1.2", "=>1.2", ">=1.2,<2", ">=1..2",
		strings.TrimSpace(strings.Repeat(">=1.0 ", 43)), // 257 bytes
	} {
		if err := x.ValidateRange(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	if err := x.ValidateRange(">=1.2 <x"); err == nil || !strings.Contains(err.Error(), ">=1.25 <1.27") {
		t.Errorf("the refusal shows no example: %v", err)
	}
}

// TestR_OCI_057_InRangeAndPrerelease: InRange decides a tag by the tag order, a tag that is no version lies in no range; the catalog's
// versioning, which the decision point's pre-release stage asks, calls latest a version that is no pre-release (Q-OCI-331) and a string
// that is no tag no version.
func TestR_OCI_057_InRangeAndPrerelease(t *testing.T) {
	x := newExposure()
	cases := []struct {
		tag, expr string
		in        bool
	}{
		{"1.0", ">=1.0 <2", true},
		{"1.0", strings.TrimSpace(strings.Repeat(">=1.0 ", 42)), true},
		{"v1.5", ">=1.0 <2", true},
		{"1.9.9-alpine", ">=1.0 <2", true},
		{"2.0", ">=1.0 <2", false},
		{"2.0-rc1", ">=1.0 <2", true}, // older than 2: the pre-release stage decides it
		{"0.9", ">=1.0 <2", false},
		{"1.0", "=1.0", true},
		{"1.00", "=1.0", false}, // two different tags never compare equal (Q-OCI-17)
		{"1.0", ">1.0", false},
		{"1.0-rc1", "<1.0", true},
		{"latest", ">=0", false},
		{"sha256-" + strings.Repeat("a", 64) + ".sig", ">=0", false},
		{"1.0", ">=1.0 <", false}, // a range that does not parse admits nothing
	}
	for _, c := range cases {
		if got := x.InRange(c.tag, c.expr); got != c.in {
			t.Errorf("InRange(%q, %q) = %v, want %v", c.tag, c.expr, got, c.in)
		}
	}
	v := formats.CatalogEntry(New()).Exposure.Versioning
	if v == nil {
		t.Fatal("the catalog entry has no versioning")
	}
	pres := []struct {
		tag     string
		pre, ok bool
	}{
		{"1.0", false, true},
		{"1.0-rc1", true, true},
		{"2.0-beta.2", true, true},
		{"1.0-alpine", false, true},
		{"latest", false, true},
		{"not a tag", false, false},
		{"", false, false},
	}
	for _, c := range pres {
		if pre, ok := v.Prerelease(c.tag); pre != c.pre || ok != c.ok {
			t.Errorf("Prerelease(%q) = %v, %v; want %v, %v", c.tag, pre, ok, c.pre, c.ok)
		}
	}
}

// TestR_OCI_057_ReachOfAFixtureGraph: an exposed tag reaches its index, the index's platform manifests, their configs and layers, a
// referrer of a reached manifest and the attachment tag of a reached digest; nothing of a tag the rules do not expose.
func TestR_OCI_057_ReachOfAFixtureGraph(t *testing.T) {
	d := func(s string) [32]byte { return sha256.Sum256([]byte(s)) }
	index, amd, arm, cfgA, cfgB, layer := d("index"), d("amd64"), d("arm64"), d("cfg-a"), d("cfg-b"), d("layer")
	ref, sig, sigLayer := d("referrer"), d("sig"), d("sig-layer")
	hidden, hiddenLayer, hiddenSig := d("hidden"), d("hidden-layer"), d("hidden-sig")
	tagOf := func(x [32]byte, suffix string) string { return "sha256-" + hex.EncodeToString(x[:]) + suffix }
	g := rows.Graph{
		Manifests: []rows.GraphManifest{
			{Digest: index}, {Digest: amd}, {Digest: arm}, {Digest: ref, Subject: &amd}, {Digest: sig}, {Digest: hidden}, {Digest: hiddenSig},
		},
		Edges: []rows.GraphEdge{
			{From: index, To: amd, Kind: "manifest"},
			{From: index, To: arm, Kind: "manifest"},
			{From: amd, To: cfgA, Kind: "config"},
			{From: amd, To: layer, Kind: "layer"},
			{From: arm, To: cfgB, Kind: "config"},
			{From: arm, To: layer, Kind: "layer"},
			{From: sig, To: sigLayer, Kind: "layer"},
			{From: hidden, To: hiddenLayer, Kind: "layer"},
		},
		Tags: []rows.GraphTag{
			{Tag: "1.0", Digest: index},
			{Tag: tagOf(index, ".sig"), Digest: sig},
			{Tag: "2.0", Digest: hidden},
			{Tag: tagOf(hidden, ".sig"), Digest: hiddenSig},
		},
	}
	r := reachOf(g, true, func(tag string) bool { return tag == "1.0" })
	for name, x := range map[string][32]byte{
		"index": index, "amd64": amd, "arm64": arm, "a config": cfgA, "b config": cfgB, "the layer": layer, "the referrer": ref,
		"the signature": sig, "the signature's layer": sigLayer,
	} {
		if !r.has(x) {
			t.Errorf("%s is not reached", name)
		}
	}
	for name, x := range map[string][32]byte{"2.0": hidden, "2.0's layer": hiddenLayer, "2.0's signature": hiddenSig} {
		if r.has(x) {
			t.Errorf("%s is reached", name)
		}
	}
	if !r.tag("1.0") || !r.tag(tagOf(index, ".sig")) || r.tag(tagOf(hidden, ".sig")) || r.tag(tagOf(hidden, "")) {
		t.Error("the attachment tags do not follow their subjects")
	}
	back, ok := decodeReach(r.encode())
	if !ok || back.cut || !slices.Equal(back.digests, r.digests) {
		t.Fatalf("the rendition does not round-trip")
	}
	g.Cut = true
	if cut, _ := decodeReach(reachOf(g, true, func(string) bool { return false }).encode()); cut == nil || !cut.cut || len(cut.digests) != 0 {
		t.Fatalf("a cut graph with nothing exposed: %+v", cut)
	}
	if _, ok := decodeReach([]byte{0, 1}); ok {
		t.Fatal("a rendition of a partial digest decodes")
	}
}
