package terraform

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// canonicalOf maps a route example to the canonical path it stands for: the module routes below v1/ to the layout's paths with the
// address in lower case, the discovery document to itself; an upload addresses no path before its archive is read.
func canonicalOf(example string) (string, bool) {
	if example == DiscoveryPath {
		return DiscoveryPath, true
	}
	rest, ok := strings.CutPrefix(example, protocolV1)
	if !ok {
		return "", false
	}
	seg := strings.Split(rest, "/")
	if len(seg) < 4 {
		return rest, true
	}
	for i := 1; i <= 3; i++ {
		seg[i] = strings.ToLower(seg[i])
	}
	return strings.Join(seg, "/"), true
}

// conformance is the fixture of the kit over the local class (R-TF-014): a publish goes through the upload route into the in-memory
// twin of the data port; the checks of the remote and the virtual class are skipped with the reason until those classes join.
func conformance() formattest.Fixture {
	seed := func(vs ...string) func(h *formattest.Host) error {
		return func(h *formattest.Host) error {
			for _, v := range vs {
				if err := publishModule(v, "module.tar.gz")(h); err != nil {
					return err
				}
			}
			return nil
		}
	}
	do := func(fn func(h *formattest.Host) error) func(context.Context, *formattest.Host) error {
		return func(_ context.Context, h *formattest.Host) error { return fn(h) }
	}
	remove := func(reason string) func(context.Context, *formattest.Host) error {
		return func(ctx context.Context, h *formattest.Host) error {
			rq, err := h.NewRequest(ctx, http.MethodGet, "v1/modules/acme/network/aws/versions", nil)
			if err != nil {
				return err
			}
			return h.Remove(ctx, rq, reason, ArchivePath("acme/network/aws", "1.0.0", ArchiveTarGz))
		}
	}
	versions := []string{"1.0.0", "1.1.0", "2.0.0-rc.1", "2.0.0"}
	const archive = "modules/acme/network/aws/1.0.0/archive.tar.gz"
	return formattest.Fixture{
		Host:    hostOptions,
		Rejects: []string{"v1/modules/acme/network/aws/1.0.0/archive.tgz", "v1/modules/acme/net%2Fwork/aws/versions", "v1/modules/acme/network/AWS/versions", "v1/modules/-acme/network/aws/versions", "v1/modules/acme/network/aws/1.0.0+b/download", "upload/modules/acme/../aws/1.0.0", "v1/providers/acme/inventory/versions"},
		Paths: []formattest.PathCase{
			{Path: archive, Want: formats.PathInfo{Kind: formats.Content, Package: "acme/network/aws", Version: "1.0.0"}},
			{Path: "modules/acme/network/aws/1.0.0/archive.zip", Want: formats.PathInfo{Kind: formats.Content, Package: "acme/network/aws", Version: "1.0.0"}},
			{Path: "modules/acme/network/aws/versions", Want: formats.PathInfo{Kind: formats.PathMetadata, Package: "acme/network/aws"}},
			{Path: "modules/acme/network/aws/1.0.0/download", Want: formats.PathInfo{Kind: formats.PathVolatile, Package: "acme/network/aws", Version: "1.0.0"}},
			{Path: "modules/acme/network/aws/1.0.0/other.tar.gz", Want: formats.PathInfo{Kind: formats.PathMetadata, Package: "acme/network/aws", Version: "1.0.0"}},
			{Path: "modules/Acme/network/aws/versions", Want: formats.PathInfo{Kind: formats.PathMetadata}},
			{Path: DiscoveryPath, Want: formats.PathInfo{Kind: formats.PathComputed}},
			{Path: "", Want: formats.PathInfo{Kind: formats.PathComputed}},
		},
		Canonical: canonicalOf,
		Protocol:  func(canonical string) string { return protocolV1 + canonical },
		Names: []formattest.NameCase{
			{Spellings: []string{"acme/network/aws", "Acme/Network/aws", "ACME/NETWORK/aws"}},
			{Spellings: []string{"hashicorp/consul/aws"}},
		},
		// The module beside every content case's own, for check 21 (R-BAS-086): one no case reads.
		OtherPackage: &formattest.OtherPackage{Name: "acme/storage/aws", Seed: publishAs("acme", "storage", "aws", "3.0.0", "module.zip")},
		OptionNames:  []string{"token = ", "QUADER_TOKEN"},
		Inspect:      append(formattest.InspectTarGz(archive, "main.tf"), formattest.InspectZip("modules/acme/network/aws/1.0.0/archive.zip", "main.tf")...),
		Content: []formattest.ContentCase{
			{Name: "discovery", Path: DiscoveryPath},
			{Name: "versions", Path: "v1/modules/acme/network/aws/versions", Seed: seed("1.0.0", "1.1.0")},
			{Name: "versions of a module spelled in another case", Path: "v1/modules/Acme/Network/aws/versions", Seed: seed("1.0.0")},
			{Name: "versions of an unknown module", Path: "v1/modules/acme/nope/aws/versions", Status: http.StatusNotFound},
			{Name: "download", Path: "v1/modules/acme/network/aws/1.0.0/download", Seed: seed("1.0.0"), Status: http.StatusNoContent},
			{Name: "download of an unknown version", Path: "v1/modules/acme/network/aws/9.9.9/download", Seed: seed("1.0.0"), Status: http.StatusNotFound},
			{Name: "archive", Path: "v1/modules/acme/network/aws/1.0.0/archive.tar.gz", Seed: seed("1.0.0")},
			{Name: "archive of the other type", Path: "v1/modules/acme/network/aws/1.0.0/archive.zip", Seed: seed("1.0.0"), Status: http.StatusNotFound},
			{Name: "archive of an unknown version", Path: "v1/modules/acme/network/aws/9.9.9/archive.tar.gz", Status: http.StatusNotFound},
		},
		Changes: []formattest.ChangeCase{
			{Name: "a first publish (OnCommit)", Package: "acme/network/aws", Do: do(publishModule("1.0.0", "module.tar.gz"))},
			{Name: "a later version (OnCommit)", Package: "acme/network/aws", Seed: seed("1.0.0"), Do: do(publishModule("1.1.0", "module.zip"))},
			{Name: "the deletion of a version (OnItemsRemoved)", Package: "acme/network/aws", Seed: seed("1.0.0", "1.1.0"), Do: remove("delete")},
			{
				Name: "the restore of a version from the trash (OnItemsRestored)", Package: "acme/network/aws",
				Seed: func(h *formattest.Host) error {
					if err := seed("1.0.0", "1.1.0")(h); err != nil {
						return err
					}
					return remove("trash")(context.Background(), h)
				},
				Do: func(ctx context.Context, h *formattest.Host) error {
					return h.Restore(ctx, nil, ArchivePath("acme/network/aws", "1.0.0", ArchiveTarGz))
				},
			},
		},
		NoRevision: map[string]string{},
		View: &formattest.ViewFixture{
			Versions: versions, Package: "acme/network/aws", Prereleases: []string{"2.0.0-rc.1"},
			Lines: map[string]formattest.Line{
				"1.0.0": {Major: "1", Minor: "0", Patch: "0"}, "1.1.0": {Major: "1", Minor: "1", Patch: "0"},
				"2.0.0-rc.1": {Major: "2", Minor: "0", Patch: "0"}, "2.0.0": {Major: "2", Minor: "0", Patch: "0"},
			},
			NoDependencies: "a module names its dependencies in its HCL, which Quader does not parse (Q-TF-16)",
			Seed:           func(h *formattest.Host) error { return seed(versions...)(h) },
		},
		Skip: map[formattest.Check]string{
			formattest.CheckRewrite:         "local class only: the remote class joins with R-TF-015 to R-TF-017",
			formattest.CheckMerge:           "local class only: the virtual class joins with R-TF-020",
			formattest.CheckDelivery:        "local class only: no remote class, so no delivery rules (remote-curation.md R-CUR-023)",
			formattest.CheckUpstreamDeleted: "local class only: no remote class, so no upstream that deletes (repositories-and-proxy.md R-REPO-029)",
			formattest.CheckCatalogue:       "local class only: no remote class, so no upstream catalogue (remote-curation.md R-CUR-023)",
			formattest.CheckVersionPlan:     "local class only: no remote class, so no download ahead and no mirror pass (remote-curation.md R-CUR-011)",
			formattest.CheckWiki:            "no wiki content: Quader reads no README of a module (Q-TF-16)",
		},
	}
}

// TestR_ARCH_010_Conformance runs the conformance kit over the format (R-TF-014): it passes with exactly the skips of the fixture, each
// with its reason. Milliseconds to a few seconds; archives of a few hundred bytes and the kit's crafted inputs.
func TestR_ARCH_010_Conformance(t *testing.T) {
	formattest.Run(t, Format{}, conformance())
}

// FuzzR_ARCH_028_Match: Match never resolves a path that is not clean and never panics.
func FuzzR_ARCH_028_Match(f *testing.F) { formattest.FuzzMatch(f, Format{}) }
