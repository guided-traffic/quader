package cargo

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cargo/cargotest"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// conformance is the fixture of the kit over the local class (R-CARGO-001, R-CARGO-002): a publish goes through its route into the
// in-memory twin of the data port and is read back through the index file and the download; a yank rewrites the line; a removal and a
// restore move the version's row (R-CARGO-013); the copy of check 31 copies the View fixture's newest version. The class remote's
// fixtures are remoteConformance's; the checks of the virtual class are skipped until its package joins.
func conformance() formattest.Fixture {
	core := cargotest.Spec{Name: "Acme_Core", Version: "1.0.0", Description: "The core of Acme."}
	core2 := cargotest.Spec{Name: "Acme_Core", Version: "1.1.0-rc.1"}
	tools := cargotest.Spec{Name: "acme-tools", Version: "0.2.3"}
	other := cargotest.Spec{Name: "acme-other", Version: "3.0.0"}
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
	request := func(method, p string, want int) func(context.Context, *formattest.Host) error {
		return func(_ context.Context, h *formattest.Host) error {
			r, err := send(h, method, p, nil)
			if err == nil && r.Code != want {
				return &statusError{method: method, path: p, got: r.Code, body: r.Body.String()}
			}
			return err
		}
	}
	// remove removes files as the item store does, for a reason: "delete", "trash" (R-CARGO-013).
	remove := func(reason string, paths ...string) func(context.Context, *formattest.Host) error {
		return func(ctx context.Context, h *formattest.Host) error {
			rq, err := h.NewRequest(ctx, http.MethodGet, paths[0], nil)
			if err != nil {
				return err
			}
			return h.Remove(ctx, rq, reason, paths...)
		}
	}
	held := seed(published(core), published(core2), published(tools))
	coreCrate := "crates/Acme_Core/Acme_Core-1.0.0.crate"
	versions := []string{"0.1.0", "1.0.0-alpha", "1.0.0-alpha.1", "1.0.0", "1.0.1+build.5", "2.0.0"}
	fx := formattest.Fixture{
		Host: hostOptions,
		Rejects: []string{
			"3/L/Log", "ab/cd/xyz", "ac/me/Acme_core", "1/ab", "2/a", "3/b/abc", "crates/serde", "crates/serde/serde-1.0.crate",
			"crates/serde/other-1.0.0.crate", "crates/serde/serde-v1.0.0.crate", "crates/1a/1a-1.0.0.crate", "api/v1/crates/1a/owners",
			"api/v1/crates/serde/v1/yank", "api/v1/crates/serde/1.0.0/yank/x", "api/v1/crates/new/x", "api/v2/crates", "me/x",
			"config.json/x", "se/rd/serde/x",
		},
		Paths: []formattest.PathCase{
			{Path: "crates/Acme_Core/Acme_Core-1.0.0.crate", Want: formats.PathInfo{Kind: formats.Content, Package: "acme_core", Version: "1.0.0"}},
			{Path: "ac/me/acme-core", Want: formats.PathInfo{Kind: formats.PathMetadata, Package: "acme_core"}},
			{Path: FileConfig, Want: formats.PathInfo{Kind: formats.PathComputed}},
			{Path: pathPublish, Want: formats.PathInfo{Kind: formats.PathMetadata}},
			{Path: pathCrates, Want: formats.PathInfo{Kind: formats.PathVolatile}},
			{Path: UpstreamDiscoveryPath, Want: formats.PathInfo{Kind: formats.PathMetadata}},
			{Path: "notes.txt", Want: formats.PathInfo{Kind: formats.PathMetadata}},
		},
		Names: []formattest.NameCase{
			{Spellings: []string{"Acme_Core", "acme-core", "acme_core", "ACME-CORE"}},
			{Spellings: []string{"serde"}},
			{Spellings: []string{"a"}},
			{Spellings: []string{"log", "Log"}},
		},
		OtherPackage: &formattest.OtherPackage{Name: "acme_other", Seed: published(other)},
		Inspect:      formattest.InspectTarGz("crates/acme/acme-1.0.0.crate", "acme-1.0.0/Cargo.toml"),
		Content: []formattest.ContentCase{
			{Name: "config.json", Path: FileConfig},
			{Name: "an index file", Path: "ac/me/acme_core", Seed: held},
			{Name: "an index file, HEAD", Method: http.MethodHead, Path: "ac/me/acme_core", Seed: held},
			{Name: "an index file of a name with -", Path: "ac/me/acme-tools", Seed: held},
			{Name: "an index file of another spelling", Path: "ac/me/acme_tools", Seed: held, Status: http.StatusNotFound},
			{Name: "an index file the registry does not hold", Path: "ab/cd/abcd", Seed: held, Status: http.StatusNotFound},
			{Name: "a .crate", Path: "crates/Acme_Core/Acme_Core-1.0.0.crate", Seed: held},
			{Name: "a .crate, HEAD", Method: http.MethodHead, Path: "crates/Acme_Core/Acme_Core-1.0.0.crate", Seed: held},
			{Name: "a .crate the registry does not hold", Path: "crates/Acme_Core/Acme_Core-9.0.0.crate", Seed: held, Status: http.StatusNotFound},
			{Name: "a .crate of another spelling", Path: "crates/acme_core/acme_core-1.0.0.crate", Seed: held, Status: http.StatusNotFound},
			{Name: "a search", Path: pathCrates + "?q=acme&per_page=1", Seed: held},
			{Name: "a search of an empty registry", Path: pathCrates + "?q=acme"},
			{Name: "the owners of a crate", Path: pathCrates + "/Acme_Core/owners", Seed: held, Status: http.StatusForbidden},
			{Name: "the token page", Path: pathMe, Status: http.StatusSeeOther},
		},
		NoContent: map[string]string{
			routeOwners: "Quader has no crate owners: the list answers 403 with who decides instead (formats/cargo.md R-CARGO-014, Q-CARGO-13)",
		},
		Changes: []formattest.ChangeCase{
			{Name: "a first version (OnCommit)", Package: "acme_core", Do: do(published(core))},
			{Name: "a second version (OnCommit)", Package: "acme_core", Seed: published(core), Do: do(published(core2))},
			{Name: "the deletion of a version (OnItemsRemoved)", Package: "acme_core", Seed: held, Do: remove("delete", coreCrate)},
			{Name: "a version to the trash (OnItemsRemoved)", Package: "acme_core", Seed: held, Do: remove("trash", coreCrate)},
			{
				Name: "the restore of a version from the trash (OnItemsRestored)", Package: "acme_core",
				Seed: seed(held, func(h *formattest.Host) error { return remove("trash", coreCrate)(context.Background(), h) }),
				Do:   func(ctx context.Context, h *formattest.Host) error { return h.Restore(ctx, nil, coreCrate) },
			},
			{Name: "a yank", Package: "acme_core", Seed: held, Do: request(http.MethodDelete, pathCrates+"/Acme_Core/1.0.0/yank", http.StatusOK)},
			{
				Name: "an unyank", Package: "acme_core",
				Seed: seed(held, func(h *formattest.Host) error {
					return request(http.MethodDelete, pathCrates+"/Acme_Core/1.0.0/yank", http.StatusOK)(context.Background(), h)
				}),
				Do: request(http.MethodPut, pathCrates+"/Acme_Core/1.0.0/unyank", http.StatusOK),
			},
		},
		NoRevision: map[string]string{
			routeOwnersAdd:    "Quader has no crate owners: the change answers 403 and changes nothing (formats/cargo.md R-CARGO-014)",
			routeOwnersRemove: "Quader has no crate owners: the change answers 403 and changes nothing (formats/cargo.md R-CARGO-014)",
		},
		Actions: map[string]formattest.RouteAction{
			routeOwnersAdd:    {Own: formats.ActionRead, Why: "a change of owners changes nothing and answers every reader who decides instead (R-CARGO-014)"},
			routeOwnersRemove: {Own: formats.ActionRead, Why: "a change of owners changes nothing and answers every reader who decides instead (R-CARGO-014)"},
		},
		GateCases: []formattest.GateCase{
			{Name: "a .crate is attested and judged by no gate", Seed: held, Path: coreCrate, Want: formats.GateNone, Attested: true},
		},
		Exposure: &formattest.ExposureFixture{
			// A requirement of R-CARGO-005 by the bounds of its comparators: the rule's prereleases decides a pre-release (Q-CARGO-59).
			Ranges: []formattest.ExposureRange{
				{Range: ">=1.2, <2", In: []string{"1.2.0", "1.9.9", "1.5.0-rc.1", "1.2.0+build.1"}, Out: []string{"2.0.0", "1.1.9", "1.2.0-rc.1", "2.0.0-rc.1"}},
				{Range: "^0.2", In: []string{"0.2.0", "0.2.9"}, Out: []string{"0.3.0", "0.1.9"}},
				{Range: "=1.0.0", In: []string{"1.0.0"}, Out: []string{"1.0.1", "v1.0.0"}},
			},
			Refused: []string{"", "~>1.2", ">=v1.2", ">=1.2 <2", "1.2.3.4", ">=1.2, " + strings.Repeat("<9.9.9, ", 32) + "<9"},
			// Check 35 (R-CARGO-025): the crate's index file and the search, with the newest release hidden.
			Documents: []string{"ac/me/acme_core", pathCrates + "?q=acme_core"},
			Hidden:    "2.0.0",
		},
		Yank: &formattest.YankFixture{Package: "acme_core", Version: "1.0.0", Absent: "9.9.9", Seed: held},
		View: &formattest.ViewFixture{
			Versions: versions, Package: "acme_core", Prereleases: []string{"1.0.0-alpha", "1.0.0-alpha.1"},
			// One line, the three numbers of the version; a pre-release in its release's, build metadata ignored (Q-CARGO-58).
			Lines: map[string]formattest.Line{
				"0.1.0": {Major: "0", Minor: "1", Patch: "0"}, "1.0.0-alpha": {Major: "1", Minor: "0", Patch: "0"},
				"1.0.0-alpha.1": {Major: "1", Minor: "0", Patch: "0"}, "1.0.0": {Major: "1", Minor: "0", Patch: "0"},
				"1.0.1+build.5": {Major: "1", Minor: "0", Patch: "1"}, "2.0.0": {Major: "2", Minor: "0", Patch: "0"},
			},
			// A requirement as Cargo's resolver reads it (R-CARGO-005, R-CARGO-024): a caret by default, the left-most non-zero part, a
			// pre-release only where a comparator of its numbers names one.
			Ranges: []formattest.RangeCase{
				{Range: "^0.2", Version: "0.2.3", Want: formats.RangeHolds},
				{Range: "0.2", Version: "0.3.0", Want: formats.RangeOutside},
				{Range: "~1.2", Version: "1.2.9", Want: formats.RangeHolds},
				{Range: "~1.2", Version: "1.3.0", Want: formats.RangeOutside},
				{Range: ">=1, <1.5", Version: "1.4.9", Want: formats.RangeHolds},
				{Range: ">=1, <1.5", Version: "1.5.0", Want: formats.RangeOutside},
				{Range: ">=1, <1.5", Version: "1.2.0-rc.1", Want: formats.RangeOutside},
				{Range: ">=1.2.0-rc.1", Version: "1.2.0-rc.2", Want: formats.RangeHolds},
				{Range: "1.0.1", Version: "1.0.1+build.5", Want: formats.RangeHolds},
				{Range: "", Version: "1.0.0", Want: formats.RangeUnknown},
				{Range: "~>1.2", Version: "1.2.0", Want: formats.RangeUnknown},
				{Range: "^1", Version: "v1.0.0", Want: formats.RangeUnknown},
			},
			Seed: func(h *formattest.Host) error {
				for _, v := range versions {
					if err := published(cargotest.Spec{Name: "Acme_Core", Version: v})(h); err != nil {
						return err
					}
				}
				return nil
			},
		},
		Merge: mergeFixture(),
		Skip: map[formattest.Check]string{
			formattest.CheckWiki:  "no wiki content: the README of a publish is shown as the version's facts (formats/cargo.md R-CARGO-001)",
			formattest.CheckSetup: "no clients yet: the setup snippets and the guide of Cargo are R-CARGO-022's (package CARGO-9)",
		},
	}
	remoteConformance(&fx)
	return fx
}

// statusError is a change case's request that did not answer as it should.
type statusError struct {
	method, path string
	got          int
	body         string
}

func (e *statusError) Error() string {
	return e.method + " " + e.path + ": " + http.StatusText(e.got) + " " + e.body
}

// TestR_CARGO_001_Conformance runs the conformance kit over the format (R-CARGO-001, R-CARGO-002, R-ARCH-010): the routes and their
// examples, the error shape, the crafted .crate files of check 6, the package rows of a publish, the yank, the documents for every
// caller, the Bastion's checks, the view. About a second; crates of a few hundred bytes.
func TestR_CARGO_001_Conformance(t *testing.T) {
	formattest.Run(t, New(), conformance())
}

// FuzzR_ARCH_028_Match: Match never resolves a path that is not clean and never panics.
func FuzzR_ARCH_028_Match(f *testing.F) { formattest.FuzzMatch(f, New()) }
