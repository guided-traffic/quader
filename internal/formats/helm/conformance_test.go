package helm

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// conformance is the fixture of the kit over the local class (R-HELM-001, R-HELM-002): an upload goes through the upload route into the
// in-memory twin of the data port, a provenance file signed by a key made once in the test; the index is rendered from the twin's rows
// (R-HELM-006). The class remote's fixtures are remoteConformance's; the virtual class's checks are skipped until it joins (R-HELM-017).
func conformance() formattest.Fixture {
	seed := func(steps ...func(h *formattest.Host) error) func(h *formattest.Host) error {
		return func(h *formattest.Host) error {
			for _, s := range steps {
				if err := s(h); err != nil {
					return err
				}
			}
			return nil
		}
	}
	do := func(fn func(h *formattest.Host) error) func(context.Context, *formattest.Host) error {
		return func(_ context.Context, h *formattest.Host) error { return fn(h) }
	}
	remove := func(reason string, paths ...string) func(context.Context, *formattest.Host) error {
		return func(ctx context.Context, h *formattest.Host) error {
			rq, err := h.NewRequest(ctx, http.MethodGet, paths[0], nil)
			if err != nil {
				return err
			}
			return h.Remove(ctx, rq, reason, paths...)
		}
	}
	nginx := seed(push("nginx", "1.0.0"), push("nginx", "1.1.0"))
	signed := seed(pushSigned("nginx", "1.0.0"), push("nginx", "1.1.0"))
	versions := []string{"0.9.0", "1.0.0-rc.1", "1.0.0", "1.1.0-alpha", "1.1.0"}
	serve := func(method, p string, body []byte) func(context.Context, *formattest.Host) error {
		return func(ctx context.Context, h *formattest.Host) error {
			r, err := h.Serve(ctx, method, p, bytes.NewReader(body), false, func(r *http.Request) { r.ContentLength = int64(len(body)) })
			if err == nil && r.Code >= 300 {
				err = fmt.Errorf("%s %s: %d %s", method, p, r.Code, r.Body.String())
			}
			return err
		}
	}
	archive := chartOf("nginx", "1.0.0", "1.0.0")
	prov := provFor("nginx", "1.0.0", archive)
	provPath := ArchivePath("nginx", "1.0.0") + suffixProvenance
	return formattest.Fixture{
		Host:        hostOptions,
		OptionNames: optionNames(),
		Rejects: []string{
			"charts/nginx/other-1.0.0.tgz", "charts/nginx/nginx-1.0.tgz.zip", "charts/nginx/nginx-one.tgz", "charts/nginx/sub/nginx-1.0.0.tgz",
			"charts/nginx", "charts/../..-1.0.0.tgz", "api/charts/nginx", "api/charts/nginx/1.0.0/extra", "api/charts/nginx/not-a-version",
			"index.yml", "api/chart",
		},
		Paths: []formattest.PathCase{
			{Path: ArchivePath("nginx", "1.0.0"), Want: formats.PathInfo{Kind: formats.Content, Package: "nginx", Version: "1.0.0"}},
			{Path: ArchivePath("nginx", "v1.2"), Want: formats.PathInfo{Kind: formats.Content, Package: "nginx", Version: "1.2.0"}},
			{Path: ArchivePath("nginx", "1.0.0") + ".prov", Want: formats.PathInfo{Kind: formats.Content, Package: "nginx", Version: "1.0.0"}},
			{Path: ArchivePath("my-chart", "0.1.0+build.7"), Want: formats.PathInfo{Kind: formats.Content, Package: "my-chart", Version: "0.1.0+build.7"}},
			{Path: "index.yaml", Want: formats.PathInfo{Kind: formats.PathComputed, NameFiltered: true}},
			{Path: "charts/nginx/notes.txt", Want: formats.PathInfo{Kind: formats.PathMetadata, Package: "nginx"}},
			{Path: "charts", Want: formats.PathInfo{Kind: formats.PathMetadata}},
		},
		Names: []formattest.NameCase{
			{Spellings: []string{"nginx"}},
			{Spellings: []string{"Nginx"}},
			{Spellings: []string{"my_chart.v2"}},
		},
		NameAnswers: &formattest.NamesFixture{ // check 42
			Seed:  func(h *formattest.Host) error { twinOf(h).indexStored = true; return nil },
			Query: formats.NameQuery{Name: "mine"}, Stored: []string{fileIndex},
			Unread: &formattest.UnreadNames{Queued: func(h *formattest.Host) int { return twinOf(h).fills }},
		},
		OtherPackage: &formattest.OtherPackage{Name: "redis", Seed: push("redis", "1.0.0")},
		// Check 31 copies a signed version: the archive leads the target's version and the provenance file joins it (R-HELM-012).
		Copy:    &formattest.CopyFixture{Package: "nginx", Version: "1.0.0", Seed: signed},
		Inspect: formattest.InspectTarGz(ArchivePath("nginx", "1.0.0"), "nginx/Chart.yaml"),
		// The README read from a chart's archive is wiki content (R-HELM-005, R-AUTHZ-034): the version's README and hasReadme, never
		// the index, whose description is the Chart.yaml's.
		WikiSamples: []string{readmeSample},
		Content: []formattest.ContentCase{
			{Name: "the index", Path: fileIndex, Seed: nginx},
			{Name: "the index, HEAD", Method: http.MethodHead, Path: fileIndex, Seed: nginx},
			{Name: "the index of an empty repository", Path: fileIndex},
			{Name: "an archive", Path: ArchivePath("nginx", "1.0.0"), Seed: nginx},
			{Name: "an archive, HEAD", Method: http.MethodHead, Path: ArchivePath("nginx", "1.0.0"), Seed: nginx},
			{Name: "an archive the repository does not hold", Path: ArchivePath("nginx", "9.0.0"), Seed: nginx, Status: http.StatusNotFound},
			{Name: "a provenance file", Path: provPath, Seed: signed},
			{Name: "a provenance file, HEAD", Method: http.MethodHead, Path: provPath, Seed: signed},
			{Name: "a version without a provenance file", Path: ArchivePath("nginx", "1.1.0") + suffixProvenance, Seed: signed, Status: http.StatusNotFound},
		},
		Changes: []formattest.ChangeCase{
			{Name: "a first version (OnCommit)", Package: "nginx", Do: do(push("nginx", "1.0.0"))},
			{Name: "a second version (OnCommit)", Package: "nginx", Seed: push("nginx", "1.0.0"), Do: do(push("nginx", "1.1.0"))},
			{Name: "a version with its provenance file (OnCommit)", Package: "nginx", Seed: push("nginx", "1.1.0"), Do: do(pushSigned("nginx", "1.0.0"))},
			{Name: "a provenance file after its archive (api/prov)", Package: "nginx", Seed: nginx, Do: serve(http.MethodPost, pathUploadProv, prov)},
			{Name: "the removal through the chart repository API", Package: "nginx", Seed: signed, Do: serve(http.MethodDelete, pathDeletePrefix+"nginx/1.0.0", nil)},
			{Name: "the deletion of a version (OnItemsRemoved)", Package: "nginx", Seed: nginx, Do: remove("delete", ArchivePath("nginx", "1.0.0"))},
			{Name: "a version to the trash with its provenance file (OnItemsRemoved)", Package: "nginx", Seed: signed, Do: remove("trash", ArchivePath("nginx", "1.0.0"))},
			{
				Name: "the restore of a version from the trash (OnItemsRestored)", Package: "nginx",
				Seed: func(h *formattest.Host) error {
					if err := signed(h); err != nil {
						return err
					}
					return remove("trash", ArchivePath("nginx", "1.0.0"))(context.Background(), h)
				},
				Do: func(ctx context.Context, h *formattest.Host) error {
					return h.Restore(ctx, nil, ArchivePath("nginx", "1.0.0"))
				},
			},
		},
		Signatures: []formattest.SignatureCase{{
			Kind: kindProvenance, Path: provPath, Commit: pushSigned("nginx", "1.0.0"),
			Want: []formats.SignatureCandidate{{
				Object: formats.SignatureLocator{Blob: sha256.Sum256(prov)}, Subject: sha256.Sum256(archive), Role: formats.SignatureRolePublisher,
				SchemeHint: formats.SignatureSchemeOpenPGP, Source: formats.SignatureSourceSibling, Location: provPath,
				SignedContent: formats.SignatureLocator{Blob: sha256.Sum256(prov), Locator: formats.SignatureLocatorCleartext},
			}},
			// The provenance file goes with its archive (R-HELM-012): the removal through the chart repository API takes both.
			RemoveSubject: func(h *formattest.Host) error {
				return serve(http.MethodDelete, pathDeletePrefix+"nginx/1.0.0", nil)(context.Background(), h)
			},
		}},
		GateCases: []formattest.GateCase{
			{Name: "a chart archive is an artifact", Seed: signed, Path: ArchivePath("nginx", "1.0.0"), Want: formats.GateArtifact, Attested: true},
			{Name: "a provenance file is a signature file", Seed: signed, Path: provPath, Want: formats.GateSignatureFile},
		},
		View: &formattest.ViewFixture{
			Versions: versions, Package: "nginx",
			Prereleases: []string{"1.0.0-rc.1", "1.1.0-alpha"},
			// One line, the three numbers of SemVer; a pre-release in its release's numbers (R-HELM-022).
			Lines: map[string]formattest.Line{
				"0.9.0": {Major: "0", Minor: "9", Patch: "0"}, "1.0.0-rc.1": {Major: "1", Minor: "0", Patch: "0"},
				"1.0.0": {Major: "1", Minor: "0", Patch: "0"}, "1.1.0-alpha": {Major: "1", Minor: "1", Patch: "0"},
				"1.1.0": {Major: "1", Minor: "1", Patch: "0"},
			},
			// A dependency's version as helm dependency update reads it: a pre-release only where the constraint names one; no version
			// and a text the library does not read are no constraint (R-HELM-022).
			Ranges: []formattest.RangeCase{
				{Range: "^1.0.0", Version: "1.1.0", Want: formats.RangeHolds},
				{Range: ">=1.1.0-0", Version: "1.1.0-alpha", Want: formats.RangeHolds},
				{Range: "^1.0.0", Version: "1.1.0-alpha", Want: formats.RangeOutside},
				{Range: "~0.9", Version: "1.0.0", Want: formats.RangeOutside},
				{Range: "latest", Version: "1.0.0", Want: formats.RangeUnknown},
				{Range: "", Version: "1.0.0", Want: formats.RangeUnknown},
			},
			RunsNothing: "nothing on the installing machine: a chart's hooks are workloads of its release in the cluster",
			Seed: func(h *formattest.Host) error {
				for _, v := range versions {
					if err := push("nginx", v)(h); err != nil {
						return err
					}
				}
				return nil
			},
		},
	}
}

// TestR_HELM_001_Conformance runs the conformance kit over the format (R-HELM-001, R-ARCH-010): the routes and their examples, the
// error shape, the crafted archives of check 6, the package rows of an upload, a removal and a restore, the view, the copy of a signed
// version (check 31), the class remote's checks over an upstream index of three versions (R-HELM-013), and the virtual class's merge
// of check 5 over a local and a remote member (R-HELM-017). Milliseconds to a second; chart archives of a few hundred bytes.
func TestR_HELM_001_Conformance(t *testing.T) {
	fx := conformance()
	remoteConformance(&fx)
	virtualConformance(&fx)
	formattest.Run(t, New(), fx)
}

// FuzzR_ARCH_028_Match: Match never resolves a path that is not clean and never panics.
func FuzzR_ARCH_028_Match(f *testing.F) { formattest.FuzzMatch(f, New()) }
