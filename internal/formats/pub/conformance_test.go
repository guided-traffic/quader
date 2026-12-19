package pub

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/formattest/crafted"
	"github.com/guided-traffic/quader/internal/formats/pub/pubtest"
)

// conformance is the fixture of the kit over the local class (R-PUB-001, R-PUB-002): a publish goes through the upload into the in-memory
// twin of the data port and is read back through the listing, the version's document, the finalize and the download; the remote class's
// fixtures are remoteConformance's (R-PUB-014 to R-PUB-016). The checks of the virtual class are skipped until its package joins.
func conformance() formattest.Fixture {
	core := pubtest.Spec{Name: "acme_core", Version: "1.2.3+4"}
	coreDev := pubtest.Spec{Name: "acme_core", Version: "2.0.0-dev.1"}
	other := pubtest.Spec{Name: "acme_other", Version: "0.1.0"}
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
	held := seed(published(core), published(coreDev))
	// remove removes archives as the item store does, for a reason: "delete", "trash" (R-PUB-013).
	remove := func(reason string, paths ...string) func(context.Context, *formattest.Host) error {
		return func(ctx context.Context, h *formattest.Host) error {
			rq, err := h.NewRequest(ctx, http.MethodGet, paths[0], nil)
			if err != nil {
				return err
			}
			return h.Remove(ctx, rq, reason, paths...)
		}
	}
	versions := []string{"0.1.0", "1.0.0-dev.1", "1.0.0", "1.0.0+1", "1.0.1", "2.0.0-beta", "2.0.0"}
	fx := formattest.Fixture{
		Host: hostOptions,
		Rejects: []string{
			"api", "api/packages", "api/packages/Bad-Name", "api/packages/new", "api/packages/1abc", "api/packages/http/score",
			"api/packages/http/versions", "api/packages/http/versions/1.x", "api/packages/http/advisories/x",
			"packages/http/versions/1.x.tar.gz", "packages/http/1.7.0.tar.gz", "packages/http/versions/1.7.0.zip",
			"packages/Bad-Name/versions/1.0.0.tar.gz", "api/search", "api/package-names", "api/archives/http-1.7.0.tar.gz",
			"api/packages/versions/finalize/http", "api/packages/versions/finalize/http/1.x", "api/packages/versions/new/x",
		},
		Paths: []formattest.PathCase{
			{Path: pubtest.Path(core), Want: formats.PathInfo{Kind: formats.Content, Package: "acme_core", Version: "1.2.3+4"}},
			{Path: "api/packages/acme_core", Want: formats.PathInfo{Kind: formats.PathMetadata, Package: "acme_core"}},
			{Path: "api/packages/acme_core/advisories", Want: formats.PathInfo{Kind: formats.PathComputed, Package: "acme_core"}},
			{Path: "api/packages/acme_core/versions/1.2.3", Want: formats.PathInfo{Kind: formats.PathComputed, Package: "acme_core", Version: "1.2.3"}},
			{Path: pathNew, Want: formats.PathInfo{Kind: formats.PathMetadata}},
			{Path: pathUpload, Want: formats.PathInfo{Kind: formats.PathMetadata}},
			{Path: "notes.txt", Want: formats.PathInfo{Kind: formats.PathMetadata}},
		},
		Names: []formattest.NameCase{
			{Spellings: []string{"acme_core"}},
			{Spellings: []string{"Acme_Core"}},
			{Spellings: []string{"http"}},
		},
		OtherPackage: &formattest.OtherPackage{Name: "acme_other", Seed: published(other)},
		Inspect:      inspectArchive(pubtest.Path(core)),
		Content: []formattest.ContentCase{
			{Name: "a listing", Path: "api/packages/acme_core", Seed: held},
			{Name: "a listing, HEAD", Method: http.MethodHead, Path: "api/packages/acme_core", Seed: held},
			{Name: "a listing of another spelling", Path: "api/packages/Acme_Core", Seed: held, Status: http.StatusNotFound},
			{Name: "a listing the repository does not hold", Path: "api/packages/http", Seed: held, Status: http.StatusNotFound},
			{Name: "a version's document", Path: "api/packages/acme_core/versions/1.2.3%2B4", Seed: held},
			{Name: "a version's document the repository does not hold", Path: "api/packages/acme_core/versions/9.0.0", Seed: held, Status: http.StatusNotFound},
			{Name: "an archive", Path: pubtest.Path(core), Seed: held},
			{Name: "an archive, HEAD", Method: http.MethodHead, Path: pubtest.Path(coreDev), Seed: held},
			{Name: "an archive the repository does not hold", Path: "packages/acme_core/versions/9.0.0.tar.gz", Seed: held, Status: http.StatusNotFound},
			{Name: "the advisories of a package", Path: "api/packages/acme_core/advisories", Seed: held, Status: http.StatusNotFound},
			{Name: "the address of an upload", Path: pathNew},
			{Name: "the finalize of a published version", Path: pathFinalize + "/acme_core/1.2.3+4", Seed: held},
			{Name: "the finalize of a version the repository does not hold", Path: pathFinalize + "/acme_core/9.0.0", Seed: held, Status: http.StatusNotFound},
		},
		Changes: []formattest.ChangeCase{
			{Name: "a first version (OnCommit)", Package: "acme_core", Do: do(published(core))},
			{Name: "a second version (OnCommit)", Package: "acme_core", Seed: published(core), Do: do(published(coreDev))},
			{Name: "the deletion of a version (OnItemsRemoved)", Package: "acme_core", Seed: held, Do: remove("delete", pubtest.Path(coreDev))},
			{Name: "a version to the trash (OnItemsRemoved)", Package: "acme_core", Seed: held, Do: remove("trash", pubtest.Path(coreDev))},
			{
				Name: "the restore of a version from the trash (OnItemsRestored)", Package: "acme_core",
				Seed: seed(held, func(h *formattest.Host) error { return remove("trash", pubtest.Path(coreDev))(context.Background(), h) }),
				Do:   func(ctx context.Context, h *formattest.Host) error { return h.Restore(ctx, nil, pubtest.Path(coreDev)) },
			},
		},
		NoContent: map[string]string{
			routeAdvisories: "the advisories of a package come with package PUB-8 (formats/pub.md R-PUB-020): until then no listing names advisoriesUpdated and the route answers 404",
		},
		Actions: map[string]formattest.RouteAction{
			routeNew: {Own: formats.ActionDeploy, Why: "versions/new names where a publish uploads and needs deploy on the repository, as the upload does (R-PUB-006)"},
			routeFinalize: {
				Own: formats.ActionDeploy, Extra: []formats.Action{formats.ActionRead},
				Why: "the finalize confirms a publish and needs deploy on the package, as the upload does (R-PUB-006), and the read of the version it names (R-PUB-009)",
			},
		},
		GateCases: []formattest.GateCase{
			{Name: "an archive is attested and judged by no gate", Seed: held, Path: pubtest.Path(core), Want: formats.GateNone, Attested: true},
		},
		Yank: &formattest.YankFixture{Package: "acme_core", Version: "1.2.3+4", Absent: "9.9.9", Seed: held},
		View: &formattest.ViewFixture{
			Versions: versions, Package: "acme_core", Prereleases: []string{"1.0.0-dev.1", "2.0.0-beta"},
			NoVersionLine:  "the version lines of pub's constraints come with the view data of package PUB-8 (formats/pub.md R-PUB-021)",
			NoDependencies: "the dependencies of a package's versions come with the view data of package PUB-8 (formats/pub.md R-PUB-021)",
			Seed: func(h *formattest.Host) error {
				for _, v := range versions {
					if err := published(pubtest.Spec{Name: "acme_core", Version: v})(h); err != nil {
						return err
					}
				}
				return nil
			},
		},
		Skip: map[formattest.Check]string{
			formattest.CheckMerge: "no virtual class yet: the virtual class joins with R-PUB-018 (package PUB-9)",
			formattest.CheckWiki:  "no wiki content: a package's README is a text of its archive (formats/pub.md R-PUB-001)",
			formattest.CheckSetup: "no clients yet: the setup snippets and the guide of pub are R-PUB-025's (package PUB-10)",
		},
	}
	remoteConformance(&fx)
	return fx
}

