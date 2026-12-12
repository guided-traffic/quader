package ollama

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

const digestZero = "sha256:0000000000000000000000000000000000000000000000000000000000000000"

// canonicalOf maps a route example to the canonical path it stands for: a manifest by tag to the tag item, by digest to the manifest
// item, a blob to the blob item, with the name and the tag folded. An upload addresses no path before its body is read.
func canonicalOf(example string) (string, bool) {
	segs := strings.Split(strings.TrimPrefix(example, apiRoot+"/"), "/")
	if len(segs) != 4 {
		return "", false
	}
	name := strings.ToLower(segs[0] + "/" + segs[1])
	switch {
	case segs[2] == wordManifests && strings.Contains(segs[3], ":"):
		return ManifestPath(name, segs[3]), true
	case segs[2] == wordManifests:
		return TagPath(name, strings.ToLower(segs[3])), true
	case segs[2] == wordBlobs && segs[3] != wordUploads:
		return BlobPath(name, segs[3]), true
	}
	return "", false
}

// protocolOf maps the package document "<name>/_tags" to the request a client sends for a name: the manifest of the tag latest, the
// tag Ollama pulls when a name names none. Ollama has no tags list.
func protocolOf(canonical string) string {
	if name, ok := strings.CutSuffix(canonical, "/"+dirTags); ok {
		return apiRoot + "/" + name + "/" + wordManifests + "/latest"
	}
	return apiRoot + "/" + canonical
}

