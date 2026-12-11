package huggingface

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

func ctxBackground() context.Context { return context.Background() }

// canonicalOf maps a route example to the stored path it stands for: a model info, a revision's model info and the refs are stored at
// their own paths; a listing and a file only by their commit, so an example that names a branch stands for none.
func canonicalOf(example string) (string, bool) {
	if example == whoamiPath {
		return example, true
	}
	r, params, err := Format{}.Match(http.MethodGet, example)
	if err != nil {
		if _, _, perr := (Format{}).Match(http.MethodPost, example); perr == nil {
			return "", false
		}
		return "", false
	}
	id := params.Get(paramModel)
	commit, isCommit := CommitOf(params.Get(paramRev))
	switch r.Name {
	case RouteModel:
		return ModelInfoPath(id), true
	case RouteRevision:
		return RevisionInfoPath(id, params.Get(paramRev)), true
	case RouteRefs:
		return RefsPath(id), true
	case RouteTree:
		if isCommit && params.Get(paramFile) == "" {
			return ListingPath(id, commit), true
		}
	case RouteFile:
		if isCommit {
			return FilePath(id, commit, params.Get(paramFile)), true
		}
	}
	return "", false
}

// conformance is the fixture of the kit (R-HF-001 to R-HF-012): every route over a remote repository of the fixture's Hub.
func conformance() formattest.Fixture {
	file := func(commit, path string) string { return testModel + "/resolve/" + commit + "/" + path }
	return formattest.Fixture{
		Host: hostOptions,
		Rejects: []string{
			"api/models/api/tiny", "api/models/acme/tiny/xet-read-token/" + refusedCommit, "datasets/acme/tiny/resolve/main/x",
			"api/datasets/acme/tiny", "spaces/acme/tiny/resolve/main/x", "acme/tiny/resolve/main/..%2Fx", "api/models/-acme/tiny",
			"api/models/acme/tiny/revision/refs%2F..%2Fx", "acme/" + refusedCommit + "/resolve/main/x",
		},
		Paths: []formattest.PathCase{
			{Path: FilePath(testModel, refusedCommit, "config.json"), Want: formats.PathInfo{Kind: formats.Content, Package: testModel, Version: refusedCommit}},
			{Path: FilePath("gpt2", refusedCommit, "onnx/model.onnx"), Want: formats.PathInfo{Kind: formats.Content, Package: "gpt2", Version: refusedCommit}},
			{Path: ModelInfoPath(testModel), Want: formats.PathInfo{Kind: formats.PathMetadata, Package: testModel}},
			{Path: RefsPath(testModel), Want: formats.PathInfo{Kind: formats.PathMetadata, Package: testModel}},
			{Path: ListingPath(testModel, refusedCommit), Want: formats.PathInfo{Kind: formats.PathMetadata, Package: testModel, Version: refusedCommit}},
			{Path: RevisionInfoPath(testModel, refusedCommit), Want: formats.PathInfo{Kind: formats.PathMetadata, Package: testModel, Version: refusedCommit}},
			{Path: whoamiPath, Want: formats.PathInfo{Kind: formats.PathComputed}},
			{Path: "", Want: formats.PathInfo{Kind: formats.PathComputed}},
			{Path: "other/file", Want: formats.PathInfo{Kind: formats.PathMetadata}},
		},
		Canonical: canonicalOf,
		Names: []formattest.NameCase{
			{Spellings: []string{testModel}},
			{Spellings: []string{"gpt2"}},
			{Spellings: []string{"Qwen/Qwen2.5-0.5B-Instruct"}},
		},
		Remote: &formattest.RemoteFixture{
			Upstream: strings.TrimSuffix(hubURL, "/"),
			// A request without a revision is answered from the stored model info of main (R-HF-004).
			Docs: []formattest.RemoteDoc{{
				Name: "model info", Path: RevisionInfoPath(testModel, defaultRevision), Request: ModelInfoPath(testModel),
				Body: modelInfoDoc(testModel, refusedCommit),
			}},
			Identity: "the handlers render every answer from the stored documents, and no stored document names an address of the upstream (R-HF-008)",
		},
		Inspect: formattest.InspectJSON(FilePath(testModel, refusedCommit, "config.json")),
		Content: []formattest.ContentCase{
			{Name: "model info", Path: "api/models/" + testModel, Remote: onRemote()},
			{Name: "model info of an unknown model", Path: "api/models/acme/nope", Remote: onRemote(), Status: http.StatusNotFound},
			{Name: "model info of a branch", Path: "api/models/" + testModel + "/revision/main", Remote: onRemote()},
			{Name: "model info of a commit", Path: "api/models/" + testModel + "/revision/" + keptCommit, Remote: onRemote()},
			{Name: "model info of an unknown revision", Path: "api/models/" + testModel + "/revision/nope", Remote: onRemote(), Status: http.StatusNotFound},
			{Name: "tree", Path: "api/models/" + testModel + "/tree/main?recursive=true", Remote: onRemote()},
			{Name: "tree of a commit", Path: "api/models/" + testModel + "/tree/" + keptCommit, Remote: onRemote()},
			{Name: "tree of a path the commit lacks", Path: "api/models/" + testModel + "/tree/main/nope", Remote: onRemote(), Status: http.StatusNotFound},
			{
				Name: "paths-info of an unknown model", Method: http.MethodPost, Path: "api/models/acme/nope/paths-info/main",
				Body: []byte("paths=config.json"), Remote: onRemote(), Status: http.StatusNotFound,
			},
			{Name: "refs", Path: "api/models/" + testModel + "/refs", Remote: onRemote()},
			{Name: "file", Path: file(refusedCommit, "config.json"), Remote: onRemote(), Seed: fillCommit(testModel, refusedCommit)},
			{Name: "file by a branch", Path: file("main", "config.json"), Remote: onRemote(), Seed: fillCommit(testModel, refusedCommit)},
			{Name: "file in LFS", Path: file(keptCommit, "model.gguf"), Remote: onRemote(), Seed: fillCommit(testModel, keptCommit)},
			{Name: "HEAD of a file", Method: http.MethodHead, Path: file(refusedCommit, "model.gguf"), Remote: onRemote()},
			{Name: "file the commit lacks", Path: file(refusedCommit, "nope.bin"), Remote: onRemote(), Status: http.StatusNotFound},
			{Name: "whoami of an anonymous caller", Path: whoamiPath, Remote: onRemote(), Status: http.StatusUnauthorized},
		},
		OptionNames: []string{"HF_TOKEN", "--token"},
		NoContent: map[string]string{
			RoutePathsInfo: "a POST, which the checks of a document's headers and of a Bastion's kept answers do not send: its case here only refuses, TestR_HF_005_PathsInfoAnswersFromTheListing serves it",
			RouteWhoami:    "the kit's caller is anonymous, and whoami answers 401 to an anonymous caller (R-HF-009); TestR_HF_009_WhoamiNamesTheCaller serves it signed in",
		},
		NoRevision: map[string]string{
			"OnItemsRemoved": "a remote's file removed by the cache cleanup leaves the commit's version to the core's rows",
		},
		Changes: []formattest.ChangeCase{
			{Name: "the first file of a commit (OnCommit)", Package: testModel, Do: func(ctx context.Context, h *formattest.Host) error {
				_, err := h.Fill(ctx, formats.Path{Path: FilePath(testModel, keptCommit, "config.json")}, "", commitFiles(keptCommit)[0].data, nil)
				return err
			}},
		},
		View: &formattest.ViewFixture{
			Versions: []string{keptCommit, otherCommit, refusedCommit}, Package: testModel,
			NoPrereleases:  "a commit is no pre-release",
			NoVersionLine:  "a commit has no major and no minor: it is a git commit's SHA-1",
			NoDependencies: "a model names no other model as a dependency the format reads",
			Seed: func(h *formattest.Host) error {
				for _, c := range []string{keptCommit, otherCommit, refusedCommit} {
					if err := fillCommit(testModel, c)(h); err != nil {
						return err
					}
				}
				return nil
			},
		},
		OtherPackage: &formattest.OtherPackage{Name: otherModel, Seed: fillCommit(otherModel, otherCommit)},
		Catalogue:    catalogueFixture(),
		Delivery: &formattest.DeliveryFixture{
			Remote: upstream, Upstream: hubURL, Package: testModel, Refused: refusedCommit, Kept: keptCommit,
			Documents:    []string{"api/models/" + testModel + "/refs"},
			Artifact:     file(refusedCommit, "config.json"),
			KeptArtifact: file(keptCommit, "config.json"),
			NoHeld: "the refs name branches and tags, and a commit the upstream no longer names has no name to list it under; a held commit " +
				"stays readable by its commit (R-HF-004)",
		},
		Probes: []string{"api/models/" + testModel, "api/models/" + testModel + "/revision/" + refusedCommit},
		Skip: map[formattest.Check]string{
			formattest.CheckMerge:         "no virtual class (Q-HF-2)",
			formattest.CheckWiki:          "no wiki content: the model card is a file of the commit",
			formattest.CheckWriteRefusals: "a remote takes no writes and no claims: no route of the format writes (R-HF-003)",
		},
	}
}

// TestR_ARCH_010_Conformance runs the conformance kit over the format (R-HF-001 to R-HF-012): it passes with exactly the skips of the
// fixture, each with its reason. Unit tier, about a second; files of a few dozen bytes and the kit's crafted inputs.
func TestR_ARCH_010_Conformance(t *testing.T) {
	formattest.Run(t, Format{}, conformance())
}

// FuzzR_ARCH_028_Match: Match never resolves a path that is not clean and never panics.
func FuzzR_ARCH_028_Match(f *testing.F) { formattest.FuzzMatch(f, Format{}) }
