package gomod

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// conformance is the fixture of the kit over the local class (R-GO-001, R-GO-002): a publish goes through the PUT route into the
// in-memory twin of the data port; the list, @latest and .info are computed from the version rows (R-GO-008); a delete, the trash and
// its restore move the rows (R-GO-009); a zip is attested and a .mod is not, neither judged by the signature gate (R-GO-022); the checks
// of the remote and the virtual class are skipped until those classes join (R-GO-011, R-GO-015).
func conformance() formattest.Fixture {
	const lib = "git.example.com/acme/lib"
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
	// remove removes files as the item store does, for a reason: "delete", "trash" (R-GO-009).
	remove := func(reason string, paths ...string) func(context.Context, *formattest.Host) error {
		return func(ctx context.Context, h *formattest.Host) error {
			rq, err := h.NewRequest(ctx, http.MethodGet, paths[0], nil)
			if err != nil {
				return err
			}
			return h.Remove(ctx, rq, reason, paths...)
		}
	}
	held := seed(publish(lib, "v1.0.0"), publish(lib, "v1.1.0"))
	zipPath := func(v string) string { p, _ := ZipPath(lib, v); return p }
	modPath := func(v string) string { p, _ := ModPath(lib, v); return p }
	pseudo := "v1.0.1-0.20261213101500-0123456789ab"
	versions := []string{"v0.9.0", "v1.0.0-rc.1", "v1.0.0", pseudo, "v1.1.0"}
	return formattest.Fixture{
		Host: hostOptions,
		Rejects: []string{
			"git.example.com/acme/lib/@v/v1.0.0.tar", "git.example.com/acme/lib/@v/list/extra", "git.example.com/acme/lib/@latest/x",
			"@v/list", "Git.example.com/acme/lib/@v/list", "git.example.com/acme/lib/@v/", "git.example.com/acme/lib",
			"git.example.com/acme/lib/@v/.zip", "git.example.com//lib/@v/list",
		},
		Paths: []formattest.PathCase{
			{Path: zipPath("v1.0.0"), Want: formats.PathInfo{Kind: formats.Content, Package: lib, Version: "v1.0.0"}},
			{Path: modPath("v1.0.0"), Want: formats.PathInfo{Kind: formats.Content, Package: lib, Version: "v1.0.0"}},
			{Path: "github.com/!azure/sdk/@v/v1.0.0.zip", Want: formats.PathInfo{Kind: formats.Content, Package: "github.com/Azure/sdk", Version: "v1.0.0"}},
			{Path: lib + "/@v/v1.0.0.info", Want: formats.PathInfo{Kind: formats.PathMetadata, Package: lib, Version: "v1.0.0"}},
			{Path: lib + "/@v/list", Want: formats.PathInfo{Kind: formats.PathMetadata, Package: lib}},
			{Path: lib + "/@latest", Want: formats.PathInfo{Kind: formats.PathMetadata, Package: lib}},
			{Path: lib + "/@v/v1.2.zip", Want: formats.PathInfo{Kind: formats.PathMetadata, Package: lib}},
			{Path: lib + "/@v/notes.txt", Want: formats.PathInfo{Kind: formats.PathMetadata, Package: lib}},
			{Path: "git.example.com", Want: formats.PathInfo{Kind: formats.PathMetadata}},
		},
		Names: []formattest.NameCase{
			{Spellings: []string{lib}},
			{Spellings: []string{"github.com/Azure/azure-sdk-for-go/v2"}},
			{Spellings: []string{"gopkg.in/yaml.v3"}},
		},
		OtherPackage: &formattest.OtherPackage{Name: "git.example.com/acme/tool", Seed: publish("git.example.com/acme/tool", "v1.0.0")},
		Inspect:      formattest.InspectZip(zipPath("v1.0.0"), lib+"@v1.0.0/go.mod"),
		Content: []formattest.ContentCase{
			{Name: "a module's list", Path: lib + "/@v/list", Seed: held},
			{Name: "a module's list, HEAD", Method: http.MethodHead, Path: lib + "/@v/list", Seed: held},
			{Name: "the list of a module the repository does not hold", Path: "git.example.com/acme/none/@v/list", Seed: held, Status: http.StatusNotFound},
			{Name: "a module's @latest", Path: lib + "/@latest", Seed: held},
			{Name: "a version's .info", Path: lib + "/@v/v1.0.0.info", Seed: held},
			{Name: "the .info of a version the repository does not hold", Path: lib + "/@v/v9.0.0.info", Seed: held, Status: http.StatusNotFound},
			{Name: "a version's .mod", Path: modPath("v1.0.0"), Seed: held},
			{Name: "a version's .zip", Path: zipPath("v1.0.0"), Seed: held},
			{Name: "a version's .zip, HEAD", Method: http.MethodHead, Path: zipPath("v1.0.0"), Seed: held},
			{Name: "a zip the repository does not hold", Path: zipPath("v9.0.0"), Seed: held, Status: http.StatusNotFound},
		},
		Changes: []formattest.ChangeCase{
			{Name: "a first version (OnCommit)", Package: lib, Do: do(publish(lib, "v1.0.0"))},
			{Name: "a second version (OnCommit)", Package: lib, Seed: publish(lib, "v1.0.0"), Do: do(publish(lib, "v1.1.0"))},
			{Name: "the deletion of a version (OnItemsRemoved)", Package: lib, Seed: held, Do: remove("delete", zipPath("v1.0.0"))},
			{
				Name: "the deletion of a module's files (OnItemsRemoved)", Package: lib, Seed: held,
				Do: remove("delete", zipPath("v1.0.0"), modPath("v1.0.0"), zipPath("v1.1.0"), modPath("v1.1.0")),
			},
			{Name: "a version to the trash (OnItemsRemoved)", Package: lib, Seed: held, Do: remove("trash", zipPath("v1.1.0"))},
			{
				Name: "the restore of a version from the trash (OnItemsRestored)", Package: lib,
				Seed: seed(held, func(h *formattest.Host) error { return remove("trash", zipPath("v1.0.0"))(context.Background(), h) }),
				Do:   func(ctx context.Context, h *formattest.Host) error { return h.Restore(ctx, nil, zipPath("v1.0.0")) },
			},
		},
		GateCases: []formattest.GateCase{
			{Name: "a module zip is attested and judged by no gate", Seed: held, Path: zipPath("v1.0.0"), Want: formats.GateNone, Attested: true},
			{Name: "a .mod is derived and not attested", Seed: held, Path: modPath("v1.0.0"), Want: formats.GateNone},
		},
		Exposure: &formattest.ExposureFixture{
			Ranges: []formattest.ExposureRange{
				{Range: ">=v1.0.0 <v2.0.0", In: []string{"v1.0.0", "v1.9.9", "v1.2.0-rc.1", pseudo}, Out: []string{"v2.0.0", "v0.9.0", "v1.0.0-rc.1"}},
				{Range: "=v1.0.0", In: []string{"v1.0.0"}, Out: []string{"v1.0.1", "1.0.0"}},
				{Range: ">v2.0.0", In: []string{"v3.1.0+incompatible"}, Out: []string{"v2.0.0"}},
			},
			Refused: []string{"", ">=1.2.0", ">=v1.2.0  <v2.0.0", "~v1.2.0", ">=v1.2", ">= v1.2.0", ">=v1.2.0 " + strings.Repeat("<v9.9.9 ", 32)},
		},
		View: &formattest.ViewFixture{
			Versions: versions, Package: lib,
			Prereleases: []string{"v1.0.0-rc.1", pseudo},
			// One line: a major version of 2 and up is another module path; a pre-release and a pseudo-version are in their release's numbers.
			Lines: map[string]formattest.Line{
				"v0.9.0": {Major: "0", Minor: "9", Patch: "0"}, "v1.0.0-rc.1": {Major: "1", Minor: "0", Patch: "0"},
				"v1.0.0": {Major: "1", Minor: "0", Patch: "0"}, pseudo: {Major: "1", Minor: "0", Patch: "1"}, "v1.1.0": {Major: "1", Minor: "1", Patch: "0"},
			},
			// A requirement is a minimum (R-GO-020): the version and every later one hold, pre-releases included.
			Ranges: []formattest.RangeCase{
				{Range: "v1.0.0", Version: "v1.0.0", Want: formats.RangeHolds},
				{Range: "v1.0.0", Version: "v1.1.0", Want: formats.RangeHolds},
				{Range: "v1.0.0", Version: pseudo, Want: formats.RangeHolds},
				{Range: "v1.0.0", Version: "v1.0.0-rc.1", Want: formats.RangeOutside},
				{Range: "v1.0.0", Version: "v0.9.0", Want: formats.RangeOutside},
				{Range: "", Version: "v1.0.0", Want: formats.RangeUnknown},
				{Range: "v1.0", Version: "v1.0.0", Want: formats.RangeUnknown},
			},
			Seed: func(h *formattest.Host) error {
				for _, v := range versions {
					if err := publish(lib, v)(h); err != nil {
						return err
					}
				}
				return nil
			},
		},
		Skip: map[formattest.Check]string{
			formattest.CheckRewrite:         "local class only: the remote class joins with R-GO-011 (package GO-4)",
			formattest.CheckMerge:           "local class only: the virtual class joins with R-GO-015 (package GO-6)",
			formattest.CheckDelivery:        "local class only: no remote class, so no delivery rules (remote-curation.md R-CUR-023)",
			formattest.CheckUpstreamDeleted: "local class only: no remote class, so no upstream that deletes (repositories-and-proxy.md R-REPO-029)",
			formattest.CheckCatalogue:       "local class only: no remote class, so no upstream catalogue (remote-curation.md R-CUR-023)",
			formattest.CheckVersionPlan:     "local class only: no remote class, so no download ahead and no mirror pass (remote-curation.md R-CUR-011)",
			formattest.CheckWiki:            "no wiki content: a module's README is inside its zip (R-GO-001)",
			formattest.CheckSetup:           "no clients yet: the setup snippets and the guide of the go command and curl are R-GO-017's (package GO-9)",
		},
	}
}

// TestR_GO_001_Conformance runs the conformance kit over the format (R-GO-001, R-ARCH-010): the routes and their examples, the error
// shape, the crafted zips of check 6, the package rows of a publish, the view. Milliseconds to a second; module zips of a few hundred
// bytes.
func TestR_GO_001_Conformance(t *testing.T) {
	formattest.Run(t, New(), conformance())
}

// FuzzR_ARCH_028_Match: Match never resolves a path that is not clean and never panics.
func FuzzR_ARCH_028_Match(f *testing.F) { formattest.FuzzMatch(f, New()) }
