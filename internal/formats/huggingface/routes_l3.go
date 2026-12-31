package huggingface

import (
	"context"
	"net/http"
	"net/url"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
)

// The routes of the classes local and virtual (R-HF-021): every request huggingface_hub, hf_xet and huggingface.js send to write a
// model, and the Xet reads and pages every class answers. The table is whole: create_repo, delete_repo, the card's check, preupload, the
// commit, the names, LFS, the Xet upload and the Xet reads are built (repos.go, preupload.go, commit.go, refs_write.go, lfs.go,
// xet_token.go, xet_write.go, xet_read.go); the model's and the commit's URL redirect a browser to their pages (page). A write route
// declares the class local; Routes gives it the class virtual, which runs it on the deployment target (forVirtual, R-HF-035). The
// dispatcher answers it 405 method_not_allowed on a remote, which is read-only.

// The route names of R-HF-021.
const (
	RouteRepoCreate    = "huggingface.repo.create"
	RouteRepoDelete    = "huggingface.repo.delete"
	RouteValidateYAML  = "huggingface.validate_yaml.post"
	RoutePreupload     = "huggingface.preupload.post"
	RouteCommit        = "huggingface.commit.post"
	RouteBranchCreate  = "huggingface.branch.post"
	RouteBranchDelete  = "huggingface.branch.delete"
	RouteTagCreate     = "huggingface.tag.post"
	RouteTagDelete     = "huggingface.tag.delete"
	RouteLFSBatch      = "huggingface.lfs.batch.post"
	RouteLFSObject     = "huggingface.lfs.object.put"
	RouteLFSComplete   = "huggingface.lfs.object.post"
	RouteLFSVerify     = "huggingface.lfs.verify.post"
	RouteXetWriteToken = "huggingface.xet_write_token.get" //nolint:gosec // G101: the name of a route, not a credential
	RouteXetWriteGet   = "huggingface.xet_write.get"
	RouteXetWritePost  = "huggingface.xet_write.post"
	RouteXetReadToken  = "huggingface.xet_read_token.get" //nolint:gosec // G101: the name of a route, not a credential
	RouteXetRecon      = "huggingface.xet_reconstruction.get"
	RouteXetReconV2    = "huggingface.xet_reconstruction_v2.get"
	RouteXetXorb       = "huggingface.xet_xorb.get"
	RouteModelPage     = "huggingface.model_page.get"
	RouteCommitPage    = "huggingface.commit_page.get"
)

// The names of a dataset's twins of the routes of R-HF-021 (R-HF-042, Q-HF-140): "dataset" where a model route's name has "model" or
// nothing. The shared routes (create_repo, delete_repo, the card's check) have none: their body names the type.
const (
	RouteDatasetPreupload     = "huggingface.dataset.preupload.post"
	RouteDatasetCommit        = "huggingface.dataset.commit.post"
	RouteDatasetBranchCreate  = "huggingface.dataset.branch.post"
	RouteDatasetBranchDelete  = "huggingface.dataset.branch.delete"
	RouteDatasetTagCreate     = "huggingface.dataset.tag.post"
	RouteDatasetTagDelete     = "huggingface.dataset.tag.delete"
	RouteDatasetLFSBatch      = "huggingface.dataset.lfs.batch.post"
	RouteDatasetLFSObject     = "huggingface.dataset.lfs.object.put"
	RouteDatasetLFSComplete   = "huggingface.dataset.lfs.object.post"
	RouteDatasetLFSVerify     = "huggingface.dataset.lfs.verify.post"
	RouteDatasetXetWriteToken = "huggingface.dataset.xet_write_token.get" //nolint:gosec // G101: the name of a route, not a credential
	RouteDatasetXetWriteGet   = "huggingface.dataset.xet_write.get"
	RouteDatasetXetWritePost  = "huggingface.dataset.xet_write.post"
	RouteDatasetXetReadToken  = "huggingface.dataset.xet_read_token.get" //nolint:gosec // G101: the name of a route, not a credential
	RouteDatasetXetRecon      = "huggingface.dataset.xet_reconstruction.get"
	RouteDatasetXetReconV2    = "huggingface.dataset.xet_reconstruction_v2.get"
	RouteDatasetXetXorb       = "huggingface.dataset.xet_xorb.get"
	RouteDatasetPage          = "huggingface.dataset_page.get"
	RouteDatasetCommitPage    = "huggingface.dataset_commit_page.get"
)

