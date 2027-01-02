package helm

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/helm/rows"
)

// gateOf is what the gate of a remote answers a GET of a file.
func gateOf(t *testing.T, h *formattest.Host, p string) (formats.Digests, error) {
	t.Helper()
	rq, err := h.NewRequest(t.Context(), http.MethodGet, p, nil)
	if err != nil {
		t.Fatal(err)
	}
	return h.Format().Remote().BeforeArtifact(t.Context(), h, rq, formats.Path{Path: p})
}

// leaveOut fills the remote's index with the entries alone, as a refresh after its upstream dropped the others.
func leaveOut(t *testing.T, h *formattest.Host, es ...upstreamEntry) {
	t.Helper()
	fill(t, h, upstreamIndex(es...), time.Now(), time.Now().Add(-time.Hour))
}

// TestR_HELM_013_TheProvenanceFileOfAHeldArchiveIsAskedAfterTheIndexDroppedIt: the gate lets the provenance file of a chart the index no
// longer lists through while the remote holds its archive live under that spelling, and announces no digest; an archive, a chart never
// held, another spelling and an archive in the trash stay 404 (Q-HELM-15280). Under require the file is held to the stored archive.
// Unit, indexes of at most three entries and archives of a few hundred bytes.
func TestR_HELM_013_TheProvenanceFileOfAHeldArchiveIsAskedAfterTheIndexDroppedIt(t *testing.T) {
	es := kitEntries()
	h, _ := remotePair(t, upstreamIndex(es...))
	fetch(t, h, kitChart, kitKept, es[1].archive)
	leaveOut(t, h, es[2])
	prov := ArchivePath(kitChart, kitKept) + suffixProvenance
	if d, err := gateOf(t, h, prov); err != nil || d.SHA256 != nil {
		t.Errorf("the .prov of the held chart: %x %v, want it asked for without a digest", d.SHA256, err)
	}
	absent := func(what, p string) {
		t.Helper()
		if _, err := gateOf(t, h, p); !hasCode(err, errs.CodeNotFound) {
			t.Errorf("%s: %v, want 404", what, err)
		}
	}
	absent("the .prov of a dropped chart the remote does not hold", ArchivePath(kitChart, kitRefused)+suffixProvenance)
	absent("its archive", ArchivePath(kitChart, kitRefused))
	absent("the .prov of the held chart under another spelling", ArchivePath(kitChart, "v"+kitKept)+suffixProvenance)
	if _, err := twinOf(h).RemoveVersion(t.Context(), nil, h.Ref().ID, kitChart, kitKept, rows.StateTrashed); err != nil {
		t.Fatal(err)
	}
	absent("the .prov of the chart in the trash", prov)

	h, _ = policyHost(t, checksumRequire, true)
	stored := chartOf(kitChart, kitKept, "the stored build")
	if _, err := h.Fill(t.Context(), formats.Path{Path: ArchivePath(kitChart, kitKept)}, mediaArchive, stored, nil); err != nil {
		t.Fatal(err)
	}
	leaveOut(t, h, es[2])
	if _, err := gateOf(t, h, prov); err != nil {
		t.Errorf("under require, the .prov of the held chart: %v, want it asked for", err)
	}
	rc := formats.RemoteContext{Repo: h.Repo(), Data: h.FormatData(ID)}
	inspect := func(signed []byte) error {
		_, err := formats.CapabilitiesOf(h.Format()).Remote.Fill.InspectFill(t.Context(), rc, formats.Path{Path: prov},
			formattest.Spool(provFor(kitChart, kitKept, signed)))
		return err
	}
	if err := inspect(stored); err != nil {
		t.Errorf("under require, the .prov of the stored archive: %v", err)
	}
	if err := inspect(chartOf(kitChart, kitKept, "another build")); !hasCode(err, errs.CodeUpstreamIntegrityMismatch) {
		t.Errorf("under require, the .prov of another build: %v, want %s", err, errs.CodeUpstreamIntegrityMismatch)
	}
}

// TestR_HELM_012_ACopyOfAChartItsUpstreamDroppedSaysThatItsSignatureIsNotKnown: a chart copied out of a remote whose index no longer
// lists it, without a provenance file, is copied with the note helm_provenance_unknown, and so is the same copy again; a listed chart
// without one, a dropped chart whose file the remote holds and a local source say nothing (Q-HELM-15280). Unit, files of a few hundred
// bytes.
func TestR_HELM_012_ACopyOfAChartItsUpstreamDroppedSaysThatItsSignatureIsNotKnown(t *testing.T) {
	es := kitEntries()
	src, dst := remotePair(t, upstreamIndex(es...))
	said := func(what string, src *formattest.Host, e upstreamEntry) []formats.CopyNote {
		t.Helper()
		notes, err := copyChartSaying(t, src, dst, e.name, e.version)
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		return notes
	}
	for _, e := range es {
		fetch(t, src, e.name, e.version, e.archive)
	}
	signed := ArchivePath(es[1].name, es[1].version) + suffixProvenance
	if _, err := src.Fill(context.Background(), formats.Path{Path: signed}, "text/plain", provFor(es[1].name, es[1].version, es[1].archive), nil); err != nil {
		t.Fatal(err)
	}
	leaveOut(t, src, es[2])
	for _, what := range []string{"a dropped chart", "the same copy again"} {
		got := said(what, src, es[0])
		if len(got) != 1 || got[0].Code != "helm_provenance_unknown" {
			t.Fatalf("%s says %+v, want helm_provenance_unknown", what, got)
		}
		for _, name := range []string{src.Ref().Name.String(), es[0].name, es[0].version} {
			if !strings.Contains(got[0].Text, name) {
				t.Errorf("%s: %q does not name %s", what, got[0].Text, name)
			}
		}
	}
	if got := said("a dropped chart with its .prov", src, es[1]); got != nil {
		t.Errorf("a dropped chart with its .prov says %+v", got)
	}
	if got := said("a listed chart", src, es[2]); got != nil {
		t.Errorf("a listed chart without a .prov says %+v", got)
	}

	src, dst = copyPair(t)
	if err := push("nginx", "1.1.0")(src); err != nil {
		t.Fatal(err)
	}
	if got := said("a local source", src, upstreamEntry{"nginx", "1.1.0", nil}); got != nil {
		t.Errorf("a chart of a local repository says %+v", got)
	}
}
