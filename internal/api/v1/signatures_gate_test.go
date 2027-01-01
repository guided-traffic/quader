package v1

import (
	"encoding/hex"
	"encoding/json"
	"testing"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/formats/oci"
	"github.com/guided-traffic/quader/internal/signatures"
	sgate "github.com/guided-traffic/quader/internal/signatures/gate"
)

// TestR_SIG_071_TheImpactRequestNamesOneChange: exactly one of anchor (with its change), block and projectAnchors, which must be false;
// the parameter anchors of the preview is references separated by commas, empty for any anchor (R-SIG-071, R-SIG-072). Unit, no document.
func TestR_SIG_071_TheImpactRequestNamesOneChange(t *testing.T) {
	id, off, on := int64(4), false, true
	remove := gen.SignatureImpactRequestChange("remove")
	if ch, err := impactChange(gen.SignatureImpactRequest{Anchor: &id, Change: &remove}); err != nil || ch.Anchor != 4 || ch.AnchorChange != sgate.AnchorRemove {
		t.Errorf("an anchor removed: %+v %v", ch, err)
	}
	if ch, err := impactChange(gen.SignatureImpactRequest{ProjectAnchors: &off}); err != nil || !ch.ProjectAnchorsOff {
		t.Errorf("project anchors off: %+v %v", ch, err)
	}
	for name, bad := range map[string]gen.SignatureImpactRequest{
		"nothing":                      {},
		"an anchor without its change": {Anchor: &id},
		"two changes":                  {Anchor: &id, Change: &remove, ProjectAnchors: &off},
		"project anchors on":           {ProjectAnchors: &on},
		"a change without anchor":      {Change: &remove, ProjectAnchors: &off},
	} {
		if _, err := impactChange(bad); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	if refs, err := previewAnchors(" installation/release-key , project/team-key"); err != nil || len(refs) != 2 || refs[1] != "project/team-key" {
		t.Errorf("two references: %v %v", refs, err)
	}
	if refs, err := previewAnchors(""); err != nil || refs == nil || len(refs) != 0 {
		t.Errorf("any anchor: %v %v", refs, err)
	}
	for _, bad := range []string{"release-key", "installation/release-key,installation/release-key", "elsewhere/x"} {
		if _, err := previewAnchors(bad); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}

// TestR_SIG_073_AVersionIsRefusedWhenOneArtifactIs: the summary of a version's files: a refusal first (its reason), then a pending one,
// else a pass by a release or by the first artifact's signature; a file that is no artifact decides nothing. Unit.
func TestR_SIG_073_AVersionIsRefusedWhenOneArtifactIs(t *testing.T) {
	pass := sgate.Assessed{Artifact: true, Judgement: sgate.Judgement{Outcome: sgate.Pass, Signature: 9}}
	released := sgate.Assessed{Artifact: true, Judgement: sgate.Judgement{Outcome: sgate.Pass, Released: true}}
	pending := sgate.Assessed{Artifact: true, Judgement: sgate.Judgement{Outcome: sgate.Pending}}
	refused := sgate.Assessed{Artifact: true, Judgement: sgate.Judgement{Outcome: sgate.Refused, Reason: sgate.ReasonMissing}}
	layer := sgate.Assessed{Judgement: sgate.Judgement{Outcome: sgate.Refused, Reason: sgate.ReasonInvalid}}
	for name, c := range map[string]struct {
		in   []sgate.Assessed
		want gateSummary
	}{
		"a signature passes":       {[]sgate.Assessed{layer, pass}, gateSummary{outcome: sgate.Pass, signature: 9}},
		"a release passes":         {[]sgate.Assessed{pass, released}, gateSummary{outcome: sgate.Pass, released: true}},
		"pending before a pass":    {[]sgate.Assessed{pass, pending}, gateSummary{outcome: sgate.Pending}},
		"a refusal before pending": {[]sgate.Assessed{pending, refused, pass}, gateSummary{outcome: sgate.Refused, reason: sgate.ReasonMissing}},
		"nothing is an artifact":   {[]sgate.Assessed{layer}, gateSummary{outcome: sgate.Pass}},
	} {
		if got := summarize(c.in); got != c.want {
			t.Errorf("%s: %+v, want %+v", name, got, c.want)
		}
	}
	if refusedMember, reason := (gateSummary{outcome: sgate.Pending}).refusedMember(); *refusedMember || reason == nil || *reason != "pending" {
		t.Errorf("pending: %v %v", *refusedMember, reason)
	}
}

// TestR_SIG_073_AnImageIndexsPlatformsAreDecidedApart: the member platforms of a version's gate keep the index's order; a stored platform
// takes its own judgement in turn (passed by a signature or a release, refused with its reason, pending), one no holder stores reads
// not_stored and takes none; the platforms' manifests are judged after the entry's own files, which the summary alone reads, at the path
// the OCI format stores a manifest by its digest. Unit.
func TestR_SIG_073_AnImageIndexsPlatformsAreDecidedApart(t *testing.T) {
	d := func(b byte) [32]byte { return [32]byte{b} }
	stored := func(p string, b byte) gatePlatform {
		return gatePlatform{platform: p, digest: d(b), file: &gateFile{path: ociManifestPath("app", d(b)), blob: d(b)}}
	}
	plats := []gatePlatform{
		stored("linux/amd64", 1),
		stored("linux/arm64", 2),
		{platform: "linux/s390x", digest: d(3)},
		stored("linux/arm/v7", 4),
		stored("linux/ppc64le", 5),
	}
	got := platformDecisions(plats, []sgate.Assessed{
		{Artifact: true, Judgement: sgate.Judgement{Outcome: sgate.Pass, Signature: 7}},
		{Artifact: true, Judgement: sgate.Judgement{Outcome: sgate.Refused, Reason: sgate.ReasonUntrusted}},
		{Artifact: true, Judgement: sgate.Judgement{Outcome: sgate.Pending}},
		{Artifact: true, Judgement: sgate.Judgement{Outcome: sgate.Pass, Released: true}},
	})
	type row struct {
		platform, decision, reason, passedBy string
		signature                            int64
	}
	want := []row{
		{"linux/amd64", "pass", "", "signature", 7},
		{"linux/arm64", "refused", "untrusted", "", 0},
		{"linux/s390x", "not_stored", "", "", 0},
		{"linux/arm/v7", "pending", "", "", 0},
		{"linux/ppc64le", "pass", "", "release", 0},
	}
	if len(got) != len(want) {
		t.Fatalf("%d platforms, want %d", len(got), len(want))
	}
	for i, g := range got {
		r := row{platform: g.Platform, decision: string(g.Decision)}
		if g.Reason != nil {
			r.reason = string(*g.Reason)
		}
		if g.PassedBy != nil {
			r.passedBy = string(g.PassedBy.Kind)
			if g.PassedBy.Signature != nil {
				r.signature = *g.PassedBy.Signature
			}
		}
		if r != want[i] {
			t.Errorf("platform %d: %+v, want %+v", i, r, want[i])
		}
	}
	if got[2].Digest != "sha256:"+hex.EncodeToString(plats[2].digest[:]) {
		t.Errorf("the digest: %s", got[2].Digest)
	}

	own := []gateFile{{path: "app/_tags/1.0", blob: d(9)}}
	all := withPlatforms(own, plats)
	if len(all) != 5 || all[0].path != "app/_tags/1.0" || all[1].blob != d(1) || all[4].blob != d(5) || len(own) != 1 {
		t.Errorf("the files judged: %+v", all)
	}
	if p := ociManifestPath("team/app", d(1)); p != oci.ManifestPath("team/app", "sha256:"+hex.EncodeToString(plats[0].digest[:])) {
		t.Errorf("the manifest's path %q is not the OCI format's", p)
	}
}

// TestR_SIG_061_TheGateNamesTheAnchorsThatKnowSigners: the anchors a repository's gate accepts carry their title and kind; a reference whose
// anchor is gone and one to a timestamping authority are not in use. Unit, microseconds.
func TestR_SIG_061_TheGateNamesTheAnchorsThatKnowSigners(t *testing.T) {
	byRef := map[string]signatures.AnchorRecord{
		"installation/release-ca": {Title: "Release CA", Kind: "ca", Material: json.RawMessage(`{"ca":{"certificates":"x"}}`)},
		"installation/timestamps": {Title: "Timestamps", Kind: "ca", Material: json.RawMessage(`{"ca":{"certificates":"x","use":"timestamping"}}`)},
	}
	got := gateAnchorsOf([]string{"installation/release-ca", "installation/timestamps", "project/gone"}, byRef)
	if len(got) != 3 || got[0].Removed || got[0].Title == nil || *got[0].Title != "Release CA" || got[0].Kind == nil {
		t.Fatalf("the anchors: %+v", got)
	}
	for _, a := range got[1:] {
		if !a.Removed || a.Title != nil || a.Kind != nil {
			t.Errorf("%s: %+v, want it not in use", a.Ref, a)
		}
	}
}
