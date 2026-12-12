package helm

import (
	"context"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// conformance is the fixture of the kit over the local class (R-HELM-001, R-HELM-002): an upload goes through the upload route into the
// in-memory twin of the data port; the index, the archives and the provenance files answer 501 until they are served (R-HELM-006,
// R-HELM-008), and the checks of the remote and the virtual class are skipped until those classes join (R-HELM-013, R-HELM-017).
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
	versions := []string{"0.9.0", "1.0.0-rc.1", "1.0.0", "1.1.0-alpha", "1.1.0"}
	const (
		indexLater = "the index of a local repository is R-HELM-006's, not built yet; the route answers 501 until then"
		provLater  = "a provenance file is taken and served with R-HELM-008's and R-HELM-009's second half, not built yet; the route answers 501"
	)
	return formattest.Fixture{
		Host: hostOptions,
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
			{Path: "index.yaml", Want: formats.PathInfo{Kind: formats.PathComputed}},
			{Path: "charts/nginx/notes.txt", Want: formats.PathInfo{Kind: formats.PathMetadata, Package: "nginx"}},
			{Path: "charts", Want: formats.PathInfo{Kind: formats.PathMetadata}},
		},
		Names: []formattest.NameCase{
			{Spellings: []string{"nginx"}},
			{Spellings: []string{"Nginx"}},
			{Spellings: []string{"my_chart.v2"}},
		},
		OtherPackage: &formattest.OtherPackage{Name: "redis", Seed: push("redis", "1.0.0")},
		Inspect:      formattest.InspectTarGz(ArchivePath("nginx", "1.0.0"), "nginx/Chart.yaml"),
		Content: []formattest.ContentCase{
			{Name: "the index", Path: fileIndex, Seed: nginx, Status: http.StatusNotImplemented},
			{Name: "an archive", Path: ArchivePath("nginx", "1.0.0"), Seed: nginx},
			{Name: "an archive, HEAD", Method: http.MethodHead, Path: ArchivePath("nginx", "1.0.0"), Seed: nginx},
			{Name: "an archive the repository does not hold", Path: ArchivePath("nginx", "9.0.0"), Seed: nginx, Status: http.StatusNotFound},
			{Name: "a provenance file", Path: ArchivePath("nginx", "1.0.0") + ".prov", Seed: nginx, Status: http.StatusNotImplemented},
		},
		NoContent: map[string]string{routeIndexGet: indexLater, routeProvGet: provLater},
		Changes: []formattest.ChangeCase{
			{Name: "a first version (OnCommit)", Package: "nginx", Do: do(push("nginx", "1.0.0"))},
			{Name: "a second version (OnCommit)", Package: "nginx", Seed: push("nginx", "1.0.0"), Do: do(push("nginx", "1.1.0"))},
			{Name: "the deletion of a version (OnItemsRemoved)", Package: "nginx", Seed: nginx, Do: remove("delete", ArchivePath("nginx", "1.0.0"))},
			{Name: "a version to the trash (OnItemsRemoved)", Package: "nginx", Seed: nginx, Do: remove("trash", ArchivePath("nginx", "1.1.0"))},
			{
				Name: "the restore of a version from the trash (OnItemsRestored)", Package: "nginx",
				Seed: func(h *formattest.Host) error {
					if err := nginx(h); err != nil {
						return err
					}
					return remove("trash", ArchivePath("nginx", "1.0.0"))(context.Background(), h)
				},
				Do: func(ctx context.Context, h *formattest.Host) error {
					return h.Restore(ctx, nil, ArchivePath("nginx", "1.0.0"))
				},
			},
		},
		NoRevision: map[string]string{
			routeUploadProv:  "a provenance file is taken by R-HELM-009's second half, not built yet; the route answers 501 and changes nothing",
			routeChartDelete: "the removal through the chart repository API is R-HELM-012's, not built yet; the route answers 501 and changes nothing",
		},
		View: &formattest.ViewFixture{
			Versions: versions, Package: "nginx",
			Prereleases:    []string{"1.0.0-rc.1", "1.1.0-alpha"},
			NoVersionLine:  "the version line of the cleanup rules is R-HELM-004's VersionLiner, not built yet",
			NoDependencies: "a chart's dependencies are not read for the screens yet (R-HELM-021)",
			Seed: func(h *formattest.Host) error {
				for _, v := range versions {
					if err := push("nginx", v)(h); err != nil {
						return err
					}
				}
				return nil
			},
		},
		Skip: map[formattest.Check]string{
			formattest.CheckRewrite:         "local class only: the remote class joins with R-HELM-013",
			formattest.CheckMerge:           "local class only: the virtual class joins with R-HELM-017",
			formattest.CheckDelivery:        "local class only: no remote class, so no delivery rules (remote-curation.md R-CUR-023)",
			formattest.CheckUpstreamDeleted: "local class only: no remote class, so no upstream that deletes (repositories-and-proxy.md R-REPO-029)",
			formattest.CheckCatalogue:       "local class only: no remote class, so no upstream catalogue (remote-curation.md R-CUR-023)",
			formattest.CheckVersionPlan:     "local class only: no remote class, so no download ahead and no mirror pass (remote-curation.md R-CUR-011)",
			formattest.CheckWiki:            "no wiki content: a chart's README is inside its archive (R-HELM-001)",
			formattest.CheckSetup:           "no clients yet: the setup snippets and the guide of helm and its push plugin are R-HELM-020's",
		},
	}
}

// TestR_HELM_001_Conformance runs the conformance kit over the format (R-HELM-001, R-ARCH-010): the routes and their examples, the
// error shape, the crafted archives of check 6, the package rows of an upload, a removal and a restore, the view. Milliseconds to a
// second; chart archives of a few hundred bytes.
func TestR_HELM_001_Conformance(t *testing.T) {
	formattest.Run(t, New(), conformance())
}

// FuzzR_ARCH_028_Match: Match never resolves a path that is not clean and never panics.
func FuzzR_ARCH_028_Match(f *testing.F) { formattest.FuzzMatch(f, New()) }