// conformance is the fixture of the kit over the local class (R-OLL-003): a push goes through the manifest route into the in-memory twin
// of the data port, its blobs stored as an upload stores them; the checks of the remote and the virtual class are skipped until those
// classes join.
func conformance() formattest.Fixture {
	const name = "team/llama"
	seed := func(tags ...string) func(h *formattest.Host) error {
		return func(h *formattest.Host) error {
			for _, t := range tags {
				if err := pushModel(name, t, t)(h); err != nil {
					return err
				}
			}
			return nil
		}
	}
	do := func(fn func(h *formattest.Host) error) func(context.Context, *formattest.Host) error {
		return func(_ context.Context, h *formattest.Host) error { return fn(h) }
	}
	cfg, layers := model("latest")
	tags := []string{"1b", "3b", "latest"}
	const uploadNoRow = "an upload session and the blob it commits are no package row and no row of the format's tables: no document the revision keys changes"
	return formattest.Fixture{
		Host: hostOptions,
		Rejects: []string{
			"v2/team/llama/manifests/%2e%2e", "v2/team/ll%41ma/manifests/1", "v2/team/llama/manifests/1%00", "team/llama/manifests/1",
			"v2/team/sub/llama/manifests/1", "v2/team/llama/tags/list", "v2/_catalog",
		},
		Paths: []formattest.PathCase{
			{Path: ManifestPath(name, digestZero), Want: formats.PathInfo{Kind: formats.Content, Package: name}},
			{Path: BlobPath(name, digestZero), Want: formats.PathInfo{Kind: formats.Content, Package: name}},
			{Path: TagPath(name, "3b"), Want: formats.PathInfo{Kind: formats.PathMetadata, Package: name, Version: "3b"}},
			{Path: TagsPath(name), Want: formats.PathInfo{Kind: formats.PathMetadata, Package: name}},
			{Path: "Team/llama/_tags/3b", Want: formats.PathInfo{Kind: formats.PathMetadata}},
			{Path: "team/llama/_other/x", Want: formats.PathInfo{Kind: formats.PathMetadata}},
		},
		Canonical: canonicalOf,
		Protocol:  protocolOf,
		Names: []formattest.NameCase{
			{Spellings: []string{"library/llama3.2", "Library/Llama3.2", "LIBRARY/LLAMA3.2"}},
			{Spellings: []string{"_team/model-a_b.c"}},
		},
		OtherPackage: &formattest.OtherPackage{Name: "team/other", Seed: pushModel("team/other", "1b", "other")},
		Inspect:      formattest.InspectJSON(ManifestPath(name, digestZero)),
		Content: []formattest.ContentCase{
			{Name: "manifest by tag", Path: "v2/team/llama/manifests/latest", Seed: seed("latest")},
			{Name: "manifest by tag, HEAD", Method: http.MethodHead, Path: "v2/team/llama/manifests/latest", Seed: seed("latest")},
			{Name: "manifest by tag spelled in another case", Path: "v2/Team/Llama/manifests/LATEST", Seed: seed("latest")},
			{Name: "manifest by digest", Path: "v2/team/llama/manifests/" + digest(manifestOf(cfg, layers)), Seed: seed("latest")},
			{Name: "manifest of an unknown tag", Path: "v2/team/llama/manifests/9b", Seed: seed("latest"), Status: http.StatusNotFound},
			{Name: "manifest of an unknown digest", Path: "v2/team/llama/manifests/" + digestZero, Status: http.StatusNotFound},
			{Name: "blob", Path: "v2/team/llama/blobs/" + layers[0].digest(), Seed: seed("latest")},
			{Name: "blob, HEAD", Method: http.MethodHead, Path: "v2/team/llama/blobs/" + cfg.digest(), Seed: seed("latest")},
			{Name: "blob of an unknown digest", Path: "v2/team/llama/blobs/" + digestZero, Status: http.StatusNotFound},
		},
		Changes: []formattest.ChangeCase{
			{Name: "a first push (OnCommit)", Package: name, Do: do(seed("latest"))},
			{Name: "a second tag (OnCommit)", Package: name, Seed: seed("latest"), Do: do(seed("3b"))},
			{
				Name: "the removal of a tag (OnItemsRemoved)", Package: name, Seed: seed("latest", "3b"),
				Do: func(ctx context.Context, h *formattest.Host) error {
					rq, err := h.NewRequest(ctx, http.MethodGet, "v2/team/llama/manifests/latest", nil)
					if err != nil {
						return err
					}
					return h.Remove(ctx, rq, "delete", TagPath(name, "latest"))
				},
			},
		},
		NoRevision: map[string]string{
			routeUploadStart: uploadNoRow,
			routeUploadPatch: uploadNoRow,
			routeUploadPut:   uploadNoRow,
		},
		View: &formattest.ViewFixture{
			Versions: tags, Package: name,
			NoPrereleases:  "no tag of a model is a ranked version (Q-OLL-17), so none is a pre-release",
			NoVersionLine:  "a tag names a size and a quantization (70b-instruct-q4_K_M), not a major and a minor",
			NoDependencies: "a model names no other model",
			Seed:           seed(tags...),
		},
		Skip: map[formattest.Check]string{
			formattest.CheckRewrite:         "local class only: the remote class joins with R-OLL-011 to R-OLL-014",
			formattest.CheckMerge:           "local class only: the virtual class joins with R-OLL-015",
			formattest.CheckDelivery:        "local class only: no remote class, so no delivery rules (remote-curation.md R-CUR-023)",
			formattest.CheckUpstreamDeleted: "local class only: no remote class, so no upstream that deletes (repositories-and-proxy.md R-REPO-029)",
			formattest.CheckCatalogue:       "local class only: no remote class, so no upstream catalogue (remote-curation.md R-CUR-023)",
			formattest.CheckVersionPlan:     "local class only: no remote class, so no download ahead and no mirror pass (remote-curation.md R-CUR-011)",
			formattest.CheckWiki:            "no wiki content: a model has no README Quader reads",
		},
	}
}

// TestR_OLL_003_Conformance runs the conformance kit over the format: the routes and their examples, the error shape, the content
// headers, the package rows of a push and a removal, the view (R-OLL-003). Milliseconds; manifests and blobs of tens of bytes.
func TestR_OLL_003_Conformance(t *testing.T) {
	formattest.Run(t, New(), conformance())
}

// FuzzR_ARCH_028_Match: Match never resolves a path that is not clean and never panics.
func FuzzR_ARCH_028_Match(f *testing.F) { formattest.FuzzMatch(f, New()) }