// The words of the paths of LFS and Xet.
const (
	gitSuffix     = ".git"
	lfsObjects    = "info/lfs/objects"
	lfsBatch      = "batch"
	lfsVerify     = "verify"
	xetWritePath  = "api/xet/write"
	xetReadPath   = "api/xet/read"
	xetRecon      = "v1/reconstructions"
	xetReconV2    = "v2/reconstructions"
	xetXorbs      = "xorbs"
	paramSession  = "session"
	paramXetRest  = "rest"
	paramObject   = "oid"
	paramSize     = "size"
	paramPart     = "part"
	paramXetHash  = "hash"
	paramXetChunk = "n"
)

// localOnly are the classes a write route declares; Routes adds the class virtual (forVirtual).
func localOnly() []formats.Class { return []formats.Class{formats.Local} }

// l3Routes is the rest of R-HF-021's table: the reads of R-HF-003 are Routes' first rows.
func (f Format) l3Routes() []formats.Route {
	return []formats.Route{
		{
			Name: RouteRepoCreate, Method: http.MethodPost, Template: "/api/repos/create", Examples: []string{"api/repos/create"},
			Action: formats.ActionDeploy, Kind: formats.Upload, Classes: localOnly(), Handler: f.repoCreate,
		},
		{
			Name: RouteRepoDelete, Method: http.MethodDelete, Template: "/api/repos/delete", Examples: []string{"api/repos/delete"},
			Action: formats.ActionDelete, Kind: formats.Delete, Classes: localOnly(), Handler: f.repoDelete,
		},
		{
			Name: RouteValidateYAML, Method: http.MethodPost, Template: "/api/validate-yaml", Examples: []string{"api/validate-yaml"},
			// A step of a commit (R-HF-025): a write's kind, so that a virtual sends it to its deployment target, with the action read.
			Action: formats.ActionRead, Kind: formats.Upload, Classes: localOnly(), Handler: f.validateYAML,
		},
		{
			Name: RoutePreupload, Method: http.MethodPost, Template: "/api/models/{model...}/preupload/{rev}",
			Examples: []string{"api/models/acme/tiny/preupload/main"},
			Action:   formats.ActionDeploy, Kind: formats.Upload, Classes: localOnly(), PackageParam: paramModel, Handler: f.preupload, Match: matchModel(opPreupload),
		},
		{
			Name: RouteCommit, Method: http.MethodPost, Template: "/api/models/{model...}/commit/{rev}",
			Examples: []string{"api/models/acme/tiny/commit/main"},
			Action:   formats.ActionDeploy, Kind: formats.Upload, Classes: localOnly(), PackageParam: paramModel, Handler: f.commit, Match: matchModel(opCommit),
		},
		{
			Name: RouteBranchCreate, Method: http.MethodPost, Template: "/api/models/{model...}/branch/{rev}",
			Examples: []string{"api/models/acme/tiny/branch/dev"},
			Action:   formats.ActionDeploy, Kind: formats.Admin, Classes: localOnly(), PackageParam: paramModel, Handler: f.branchCreate, Match: matchModel(opBranch),
		},
		{
			Name: RouteBranchDelete, Method: http.MethodDelete, Template: "/api/models/{model...}/branch/{rev}",
			Examples: []string{"api/models/acme/tiny/branch/dev"},
			Action:   formats.ActionDelete, Kind: formats.Delete, Classes: localOnly(), PackageParam: paramModel, Handler: f.branchDelete, Match: matchModel(opBranch),
		},
		{
			Name: RouteTagCreate, Method: http.MethodPost, Template: "/api/models/{model...}/tag/{rev}",
			Examples: []string{"api/models/acme/tiny/tag/main"},
			Action:   formats.ActionDeploy, Kind: formats.Admin, Classes: localOnly(), PackageParam: paramModel, Handler: f.tagCreate, Match: matchModel(opTag),
		},
		{
			Name: RouteTagDelete, Method: http.MethodDelete, Template: "/api/models/{model...}/tag/{rev}",
			Examples: []string{"api/models/acme/tiny/tag/v1.0"},
			Action:   formats.ActionDelete, Kind: formats.Delete, Classes: localOnly(), PackageParam: paramModel, Handler: f.tagDelete, Match: matchModel(opTag),
		},
		{
			Name: RouteLFSBatch, Method: http.MethodPost, Template: "/{org}/{name}.git/info/lfs/objects/batch",
			Examples: []string{"acme/tiny.git/info/lfs/objects/batch"},
			Action:   formats.ActionDeploy, Kind: formats.Upload, Classes: localOnly(), PackageParam: paramModel, Handler: f.lfsBatch, Match: matchLFS(lfsBatch),
		},
		{
			Name: RouteLFSObject, Method: http.MethodPut, Template: "/{org}/{name}.git/info/lfs/objects/{oid}/{size}[/{part}]",
			Examples: []string{"acme/tiny.git/info/lfs/objects/" + exampleSHA256 + "/2048", "acme/tiny.git/info/lfs/objects/" + exampleSHA256 + "/10485760/2"},
			Action:   formats.ActionDeploy, Kind: formats.Upload, Classes: localOnly(), PackageParam: paramModel, Handler: f.lfsObject, Match: matchLFS(""),
			UploadGrant: true,
			UploadStep:  true,
		},
		{
			Name: RouteLFSComplete, Method: http.MethodPost, Template: "/{org}/{name}.git/info/lfs/objects/{oid}/{size}",
			Examples: []string{"acme/tiny.git/info/lfs/objects/" + exampleSHA256 + "/10485760"},
			Action:   formats.ActionDeploy, Kind: formats.Upload, Classes: localOnly(), PackageParam: paramModel, Handler: f.lfsComplete, Match: matchLFS(""),
			UploadGrant: true,
			UploadStep:  true,
		},
		{
			Name: RouteLFSVerify, Method: http.MethodPost, Template: "/{org}/{name}.git/info/lfs/objects/{oid}/{size}/verify",
			Examples: []string{"acme/tiny.git/info/lfs/objects/" + exampleSHA256 + "/2048/verify"},
			Action:   formats.ActionDeploy, Kind: formats.Upload, Classes: localOnly(), PackageParam: paramModel, Handler: f.lfsVerify, Match: matchLFS(lfsVerify),
			UploadStep: true,
		},
		{
			Name: RouteXetWriteToken, Method: http.MethodGet, Template: "/api/models/{model...}/xet-write-token/{rev}",
			Examples: []string{"api/models/acme/tiny/xet-write-token/main"},
			Action:   formats.ActionDeploy, Kind: formats.Upload, Classes: localOnly(), PackageParam: paramModel, Handler: f.xetWriteToken, Match: matchModel(opXetWriteToken),
		},
		{
			Name: RouteXetWriteGet, Method: http.MethodGet, Template: "/api/xet/write/{org}/{name}/{session}/{rest...}",
			Examples: []string{"api/xet/write/acme/tiny/" + exampleSession + "/v1/chunks/default/" + exampleSHA256},
			Action:   formats.ActionDeploy, Kind: formats.Upload, Classes: localOnly(), PackageParam: paramModel, Handler: f.xetWriteGet, Match: matchXetWrite,
			XetToken: true,
		},
		{
			Name: RouteXetWritePost, Method: http.MethodPost, Template: "/api/xet/write/{org}/{name}/{session}/{rest...}",
			Examples: []string{"api/xet/write/acme/tiny/" + exampleSession + "/v1/xorbs/default/" + exampleSHA256},
			Action:   formats.ActionDeploy, Kind: formats.Upload, Classes: localOnly(), PackageParam: paramModel, Handler: f.xetWritePost, Match: matchXetWrite,
			XetToken:   true,
			UploadStep: true,
		},
		{
			Name: RouteXetReadToken, Method: http.MethodGet, Template: "/api/models/{model...}/xet-read-token/{rev}",
			Examples: []string{"api/models/acme/tiny/xet-read-token/main"},
			Action:   formats.ActionRead, Kind: formats.Volatile, PackageParam: paramModel, Handler: redirectMoved(f.xetReadToken), Match: matchModel(opXetReadToken),
		},
		{
			// Every Xet read is volatile (Q-HF-100): a token, a grant's link and a xorb are answers for one caller, never kept by a
			// Bastion or a cache. The Xet token of xet-read-token reads here (R-HF-034, Q-HF-69); each xorb's link carries a grant of 3,600 s of the
			// Quader token the Xet token narrows, so that a long download outlives the token (R-EP-021).
			Name: RouteXetRecon, Method: http.MethodGet, Template: "/api/xet/read/{model...}/{commit}/v1/reconstructions/{hash}",
			Examples: []string{"api/xet/read/acme/tiny/" + refExampleCommit + "/v1/reconstructions/" + exampleSHA256},
			Action:   formats.ActionRead, Kind: formats.Volatile, PackageParam: paramModel, XetToken: true, RegistryTokenGrant: true,
			DownloadGrantTTL: xetGrantTTL, Handler: f.xetReconstruction, Match: matchXetRead(xetRecon),
		},
		{
			Name: RouteXetReconV2, Method: http.MethodGet, Template: "/api/xet/read/{model...}/{commit}/v2/reconstructions/{id}",
			Examples: []string{"api/xet/read/acme/tiny/" + refExampleCommit + "/v2/reconstructions/" + exampleSHA256},
			Action:   formats.ActionRead, Kind: formats.Volatile, PackageParam: paramModel, XetToken: true, Handler: f.xetNoV2,
			Match: matchXetRead(xetReconV2),
		},
		{
			// A xorb's link is read with the grant of its reconstruction alone (R-EP-021): hf_xet sends it no credential.
			Name: RouteXetXorb, Method: http.MethodGet, Template: "/api/xet/read/{model...}/{commit}/xorbs/{hash}/{n}",
			Examples: []string{"api/xet/read/acme/tiny/" + refExampleCommit + "/xorbs/" + exampleSHA256 + "/0"},
			Action:   formats.ActionRead, Kind: formats.Volatile, PackageParam: paramModel, XetToken: true, DownloadGrant: true,
			Handler: f.xetXorb, Match: matchXetRead(xetXorbs),
		},
		{
			Name: RouteModelPage, Method: http.MethodGet, Template: "/{org}/{name}", Examples: []string{"acme/tiny"},
			Action: formats.ActionRead, Kind: formats.Computed, PackageParam: paramModel, Handler: f.page, Match: matchPage(false),
		},
		{
			Name: RouteCommitPage, Method: http.MethodGet, Template: "/{org}/{name}/commit/{commit}",
			Examples: []string{"acme/tiny/commit/" + refExampleCommit},
			Action:   formats.ActionRead, Kind: formats.Computed, PackageParam: paramModel, Handler: f.page, Match: matchPage(true),
		},
	}
}

