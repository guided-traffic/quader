package huggingface

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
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
	case RouteModel, RouteDataset:
		return InfoPath(id), true
	case RouteRevision, RouteDatasetRevision:
		return RevisionInfoPath(id, params.Get(paramRev)), true
	case RouteRefs, RouteDatasetRefs:
		return RefsPath(id), true
	case RouteTree, RouteDatasetTree:
		if isCommit && params.Get(paramFile) == "" {
			return ListingPath(id, commit), true
		}
	case RouteFile, RouteDatasetFile:
		if isCommit {
			return FilePath(id, commit, params.Get(paramFile)), true
		}
	}
	return "", false
}

// serveChange is a change case's request through the format's route: it fails unless the route answers 200.
func serveChange(method, path, body string) func(ctx context.Context, h *formattest.Host) error {
	return func(ctx context.Context, h *formattest.Host) error {
		resp, err := h.Serve(ctx, method, path, strings.NewReader(body), false, func(r *http.Request) { r.ContentLength = int64(len(body)) })
		if err != nil {
			return err
		}
		if resp.Code != http.StatusOK {
			return fmt.Errorf("%s %s: %d %s", method, path, resp.Code, resp.Body.String())
		}
		return nil
	}
}

// localChanges are the changes of check 9 over a local repository: the ingest commit and the items' removal and restore, and every write
// route the format builds (R-HF-022, R-HF-025, R-HF-026).
func localChanges() []formattest.ChangeCase {
	api := "api/models/" + testModel
	seeded := seedLocal(testModel, keptCommit)
	commitBody := `{"key":"header","value":{"summary":"Add a file"}}` + "\n" +
		`{"key":"file","value":{"path":"notes.txt","content":"aGVsbG8=","encoding":"base64"}}` + "\n"
	return []formattest.ChangeCase{
		{Name: "a local commit (OnCommit)", Package: testModel, Do: func(ctx context.Context, h *formattest.Host) error {
			return commitLocal(ctx, h, testModel, keptCommit, "", defaultRevision)
		}},
		{Name: "a local commit removed (OnItemsRemoved)", Package: testModel, Seed: seedLocal(testModel, keptCommit, refusedCommit), Do: func(ctx context.Context, h *formattest.Host) error {
			var paths []string
			for _, f := range commitFiles(keptCommit) {
				paths = append(paths, FilePath(testModel, keptCommit, f.path))
			}
			return h.Remove(ctx, nil, "delete", paths...)
		}},
		{
			Name: "a local commit restored from the trash (OnItemsRestored)", Package: testModel,
			Seed: func(h *formattest.Host) error {
				if err := seedLocal(testModel, keptCommit, refusedCommit)(h); err != nil {
					return err
				}
				var paths []string
				for _, f := range commitFiles(keptCommit) {
					paths = append(paths, FilePath(testModel, keptCommit, f.path))
				}
				return h.Remove(ctxBackground(), nil, "trash", paths...)
			},
			Do: func(ctx context.Context, h *formattest.Host) error {
				return h.Restore(ctx, nil, FilePath(testModel, keptCommit, commitFiles(keptCommit)[0].path))
			},
		},
		{Name: "the next local commit (OnCommit)", Package: testModel, Seed: seeded, Do: func(ctx context.Context, h *formattest.Host) error {
			return commitLocal(ctx, h, testModel, refusedCommit, keptCommit, defaultRevision)
		}},
		{
			Name: "create_repo's first commit", Package: "acme/fresh",
			Do: serveChange(http.MethodPost, "api/repos/create", `{"type":"model","name":"fresh","organization":"acme"}`),
		},
		{Name: "a commit through the commit route", Package: testModel, Seed: seeded, Do: serveChange(http.MethodPost, api+"/commit/main", commitBody)},
		{Name: "a branch created", Package: testModel, Seed: seeded, Do: serveChange(http.MethodPost, api+"/branch/dev", `{}`)},
		{
			Name: "a branch deleted", Package: testModel,
			Seed: func(h *formattest.Host) error {
				if err := seeded(h); err != nil {
					return err
				}
				return serveChange(http.MethodPost, api+"/branch/dev", `{}`)(ctxBackground(), h)
			},
			Do: serveChange(http.MethodDelete, api+"/branch/dev", ""),
		},
		{Name: "a tag created", Package: testModel, Seed: seeded, Do: serveChange(http.MethodPost, api+"/tag/main", `{"tag":"v2.0","message":"second"}`)},
		{
			Name: "a tag deleted", Package: testModel,
			Seed: func(h *formattest.Host) error {
				if err := seeded(h); err != nil {
					return err
				}
				tagLocal(h, testModel, "v1.0", keptCommit)
				return nil
			},
			Do: serveChange(http.MethodDelete, api+"/tag/v1.0", ""),
		},
		{
			Name: "delete_repo", Package: testModel, Seed: seeded,
			Do: serveChange(http.MethodDelete, "api/repos/delete", `{"type":"model","name":"tiny","organization":"acme"}`),
		},
	}
}

