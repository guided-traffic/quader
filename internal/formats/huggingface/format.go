// Package huggingface is the format of the Hugging Face Hub's API for models and datasets (formats/huggingface.md R-HF-001 to R-HF-051):
// a remote repository of huggingface.co or a Hub-compatible upstream, and local and virtual repositories, which huggingface_hub (the CLI
// hf, transformers, diffusers, datasets and the rest) and llama.cpp's -hf reach with the repository's URL as their endpoint
// (HF_ENDPOINT, MODEL_ENDPOINT).
//
// A package is a model, "{org}/{name}", or a dataset, "datasets/{org}/{name}" (R-HF-041): every route of a model has a dataset's twin
// whose path puts the type's prefix before the ID, as the Hub writes it, and whose handler is the model route's (R-HF-042). A version is
// a commit, 40 lower-case hexadecimal characters. Everything a commit addresses is immutable: the file of a commit is stored at
// models/{id}/{commit}/{path} (datasets/{id}/… for a dataset), the info at a commit and the commit's listing are stored once and never
// revalidated. A branch or a tag resolves to a commit by the stored model info of that revision, which the
// metadata period renews (Q-HF-5). Quader answers the HEAD of a file from the commit's listing and never forwards it (Q-HF-7), rebuilds
// every document it serves without a Xet signal (Q-HF-4), and verifies every file it stores: an LFS file by the SHA-256 of its listing
// entry, a file in git by its git blob SHA-1 (Q-HF-9). The format has no side tables: its state is the remote's stored documents and
// files.
//
//	client                         Quader (remote)                                upstream
//	api/models/{id}  ──────────▶  model info of the default branch (600 s) ──▶  GET api/models/{id}
//	tree/{rev}?recursive ──────▶  the commit's listing, every page, once ────▶  GET api/models/{id}/tree/{commit}?recursive=true
//	HEAD {id}/resolve/{rev}/f ─▶  headers from the listing, no request
//	GET {id}/resolve/{rev}/f ──▶  the stored file, or one fetch by commit ───▶  GET {id}/resolve/{commit}/f (redirect followed)
package huggingface

import (
	"context"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
)

// ID is the format name.
const ID formats.ID = "huggingface"

// Layout is the name of the format's one layout.
const Layout = "huggingface"

// The clients (R-HF-001, R-HF-013): huggingface_hub and everything built on it through its CLI hf, and llama.cpp's -hf.
const (
	ClientHF       = "hf"
	ClientLlamaCpp = "llama.cpp"
)

// PresetHuggingFace is the id of the one upstream preset (R-HF-001), the key of its well-known repository in the project upstream.
const PresetHuggingFace = "huggingface"

// The route names (R-HF-003).
const (
	RouteModel     = "huggingface.model.get"
	RouteRevision  = "huggingface.revision.get"
	RouteTree      = "huggingface.tree.get"
	RoutePathsInfo = "huggingface.paths_info.post"
	RouteRefs      = "huggingface.refs.get"
	RouteFile      = "huggingface.file.get"
	RouteWhoami    = "huggingface.whoami.get"
)

// The names of a dataset's twins of the read routes (R-HF-042, Q-HF-140): "dataset" where a model route's name has "model" or nothing.
const (
	RouteDataset          = "huggingface.dataset.get"
	RouteDatasetRevision  = "huggingface.dataset.revision.get"
	RouteDatasetTree      = "huggingface.dataset.tree.get"
	RouteDatasetPathsInfo = "huggingface.dataset.paths_info.post"
	RouteDatasetRefs      = "huggingface.dataset.refs.get"
	RouteDatasetFile      = "huggingface.dataset.file.get"
)

// The route parameters. paramModel holds the package name: a model's ID, or a dataset's datasets/{id} on a dataset's twin.
const (
	paramModel = "model"
	paramRev   = "rev"
	paramFile  = "file"
)

// The cache periods of a remote (Q-HF-5) and the artifact limit of a new remote (Q-HF-11).
const (
	metadataTTLSeconds = 600
	notFoundTTLSeconds = 300
	// DefaultMaxArtifactBytes is 150 GiB (Q-HF-68): above huggingface_hub's limit of a plain-HTTP download, a file is read by Xet
	// (R-HF-033), so the cap of a new remote holds the largest single files of the Hub's models.
	DefaultMaxArtifactBytes int64 = 161_061_273_600
)