// The examples' values: a SHA-256, a commit and a Xet upload's session.
const (
	exampleSHA256    = "4c2b0f0b5bd2b9c0bdbe5d7b9d1e3f4a5b6c7d8e9f00112233445566778899aa"
	refExampleCommit = "7ae557604adf67be50417f59c2c2f167def9a775"
	exampleSession   = "3f1d2c4b5a69788796a5b4c3d2e1f0aa3f1d2c4b5a69788796a5b4c3d2e1f0aa"
)

// page answers the model's URL and the commit URL a client prints (create_repo's url, the commit's commitUrl) with a redirect to the
// model's and the commit's page of the addressed repository's project (R-HF-021, R-HF-037), on the web interface's origin
// (formats.LinkBuilder.Page, Q-HF-129): what a browser that follows the URL a person copied from hf upload's output wants. It reads
// nothing: the page says whether the model and the commit exist, to whoever may read them, so the redirect tells nobody more than the URL
// they hold. An endpoint that names no page of the web interface (endpoints.md Q-EP-112) answers 404: there is no page to send the
// browser to.
func (f Format) page(_ context.Context, rq *formats.Request, w http.ResponseWriter) error {
	route := pageRoute(rq.Addressed().Project, rq.Params.Get(paramModel), rq.Params.Get(paramRev))
	link := rq.Host.Links(rq).Page(route)
	if link == "" {
		return errs.NotFoundBecause("This endpoint names no page of the web interface.")
	}
	w.Header().Set("Location", link)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusFound)
	return nil
}

