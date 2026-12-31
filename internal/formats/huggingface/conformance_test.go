package huggingface

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

func ctxBackground() context.Context { return context.Background() }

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
// route the format builds (R-HF-022, R-HF-025, R-HF-026), then a dataset's (R-HF-045).
func localChanges() []formattest.ChangeCase {
	return append(modelChanges(), datasetChanges()...)
}

// datasetChanges are the changes of check 9 of a local dataset beside the model of its ID: its ingest commit, create_repo and delete_repo
// with the type dataset, and the writes of its twins (R-HF-045).
func datasetChanges() []formattest.ChangeCase {
	api := InfoPath(testDataset)
	seeded := func(h *formattest.Host) error {
		if err := seedLocal(testModel, keptCommit)(h); err != nil {
			return err
		}
		return seedLocal(testDataset, keptCommit)(h)
	}
	commitBody := `{"key":"header","value":{"summary":"Add a file"}}` + "\n" +
		`{"key":"file","value":{"path":"data/notes.csv","content":"aGVsbG8=","encoding":"base64"}}` + "\n"
	return []formattest.ChangeCase{
		{Name: "a local dataset's commit (OnCommit)", Package: testDataset, Seed: seedLocal(testModel, keptCommit), Do: func(ctx context.Context, h *formattest.Host) error {
			return commitLocal(ctx, h, testDataset, keptCommit, "", defaultRevision)
		}},
		{
			Name: "create_repo's first commit of a dataset", Package: "datasets/acme/fresh",
			Do: serveChange(http.MethodPost, "api/repos/create", `{"type":"dataset","name":"fresh","organization":"acme"}`),
		},
		{Name: "a dataset's commit through the commit route", Package: testDataset, Seed: seeded, Do: serveChange(http.MethodPost, api+"/commit/main", commitBody)},
		{Name: "a dataset's branch created", Package: testDataset, Seed: seeded, Do: serveChange(http.MethodPost, api+"/branch/dev", `{}`)},
		{
			Name: "a dataset's branch deleted", Package: testDataset,
			Seed: func(h *formattest.Host) error {
				if err := seeded(h); err != nil {
					return err
				}
				return serveChange(http.MethodPost, api+"/branch/dev", `{}`)(ctxBackground(), h)
			},
			Do: serveChange(http.MethodDelete, api+"/branch/dev", ""),
		},
		{Name: "a dataset's tag created", Package: testDataset, Seed: seeded, Do: serveChange(http.MethodPost, api+"/tag/main", `{"tag":"v2.0"}`)},
		{
			Name: "a dataset's tag deleted", Package: testDataset,
			Seed: func(h *formattest.Host) error {
				if err := seeded(h); err != nil {
					return err
				}
				tagLocal(h, testDataset, "v1.0", keptCommit)
				return nil
			},
			Do: serveChange(http.MethodDelete, api+"/tag/v1.0", ""),
		},
		{
			Name: "delete_repo of a dataset", Package: testDataset, Seed: seeded,
			Do: serveChange(http.MethodDelete, "api/repos/delete", `{"type":"dataset","name":"tiny","organization":"acme"}`),
		},
	}
}