// MaxDocumentBytes bounds a document of the upstream: a model info, the refs, one page of a listing (R-HF-016).
const MaxDocumentBytes = 16 << 20

// Format implements formats.Format for the Hub's read API. Its one state is the Xet threshold of each replica (R-HF-033), shared by
// every copy of the value New returns; a Format not made by New reads by Xet above [DefaultXetReadThreshold] alone. New builds the
// routes once, so a request's Match does not build them again; a Format not made by New builds them on every call.
type Format struct {
	formats.Base
	xet   *xetBindings
	table *routeTable
}

// routeTable holds the routes New built, shared by every copy of the value, as the handlers bound into them are.
type routeTable struct {
	routes []formats.Route
}

var _ formats.Format = Format{}

// New returns the format.
func New() Format {
	f := Format{xet: &xetBindings{}, table: &routeTable{}}
	f.table.routes = f.buildRoutes()
	return f
}

// Descriptor returns the catalog entry of R-HF-001.
func (Format) Descriptor() formats.Descriptor {
	metadataTTL, notFoundTTL, maxArtifact := metadataTTLSeconds, notFoundTTLSeconds, DefaultMaxArtifactBytes
	return formats.Descriptor{
		Facts: catalog.Facts{
			ID:          ID,
			DisplayName: "Hugging Face",
			// A remote of the Hub, a local repository of the models its clients upload (R-HF-020), and a virtual repository over
			// both that resolves a model to one member (R-HF-035). Each serves datasets beside models, with no setting (R-HF-040,
			// Q-HF-138).
			Classes: []formats.Class{formats.Local, formats.Remote, formats.Virtual},
			// A virtual repository resolves a model after its pin rules and claims, and a local repository's first create of a
			// model is the first publish of a name (R-HF-022, R-HF-035, R-REPO-023, R-REPO-048).
			PinsAndClaims: true,
			// The body of a commit's model card is wiki content: the version's README (R-HF-018, R-AUTHZ-034, Q-HF-122). The file
			// README.md through resolve is a file of the commit, an artifact; no route serves the body alone.
			Wiki: true,
			// The Hub as the one-click upstream. No extra host: the CDN a download is redirected to receives no credential, and a
			// redirect is followed to any host without one (R-REPO-039).
			UpstreamPresets: []catalog.UpstreamPreset{
				// An account doubles the Hub's API limit of an address (H-2930).
				{ID: PresetHuggingFace, DisplayName: "Hugging Face", URL: "https://huggingface.co/", Default: true, AccountRaisesLimit: true},
			},
			// The upstream test reads the upstream URL itself (Q-HF-3): a probe path cannot carry a query, and api/whoami-v2 would
			// report every remote without a token as not signed in.
			DefaultMetadataTTLSeconds: &metadataTTL,
			DefaultNotFoundTTLSeconds: &notFoundTTL,
			DefaultMaxArtifactBytes:   &maxArtifact,
			// A file is verified against its commit's listing whatever integrity.checksumPolicy says (Q-HF-9); require would refuse
			// every file in git, whose listing names a git blob SHA-1 and no SHA-256, and with it every model (Q-HF-34).
			ChecksumAlwaysVerified:     true,
			ChecksumRequireUnsupported: true,
			Layout:                     Layout,
			ProtocolBasePath:           "/api/huggingface/{project}/{key}/",
			PatternSubject:             formats.SubjectName,
			PackageNames:               true,
			SettingsSchema:             settingsSchema,
			// huggingface_hub prints the member error of a refusal (R-HF-010); a Bastion answers in the same shape (Q-HF-10).
			// The headers of the Hub's answers every reader of an answer may receive: the commit, a file's identity and size, and the
			// code and message of a refusal, which huggingface_hub prints (R-HF-006, R-HF-010), and the two signals of a file above
			// the Xet threshold, X-Xet-Hash and the Link to its token route, without which the client reads no file by Xet through a
			// Bastion, also not one it kept from a plain GET (R-HF-033, Q-HF-132, bastion.md Q-BAS-570). paths-info reads with a
			// form (R-HF-005), once per spelling of a model's and a dataset's ID (R-HF-042).
			Bastion: catalog.BastionFacts{
				ErrorShape:    catalog.ShapeNPM,
				ReplayHeaders: []string{headerErrorCode, headerErrorMessage, "X-Linked-Etag", "X-Linked-Size", headerRepoCommit, headerXetHash, "Link"},
				ReadWithBody: []catalog.BodyRoute{
					{Method: http.MethodPost, Template: "/api/models/{name}/paths-info/{rev}"},
					{Method: http.MethodPost, Template: "/api/models/{org}/{name}/paths-info/{rev}"},
					{Method: http.MethodPost, Template: "/api/datasets/{name}/paths-info/{rev}"},
					{Method: http.MethodPost, Template: "/api/datasets/{org}/{name}/paths-info/{rev}"},
				},
			},
			// A file is answered from the remote engine's answer, so the remote can pass it through; a file above the Xet threshold is read
			// through Xet from a stored copy and is refused on a remote that passes files through (R-REPO-044, Q-HF-134).
			PassThrough: true,
		},
		ContractVersion: formats.ContractVersion,
		Names:           names{},
		Clients: []formats.Client{
			{ID: ClientHF, DisplayName: "hf and huggingface_hub"},
			{ID: ClientLlamaCpp, DisplayName: "llama.cpp"},
		},
		PropertyPrefix: "huggingface.",
		// The port reads the generic rows of a remote's commits for the view, holds the replica's cache of listings (port.go,
		// Q-HF-18), and keeps a local repository's commits, listings, branches and tags (migration 00268).
		DataPort: reflect.TypeFor[Store](),
		// A model's file exists only in a commit its client made (R-HF-020, Q-STOR-741): a copy brings no commit.
		NoCopy:           "A model's file exists only in a commit its client made; a copy brings no commit, branch or tag.",
		MaxDocumentBytes: MaxDocumentBytes,
		// A file's digest comes from its commit's listing, which its address names (Q-HF-9).
		VerifyAnnouncedDigests: true,
		// A fetch of a commit is the download of any of its files: each is what a client asked for of the version.
		VersionFetch: formats.FetchAnyFile,
		// The model info of one revision names a commit, a HEAD of one file names that file (R-HF-012, Q-HF-12); a dataset's twins are
		// the same probes (R-HF-044). The tree and paths-info are no probes: a client reads them to choose among the files.
		Probes: []formats.ProbeRoute{
			{Route: RouteModel, Method: http.MethodGet, What: "the model info of the default branch"},
			{Route: RouteModel, Method: http.MethodHead, What: "a HEAD of the model info of the default branch"},
			{Route: RouteRevision, Method: http.MethodGet, What: "the model info of a revision"},
			{Route: RouteRevision, Method: http.MethodHead, What: "a HEAD of the model info of a revision"},
			{Route: RouteFile, Method: http.MethodHead, What: "a HEAD of a file of a revision", File: true},
			{Route: RouteDataset, Method: http.MethodGet, What: "the dataset info of the default branch"},
			{Route: RouteDataset, Method: http.MethodHead, What: "a HEAD of the dataset info of the default branch"},
			{Route: RouteDatasetRevision, Method: http.MethodGet, What: "the dataset info of a revision"},
			{Route: RouteDatasetRevision, Method: http.MethodHead, What: "a HEAD of the dataset info of a revision"},
			{Route: RouteDatasetFile, Method: http.MethodHead, What: "a HEAD of a file of a dataset's revision", File: true},
		},
		// The upstream catalogue (remote-curation.md R-CUR-007): a model looked up by its ID, the Hub's search; the Hub's model IDs name
		// their organization at once, which has no listing of its own in the read API.
		Catalogue: formats.CatalogueDeclaration{
			Lookup:   true,
			Search:   true,
			NoLevels: "A model ID names its organization and its name at once; enter both, such as Qwen/Qwen2.5-0.5B-Instruct.",
		},
		VersionCanon: versionCanon{},
		// The files of one commit that one caller fetches at once are one download (R-OPS-049).
		DownloadUnit: formats.DownloadUnitVersion,
	}
}

