package oci

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/oci/manifest"
	"github.com/guided-traffic/quader/internal/formats/oci/rows"
	"github.com/guided-traffic/quader/internal/qname"
)

const digestZero = "sha256:0000000000000000000000000000000000000000000000000000000000000000"

// The image the fixtures seed: a config, a layer and the manifest over them.
var (
	seedConfig   = []byte("{}")
	seedLayer    = []byte("layer one")
	seedManifest = imageManifestBytes(sha(seedConfig), sha(seedLayer))
	// deliveredLayer and deliveredManifest are the image of the tag 2.0.0 of the Delivery fixture's upstream.
	deliveredLayer    = []byte("old layer")
	deliveredManifest = imageManifestBytes(sha(seedConfig), sha(deliveredLayer))
	seedDigest        = sha(seedManifest)
	// looseBlob is a blob no manifest references, which the content case of a blob's delete removes.
	looseBlob = []byte("a blob no manifest references")
	// finishedBlob is the last and only bytes of kitSession, which the content case of a session's finish commits.
	finishedBlob = []byte("the last bytes of a session")
	// kitSession is the upload session the content cases of a session's state, chunk, finish and cancel address.
	kitSession = uuid.MustParse("0e4b8d38-39a4-4d3e-9c1e-5a0d0f6c2a11")
)

// readmeSample is the body of the README of the Helm chart the fixtures seed, the fixture's wiki sample (R-OCI-042, R-AUTHZ-034): no
// answer of the registry holds it, the gzipped content layer included.
const readmeSample = "A chart of the registry's tests."

// The Helm chart the fixtures seed under "web": its config, its content layer with a Chart.yaml and a README, and the manifest over them
// as helm push writes it.
var (
	webConfig   = []byte(`{"apiVersion":"v2","name":"web","version":"1.0.0"}`)
	webLayer    = tgzOf("web", map[string]string{"Chart.yaml": "apiVersion: v2\nname: web\nversion: 1.0.0\n", "README.md": "# web\n\n" + readmeSample + "\n"})
	webManifest = signatureManifest("", descOf(manifest.MediaTypeHelmConfig, webConfig), nil, nil, descOf(manifest.MediaTypeHelmContent, webLayer))
)

// tgzOf is a chart's content layer: the files below the chart's directory, a gzipped tar of a few hundred bytes.
func tgzOf(dir string, files map[string]string) []byte {
	var b bytes.Buffer
	gw := gzip.NewWriter(&b)
	tw := tar.NewWriter(gw)
	for _, n := range slices.Sorted(maps.Keys(files)) {
		if err := tw.WriteHeader(&tar.Header{Name: dir + "/" + n, Mode: 0o644, Size: int64(len(files[n])), Typeflag: tar.TypeReg}); err != nil {
			panic(err)
		}
		_, _ = tw.Write([]byte(files[n]))
	}
	if err := tw.Close(); err != nil {
		panic(err)
	}
	if err := gw.Close(); err != nil {
		panic(err)
	}
	return b.Bytes()
}

// seedChart stores the blobs of the Helm chart under "web" and pushes its manifest as the tag "1.0.0" the way helm push does.
func seedChart(h *formattest.Host) error {
	bind(h)
	h.PutItem(BlobPath("web", sha(webConfig)), "application/octet-stream", webConfig)
	h.PutItem(BlobPath("web", sha(webLayer)), "application/octet-stream", webLayer)
	return pushManifest(h, "web/manifests/1.0.0", webManifest)
}

// sessions binds the host's upload-session port to the host and, when open is set, opens kitSession under the image name "app",
// so that a content case can address a session the seed started.
func sessions(open bool) func(h *formattest.Host) error {
	return func(h *formattest.Host) error {
		bind(h)
		up, ok := h.Uploads().(*memSessions)
		if !ok {
			return fmt.Errorf("the host's upload-session port is %T, not the fixture's", h.Uploads())
		}
		up.h = h
		if open {
			up.sessions[kitSession] = &memSession{binding: "app"}
		}
		return nil
	}
}