// localContent are the content cases of a local repository (R-HF-020): a model of two commits on main, the first tagged v1.0.
func localContent(file func(commit, path string) string) []formattest.ContentCase {
	seed := func(h *formattest.Host) error {
		if err := seedLocal(testModel, keptCommit, refusedCommit)(h); err != nil {
			return err
		}
		tagLocal(h, testModel, "v1.0", keptCommit)
		return nil
	}
	return []formattest.ContentCase{
		{Name: "local model info", Path: "api/models/" + testModel, Seed: seed},
		{Name: "model's page", Path: testModel, Seed: seed, Status: http.StatusFound},
		{Name: "commit's page", Path: testModel + "/commit/" + keptCommit, Seed: seed, Status: http.StatusFound},
		{Name: "local model info of a tag", Path: "api/models/" + testModel + "/revision/v1.0", Seed: seed},
		{Name: "local model info of a commit", Path: "api/models/" + testModel + "/revision/" + keptCommit, Seed: seed},
		{Name: "local model info of an unknown model", Path: "api/models/acme/nope", Seed: seed, Status: http.StatusNotFound},
		{Name: "local model info of an unknown revision", Path: "api/models/" + testModel + "/revision/nope", Seed: seed, Status: http.StatusNotFound},
		{Name: "local tree", Path: "api/models/" + testModel + "/tree/main?recursive=true", Seed: seed},
		{Name: "local refs", Path: "api/models/" + testModel + "/refs", Seed: seed},
		{Name: "local file", Path: file("main", "config.json"), Seed: seed},
		{Name: "local file of a tag", Path: file("v1.0", "config.json"), Seed: seed},
		{Name: "local file in LFS", Path: file(refusedCommit, "model.gguf"), Seed: seed},
		{Name: "HEAD of a local file", Method: http.MethodHead, Path: file("main", "model.gguf"), Seed: seed},
		{Name: "local file the commit lacks", Path: file("main", "nope.bin"), Seed: seed, Status: http.StatusNotFound},
		{Name: "local Xet read token", Path: "api/models/" + testModel + "/xet-read-token/v1.0", Seed: seed},
		{Name: "local Xet reconstruction", Path: xetCase(keptCommit, "v1/reconstructions/"+weightsSHA256(keptCommit)), Seed: seed},
		{Name: "local Xet reconstruction by v2", Path: xetCase(keptCommit, "v2/reconstructions/"+weightsSHA256(keptCommit)), Seed: seed, Status: http.StatusNotImplemented},
		{Name: "local Xet reconstruction of a SHA-256 the commit lacks", Path: xetCase(keptCommit, "v1/reconstructions/"+exampleSHA256), Seed: seed, Status: http.StatusNotFound},
		{Name: "local Xet xorb", Path: xetCase(keptCommit, "xorbs/"+weightsSHA256(keptCommit)+"/0"), Seed: seed},
		{Name: "local Xet xorb past the file's last", Path: xetCase(keptCommit, "xorbs/"+weightsSHA256(keptCommit)+"/1"), Seed: seed, Status: http.StatusNotFound},
	}
}