// versionCanon is the canonical form of a version (R-CUR-006): a commit in lower case.
type versionCanon struct{}

func (versionCanon) Canonical(v string) (string, bool) { return CommitOf(v) }

// readAction is the action of every read route of the format.
func readAction() []formats.Action { return []formats.Action{formats.ActionRead} }

// Routes are the requests of the Hub's read API that the clients send (R-HF-003), then the writes, Xet's routes and the pages of L3
// (R-HF-021, routes_l3.go), then a dataset's twin of each of them that names a model (R-HF-042, datasetRoutes), each given the class
// virtual (R-HF-035, virtual.go). A HEAD reaches the GET route of its path. Every other path matches none and answers 404 EntryNotFound
// (R-HF-008). Every route reads a Quader token in the Hub's spelling too, the one form llama.cpp sends (R-HF-009, ADR-368).
func (f Format) Routes() []formats.Route {
	if f.table != nil {
		return f.table.routes
	}
	return f.buildRoutes()
}

// buildRoutes builds the routes Routes lists.
func (f Format) buildRoutes() []formats.Route {
	routes := []formats.Route{
		{
			Name: RouteModel, Method: http.MethodGet, Template: "/api/models/{model...}",
			Examples: []string{"api/models/Qwen/Qwen2.5-0.5B-Instruct", "api/models/gpt2"},
			Action:   formats.ActionRead, Kind: formats.Metadata, PackageParam: paramModel, Handler: f.modelInfo, Match: matchModel(""),
		},
		{
			Name: RouteRevision, Method: http.MethodGet, Template: "/api/models/{model...}/revision/{rev}",
			Examples: []string{"api/models/Qwen/Qwen2.5-0.5B-Instruct/revision/main", "api/models/gpt2/revision/refs%2Fpr%2F1"},
			Action:   formats.ActionRead, Kind: formats.Metadata, PackageParam: paramModel, Handler: f.modelInfo, Match: matchModel(opRevision),
		},
		{
			Name: RouteTree, Method: http.MethodGet, Template: "/api/models/{model...}/tree/{rev}[/{path...}]",
			Examples: []string{"api/models/Qwen/Qwen2.5-0.5B-Instruct/tree/main", "api/models/gpt2/tree/main/onnx"},
			Action:   formats.ActionRead, Kind: formats.Metadata, PackageParam: paramModel, Handler: f.tree, Match: matchModel(opTree),
		},
		{
			Name: RoutePathsInfo, Method: http.MethodPost, Template: "/api/models/{model...}/paths-info/{rev}",
			Examples: []string{"api/models/Qwen/Qwen2.5-0.5B-Instruct/paths-info/main", "api/models/gpt2/paths-info/main"},
			Action:   formats.ActionRead, Kind: formats.Metadata, PackageParam: paramModel, Handler: f.pathsInfo, Match: matchModel(opPathsInfo),
		},
		{
			Name: RouteRefs, Method: http.MethodGet, Template: "/api/models/{model...}/refs",
			Examples: []string{"api/models/Qwen/Qwen2.5-0.5B-Instruct/refs", "api/models/gpt2/refs"},
			Action:   formats.ActionRead, Kind: formats.Metadata, PackageParam: paramModel, Handler: f.refs, Match: matchModel(opRefs),
		},
		{
			Name: RouteFile, Method: http.MethodGet, Template: "/{model...}/resolve/{rev}/{path...}",
			Examples: []string{"Qwen/Qwen2.5-0.5B-Instruct/resolve/7ae557604adf67be50417f59c2c2f167def9a775/config.json", "gpt2/resolve/607a30d783dfa663caf39e06633721c8d4cfcd7e/onnx/model.onnx"},
			Action:   formats.ActionRead, Kind: formats.Download, PackageParam: paramModel, Handler: f.file, Match: matchFile,
		},
		{
			Name: RouteWhoami, Method: http.MethodGet, Template: "/" + whoamiPath, Examples: []string{whoamiPath},
			Action: formats.ActionRead, Kind: formats.Computed, Handler: f.whoami,
		},
	}
	routes = append(routes, f.l3Routes()...)
	routes = append(routes, f.datasetRoutes(routes)...)
	f.forVirtual(routes)
	for i := range routes {
		routes[i].HubTokenSpelling = true
	}
	return routes
}