// bind gives the twin of the data port the Host it reads items and package rows through.
func bind(h *formattest.Host) *twin {
	tw := h.FormatData(ID).(*twin)
	tw.host = h
	return tw
}

// seed stores the blobs of the image under "app" and pushes its manifest as the tag "1" the way a client does.
func seed(h *formattest.Host) error {
	bind(h)
	h.PutItem(BlobPath("app", sha(seedConfig)), "application/octet-stream", seedConfig)
	h.PutItem(BlobPath("app", sha(seedLayer)), "application/octet-stream", seedLayer)
	return pushManifest(h, "app/manifests/1", seedManifest)
}

func pushManifest(h *formattest.Host, path string, body []byte) error {
	resp, err := h.Serve(context.Background(), http.MethodPut, path, bytes.NewReader(body), false, func(r *http.Request) {
		r.Header.Set("Content-Type", ctImage)
		r.ContentLength = int64(len(body))
	})
	if err != nil {
		return err
	}
	if resp.Code != http.StatusCreated {
		return fmt.Errorf("PUT %s: %d %s", path, resp.Code, resp.Body)
	}
	return nil
}

// conformance is the fixture of the kit: the checks that need a built protocol (the remote and virtual adapters, the setup snippets)
// are skipped or listed as not built, each with its reason, and the work package that builds the operation removes the entry (the kit
// refuses a skip the format contradicts).
func conformance() formattest.Fixture {
	const uploadNoRow = "an upload session and the blob it commits are no package row and no row of the format's tables: no document the revision keys changes"
	return formattest.Fixture{
		SmallData: "the data is a manifest of at most 4 MiB or the names of a tags list",
		Rejects:   []string{"app/manifests/%2e%2e", "../app/manifests/1", "app/manifests/1%00"},
		Paths: []formattest.PathCase{
			{Path: "app/_manifests/" + digestZero, Want: formats.PathInfo{Kind: formats.Content, Package: "app"}},
			{Path: "team/app/_blobs/" + digestZero, Want: formats.PathInfo{Kind: formats.Content, Package: "team/app"}},
			{Path: "team/app/_tags/1.0", Want: formats.PathInfo{Kind: formats.PathMetadata, Package: "team/app", Version: "1.0"}},
			{Path: "team/app/_taglist", Want: formats.PathInfo{Kind: formats.PathMetadata, Package: "team/app"}},
		},
		Host: func() formattest.HostOptions {
			return formattest.HostOptions{
				Data: newTwin(), Resolver: proceedResolver{},
				Uploads: &memSessions{sessions: map[uuid.UUID]*memSession{}, partSize: 5 << 20},
			}
		},
		// Check 36: the tag 1 of app, pushed again on another layer (Q-OCI-340).
		Again: &formattest.AgainFixture{First: seed, Second: func(h *formattest.Host) error {
			bind(h)
			layer := []byte("another layer")
			h.PutItem(BlobPath("app", sha(seedConfig)), "application/octet-stream", seedConfig)
			h.PutItem(BlobPath("app", sha(layer)), "application/octet-stream", layer)
			return pushManifest(h, "app/manifests/1", imageManifestBytes(sha(seedConfig), sha(layer)))
		}},
		Signatures: signatureCases(),
		GateCases:  gateCases(),
		Protocol:   protocol,
		Timeless:   "a manifest is a document of at most 4 MiB that is held in memory, read within bounds of its values",
		Inspect:    formattest.InspectJSON("team/app/_manifests/" + digestZero),
		Names:      []formattest.NameCase{{Spellings: []string{"library/nginx"}}, {Spellings: []string{"a__b/c-d"}}},
		// The image beside every content case's own, for check 21 (R-BAS-086): the same blobs and manifest under another name, which
		// no case reads.
		OtherPackage: &formattest.OtherPackage{Name: "other", Seed: func(h *formattest.Host) error {
			bind(h)
			h.PutItem(BlobPath("other", sha(seedConfig)), "application/octet-stream", seedConfig)
			h.PutItem(BlobPath("other", sha(seedLayer)), "application/octet-stream", seedLayer)
			return pushManifest(h, "other/manifests/1", seedManifest)
		}},
		// A Helm chart's README, read from its content layer, is wiki content (R-OCI-042, R-AUTHZ-034): the version's README and
		// hasReadme, never an answer of the registry.
		WikiSamples: []string{readmeSample},
		Content: []formattest.ContentCase{
			{Name: "manifest by tag", Path: "app/manifests/1", Seed: seed},
			{Name: "a Helm chart's manifest", Path: "web/manifests/1.0.0", Seed: seedChart},
			{Name: "a Helm chart's content layer", Path: "web/blobs/" + sha(webLayer), Seed: seedChart},
			{Name: "manifest by tag, HEAD", Method: http.MethodHead, Path: "app/manifests/1", Seed: seed},
			{Name: "manifest by digest", Path: "app/manifests/" + seedDigest, Seed: seed},
			{Name: "blob", Path: "app/blobs/" + sha(seedLayer), Seed: seed},
			{Name: "tags list", Path: "app/tags/list", Seed: func(h *formattest.Host) error {
				bind(h).putTag("app", "1", digestN(1))
				return nil
			}},
			// A tag pushed as a client pushes it, so the package rows hold it as a version. The twin's tags list is kept apart from
			// the push, so the seed names the tag there too.
			{Name: "tags list of a pushed tag", Path: "app/tags/list", Seed: func(h *formattest.Host) error {
				if err := seed(h); err != nil {
					return err
				}
				bind(h).putTag("app", "1", sha256.Sum256(seedManifest))
				return nil
			}},
			{Name: "tags list of an unknown name", Path: "nothing/tags/list", Status: http.StatusNotFound, Seed: func(h *formattest.Host) error { bind(h); return nil }},
			{Name: "referrers", Path: "app/referrers/" + digestZero, Seed: func(h *formattest.Host) error { bind(h); return nil }},
			// The upload session's routes and a blob's delete write no package row, so they are content cases: check 13 holds the
			// start's, the finish's and the delete's decision on a path of the image name and their stop at its refusal; the state, a
			// chunk and the cancel are decided by the route's action alone, before the handler, and the session is the host's
			// (R-OCI-011). The finish names its digest in the query.
			{Name: "an upload session's start", Method: http.MethodPost, Path: "app/blobs/uploads/", Status: http.StatusAccepted, Seed: sessions(false)},
			{Name: "an upload session's state", Path: "app/blobs/uploads/" + kitSession.String(), Status: http.StatusNoContent, Seed: sessions(true)},
			{
				Name: "an upload session's chunk", Method: http.MethodPatch, Path: "app/blobs/uploads/" + kitSession.String(),
				Body: []byte("chunk"), Status: http.StatusAccepted, Seed: sessions(true),
			},
			{Name: "an upload session's cancel", Method: http.MethodDelete, Path: "app/blobs/uploads/" + kitSession.String(), Status: http.StatusNoContent, Seed: sessions(true)},
			{
				Name: "an upload session's finish", Method: http.MethodPut, Path: "app/blobs/uploads/" + kitSession.String() + "?digest=" + sha(finishedBlob),
				Body: finishedBlob, Status: http.StatusCreated, Seed: sessions(true),
			},
			{Name: "a blob's delete", Method: http.MethodDelete, Path: "app/blobs/" + sha(looseBlob), Status: http.StatusAccepted, Seed: func(h *formattest.Host) error {
				bind(h)
				h.PutItem(BlobPath("app", sha(looseBlob)), "application/octet-stream", looseBlob)
				return nil
			}},
		},
		Actions: map[string]formattest.RouteAction{
			routeManifestPut: {Extra: []formats.Action{formats.ActionOverwrite}, Why: "a tag that names another digest is replaced (R-OCI-006)"},
			routeUploadPut: {Refused: http.StatusNotFound, Why: "a finish whose deploy is refused is a session the caller may not continue: " +
				"404 BLOB_UPLOAD_UNKNOWN, as the host answers a chunk whose deploy is gone, so that a session id tells nothing of the name's " +
				"grants or owners (handleUploadPut, R-OCI-011)"},
		},
		OptionNames: optionNames(),
		Changes: append(changes(), []formattest.ChangeCase{
			{
				Name: "push a manifest by tag", Package: "app", Seed: func(h *formattest.Host) error {
					bind(h)
					h.PutItem(BlobPath("app", sha(seedConfig)), "application/octet-stream", seedConfig)
					h.PutItem(BlobPath("app", sha(seedLayer)), "application/octet-stream", seedLayer)
					return nil
				},
				Do: func(_ context.Context, h *formattest.Host) error {
					return pushManifest(h, "app/manifests/1", seedManifest)
				},
			},
			{
				Name: "push a manifest by digest", Package: "app", Seed: func(h *formattest.Host) error {
					bind(h)
					h.PutItem(BlobPath("app", sha(seedConfig)), "application/octet-stream", seedConfig)
					h.PutItem(BlobPath("app", sha(seedLayer)), "application/octet-stream", seedLayer)
					return nil
				},
				Do: func(_ context.Context, h *formattest.Host) error {
					return pushManifest(h, "app/manifests/"+seedDigest, seedManifest)
				},
			},
			{
				Name: "push a second tag", Package: "app", Seed: func(h *formattest.Host) error {
					bind(h)
					for _, b := range [][]byte{seedConfig, seedLayer, deliveredLayer} {
						h.PutItem(BlobPath("app", sha(b)), "application/octet-stream", b)
					}
					return pushManifest(h, "app/manifests/1", seedManifest)
				},
				Do: func(_ context.Context, h *formattest.Host) error {
					return pushManifest(h, "app/manifests/2", deliveredManifest)
				},
			},
			{
				Name: "move a tag", Package: "app", Seed: func(h *formattest.Host) error {
					bind(h)
					for _, b := range [][]byte{seedConfig, seedLayer, deliveredLayer} {
						h.PutItem(BlobPath("app", sha(b)), "application/octet-stream", b)
					}
					return pushManifest(h, "app/manifests/1", seedManifest)
				},
				Do: func(_ context.Context, h *formattest.Host) error {
					return pushManifest(h, "app/manifests/1", deliveredManifest)
				},
			},
		}...),
		NoRevision: map[string]string{
			// A blob is no row of the format and no package version: removing one changes what no document renders.
			routeBlobDelete:  "a blob item is no package row and no row of the format's tables: removing one changes no document the revision keys",
			routeUploadStart: uploadNoRow, routeUploadStatus: uploadNoRow, routeUploadPatch: uploadNoRow,
			routeUploadPut: uploadNoRow, routeUploadCancel: uploadNoRow,
		},
		// The virtual handlers decide a tags list for the caller in every member and answer a manifest from the first member that
		// holds it; none asks the core's merged document (Q-OCI-160).
		NoLocalDocument: "the virtual handlers never ask Resolver.Metadata, so the merged-metadata cache keeps no OCI document (Q-OCI-160)",
		Exposure: &formattest.ExposureFixture{
			Ranges: []formattest.ExposureRange{
				{Range: ">=1.0 <2", In: []string{"1.0", "v1.5", "1.9.9-alpine", "1.5-rc1"}, Out: []string{"2.0", "0.9", "latest"}},
				{Range: "=1.0", In: []string{"1.0"}, Out: []string{"1.00", "v1.0"}},
			},
			Refused: []string{"", "1.0", ">=latest", ">=1.0  <2", "~1.0"},
			// Check 35 (R-OCI-057): the tags list, with the newest tag hidden.
			Documents: []string{"app/tags/list"},
			Hidden:    "3.0",
		},
		View: &formattest.ViewFixture{
			// A variant (1.0-alpine) is no pre-release, a tag whose suffix is a pre-release marker is (Q-OCI-270).
			Versions: []string{"1.0", "1.0-alpine", "2.0-rc.1", "2.0", "3.0"}, Package: "app", Prereleases: []string{"2.0-rc.1"},
			// A variant is a line of its own, a pre-release is in the line of its release (ADR-331).
			Lines: map[string]formattest.Line{
				"1.0": {Major: "1", Minor: "0", Patch: "0"}, "1.0-alpine": {Major: "1", Minor: "0", Patch: "0", Line: "alpine"},
				"2.0-rc.1": {Major: "2", Minor: "0", Patch: "0"}, "2.0": {Major: "2", Minor: "0", Patch: "0"}, "3.0": {Major: "3", Minor: "0", Patch: "0"},
			},
			// A chart's dependency at oci:// as `helm dependency update` reads its version against the tags (Helm 4.3.3, Q-OCI-13060): a
			// version is that tag alone, `_` standing for `+`; a range takes only tags that are whole versions without a `v`.
			Ranges: []formattest.RangeCase{
				{Range: "^1.0.0", Version: "1.2.0", Want: formats.RangeHolds},
				{Range: "^1.0.0", Version: "1.2.3_build", Want: formats.RangeHolds},
				{Range: "^2.0.0-0", Version: "2.0.0-rc.1", Want: formats.RangeHolds},
				{Range: "*", Version: "2.0.0-rc.1", Want: formats.RangeOutside},
				{Range: "~1.3", Version: "v1.3.0", Want: formats.RangeOutside},
				{Range: "~1.4", Version: "1.4", Want: formats.RangeOutside},
				{Range: ">=1.0.0 <1.3.0", Version: "latest", Want: formats.RangeOutside},
				{Range: "1.4", Version: "1.4", Want: formats.RangeHolds},
				{Range: "v1.3.0", Version: "v1.3.0", Want: formats.RangeHolds},
				{Range: "1.3.0", Version: "v1.3.0", Want: formats.RangeOutside},
				{Range: "1.2.3+build", Version: "1.2.3_build", Want: formats.RangeHolds},
				{Range: "1.2.3", Version: "1.2.3_build", Want: formats.RangeOutside},
				{Range: "latest", Version: "latest", Want: formats.RangeUnknown},
				{Range: "", Version: "1.2.0", Want: formats.RangeUnknown},
			},
			RunsNothing: "an image runs when a container is started from it, not when it is pulled",
			Seed: func(h *formattest.Host) error {
				bind(h)
				h.PutItem(BlobPath("app", sha(seedConfig)), "application/octet-stream", seedConfig)
				h.PutItem(BlobPath("app", sha(seedLayer)), "application/octet-stream", seedLayer)
				for _, tag := range []string{"1.0", "1.0-alpine", "2.0-rc.1", "2.0", "3.0"} {
					if err := pushManifest(h, "app/manifests/"+tag, seedManifest); err != nil {
						return err
					}
					// The twin's tags list is kept apart from the push, so the seed names the tag there too (check 35 reads it).
					bind(h).putTag("app", tag, sha256.Sum256(seedManifest))
				}
				return nil
			},
		},
		// A remote's tags list is rendered with the name of this host; some registries answer with a name that carries their own host
		// ("registry.example.org/acme/app"), which must not reach a client (R-OCI-024). A manifest holds no address of the upstream and
		// is served as stored.
		Remote: &formattest.RemoteFixture{
			Upstream: "https://registry.example.org",
			// A mirror pass stores the tags its settings select, latest alone by default (Q-OCI-181): check 28 holds what it plans for
			// every tag.
			Settings: json.RawMessage(`{"mirror":{"tags":["*"]}}`),
			Docs: []formattest.RemoteDoc{
				{Name: "tags list", Path: "acme/app/_taglist", Request: "acme/app/tags/list", Body: []byte(`{"name":"registry.example.org/acme/app","tags":["1","2","latest"]}`)},
			},
			DownloadLinks: func(doc []byte) []string {
				var d struct {
					Name string `json:"name"`
				}
				if json.Unmarshal(doc, &d) != nil || !strings.Contains(strings.SplitN(d.Name, "/", 2)[0], ".") {
					return nil
				}
				return []string{"https://" + d.Name}
			},
		},
		Catalogue: catalogueFixture(),
		// Check 28 (R-REPO-065, Q-OCI-224): a HEAD of the manifest of 2.0.0 by its digest and of its layer, beside the manifest of the tag.
		Probes: []string{"app/manifests/" + sha(deliveredManifest), "app/blobs/" + sha(deliveredLayer)},
		// A pull of 2.0.0 reads the tag's manifest, then its config and its layer: check 28 holds the plans to all three.
		Download: []string{"app/blobs/" + sha(seedConfig), "app/blobs/" + sha(deliveredLayer)},
		// The delivery rules of a remote (check 23, R-CUR-003, R-OCI-038): the version is the tag, so a rule that refuses the tag
		// "2.0.0" leaves it out of the tags list and refuses its manifest, and a rule that refuses the image refuses its tags list. The
		// tags are versions of the tag order, so the range of the image's allow can hold one and not the other (R-CUR-026).
		// The manifests under their digests and the blobs are the content a plan of a tag names (check 28, R-CUR-011, Q-OCI-224).
		Delivery: &formattest.DeliveryFixture{
			Remote: func() *formattest.MemRemote {
				return &formattest.MemRemote{Docs: map[string][]byte{
					TaglistPath("app"):      []byte(`{"name":"app","tags":["1.0.0","2.0.0"]}`),
					TagPath("app", "1.0.0"): seedManifest,
					TagPath("app", "2.0.0"): deliveredManifest,
				}, Artifacts: map[string][]byte{
					ManifestPath("app", sha(seedManifest)): seedManifest, ManifestPath("app", sha(deliveredManifest)): deliveredManifest,
					BlobPath("app", sha(seedConfig)): seedConfig, BlobPath("app", sha(seedLayer)): seedLayer,
					BlobPath("app", sha(deliveredLayer)): deliveredLayer,
				}}
			},
			Package: "app", Refused: "2.0.0", Kept: "1.0.0",
			Documents: []string{"app/tags/list"},
			Queries:   []string{"app/referrers/" + sha(seedManifest)},
			Artifact:  "app/manifests/2.0.0", KeptArtifact: "app/manifests/1.0.0",
			// Check 32 (R-REPO-044, Q-OCI-352): a tag's manifest stays stored as metadata; its manifest under its digest passes through.
			PassArtifact: "app/manifests/" + sha(deliveredManifest),
			// Check 24 (R-OCI-024, Q-REPO-494): the upstream dropped the tag 2.0.0, whose document the remote holds; the tags list
			// names it still.
			Held: &formattest.HeldFixture{
				Dropped: func() *formattest.MemRemote {
					return &formattest.MemRemote{Docs: map[string][]byte{
						TaglistPath("app"):      []byte(`{"name":"app","tags":["1.0.0"]}`),
						TagPath("app", "1.0.0"): seedManifest,
						TagPath("app", "2.0.0"): deliveredManifest,
					}}
				},
				Hold: func(h *formattest.Host) error {
					t, ok := h.FormatData(ID).(*twin)
					if !ok {
						return fmt.Errorf("the host's OCI data port is %T, no twin", h.FormatData(ID))
					}
					t.holdTags("app", "2.0.0")
					return nil
				},
				Lists: []string{"app/tags/list"},
			},
		},
		// The one document the members of a virtual repository contribute to is the tags list of an image name (R-OCI-027): the union of
		// the members' tags, each attributed to the member the tier resolution picks.
		Merge: &formattest.MergeFixture{
			NoHold: "the tags list hands the merge the documents the format writes from each member's tags, the held ones included " +
				"(R-OCI-024); a member whose tags cannot be read never reaches the merge",
			Cases: []formattest.MergeCase{
				{
					Name: "a local and a remote member that share a tag", Path: "app/_taglist", Request: "app/tags/list",
					Parts: []formats.MemberDocument{
						{Member: formats.RepoRef{Name: qname.Repo{Project: "it", Key: "local"}}, Tier: formats.TierLocal, Position: 0, Doc: taglistDoc("app", "1", "2")},
						{Member: formats.RepoRef{Name: qname.Repo{Project: "it", Key: "remote"}}, Tier: formats.TierRemote, Position: 1, Doc: taglistDoc("app", "2", "3")},
					},
					Sources: []string{"local", "remote"},
					// Check 35: the tags list plans its members and reads each itself (R-OCI-027); the kit's store answers the local
					// member's tags for every member, and the remote member, whose upstream the virtual Host does not reach, adds none.
					Hidden: "2",
					Seed: func(h *formattest.Host) error {
						for _, tag := range []string{"1", "2"} {
							bind(h).putTag("app", tag, sha256.Sum256(seedManifest))
						}
						return nil
					},
				},
				{
					Name: "a local member is preferred over a remote member that comes first", Path: "team/app/_taglist", Request: "team/app/tags/list",
					Parts: []formats.MemberDocument{
						{Member: formats.RepoRef{Name: qname.Repo{Project: "it", Key: "first"}}, Tier: formats.TierRemote, Position: 0, Doc: taglistDoc("team/app", "latest", "x")},
						{Member: formats.RepoRef{Name: qname.Repo{Project: "it", Key: "second"}}, Tier: formats.TierLocal, Position: 1, Doc: taglistDoc("team/app", "latest", "y")},
					},
					Sources: []string{"first", "second"},
				},
			},
			Versions: func(doc []byte) []string {
				var d struct {
					Tags []string `json:"tags"`
				}
				_ = json.Unmarshal(doc, &d)
				return d.Tags
			},
			VersionSource: func(merged []byte, tag string) string {
				var d mergedTaglist
				if json.Unmarshal(merged, &d) != nil {
					return ""
				}
				for i, t := range d.Tags {
					if t == tag {
						return d.Members[d.From[i]]
					}
				}
				return ""
			},
		},
	}
}