// inspectArchive are the crafted archives of check 6 (R-PUB-004): each is refused with a client error within the deadline.
func inspectArchive(path string) []formattest.InspectCase {
	minimal := "name: acme_core\nversion: 1.2.3+4\n"
	var laughs strings.Builder
	laughs.WriteString(minimal + "a0: &a0 [x, x, x, x, x, x, x, x, x, x]\n")
	for i := 1; i < 10; i++ {
		fmt.Fprintf(&laughs, "a%d: &a%d [*a%d, *a%d, *a%d, *a%d, *a%d, *a%d, *a%d, *a%d, *a%d, *a%d]\n", i, i, i-1, i-1, i-1, i-1, i-1, i-1, i-1, i-1, i-1, i-1)
	}
	deep := minimal + "x: " + strings.Repeat("[", 100_000) + strings.Repeat("]", 100_000) + "\n"
	cases := []struct {
		name string
		data []byte
	}{
		{"not a gzip", []byte("this is not an archive")},
		{"a gzip expanding to 512 MiB", crafted.GzipZeros(512 << 20)},
		{"a pubspec of a billion aliases", pubtest.Tar(map[string]string{"pubspec.yaml": laughs.String()})},
		{"a pubspec nested 100,000 deep", pubtest.Tar(map[string]string{"pubspec.yaml": deep})},
		{"an archive without a pubspec", pubtest.Tar(map[string]string{"README.md": "# acme_core\n"})},
		{"an archive of another version at the path", pubtest.Archive(pubtest.Spec{Name: "acme_core", Version: "2.0.0"})},
	}
	out := make([]formattest.InspectCase, 0, len(cases))
	for _, c := range cases {
		data := c.data
		out = append(out, formattest.InspectCase{Name: c.name, Path: path, MediaType: mediaArchive, Input: crafted.Input{
			Name: c.name, Size: int64(len(data)), Open: func() io.ReadCloser { return io.NopCloser(bytes.NewReader(data)) },
			ReaderAt: bytes.NewReader(data),
		}})
	}
	return out
}

// TestR_PUB_001_Conformance runs the conformance kit over the format (R-PUB-001, R-PUB-002, R-ARCH-010): the routes and their examples,
// the error shape, the crafted archives of check 6, the package rows of a publish, the documents for every caller, the Bastion's checks.
// Archives of about 400 bytes; the crafted ones are gzips of a few kilobytes that expand.
func TestR_PUB_001_Conformance(t *testing.T) {
	formattest.Run(t, New(), conformance())
}

// FuzzR_ARCH_028_Match: Match never resolves a path that is not clean and never panics.
func FuzzR_ARCH_028_Match(f *testing.F) { formattest.FuzzMatch(f, New()) }
