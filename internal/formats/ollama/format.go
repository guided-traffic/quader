// Package ollama is the format of Ollama's model registries (formats/ollama.md R-OLL-001 to R-OLL-021): the registry API below
// /v2/ that `ollama pull` and `ollama push` speak, its names of a namespace and a model compared without case, the manifests of a model
// and of a model list with Ollama's own layer types, and the uploads of its two push paths. It is a format of its own on the platform's
// registry services (Q-OLL-1, ADR-380): the upload sessions, the item store, the authorization and the dispatcher are the core's, and the
// reader of its manifests is its own (manifest.go), so that it imports no code of the OCI format.
//
//	ollama push ─▶ POST <name>/blobs/uploads/[?digest=|?mount=]  ─▶ a session (202), a held blob or a mount (201)
//	               PATCH <session> (Content-Range: a-b) …         ─▶ the parts, in the order of the session
//	               PUT <session>?digest=                          ─▶ the blob <name>/_blobs/<digest>
//	               PUT <name>/manifests/<tag>                     ─▶ the manifest, the tag, the version and the rows
//	ollama pull ─▶ GET <name>/manifests/<tag>, HEAD/GET <name>/blobs/<digest>
//
// A client reaches a repository through a host bound to it (Q-OLL-2, BoundRegistry): /v2/ there, with the token handshake Ollama signs
// with its key (R-OLL-006) and a blob's Location that authorizes the parts Ollama reads without a credential (R-OLL-007). The path
// /api/ollama/<project>/<key>/v2/ serves the same routes to tools and tests. The local class is this package's handlers, the remote class
// remote.go's adapter and the virtual class virtual.go's walk over its members (R-OLL-015).
package ollama