// unbuiltStore is the data port of a test that reaches no handler which reads it: a call would panic on the nil interface.
type unbuiltStore struct{ Store }

// protocol is the inverse of canonical for the package document: "<name>/_taglist" is requested at "<name>/tags/list".
func protocol(canonical string) string {
	if name, ok := strings.CutSuffix(canonical, "/"+fileTaglist); ok {
		return name + "/tags/list"
	}
	return canonical
}

// TestR_ARCH_010_Conformance runs the conformance kit over the skeleton.
func TestR_ARCH_010_Conformance(t *testing.T) {
	formattest.Run(t, New(), conformance())
}

// FuzzR_ARCH_028_Match: Match never resolves a path that is not clean and never panics.
func FuzzR_ARCH_028_Match(f *testing.F) { formattest.FuzzMatch(f, New()) }

// FuzzR_ARCH_028_Inspect: Inspect of a manifest or a tag item never panics, finishes within its deadline and fails only with a client
// error; the seeds are manifests of the four types and a near-valid document.
func FuzzR_ARCH_028_Inspect(f *testing.F) {
	formattest.FuzzInspect(f, New(), ManifestPath("app", digestZero), seedManifest, indexOf(digestZero+" linux/amd64"),
		[]byte(`{"schemaVersion":2,"mediaType":"application/vnd.docker.distribution.manifest.v2+json"}`))
}

