package helm

import (
	"bytes"
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/helm/rows"
)

// policyHost is a remote of the kit whose index holds the chart kitChart kitKept, with its digest or without, under a checksum policy.
func policyHost(t *testing.T, policy string, digest bool) (h *formattest.Host, archive []byte) {
	t.Helper()
	archive = chartOf(kitChart, kitKept, "require")
	doc := upstreamIndex(upstreamEntry{kitChart, kitKept, archive})
	if !digest {
		var kept []string
		for line := range strings.Lines(string(doc)) {
			if !strings.Contains(line, "digest:") {
				kept = append(kept, line)
			}
		}
		doc = []byte(strings.Join(kept, ""))
	}
	o := hostOptions()
	o.Class, o.RemoteURL, o.Remote = formats.Remote, kitUpstream, &formattest.MemRemote{Docs: map[string][]byte{fileIndex: doc}}
	o.Document = map[string]any{"integrity": map[string]any{"checksumPolicy": policy}}
	h = formattest.NewHost(New(), o)
	if err := h.FillUpstream(context.Background(), fileIndex); err != nil {
		t.Fatal(err)
	}
	return h, archive
}

// TestR_HELM_013_RequireHoldsAProvenanceFile: with integrity.checksumPolicy require a remote stores a provenance file that reads as one
// and names, for its archive, the file name and the SHA-256 the index announces; one that names another digest or another file, and one
// that does not read, is upstream_integrity_mismatch with the reason. With verify-if-available every one of them is stored as it came, and
// a stored file that is read again is refused by neither (Q-HELM-46060). Unit, an index of one entry and files of a few hundred bytes.
func TestR_HELM_013_RequireHoldsAProvenanceFile(t *testing.T) {
	p := formats.Path{Path: ArchivePath(kitChart, kitKept) + suffixProvenance}
	archive := chartOf(kitChart, kitKept, "require")
	for _, c := range []struct {
		name string
		prov []byte
		why  string // "" for a file that is held
	}{
		{"its archive's", provFor(kitChart, kitKept, archive), ""},
		{"another build's", provFor(kitChart, kitKept, chartOf(kitChart, kitKept, "another build")), "but the archive's SHA-256 is"},
		{"another chart's", provFor(kitOther, kitKept, archive), "The provenance file signs redis-1.2.0.tgz, not podinfo-1.2.0.tgz."},
		{"no signed message", []byte("files:\n"), "The provenance file is refused: "},
		{"one above its bound", bytes.Repeat([]byte("a"), 64<<10+1), "The provenance file is refused: "},
	} {
		t.Run(c.name, func(t *testing.T) {
			for _, policy := range []string{checksumRequire, "verify-if-available"} {
				h, _ := policyHost(t, policy, true)
				caps := formats.CapabilitiesOf(h.Format()).Remote
				if !caps.Fill.InspectsFill(p) || caps.FillStreams.StreamsFill(p) {
					t.Fatal("the fill of a provenance file is read before its client gets a byte")
				}
				rc := formats.RemoteContext{Repo: h.Repo(), Data: h.FormatData(ID)}
				ins, err := caps.Fill.InspectFill(t.Context(), rc, p, formattest.Spool(c.prov))
				switch e, ok := errs.As(err); {
				case ins != nil:
					t.Errorf("%s: a provenance file states %+v of its version", policy, ins)
				case policy != checksumRequire || c.why == "":
					if err != nil {
						t.Errorf("%s: %v, want it stored", policy, err)
					}
				case !ok || e.Kind != errs.UpstreamFailed || e.Code != errs.CodeUpstreamIntegrityMismatch || !strings.Contains(e.Detail, c.why) ||
					!strings.HasSuffix(e.Detail, "The checksum policy of the remote is require, so the file was not stored."):
					t.Errorf("%s: %v, want the refusal to say %q", policy, err, c.why)
				}
				rc.Reread = true
				if _, err := caps.Fill.InspectFill(t.Context(), rc, p, formattest.Spool(c.prov)); err != nil {
					t.Errorf("%s: a stored file read again: %v", policy, err)
				}
			}
		})
	}

	// The entry left the index, or lost its digest, between the gate and the end of the fetch.
	h, _ := policyHost(t, checksumRequire, false)
	rc := formats.RemoteContext{Repo: h.Repo(), Data: h.FormatData(ID)}
	if _, err := formats.CapabilitiesOf(h.Format()).Remote.Fill.InspectFill(t.Context(), rc, p, formattest.Spool(provFor(kitChart, kitKept, archive))); !hasCode(err, errs.CodeUpstreamIntegrityMismatch) {
		t.Errorf("a provenance file whose archive has no digest any more: %v", err)
	}
}