// modelChanges are the changes of check 9 of a local model.
func modelChanges() []formattest.ChangeCase {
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
		{Name: "local model info of an unknown pull request", Path: "api/models/" + testModel + "/revision/refs%2Fpr%2F1", Seed: seed, Status: http.StatusNotFound},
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

// localDatasetContent are the content cases of a local dataset of the fixture's commits beside the model of its ID, read through its
// twins (R-HF-045): its info, tree, refs, files and Xet reads.
func localDatasetContent() []formattest.ContentCase {
	seed := func(h *formattest.Host) error {
		for _, pkg := range []string{testModel, testDataset} {
			if err := seedLocal(pkg, keptCommit, refusedCommit)(h); err != nil {
				return err
			}
		}
		tagLocal(h, testDataset, "v1.0", keptCommit)
		return nil
	}
	api := InfoPath(testDataset)
	file := func(rev, path string) string { return testDataset + "/resolve/" + rev + "/" + path }
	xetRead := func(tail string) string { return xetReadPath + "/" + testDataset + "/" + keptCommit + "/" + tail }
	return []formattest.ContentCase{
		{Name: "local dataset info", Path: api, Seed: seed},
		{Name: "local dataset info of a tag", Path: api + "/revision/v1.0", Seed: seed},
		{Name: "local dataset tree", Path: api + "/tree/main?recursive=true", Seed: seed},
		{Name: "local dataset refs", Path: api + "/refs", Seed: seed},
		{Name: "local dataset info of refs/convert/parquet", Path: api + "/revision/refs%2Fconvert%2Fparquet", Seed: seed, Status: http.StatusNotFound},
		{Name: "local dataset file of a tag", Path: file("v1.0", "config.json"), Seed: seed},
		{Name: "local dataset file in LFS", Path: file(refusedCommit, "model.gguf"), Seed: seed},
		{Name: "HEAD of a local dataset file", Method: http.MethodHead, Path: file("main", "model.gguf"), Seed: seed},
		{Name: "local dataset Xet read token", Path: api + "/xet-read-token/v1.0", Seed: seed},
		{Name: "local dataset Xet reconstruction", Path: xetRead("v1/reconstructions/" + weightsSHA256(keptCommit)), Seed: seed},
		{Name: "local dataset Xet reconstruction by v2", Path: xetRead("v2/reconstructions/" + weightsSHA256(keptCommit)), Seed: seed, Status: http.StatusNotImplemented},
		{Name: "local dataset Xet xorb", Path: xetRead("xorbs/" + weightsSHA256(keptCommit) + "/0"), Seed: seed},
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

// datasetContent are the content cases of a dataset's twins over a remote repository of the fixture's Hub (R-HF-042, R-HF-043): its reads
// answer as a model's, its pages redirect, its Xet reads serve a file above the threshold.
func datasetContent() []formattest.ContentCase {
	api := "api/datasets/" + testModel
	file := func(commit, path string) string { return testDataset + "/resolve/" + commit + "/" + path }
	parquet := sha256.Sum256(datasetFiles(keptCommit)[2].data)
	xetRead := func(tail string) string { return xetReadPath + "/" + testDataset + "/" + keptCommit + "/" + tail }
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
		{Name: "dataset Xet read token", Path: api + "/xet-read-token/main", Remote: onRemote()},
		{Name: "dataset Xet reconstruction", Path: xetRead("v1/reconstructions/" + hex.EncodeToString(parquet[:])), Remote: onRemote()},
		{Name: "dataset Xet reconstruction of a SHA-256 the commit lacks", Path: xetRead("v1/reconstructions/" + exampleSHA256), Remote: onRemote(), Status: http.StatusNotFound},
	}
}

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
			{Path: whoamiPath, Want: formats.PathInfo{Kind: formats.PathVolatile}},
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
		SmallData: "the data is a commit or the names of a model's refs",
		Timeless:  "no file arrives as an upload of its own, so Inspect reads nothing",
		Inspect:   formattest.InspectJSON(FilePath(testModel, refusedCommit, "config.json")),
		// Check 36: a model of two commits with a tag, uploaded again after its deletion: a commit's ID is drawn anew, so the upload makes
		// another one, whose branch and tag take the names of the first (Q-HF-76, Q-HF-80).
		Again: &formattest.AgainFixture{First: tagged(keptCommit, refusedCommit), Second: tagged(otherCommit)},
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
		}, slices.Concat(localContent(file), localDatasetContent(), datasetContent())...),
		OptionNames: []string{"HF_TOKEN", "--token"},
		NoContent: map[string]string{
			RoutePathsInfo:  "a POST, which the checks of a document's headers and of a Bastion's kept answers do not send: its case here only refuses, TestR_HF_005_R_HF_016_PathsInfoAnswersFromTheListing serves it",
			RouteWhoami:     "the kit's caller is anonymous, and whoami answers 401 to an anonymous caller (R-HF-009); TestR_HF_009_WhoamiNamesTheCaller and check 38 serve it signed in",
			RouteXetReconV2: "answers 501 alone, on which hf_xet asks v1 (R-HF-034); its case is local Xet reconstruction by v2",
			RouteDatasetPathsInfo: "a POST, which the checks of a document's headers and of a Bastion's kept answers do not send: its case here only " +
				"refuses, TestR_HF_042_ADatasetsReadsAnswerThroughItsTwins serves it",
			RouteDatasetXetReconV2: "answers 501 alone, on which hf_xet asks v1 (R-HF-034); its case is local dataset Xet reconstruction by v2",
		},
		NoRevision: map[string]string{
			RoutePreupload:            "the preupload reads the branch's head and answers each file's upload mode, and writes nothing (R-HF-024)",
			RouteValidateYAML:         "the card's check before a commit (R-HF-025) reads and writes nothing",
			RouteLFSBatch:             "the batch answers each object's action and URLs, and writes nothing (R-HF-027)",
			RouteLFSObject:            "an object or its part is held in an upload session, no package row, until the commit takes it (R-HF-028)",
			RouteLFSComplete:          "the completion assembles the object's upload session, no package row, until the commit takes it (R-HF-028)",
			RouteLFSVerify:            "the verification reads whether the object is held or stored, and writes nothing (R-HF-028)",
			RouteXetWriteToken:        "the Xet write token issues a token and the casUrl of a new upload, and writes nothing (R-HF-029)",
			RouteXetWriteGet:          "the chunk lookup answers 404 always and writes nothing (R-HF-030, Q-HF-65)",
			RouteXetWritePost:         "a xorb or a shard's file is held in an upload session, no package row, until the commit takes it (R-HF-030, R-HF-031)",
			RouteDatasetPreupload:     "a dataset's preupload, as a model's (R-HF-024, R-HF-045): it writes nothing",
			RouteDatasetLFSBatch:      "a dataset's LFS batch, as a model's (R-HF-027, R-HF-045): it writes nothing",
			RouteDatasetLFSObject:     "a dataset's LFS object, as a model's (R-HF-028, R-HF-045): held in an upload session until the commit takes it",
			RouteDatasetLFSComplete:   "a dataset's LFS completion, as a model's (R-HF-028, R-HF-045): it assembles an upload session",
			RouteDatasetLFSVerify:     "a dataset's LFS verification, as a model's (R-HF-028, R-HF-045): it writes nothing",
			RouteDatasetXetWriteToken: "a dataset's Xet write token, as a model's (R-HF-029, R-HF-045): it writes nothing",
			RouteDatasetXetWriteGet:   "a dataset's chunk lookup, as a model's (R-HF-030, R-HF-045): it answers 404 always",
			RouteDatasetXetWritePost:  "a dataset's xorb or shard, as a model's (R-HF-030, R-HF-045): held in an upload session until the commit takes it",
		},
		Changes: localChanges(),
		View: &formattest.ViewFixture{
			Versions: []string{keptCommit, otherCommit, refusedCommit}, Package: testModel,
			NoPrereleases:  "a commit is no pre-release",
			NoVersionLine:  "a commit has no major and no minor: it is a git commit's SHA-1",
			NoDependencies: "a model names no other model as a dependency the format reads",
			RunsNothing:    "nothing at the download: what a weight file runs when it is loaded is the model check's (R-MAL-044)",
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