// changes are the writes of kit check 9 that this build serves: the deletion of a tag, of a manifest by digest, and the removal of a
// manifest through the items (the hook OnItemsRemoved), each of which raises the revision of the image name.
func changes() []formattest.ChangeCase {
	do := func(method, path string, want int) func(context.Context, *formattest.Host) error {
		return func(ctx context.Context, h *formattest.Host) error {
			r, err := h.Serve(ctx, method, path, nil, false)
			if err == nil && r.Code != want {
				err = fmt.Errorf("%s %s: status %d: %s", method, path, r.Code, r.Body)
			}
			return err
		}
	}
	// seedImage stores the item of a tagged manifest, the tag's row and the version the tag leads, as a push does.
	seedImage := func(tagged bool) func(h *formattest.Host) error {
		return func(h *formattest.Host) error {
			ctx := context.Background()
			bind(h).putManifest(rows.Manifest{Name: "app", Digest: digestN(1)})
			h.PutItem(ManifestPath("app", digestText(digestN(1))), manifestType, []byte("m"))
			if !tagged {
				return nil
			}
			tag := h.PutItem(TagPath("app", "1"), manifestType, []byte("m"))
			bind(h).putTag("app", "1", digestN(1)) // the push records the manifest the tag names
			return h.Seed(ctx, func(w formats.PackageWriter) error {
				pkg, _, err := w.EnsureLocked(ctx, h.Ref(), "app", "app")
				if err != nil {
					return err
				}
				_, err = w.InsertVersion(ctx, pkg, formats.NewVersion{Version: "1", LeadItem: &tag})
				return err
			})
		}
	}
	d1 := digestText(digestN(1))
	// seedTagged stores a manifest whose tag item holds its bytes, as a push by tag does: the manifest's removal takes the tag.
	body := []byte(`{"schemaVersion":2}`)
	tagged := sha256.Sum256(body)
	seedTagged := func(h *formattest.Host) error {
		ctx := context.Background()
		bind(h).putManifest(rows.Manifest{Name: "app", Digest: tagged})
		h.PutItem(ManifestPath("app", digestText(tagged)), manifestType, body)
		tag := h.PutItem(TagPath("app", "1"), manifestType, body)
		return h.Seed(ctx, func(w formats.PackageWriter) error {
			pkg, _, err := w.EnsureLocked(ctx, h.Ref(), "app", "app")
			if err != nil {
				return err
			}
			_, err = w.InsertVersion(ctx, pkg, formats.NewVersion{Version: "1", LeadItem: &tag})
			return err
		})
	}
	return []formattest.ChangeCase{
		{Name: "the deletion of a tag (DELETE, OnItemsRemoved)", Package: "app", Seed: seedImage(true), Do: do(http.MethodDelete, "app/manifests/1", http.StatusAccepted)},
		{Name: "the deletion of a manifest by digest (DELETE, OnItemsRemoved)", Package: "app", Seed: seedImage(false), Do: do(http.MethodDelete, "app/manifests/"+d1, http.StatusAccepted)},
		{
			Name: "the removal of a manifest through the items (OnItemsRemoved)", Package: "app", Seed: seedImage(false),
			Do: func(ctx context.Context, h *formattest.Host) error {
				return h.Remove(ctx, nil, "delete", ManifestPath("app", d1))
			},
		},
		{
			Name: "a tagged manifest to the trash with its tag (OnItemsRemoved)", Package: "app", Seed: seedTagged,
			Do: func(ctx context.Context, h *formattest.Host) error {
				return h.Remove(ctx, nil, "trash", ManifestPath("app", digestText(tagged)))
			},
		},
		{
			Name: "the restore of a tagged manifest from the trash (OnItemsRestored)", Package: "app",
			Seed: func(h *formattest.Host) error {
				if err := seedTagged(h); err != nil {
					return err
				}
				return h.Remove(context.Background(), nil, "trash", ManifestPath("app", digestText(tagged)))
			},
			Do: func(ctx context.Context, h *formattest.Host) error {
				return h.Restore(ctx, nil, ManifestPath("app", digestText(tagged)))
			},
		},
	}
}

// taglistDoc is the tags list document of one member.
func taglistDoc(name string, tags ...string) []byte {
	b, _ := json.Marshal(tagsDoc{Name: name, Tags: tags})
	return b
}