// A dataset's twin of a route (R-HF-042, Q-HF-140) is the model route with a name and examples of its own, its path the model's with
// the type's prefix before the ID as huggingface_hub writes it (api/datasets/{id}/…, datasets/{id}/resolve/…, datasets/{id}.git/…, and
// Quader's own Xet paths api/xet/…/datasets/{id}/…), and its package datasets/{id}. Its grammar is the model route's on the path with
// the prefix taken out, so a dataset's path reads as the model's does, and since no model ID begins with a reserved segment (datasets,
// api) no path reads as both. Its handler is the model route's, which reads the type from the package name; a write answers 501 until a
// local repository takes datasets, and a Xet read 404 EntryNotFound until a dataset's Xet reads are built (Q-HF-88).
//
//	model                                     dataset
//	api/models/{id}/revision/{rev}       ─▶  api/datasets/{id}/revision/{rev}
//	{id}/resolve/{rev}/{path}            ─▶  datasets/{id}/resolve/{rev}/{path}
//	{org}/{name}.git/info/lfs/…          ─▶  datasets/{org}/{name}.git/info/lfs/…
//	api/xet/read/{id}/{commit}/…         ─▶  api/xet/read/datasets/{id}/{commit}/…

// How a dataset's twin answers.
const (
	// twinServes runs the model route's handler.
	twinServes = iota
	// twinNotBuilt answers a write 501 once the caller holds its action, create_pr 400 first (notBuilt).
	twinNotBuilt
	// twinNotServed answers a Xet read 404 EntryNotFound, on which huggingface_hub downloads by plain HTTP (notServed).
	twinNotServed
)