// xetCase is the path of a Xet read of the fixture's model below the casUrl of a commit (R-HF-034, Q-HF-98).
func xetCase(commit, tail string) string {
	return xetReadPath + "/" + testModel + "/" + commit + "/" + tail
}

// weightsSHA256 is the SHA-256 of the fixture's file in LFS of a commit, the hash its Xet reads name.
func weightsSHA256(commit string) string {
	for _, f := range commitFiles(commit) {
		if f.lfs {
			sum := sha256.Sum256(f.data)
			return hex.EncodeToString(sum[:])
		}
	}
	panic("no file in LFS")
}

// datasetContent are the content cases of a dataset's twins over a remote repository of the fixture's Hub (R-HF-042): its reads answer
// as a model's, its pages redirect, its Xet reads answer 404 until they are built (Q-HF-88).
func datasetContent() []formattest.ContentCase {
	api := "api/datasets/" + testModel
	file := func(commit, path string) string { return testDataset + "/resolve/" + commit + "/" + path }
	return []formattest.ContentCase{
		{Name: "dataset info", Path: api, Remote: onRemote()},
		{Name: "dataset info of a commit", Path: api + "/revision/" + keptCommit, Remote: onRemote()},
		{Name: "dataset tree", Path: api + "/tree/main?recursive=true", Remote: onRemote()},
		{
			Name: "paths-info of an unknown dataset", Method: http.MethodPost, Path: "api/datasets/acme/nope/paths-info/main",
			Body: []byte("paths=data/train.csv"), Remote: onRemote(), Status: http.StatusNotFound,
		},
		{Name: "dataset refs", Path: api + "/refs", Remote: onRemote()},
		{Name: "dataset file in LFS by a branch", Path: file("main", "data/train.parquet"), Remote: onRemote(), Seed: fillCommit(testDataset, refusedCommit)},
		{Name: "HEAD of a dataset file", Method: http.MethodHead, Path: file(keptCommit, "data/train.parquet"), Remote: onRemote()},
		{Name: "dataset's page", Path: testDataset, Remote: onRemote(), Status: http.StatusFound},
		{Name: "dataset commit's page", Path: testDataset + "/commit/" + keptCommit, Remote: onRemote(), Status: http.StatusFound},
		{Name: "dataset Xet read token", Path: api + "/xet-read-token/main", Remote: onRemote(), Status: http.StatusNotFound},
		{Name: "dataset Xet reconstruction", Path: xetReadPath + "/" + testDataset + "/" + keptCommit + "/v1/reconstructions/" + exampleSHA256, Remote: onRemote(), Status: http.StatusNotFound},
		{Name: "dataset Xet reconstruction by v2", Path: xetReadPath + "/" + testDataset + "/" + keptCommit + "/v2/reconstructions/" + exampleSHA256, Remote: onRemote(), Status: http.StatusNotFound},
		{Name: "dataset Xet xorb", Path: xetReadPath + "/" + testDataset + "/" + keptCommit + "/xorbs/" + exampleSHA256 + "/0", Remote: onRemote(), Status: http.StatusNotFound},
	}
}

// datasetNoXet is why a dataset's Xet reads have no content case that serves (Q-HF-88).
const datasetNoXet = "a dataset's Xet reads answer 404 EntryNotFound until they are built (Q-HF-88), and no file of a dataset names a Xet signal meanwhile"

// datasetNoWrite is why a dataset's writes change no package row (Q-HF-88).
const datasetNoWrite = "a dataset's write answers 501 until a local repository takes datasets (Q-HF-88) and writes nothing"

// datasetUnsent is why the kit sends no dataset's probe: the delivery fixture's package is the model.
const datasetUnsent = "the delivery fixture's package is the model; TestR_HF_042_ADatasetsReadsAnswerThroughItsTwins sends a dataset's probes"