// pageRoute is the route of a model's page in a project, "projects/<project>/packages/huggingface/<org>/<name>", and with a commit the
// commit's page, "…/<name>@<commit>"; every segment escaped.
func pageRoute(project, id, commit string) string {
	var b strings.Builder
	b.WriteString("projects/" + url.PathEscape(project) + "/packages/" + string(ID))
	for _, seg := range strings.Split(id, "/") {
		b.WriteString("/" + url.PathEscape(seg))
	}
	if commit != "" {
		b.WriteString("@" + commit)
	}
	return b.String()
}

// refusePullRequest answers 400 to create_pr on a write (R-HF-021): pull requests are not offered.
func refusePullRequest(rq *formats.Request) error {
	switch v := strings.ToLower(rq.URL.Query().Get("create_pr")); v {
	case "", "0", "false", "none":
		return nil
	}
	return errs.E(errs.Invalid, errs.CodeInvalid, "Quader takes no pull requests: write to a branch without create_pr.")
}

// localID reads "{org}/{name}" from two escaped segments: a model ID of a local repository has two (R-HF-020).
func localID(org, name string) (string, bool) {
	o, err1 := url.PathUnescape(org)
	n, err2 := url.PathUnescape(name)
	id := o + "/" + n
	return id, err1 == nil && err2 == nil && ValidID(id)
}