// TestR_HELM_013_RequireHoldsAProvenanceFileToTheStoredArchive: where the remote holds the archive and the index names another build's
// digest, the provenance file is held to the stored archive's SHA-256: the one of the archive is stored, the one of the other build is
// upstream_integrity_mismatch (Q-HELM-46060). An archive in the trash is none the remote holds: the index decides again. Unit, two
// archives of a few hundred bytes.
func TestR_HELM_013_RequireHoldsAProvenanceFileToTheStoredArchive(t *testing.T) {
	a := formats.Path{Path: ArchivePath(kitChart, kitKept)}
	p := formats.Path{Path: a.Path + suffixProvenance}
	h, indexed := policyHost(t, checksumRequire, true)
	stored := chartOf(kitChart, kitKept, "the build stored first")
	fill := formats.CapabilitiesOf(h.Format()).Remote.Fill
	rc := formats.RemoteContext{Repo: h.Repo(), Data: h.FormatData(ID)}
	if _, err := h.Fill(t.Context(), a, mediaArchive, stored, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := fill.InspectFill(t.Context(), rc, p, formattest.Spool(provFor(kitChart, kitKept, stored))); err != nil {
		t.Errorf("the provenance file of the stored archive: %v", err)
	}
	_, err := fill.InspectFill(t.Context(), rc, p, formattest.Spool(provFor(kitChart, kitKept, indexed)))
	if e, ok := errs.As(err); !ok || e.Kind != errs.UpstreamFailed || e.Code != errs.CodeUpstreamIntegrityMismatch ||
		!strings.Contains(e.Detail, "but the archive's SHA-256 is") {
		t.Errorf("the provenance file of the build the index names: %v, want %s", err, errs.CodeUpstreamIntegrityMismatch)
	}

	if _, err := twinOf(h).RemoveVersion(t.Context(), nil, h.Repo().NumericID(), kitChart, kitKept, rows.StateTrashed); err != nil {
		t.Fatal(err)
	}
	if _, err := fill.InspectFill(t.Context(), rc, p, formattest.Spool(provFor(kitChart, kitKept, indexed))); err != nil {
		t.Errorf("the provenance file of the build the index names, with the stored archive in the trash: %v", err)
	}
}

// TestR_HELM_013_RequireAsksForNoProvenanceFileWithoutADigest: where the index names no digest for the archive, the gate refuses its
// provenance file under require before a request, and says that the remote's policy decided; the archive is announced no digest, which the
// engine refuses under that policy. With another policy neither is refused, and a provenance file is announced none of its own (H-3300).
// Unit, an index of one entry.
func TestR_HELM_013_RequireAsksForNoProvenanceFileWithoutADigest(t *testing.T) {
	a := ArchivePath(kitChart, kitKept)
	for _, c := range []struct {
		policy       string
		digest       bool
		path         string
		announced    bool
		refusedFirst bool
	}{
		{checksumRequire, false, a + suffixProvenance, false, true},
		{checksumRequire, false, a, false, false},
		{checksumRequire, true, a + suffixProvenance, false, false},
		{checksumRequire, true, a, true, false},
		{"verify-if-available", false, a + suffixProvenance, false, false},
		{"verify-if-available", false, a, false, false},
	} {
		h, _ := policyHost(t, c.policy, c.digest)
		rq, err := h.NewRequest(t.Context(), http.MethodGet, c.path, nil)
		if err != nil {
			t.Fatal(err)
		}
		d, err := h.Format().Remote().BeforeArtifact(t.Context(), h, rq, formats.Path{Path: c.path})
		if (err != nil) != c.refusedFirst || (d.SHA256 != nil) != c.announced {
			t.Errorf("%s, a digest %v, %s: %x %v", c.policy, c.digest, c.path, d.SHA256, err)
		}
		if e, ok := errs.As(err); c.refusedFirst && (!ok || e.Kind != errs.UpstreamFailed || e.Code != errs.CodeUpstreamDigestMissing ||
			!strings.Contains(e.Detail, "The checksum policy of the remote requires") || !strings.Contains(e.Detail, "did not ask for the file")) {
			t.Errorf("the refusal: %v", err)
		}
	}
}

// TestR_AUTHZ_008_AStoredProvenanceFileMakesNoVersionCached: the archive is a version's lead file and its provenance file is not, so a
// version of which a remote holds the provenance file alone does not count as cached; the provenance file alone is bound by the format's
// own check (R-REPO-041), and neither the index nor a folder is read at a fill. Unit, no bytes.
func TestR_AUTHZ_008_AStoredProvenanceFileMakesNoVersionCached(t *testing.T) {
	caps := formats.CapabilitiesOf(New()).Remote
	a := ArchivePath(kitChart, kitKept)
	for _, c := range []struct {
		p                     formats.Path
		inspects, leads, bind bool
	}{
		{formats.Path{Path: a}, true, true, false},
		{formats.Path{Path: a + suffixProvenance}, true, false, true},
		{remoteIndexPath(), false, false, false},
		{formats.Path{Path: dirCharts + "/" + kitChart, Folder: true}, false, false, false},
		{formats.Path{Path: dirCharts + "/" + kitChart + "/other.prov"}, false, false, false},
	} {
		if i, l, b := caps.Fill.InspectsFill(c.p), caps.FillLead.LeadsFill(c.p), caps.FillBinds.BindsFill(c.p); i != c.inspects || l != c.leads || b != c.bind {
			t.Errorf("%s: read %v, leads %v, bound %v; want %v, %v, %v", c.p.Path, i, l, b, c.inspects, c.leads, c.bind)
		}
	}
}