// datasetTwin is the name and the examples of a dataset's twin of a model route, and how it answers.
type datasetTwin struct {
	name     string
	examples []string
	answers  int
}

// datasetTwins are the twins of the model routes that name a package, by the model route's name; a function, because a package-level
// map is shared state (R-ARCH-032).
func datasetTwins() map[string]datasetTwin {
	return map[string]datasetTwin{
		RouteModel:     {RouteDataset, []string{"api/datasets/stanfordnlp/imdb", "api/datasets/imdb"}, twinServes},
		RouteRevision:  {RouteDatasetRevision, []string{"api/datasets/stanfordnlp/imdb/revision/main", "api/datasets/stanfordnlp/imdb/revision/refs%2Fconvert%2Fparquet"}, twinServes},
		RouteTree:      {RouteDatasetTree, []string{"api/datasets/stanfordnlp/imdb/tree/main", "api/datasets/imdb/tree/main/plain_text"}, twinServes},
		RoutePathsInfo: {RouteDatasetPathsInfo, []string{"api/datasets/stanfordnlp/imdb/paths-info/main", "api/datasets/imdb/paths-info/main"}, twinServes},
		RouteRefs:      {RouteDatasetRefs, []string{"api/datasets/stanfordnlp/imdb/refs", "api/datasets/imdb/refs"}, twinServes},
		RouteFile: {RouteDatasetFile, []string{
			"datasets/stanfordnlp/imdb/resolve/" + refExampleCommit + "/plain_text/train-00000-of-00001.parquet",
			"datasets/imdb/resolve/" + refExampleCommit + "/plain_text/test-00000-of-00001.parquet",
		}, twinServes},
		RoutePreupload:     {RouteDatasetPreupload, []string{"api/datasets/acme/tickets/preupload/main"}, twinNotBuilt},
		RouteCommit:        {RouteDatasetCommit, []string{"api/datasets/acme/tickets/commit/main"}, twinNotBuilt},
		RouteBranchCreate:  {RouteDatasetBranchCreate, []string{"api/datasets/acme/tickets/branch/dev"}, twinNotBuilt},
		RouteBranchDelete:  {RouteDatasetBranchDelete, []string{"api/datasets/acme/tickets/branch/dev"}, twinNotBuilt},
		RouteTagCreate:     {RouteDatasetTagCreate, []string{"api/datasets/acme/tickets/tag/main"}, twinNotBuilt},
		RouteTagDelete:     {RouteDatasetTagDelete, []string{"api/datasets/acme/tickets/tag/v1.0"}, twinNotBuilt},
		RouteLFSBatch:      {RouteDatasetLFSBatch, []string{"datasets/acme/tickets.git/info/lfs/objects/batch"}, twinNotBuilt},
		RouteLFSObject:     {RouteDatasetLFSObject, []string{"datasets/acme/tickets.git/info/lfs/objects/" + exampleSHA256 + "/2048", "datasets/acme/tickets.git/info/lfs/objects/" + exampleSHA256 + "/10485760/2"}, twinNotBuilt},
		RouteLFSComplete:   {RouteDatasetLFSComplete, []string{"datasets/acme/tickets.git/info/lfs/objects/" + exampleSHA256 + "/10485760"}, twinNotBuilt},
		RouteLFSVerify:     {RouteDatasetLFSVerify, []string{"datasets/acme/tickets.git/info/lfs/objects/" + exampleSHA256 + "/2048/verify"}, twinNotBuilt},
		RouteXetWriteToken: {RouteDatasetXetWriteToken, []string{"api/datasets/acme/tickets/xet-write-token/main"}, twinNotBuilt},
		RouteXetWriteGet:   {RouteDatasetXetWriteGet, []string{"api/xet/write/datasets/acme/tickets/" + exampleSession + "/v1/chunks/default/" + exampleSHA256}, twinNotBuilt},
		RouteXetWritePost:  {RouteDatasetXetWritePost, []string{"api/xet/write/datasets/acme/tickets/" + exampleSession + "/v1/xorbs/default/" + exampleSHA256}, twinNotBuilt},
		RouteXetReadToken:  {RouteDatasetXetReadToken, []string{"api/datasets/acme/tickets/xet-read-token/main"}, twinNotServed},
		RouteXetRecon:      {RouteDatasetXetRecon, []string{"api/xet/read/datasets/acme/tickets/" + refExampleCommit + "/v1/reconstructions/" + exampleSHA256}, twinNotServed},
		RouteXetReconV2:    {RouteDatasetXetReconV2, []string{"api/xet/read/datasets/acme/tickets/" + refExampleCommit + "/v2/reconstructions/" + exampleSHA256}, twinNotServed},
		RouteXetXorb:       {RouteDatasetXetXorb, []string{"api/xet/read/datasets/acme/tickets/" + refExampleCommit + "/xorbs/" + exampleSHA256 + "/0"}, twinNotServed},
		RouteModelPage:     {RouteDatasetPage, []string{"datasets/acme/tickets"}, twinServes},
		RouteCommitPage:    {RouteDatasetCommitPage, []string{"datasets/acme/tickets/commit/" + refExampleCommit}, twinServes},
	}
}