import (
	"context"
	"net/http"
	"reflect"
	"strings"
	"sync/atomic"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// ID is the format name.
const ID formats.ID = "ollama"

// Layout is the name of the format's one layout (R-OLL-005).
const Layout = "ollama"

// ClientOllama is the format's one client: the Ollama server, which `ollama pull`, `ollama push` and every program that asks it to
// pull drive.
const ClientOllama = "ollama"

// Format implements formats.Format for Ollama.
type Format struct {
	formats.Base
	routes []formats.Route
	// port is the data port the composition root bound (Bind), read by the upstream catalogue, whose calls are handed no Host.
	port atomic.Pointer[portBox]
}

var _ formats.Format = (*Format)(nil)

// New creates the format.
func New() *Format {
	f := &Format{}
	f.routes = f.buildRoutes()
	return f
}

// DefaultMaxArtifactBytes is the artifact limit of a new remote (R-OLL-001, Q-OLL-11): 150 GiB, the default bound of an upload session,
// so a model's layer that one Quader takes, another's remote of it fetches.
const DefaultMaxArtifactBytes int64 = 150 << 30

// The probes of the presets (Q-REPO-629): the manifest of a small model's tag latest, the first request of an Ollama pull. Neither
// registry answers the format's v2/ [V-live 2026-12-17]: registry.ollama.ai with 404, Hugging Face with 401 and no challenge; both
// answer these with 200 and the manifest, 707 bytes.
const (
	ollamaProbePath      = "v2/library/all-minilm/manifests/latest"
	huggingFaceProbePath = "v2/bartowski/SmolLM2-135M-Instruct-GGUF/manifests/latest"
)

// upstreamPresets are the format's two public registries (R-OLL-001, R-REPO-062), registry.ollama.ai the default. Neither has an extra
// host: a token realm is followed only on the upstream's own host (R-OLL-011), and R2 and the Hub's CDN, to which a blob is redirected,
// receive no credential (R-REPO-039). ollama.com is the Ollama preset's catalogue host: a person's lookup reads a model's tags page
// there (Q-OLL-65, Q-OLL-75), without a credential; a run, a push and a client's pull never reach it.
func upstreamPresets() []catalog.UpstreamPreset {
	return []catalog.UpstreamPreset{
		{
			ID: "ollama", DisplayName: "Ollama", URL: "https://registry.ollama.ai/", Default: true, ProbePath: ollamaProbePath,
			CatalogueHosts: []catalog.PresetHost{{Pattern: libraryHost}}, Terms: ollamaTerms(),
		},
		{ID: "huggingface-gguf", DisplayName: "Hugging Face GGUF", URL: "https://huggingface.co/", ProbePath: huggingFaceProbePath},
	}
}

// ollamaTerms are Ollama's terms of service (Q-OLL-65, the owner's decision of 2026-12-20): the page that lists a model's tags is
// read when a person looks the model up, and section 4 does not allow automated access to Ollama's services without permission. The
// version is the month the terms name ("Last updated: August 2026" [V-live 2026-12-20]), on its first day.
func ollamaTerms() *catalog.PresetTerms {
	return &catalog.PresetTerms{URL: "https://ollama.com/terms", Note: catalog.TermsNoteOllama, Version: "2026-08-01"}
}

// Descriptor returns the catalog entry of R-OLL-001 with the classes local, remote and virtual.
func (f *Format) Descriptor() formats.Descriptor {
	metadataTTL, notFoundTTL, maxArtifact := 300, 300, DefaultMaxArtifactBytes
	return formats.Descriptor{
		Facts: catalog.Facts{
			ID:               ID,
			DisplayName:      "Ollama",
			Classes:          []formats.Class{formats.Local, formats.Remote, formats.Virtual},
			Layout:           Layout,
			ProtocolBasePath: "/api/ollama/{project}/{key}/",
			UpstreamPresets:  upstreamPresets(),
			// The upstream test of another registry requests /v2/, the base of the protocol; a preset's asks a model's manifest
			// (Q-REPO-629). A key is first used at a model that needs it (R-REPO-024).
			ProbePath:                 "v2/",
			DefaultMetadataTTLSeconds: &metadataTTL,
			DefaultNotFoundTTLSeconds: &notFoundTTL,
			DefaultMaxArtifactBytes:   &maxArtifact,
			// A manifest by digest and a blob are named by their SHA-256, which every fill is verified against (R-OLL-013).
			ChecksumAlwaysVerified: true,
			PatternSubject:         formats.SubjectName,
			PackageNames:           true,
			// A name is "<namespace>/<model>": the namespace has a page of its own (R-UI-220), as `library` or an organization does.
			Namespaces:    &catalog.NamespaceRule{Kind: catalog.NamespaceNamespace, Separator: "/"},
			PinsAndClaims: true,
			// Names and tags are stored folded and digests are lower-case hex: every canonical path is lower case (R-OLL-002).
			LowerCasePaths: true,
			// Writes pass the ownership check with the name as the package (R-OLL-009).
			OwnershipDefault: catalog.OwnershipEnforce,
			// An Ollama client calls /v2/<namespace>/<model>/… on the host of the model's name: a host bound to the repository serves the
			// routes below v2/ there, and the token service there grants the names of the bound repository (R-OLL-001, R-EP-022).
			BoundRegistry: true,
			// Ollama prints the registry's error list as it came (R-OLL-003); a Bastion answers in the same shape.
			Bastion: catalog.BastionFacts{ErrorShape: catalog.ShapeDistribution, ReplayHeaders: []string{"Docker-Content-Digest"}},
			// A blob is answered from the remote engine's answer, so the remote can pass it through; a tag's manifest stays stored as
			// metadata (R-REPO-044, Q-REPO-595).
			PassThrough: true,
		},
		ContractVersion: formats.ContractVersion,
		CopyRenames:     true,
		Names:           names{},
		Clients:         []formats.Client{{ID: ClientOllama, DisplayName: "Ollama"}},
		PropertyPrefix:  "ollama.",
		// A pull fetches a tag's manifest by its tag (R-API-079); its blobs are no fetch of the version.
		VersionFetch:     formats.FetchDocument,
		MaxDocumentBytes: MaxManifestBytes,
		// A manifest is read within 4 MiB, 32 levels of nesting and 100,000 JSON values (R-OLL-004).
		Limits:   untrusted.Limits{JSONDepth: maxDepth, JSONMembers: maxValues},
		DataPort: reflect.TypeFor[Store](),
		// The tag or the manifest a push, a copy or a move was about is journaled; its layers are found from it (linker.go, Q-OLL-77).
		StoredJournal: true,
		// The manifest of a tag, by GET or HEAD, names one version (R-REPO-065, R-OLL-016); probe.go.
		Probes: probes(),
		// The upstream catalogue: the lookup by exact name, no search and no levels (R-OLL-016); catalogue.go.
		Catalogue:              formats.CatalogueDeclaration{Lookup: true, NoSearch: noSearch, NoLevels: noLevels},
		VersionCanon:           versionCanon{},
		DownloadUnit:           formats.DownloadUnitImage, // a tag with its manifest, its config and its layers (R-OPS-049)
		VerifyAnnouncedDigests: true,
	}
}

// Routes returns the endpoint map of R-OLL-003.
func (f *Format) Routes() []formats.Route { return f.routes }

// Match resolves a method and the escaped repository-relative path to one route.
func (f *Format) Match(method, escapedPath string) (*formats.Route, formats.Params, error) {
	return formats.MatchRoutes(f.routes, method, escapedPath)
}

// Signatures declares that the format has none (R-SIG-002): Ollama checks no signature of a model, and a manifest names its blobs by
// digest.
func (f *Format) Signatures() formats.SignatureAdapter {
	return formats.NoSignatures(
		"Ollama has no signature of a model and checks none; a manifest names its config and layers by their SHA-256.",
		"A model is the pusher's or the upstream's content as its manifest names it; Quader attests none of it.",
	)
}

// The route parameters.
const (
	paramName      = "name"
	paramReference = "reference"
	paramDigest    = "digest"
	paramSession   = "session"
)

// The words of the protocol path after a name (R-OLL-003).
const (
	wordManifests = "manifests"
	wordBlobs     = "blobs"
	wordUploads   = "uploads"
)

// The names of the routes: "ollama.<resource>.<operation>".
const (
	routeManifestGetTag = "ollama.manifest.get.tag"
	routeManifestGetDgs = "ollama.manifest.get.digest"
	routeManifestPut    = "ollama.manifest.put"
	routeBlobGet        = "ollama.blob.get"
	routeUploadStart    = "ollama.upload.start"
	routeUploadPatch    = "ollama.upload.patch"
	routeUploadPut      = "ollama.upload.put"
)

// apiRoot is the segment every route lies below: the registry API's root is fixed at /v2/ (R-OLL-001), by path below the protocol base
// path and on a bound host from the host's root.
const apiRoot = "v2"

// segments splits an escaped repository-relative path, as received, below v2/: a name is exactly two segments, so a path is
// "v2/<ns>/<model>/<word>" and one or two more, and segs starts at the namespace. Nothing is decoded: a '%' is no character of a
// name, a tag, a digest or a session, so a path that holds one matches no route. A trailing slash is reported apart (the upload start is "<name>/blobs/uploads/").
func segments(escaped string) (segs []string, trailing bool) {
	p, ok := strings.CutPrefix(strings.TrimPrefix(escaped, "/"), apiRoot+"/")
	if !ok {
		return nil, false
	}
	p, trailing = strings.CutSuffix(p, "/")
	if p == "" {
		return nil, false
	}
	segs = strings.Split(p, "/")
	for _, s := range segs {
		if s == "" || strings.Contains(s, "%") {
			return nil, false
		}
	}
	return segs, trailing
}

// matchLast matches "<ns>/<model>/<word>/<last>" and names the last segment param.
func matchLast(word, param string) func(string) (formats.Params, bool) {
	return func(escaped string) (formats.Params, bool) {
		segs, trailing := segments(escaped)
		if len(segs) != 4 || trailing || segs[2] != word {
			return nil, false
		}
		return formats.Params{paramName: segs[0] + "/" + segs[1], param: segs[3]}, true
	}
}

// matchManifestBy splits the pull of a manifest by its reference: a tag holds no ':', a digest always does, so the split is by syntax.
// The two have different path kinds: a tag is metadata, a manifest by digest immutable content (R-OLL-005).
func matchManifestBy(digest bool) func(string) (formats.Params, bool) {
	return func(escaped string) (formats.Params, bool) {
		p, ok := matchLast(wordManifests, paramReference)(escaped)
		if !ok || strings.Contains(p[paramReference], ":") != digest {
			return nil, false
		}
		return p, true
	}
}

// matchUploadStart matches "<ns>/<model>/blobs/uploads/", with the trailing slash Ollama sends.
func matchUploadStart(escaped string) (formats.Params, bool) {
	segs, trailing := segments(escaped)
	if len(segs) != 4 || !trailing || segs[2] != wordBlobs || segs[3] != wordUploads {
		return nil, false
	}
	return formats.Params{paramName: segs[0] + "/" + segs[1]}, true
}

// matchUploadSession matches "<ns>/<model>/blobs/uploads/<session>".
func matchUploadSession(escaped string) (formats.Params, bool) {
	segs, trailing := segments(escaped)
	if len(segs) != 5 || trailing || segs[2] != wordBlobs || segs[3] != wordUploads {
		return nil, false
	}
	return formats.Params{paramName: segs[0] + "/" + segs[1], paramSession: segs[4]}, true
}

// buildRoutes is the endpoint map of R-OLL-003. There is no tags list, no catalog, no referrers and no DELETE: Ollama sends none, and
// every other path answers 404 NAME_UNKNOWN from the dispatcher. A HEAD reaches the GET route of its path. The writes serve the classes
// local and virtual, so that a remote answers 405 and a write addressed to a virtual repository reaches the handler with the virtual
// repository as the addressed one, which resolves the deploy target itself (writeRequest, R-OLL-015); the reads serve every class.
func (f *Format) buildRoutes() []formats.Route {
	const (
		read    = formats.ActionRead
		deploy  = formats.ActionDeploy
		dgst    = "sha256:0000000000000000000000000000000000000000000000000000000000000000"
		session = "0e4b8d38-39a4-4d3e-9c1e-5a0d0f6c2a11"
	)
	route := func(name, method, tmpl string, kind formats.RouteKind, action formats.Action,
		match func(string) (formats.Params, bool), examples []string, h formats.HandlerFunc,
	) formats.Route {
		r := formats.Route{
			Name: name, Method: method, Template: tmpl, Examples: examples, Action: action, Kind: kind,
			Match: match, Handler: named(h), PackageParam: paramName,
		}
		if action != read {
			r.Classes = []formats.Class{formats.Local, formats.Virtual}
		}
		return r
	}
	blobGet := route(routeBlobGet, http.MethodGet, "/v2/{namespace}/{model}/blobs/{digest}", formats.Download, read,
		matchLast(wordBlobs, paramDigest), []string{"v2/library/llama3.2/blobs/" + dgst}, f.handleBlobGet)
	// Ollama reads a blob's parts from the Location of its GET without a credential, reusing that one URL for hours (R-OLL-007): the
	// URL carries a grant, also for a registry token's request, that lives a day (R-EP-023, Q-OLL-6).
	blobGet.DownloadGrant, blobGet.RegistryTokenGrant, blobGet.DownloadGrantTTL = true, true, formats.MaxDownloadGrantTTL
	return []formats.Route{
		route(routeManifestGetTag, http.MethodGet, "/v2/{namespace}/{model}/manifests/{tag}", formats.Metadata, read,
			matchManifestBy(false), []string{"v2/library/llama3.2/manifests/3b", "v2/team/model/manifests/latest"}, f.handleManifestGet),
		route(routeManifestGetDgs, http.MethodGet, "/v2/{namespace}/{model}/manifests/{digest}", formats.Download, read,
			matchManifestBy(true), []string{"v2/library/llama3.2/manifests/" + dgst}, f.handleManifestGet),
		route(routeManifestPut, http.MethodPut, "/v2/{namespace}/{model}/manifests/{reference}", formats.Upload, deploy,
			matchLast(wordManifests, paramReference), []string{"v2/team/model/manifests/1b", "v2/team/model/manifests/" + dgst}, f.handleManifestPut),
		blobGet,
		uploadStep(route(routeUploadStart, http.MethodPost, "/v2/{namespace}/{model}/blobs/uploads/", formats.Upload, deploy,
			matchUploadStart, []string{"v2/team/model/blobs/uploads/"}, f.handleUploadStart)),
		uploadStep(route(routeUploadPatch, http.MethodPatch, "/v2/{namespace}/{model}/blobs/uploads/{session}", formats.Upload, deploy,
			matchUploadSession, []string{"v2/team/model/blobs/uploads/" + session}, f.handleUploadPatch)),
		uploadStep(route(routeUploadPut, http.MethodPut, "/v2/{namespace}/{model}/blobs/uploads/{session}", formats.Upload, deploy,
			matchUploadSession, []string{"v2/team/model/blobs/uploads/" + session}, f.handleUploadPut)),
	}
}

// uploadStep marks a route whose request publishes nothing by itself ([formats.Route.UploadStep], usage-and-limits.md R-LIM-005).
func uploadStep(r formats.Route) formats.Route {
	r.UploadStep = true
	return r
}

// named folds the name of the path before the handler runs (R-OLL-002, Q-OLL-3): the handlers decide and store on the name in lower
// case, and keep the spelling of the request as the parameter "spelling" (a remote asks its upstream as the client wrote it). A name
// outside the grammar names no model: 404 NAME_UNKNOWN.
func named(h formats.HandlerFunc) formats.HandlerFunc {
	return func(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
		spelled := rq.Params.Get(paramName)
		name, ok := FoldName(spelled)
		if !ok {
			return errNameUnknown()
		}
		rq.Params[paramName], rq.Params["spelling"] = name, spelled
		return h(ctx, rq, w)
	}
}