// matchLFS takes {org}/{name}.git/info/lfs/objects/<tail>: the batch for "batch", an object's {oid}/{size}/verify for "verify", and an
// object's {oid}/{size}[/{part}] for "".
func matchLFS(op string) func(string) (formats.Params, bool) {
	return func(escaped string) (formats.Params, bool) {
		seg := strings.SplitN(escaped, "/", 3)
		if len(seg) != 3 {
			return nil, false
		}
		name, ok := strings.CutSuffix(seg[1], gitSuffix)
		if !ok {
			return nil, false
		}
		id, ok := localID(seg[0], name)
		if !ok {
			return nil, false
		}
		tail, ok := strings.CutPrefix(seg[2], lfsObjects+"/")
		if !ok {
			return nil, false
		}
		p := formats.Params{paramModel: id}
		if op == lfsBatch {
			return p, tail == lfsBatch
		}
		parts := strings.Split(tail, "/")
		if len(parts) < 2 || !hexOf(parts[0], 64) || !decimal(parts[1]) {
			return nil, false
		}
		p[paramObject], p[paramSize] = parts[0], parts[1]
		switch {
		case op == lfsVerify:
			return p, len(parts) == 3 && parts[2] == lfsVerify
		case len(parts) == 2:
			return p, true
		case len(parts) == 3 && decimal(parts[2]):
			p[paramPart] = parts[2]
			return p, true
		}
		return nil, false
	}
}

// decimal reports whether s is a number of at most 19 decimal digits without a sign.
func decimal(s string) bool {
	if s == "" || len(s) > 19 {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// matchXetWrite takes api/xet/write/{org}/{name}/{session}/<rest>: a request into a Xet upload (R-HF-030).
func matchXetWrite(escaped string) (formats.Params, bool) {
	rest, ok := strings.CutPrefix(escaped, xetWritePath+"/")
	if !ok {
		return nil, false
	}
	seg := strings.SplitN(rest, "/", 4)
	if len(seg) != 4 || seg[3] == "" || !hexOf(seg[2], 2*(sessionNonce+sessionTag)) {
		return nil, false
	}
	id, ok := localID(seg[0], seg[1])
	if !ok {
		return nil, false
	}
	return formats.Params{paramModel: id, paramSession: seg[2], paramXetRest: seg[3]}, true
}

// matchPage takes {org}/{name}, and with commit {org}/{name}/commit/{commit}: the model's and the commit's page (R-HF-037).
func matchPage(commit bool) func(string) (formats.Params, bool) {
	return func(escaped string) (formats.Params, bool) {
		seg := strings.Split(escaped, "/")
		switch {
		case !commit && len(seg) == 2:
		case commit && len(seg) == 4 && seg[2] == opCommit && IsCommit(seg[3]):
		default:
			return nil, false
		}
		id, ok := localID(seg[0], seg[1])
		if !ok {
			return nil, false
		}
		p := formats.Params{paramModel: id}
		if commit {
			p[paramRev] = seg[3]
		}
		return p, true
	}
}