// twinLeads are the leads of a model route's path and of its dataset twin's, the most specific first: the Hub's API, Quader's Xet
// paths, and every other path, which begins with the ID.
var twinLeads = [...]struct{ model, dataset string }{
	{apiModels + "/", apiDatasets + "/"},
	{xetWritePath + "/", xetWritePath + "/" + datasetPrefix},
	{xetReadPath + "/", xetReadPath + "/" + datasetPrefix},
	{"", datasetPrefix},
}

// datasetRoutes are the dataset twins of the routes that name a package (R-HF-042). A route of a package without a twin is a fault of
// datasetTwins, which TestR_HF_042_EveryModelRouteHasADatasetTwin holds to every route.
func (f Format) datasetRoutes(models []formats.Route) []formats.Route {
	var out []formats.Route
	twins := datasetTwins()
	for _, r := range models {
		tw, ok := twins[r.Name]
		if !ok || r.PackageParam == "" || r.Match == nil {
			continue
		}
		lead := twinLeads[len(twinLeads)-1]
		for _, l := range twinLeads {
			if strings.HasPrefix(r.Template, "/"+l.model) {
				lead = l
				break
			}
		}
		d := r
		d.Name, d.Examples = tw.name, tw.examples
		d.Classes = slices.Clone(r.Classes)
		d.Template = "/" + lead.dataset + strings.Replace(strings.TrimPrefix(r.Template, "/"+lead.model), "{model...}", "{dataset...}", 1)
		d.Match = datasetMatch(lead.model, lead.dataset, r.Match)
		switch tw.answers {
		case twinNotBuilt:
			d.Handler = f.notBuilt
		case twinNotServed:
			d.Handler = f.notServed
		}
		out = append(out, d)
	}
	return out
}