// conformance is the fixture of the kit (R-HF-001 to R-HF-021, R-HF-042): every read route over a remote repository of the fixture's Hub
// and over a local repository of commits seeded through the ingest commit, and a dataset's twins over the remote.
func conformance() formattest.Fixture {
	file := func(commit, path string) string { return testModel + "/resolve/" + commit + "/" + path }
	return formattest.Fixture{
		Host: hostOptions,
		// The body of a commit's model card is wiki content (R-AUTHZ-034, R-HF-018): the version's README and hasReadme, never a
		// protocol answer. README.md through resolve is a file of the commit, an artifact, and no content case fetches it.
		WikiSamples: []string{cardSample},
		// A dataset's twins read every path of a dataset (R-HF-042); what the Hub has and Quader does not offer stays unmatched.
		Rejects: []string{
			"api/models/api/tiny", "acme/tiny.git/info/refs", "spaces/acme/tiny/resolve/main/x", "acme/tiny/resolve/main/..%2Fx",
			"api/models/-acme/tiny", "api/models/acme/tiny/revision/refs%2F..%2Fx", "acme/" + refusedCommit + "/resolve/main/x",
			"api/datasets", "info", "parquet", "kernels/tiny/resolve/main/x", "buckets/tiny/resolve/main/x", "datasets/api/models/acme/tiny",
			"datasets/datasets/acme/tiny/resolve/main/x", "api/datasets/datasets/acme/tiny", "api/datasets/acme/tiny/lfs-files/duplicate",
			"datasets/acme/tiny.git/info/refs", "datasets/acme/tiny/resolve/main/..%2Fx", "api/datasets/acme/tiny/commits/main",
		},
		Paths: []formattest.PathCase{
			{Path: FilePath(testModel, refusedCommit, "config.json"), Want: formats.PathInfo{Kind: formats.Content, Package: testModel, Version: refusedCommit}},
			{Path: FilePath("gpt2", refusedCommit, "onnx/model.onnx"), Want: formats.PathInfo{Kind: formats.Content, Package: "gpt2", Version: refusedCommit}},
			{Path: InfoPath(testModel), Want: formats.PathInfo{Kind: formats.PathMetadata, Package: testModel}},
			{Path: RefsPath(testModel), Want: formats.PathInfo{Kind: formats.PathMetadata, Package: testModel}},
			{Path: ListingPath(testModel, refusedCommit), Want: formats.PathInfo{Kind: formats.PathMetadata, Package: testModel, Version: refusedCommit}},
			{Path: RevisionInfoPath(testModel, refusedCommit), Want: formats.PathInfo{Kind: formats.PathMetadata, Package: testModel, Version: refusedCommit}},
			{Path: whoamiPath, Want: formats.PathInfo{Kind: formats.PathComputed}},
			{Path: "", Want: formats.PathInfo{Kind: formats.PathComputed}},
			{Path: "other/file/x", Want: formats.PathInfo{Kind: formats.PathMetadata}},
			{Path: "acme/tiny", Want: formats.PathInfo{Kind: formats.PathMetadata, Package: testModel}},
			{Path: FilePath(testDataset, refusedCommit, "data/train.csv"), Want: formats.PathInfo{Kind: formats.Content, Package: testDataset, Version: refusedCommit}},
			{Path: FilePath("datasets/imdb", refusedCommit, "plain_text/train.parquet"), Want: formats.PathInfo{Kind: formats.Content, Package: "datasets/imdb", Version: refusedCommit}},
			{Path: InfoPath(testDataset), Want: formats.PathInfo{Kind: formats.PathMetadata, Package: testDataset}},
			{Path: RefsPath(testDataset), Want: formats.PathInfo{Kind: formats.PathMetadata, Package: testDataset}},
			{Path: ListingPath(testDataset, refusedCommit), Want: formats.PathInfo{Kind: formats.PathMetadata, Package: testDataset, Version: refusedCommit}},
			{Path: testDataset, Want: formats.PathInfo{Kind: formats.PathMetadata, Package: testDataset}},
		},
		Canonical: canonicalOf,
		Names: []formattest.NameCase{
			{Spellings: []string{testModel}},
			{Spellings: []string{"gpt2"}},
			{Spellings: []string{"Qwen/Qwen2.5-0.5B-Instruct"}},
			{Spellings: []string{testDataset}},
			{Spellings: []string{"datasets/imdb"}},
		},
		Remote: &formattest.RemoteFixture{
			Upstream: strings.TrimSuffix(hubURL, "/"),
			// A request without a revision is answered from the stored model info of main (R-HF-004).
			Docs: []formattest.RemoteDoc{{
				Name: "model info", Path: RevisionInfoPath(testModel, defaultRevision), Request: InfoPath(testModel),
				Body: modelInfoDoc(testModel, refusedCommit),
			}},
			Identity: "the handlers render every answer from the stored documents, and no stored document names an address of the upstream (R-HF-008)",
		},
		Inspect: formattest.InspectJSON(FilePath(testModel, refusedCommit, "config.json")),
		Content: append([]formattest.ContentCase{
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
			{Name: "Xet read token", Path: "api/models/" + testModel + "/xet-read-token/v1.0", Remote: onRemote()},
			{Name: "Xet reconstruction", Path: xetCase(keptCommit, "v1/reconstructions/"+weightsSHA256(keptCommit)), Remote: onRemote()},
			// The kit's remote engine caches nothing (MemRemote.Cached): a remote's stored xorb is TestR_HF_034_….
			{
				Name: "Xet xorb of a file not stored yet", Path: xetCase(keptCommit, "xorbs/"+weightsSHA256(keptCommit)+"/0"), Remote: onRemote(),
				Status: http.StatusServiceUnavailable,
			},
		}, append(localContent(file), datasetContent()...)...),
		OptionNames: []string{"HF_TOKEN", "--token"},
		NoContent: map[string]string{
			RoutePathsInfo:  "a POST, which the checks of a document's headers and of a Bastion's kept answers do not send: its case here only refuses, TestR_HF_005_R_HF_016_PathsInfoAnswersFromTheListing serves it",
			RouteWhoami:     "the kit's caller is anonymous, and whoami answers 401 to an anonymous caller (R-HF-009); TestR_HF_009_WhoamiNamesTheCaller serves it signed in",
			RouteXetReconV2: "answers 501 alone, on which hf_xet asks v1 (R-HF-034); its case is local Xet reconstruction by v2",
			RouteDatasetPathsInfo: "a POST, which the checks of a document's headers and of a Bastion's kept answers do not send: its case here only " +
				"refuses, TestR_HF_042_ADatasetsReadsAnswerThroughItsTwins serves it",
			RouteDatasetXetReadToken: datasetNoXet,
			RouteDatasetXetRecon:     datasetNoXet,
			RouteDatasetXetReconV2:   datasetNoXet,
			RouteDatasetXetXorb:      datasetNoXet,
		},
		NoRevision: map[string]string{
			RoutePreupload:        "the preupload reads the branch's head and answers each file's upload mode, and writes nothing (R-HF-024)",
			RouteValidateYAML:     "the card's check before a commit (R-HF-025) reads and writes nothing",
			RouteLFSBatch:         "the batch answers each object's action and URLs, and writes nothing (R-HF-027)",
			RouteLFSObject:        "an object or its part is held in an upload session, no package row, until the commit takes it (R-HF-028)",
			RouteLFSComplete:      "the completion assembles the object's upload session, no package row, until the commit takes it (R-HF-028)",
			RouteLFSVerify:        "the verification reads whether the object is held or stored, and writes nothing (R-HF-028)",
			RouteXetWriteToken:    "the Xet write token issues a token and the casUrl of a new upload, and writes nothing (R-HF-029)",
			RouteXetWriteGet:      "the chunk lookup answers 404 always and writes nothing (R-HF-030, Q-HF-65)",
			RouteXetWritePost:     "a xorb or a shard's file is held in an upload session, no package row, until the commit takes it (R-HF-030, R-HF-031)",
			RouteDatasetPreupload: datasetNoWrite, RouteDatasetCommit: datasetNoWrite, RouteDatasetBranchCreate: datasetNoWrite,
			RouteDatasetBranchDelete: datasetNoWrite, RouteDatasetTagCreate: datasetNoWrite, RouteDatasetTagDelete: datasetNoWrite,
			RouteDatasetLFSBatch: datasetNoWrite, RouteDatasetLFSObject: datasetNoWrite, RouteDatasetLFSComplete: datasetNoWrite,
			RouteDatasetLFSVerify: datasetNoWrite, RouteDatasetXetWriteToken: datasetNoWrite, RouteDatasetXetWriteGet: datasetNoWrite,
			RouteDatasetXetWritePost: datasetNoWrite,
		},
		Changes: localChanges(),
		View: &formattest.ViewFixture{
			Versions: []string{keptCommit, otherCommit, refusedCommit}, Package: testModel,
			NoPrereleases:  "a commit is no pre-release",
			NoVersionLine:  "a commit has no major and no minor: it is a git commit's SHA-1",
			NoDependencies: "a model names no other model as a dependency the format reads",
			Seed:           seedLocal(testModel, keptCommit, otherCommit, refusedCommit),
		},
		OtherPackage: &formattest.OtherPackage{Name: otherModel, Seed: func(h *formattest.Host) error {
			if h.Ref().Class == formats.Local {
				return seedLocal(otherModel, otherCommit)(h)
			}
			return fillCommit(otherModel, otherCommit)(h)
		}},
		Catalogue: catalogueFixture(),
		Delivery: &formattest.DeliveryFixture{
			Remote: upstream, Upstream: hubURL, Package: testModel, Refused: refusedCommit, Kept: keptCommit,
			Documents:    []string{"api/models/" + testModel + "/refs"},
			Artifact:     file(refusedCommit, "config.json"),
			KeptArtifact: file(keptCommit, "config.json"),
			NoHeld: "the refs name branches and tags, and a commit the upstream no longer names has no name to list it under; a held commit " +
				"stays readable by its commit (R-HF-004)",
		},
		Actions: map[string]formattest.RouteAction{
			RouteValidateYAML: {Own: formats.ActionRead, Why: "the card's check before a commit (R-HF-025) reads and writes nothing, and asks read on the repository"},
		},
		Probes: []string{"api/models/" + testModel, "api/models/" + testModel + "/revision/" + refusedCommit},
		UnsentProbes: map[string]string{
			http.MethodGet + " " + RouteDataset: datasetUnsent, http.MethodHead + " " + RouteDataset: datasetUnsent,
			http.MethodGet + " " + RouteDatasetRevision: datasetUnsent, http.MethodHead + " " + RouteDatasetRevision: datasetUnsent,
			http.MethodHead + " " + RouteDatasetFile: datasetUnsent,
		},
		NoLocalDocument: "the virtual handlers resolve a model to one member themselves and never ask Resolver.Metadata, so the merged-metadata cache keeps no Hugging Face document (R-HF-035)",
		Skip: map[formattest.Check]string{
			formattest.CheckMerge: "the virtual class serves every path from the one member a model resolves to and merges no document (R-HF-035, Q-HF-79)",
		},
	}
}

// TestR_ARCH_010_R_HF_003_Conformance runs the conformance kit over the format (R-HF-001 to R-HF-012, the routes of R-HF-003 by the
// kit's route checks): it passes with exactly the skips of the fixture, each with its reason. Unit tier, about a second; files of a few
// dozen bytes and the kit's crafted inputs.
func TestR_ARCH_010_R_HF_003_Conformance(t *testing.T) {
	formattest.Run(t, New(), conformance())
}

// FuzzR_ARCH_028_Match: Match never resolves a path that is not clean and never panics.
func FuzzR_ARCH_028_Match(f *testing.F) { formattest.FuzzMatch(f, New()) }