// datasetMatch takes a dataset's path: the dataset's lead taken out and the model's put in, the model route's grammar decides, and the
// package is the dataset's.
func datasetMatch(modelLead, datasetLead string, model func(string) (formats.Params, bool)) func(string) (formats.Params, bool) {
	return func(escaped string) (formats.Params, bool) {
		rest, ok := strings.CutPrefix(escaped, datasetLead)
		if !ok {
			return nil, false
		}
		p, ok := model(modelLead + rest)
		if !ok {
			return nil, false
		}
		p[paramModel] = typeDataset.pkg(p[paramModel])
		return p, true
	}
}

// notBuilt answers a dataset's write before a local repository takes datasets (Q-HF-88): 400 for a pull request, which is not offered
// (Q-HF-81), else 501 once the caller holds the route's action on the dataset.
func (f Format) notBuilt(ctx context.Context, rq *formats.Request, _ http.ResponseWriter) error {
	if err := refusePullRequest(rq); err != nil {
		return err
	}
	id := rq.Params.Get(paramModel)
	if err := rq.Host.Authorize(ctx, rq, formats.Target{Package: id, Path: InfoPath(id), Actions: []formats.Action{rq.Route.Action}}); err != nil {
		return err
	}
	return errs.E(errs.NotImplemented, errs.CodeNotImplemented, "Quader does not take uploads of Hugging Face datasets yet.")
}

// notServed answers a dataset's Xet read before it is built as a path the Hub does not have (Q-HF-88): huggingface_hub then downloads
// the file by plain HTTP. No file of a dataset names a Xet signal meanwhile (writeXetSignals).
func (f Format) notServed(context.Context, *formats.Request, http.ResponseWriter) error {
	return errs.NotFoundBecause("the format serves no Xet read of a dataset yet", errs.WithHeader(headerErrorCode, codeEntryNotFound))
}

// Match resolves a request to one of the routes.
func (f Format) Match(method, escapedPath string) (*formats.Route, formats.Params, error) {
	return formats.MatchRoutes(f.Routes(), method, escapedPath)
}

// matchModel takes api/models/<id>[/<op>/<rest>] for one word of the routes ("" for the model info). The model ID's segments are
// plain words; a revision is one escaped segment, so that an encoded "/" stays inside it (refs%2Fpr%2F1); the tree's path follows it. A
// dataset's twin takes api/datasets/ in its place (datasetRoutes).
func matchModel(op string) func(string) (formats.Params, bool) {
	return func(escaped string) (formats.Params, bool) {
		rest, ok := strings.CutPrefix(escaped, apiModels+"/")
		if !ok {
			return nil, false
		}
		id, gotOp, tail, ok := splitID(rest)
		if !ok || gotOp != op {
			return nil, false
		}
		p := formats.Params{paramModel: id}
		switch op {
		case "", opRefs:
			return p, tail == ""
		case opRevision, opPathsInfo, opPreupload, opCommit, opBranch, opTag, opXetWriteToken, opXetReadToken:
			rev, ok := unescapeRevision(tail)
			p[paramRev] = rev
			return p, ok
		case opTree:
			revSeg, sub, _ := strings.Cut(tail, "/")
			rev, ok := unescapeRevision(revSeg)
			if !ok {
				return nil, false
			}
			p[paramRev] = rev
			if sub != "" {
				path, err := url.PathUnescape(sub)
				if err != nil || !ValidFilePath(path) {
					return nil, false
				}
				p[paramFile] = path
			}
			return p, true
		}
		return nil, false
	}
}

// matchFile takes <id>/resolve/<rev>/<path>: a one-segment ID when its second segment is "resolve".
func matchFile(escaped string) (formats.Params, bool) {
	seg := strings.SplitN(escaped, "/", 3)
	if len(seg) < 3 {
		return nil, false
	}
	id, rest := seg[0], seg[2]
	if seg[1] != opResolve {
		more := strings.SplitN(seg[2], "/", 2)
		if more[0] != opResolve || len(more) != 2 {
			return nil, false
		}
		id, rest = seg[0]+"/"+seg[1], more[1]
	}
	revSeg, file, ok := strings.Cut(rest, "/")
	if !ok || !ValidID(id) {
		return nil, false
	}
	rev, ok := unescapeRevision(revSeg)
	if !ok {
		return nil, false
	}
	path, err := url.PathUnescape(file)
	if err != nil || !ValidFilePath(path) {
		return nil, false
	}
	return formats.Params{paramModel: id, paramRev: rev, paramFile: path}, true
}

// unescapeRevision reads one escaped segment as a revision.
func unescapeRevision(seg string) (string, bool) {
	if seg == "" || strings.Contains(seg, "/") {
		return "", false
	}
	rev, err := url.PathUnescape(seg)
	if err != nil || !ValidRevision(rev) {
		return "", false
	}
	return rev, true
}

// Classify says what a path is (R-HF-002, R-HF-041, R-REPO-003): a file of a commit is content of its package (a model, a dataset) and
// commit; the stored documents are metadata of their package, a commit's info and listing of that commit too; a request path of a route
// is what its route serves, of its package (and of its commit where the revision is one); the root and a folder are computed listings;
// every other path is metadata of no package, which costs a refetch and never freezes a list.
func (f Format) Classify(p formats.Path) formats.PathInfo {
	if p.Path == "" || p.Path == whoamiPath {
		return formats.PathInfo{Kind: formats.PathComputed}
	}
	if s, ok := parseStored(p.Path); ok && !p.Folder {
		switch s.kind {
		case kindFile:
			return formats.PathInfo{Kind: formats.Content, Package: s.id, Version: s.commit}
		default:
			return formats.PathInfo{Kind: formats.PathMetadata, Package: s.id, Version: s.commit}
		}
	}
	if p.Folder {
		return formats.PathInfo{Kind: formats.PathComputed, Package: folderPackage(p.Path)}
	}
	escaped := escapePath(p.Path)
	if r, params, err := f.Match(http.MethodGet, escaped); err == nil {
		commit, _ := CommitOf(params.Get(paramRev))
		if !IsCommit(commit) {
			commit = ""
		}
		kind := formats.PathMetadata
		if r.Kind == formats.Download {
			kind = formats.Content
		}
		return formats.PathInfo{Kind: kind, Package: params.Get(paramModel), Version: commit}
	}
	if _, params, err := f.Match(http.MethodPost, escaped); err == nil {
		return formats.PathInfo{Kind: formats.PathMetadata, Package: params.Get(paramModel)}
	}
	return formats.PathInfo{Kind: formats.PathMetadata}
}

// folderPackage is the package a folder below models/ or datasets/ belongs to: models/{id}/, datasets/{id}/ and every folder below
// them; "" for another folder.
func folderPackage(p string) string {
	p = strings.TrimSuffix(p, "/")
	for _, t := range repoTypes {
		if rest, ok := strings.CutPrefix(p, t.fileDir()+"/"); ok {
			if id := folderID(rest); id != "" {
				return t.pkg(id)
			}
			return ""
		}
	}
	return ""
}

// folderID is the ID of a folder's path below models/ or datasets/.
func folderID(rest string) string {
	seg := strings.Split(rest, "/")
	switch {
	case len(seg) >= 2 && IsCommit(seg[1]) && ValidID(seg[0]):
		return seg[0]
	case len(seg) >= 2 && ValidID(seg[0]+"/"+seg[1]):
		return seg[0] + "/" + seg[1]
	case len(seg) == 1 && ValidID(seg[0]):
		return seg[0]
	}
	return ""
}

// escapePath escapes each segment of a decoded path for the route matchers.
func escapePath(p string) string {
	seg := strings.Split(p, "/")
	for i, s := range seg {
		seg[i] = url.PathEscape(s)
	}
	return strings.Join(seg, "/")
}

// PackageDocumentPath is the info of the default branch of a model or a dataset (R-HF-001, R-HF-041): the document a client reads first.
func (Format) PackageDocumentPath(name string) (formats.Path, bool) {
	if !ValidPackage(name) {
		return formats.Path{}, false
	}
	return formats.Path{Path: InfoPath(name)}, true
}

// Signatures declares that the format has none: neither client checks a signature, and the Hub publishes none (R-HF-001, R-SIG-002).
func (Format) Signatures() formats.SignatureAdapter {
	return formats.NoSignatures(
		"The Hugging Face Hub publishes no signatures of models, and neither huggingface_hub nor llama.cpp checks one.",
		"A remote of models holds the Hub's files as the Hub's commits address them; Quader attests none of them.",
	)
}
