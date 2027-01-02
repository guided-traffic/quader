package vsx

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/vsx/rows"
	"github.com/guided-traffic/quader/internal/formats/vsx/vsxtest"
)

// listGap is what a remote answers for a .vsix while the list of its versions could not be stored (kit check 43).
const listGap = "503 unavailable: the fill check reads the rows of the list the object store did not take (remote-repositories.md H-5309)"

// The kit's upstream of the class remote (R-VSX-012 to R-VSX-016): an Open VSX registry that holds one extension with a universal version
// signed by its key and a version for linux-x64 that is not signed, each .vsix of under a kilobyte. The stub of the integration tier is
// test/vsxstub.

const (
	kitUpstream  = "https://open-vsx.kit.test/"
	kitNamespace = "kit"
	kitName      = "core"
	kitKept      = "1.2.0"
	kitRefused   = "1.9.7"
	kitPublished = "2026-12-01T10:00:00.123456Z"
)

var kitKey = vsxtest.NewKey(7)

func kitSpec(v, tp string) vsxtest.Spec {
	return vsxtest.Spec{Namespace: kitNamespace, Name: kitName, Version: v, Platform: tp}
}

// kitSpecs are the versions the kit's upstream lists: each version universal, signed, and for linux-x64, not signed.
func kitSpecs(versions ...string) []vsxtest.Spec {
	var out []vsxtest.Spec
	for _, v := range versions {
		out = append(out, kitSpec(v, ""), kitSpec(v, "linux-x64"))
	}
	return out
}

// signer is the key of a spec's signature: universal versions are signed.
func signer(s vsxtest.Spec) *vsxtest.Key {
	if s.Platform == "" {
		return &kitKey
	}
	return nil
}

// kitRemote is the fake upstream: the extension's document and its one page of the versions given, and every version's files.
func kitRemote(versions ...string) *formattest.MemRemote {
	e := extension{ns: kitNamespace, name: kitName}
	m := &formattest.MemRemote{Docs: map[string][]byte{}, Artifacts: map[string][]byte{}}
	var objects []map[string]any
	for _, s := range kitSpecs(versions...) {
		objects = append(objects, vsxtest.Object(kitUpstream, s, signer(s), kitPublished))
	}
	if len(objects) > 0 {
		m.Docs[e.document()] = vsxtest.Document(objects[len(objects)-2])
	}
	m.Docs[e.page(0)] = vsxtest.Page(0, len(objects), objects...)
	for _, s := range kitSpecs(kitKept, kitRefused) {
		file := vsxtest.VSIX(s)
		m.Artifacts[s.VSIXPath()] = file
		m.Docs[s.Dir()+s.FileName(".sha256")] = vsxtest.SHA256(file)
		if l, ok := parseStored(s.VSIXPath()); ok {
			m.Docs[l.as(fileManifest).stored()] = vsxtest.PackageJSON(s)
		}
		if k := signer(s); k != nil {
			m.Docs[s.Dir()+s.FileName(".sigzip")] = k.Sigzip(file)
		}
	}
	m.Docs[kitKey.Path()] = kitKey.PEM()
	return m
}

// kitSearching is the fake upstream whose search finds the extension, whatever it is asked.
func kitSearching(versions ...string) *formattest.MemRemote {
	m := kitRemote(versions...)
	m.Queries = func(context.Context, *formats.Request, formats.Query) (*formats.QueryResult, error) {
		return &formats.QueryResult{ContentType: mediaJSON, Body: []byte(`{"offset":0,"totalSize":1,"extensions":[{"namespace":"kit","name":"core"}]}`)}, nil
	}
	return m
}

// kitSearchURL is the catalogue's search for "kit" at the kit's upstream; kitSearchAnswer its answer, two extensions of three.
const kitSearchURL = kitUpstream + "api/-/search?includeAllVersions=false&offset=0&query=kit&size=50"

var kitSearchAnswer = []byte(`{"offset":0,"totalSize":3,"extensions":[` +
	`{"namespace":"kit","name":"core","version":"1.2.0","timestamp":"2026-01-02T03:04:05Z","description":"The kit's extension.","verified":true},` +
	`{"namespace":"kit","name":"extra","version":"0.1.0","downloadCount":7}]}`)

// kitDocuments are the documents of the extension the kit's upstream lists: its document and its page.
func kitDocuments(m *formattest.MemRemote) map[string][]byte {
	e := extension{ns: kitNamespace, name: kitName}
	return map[string][]byte{e.document(): m.Docs[e.document()], e.page(0): m.Docs[e.page(0)]}
}

// filledVSIX stores a version's .vsix as a remote's fill commits it, with what InspectFill hands OnCommit.
func filledVSIX(s vsxtest.Spec) func(h *formattest.Host) error {
	return func(h *formattest.Host) error {
		l, ok := parseStored(s.VSIXPath())
		if !ok {
			return errors.New("no .vsix path: " + s.VSIXPath())
		}
		ins := &formats.Inspection{
			Package: l.ext.id(), Version: l.version, Properties: map[string]string{propPlatform: string(l.platform)},
			Payload: &filled{signature: rows.SignatureNotSigned},
		}
		_, err := h.Fill(context.Background(), formats.Path{Path: l.stored()}, mediaVSIX, vsxtest.VSIX(s), ins)
		return err
	}
}

// storedUpstream stores what a remote holds once the engine fetched the upstream's documents: every document of the fake upstream, and
// the rows the extension's document and its page write, which the fill's check reads.
func storedUpstream(m *formattest.MemRemote) func(h *formattest.Host) error {
	return func(h *formattest.Host) error {
		tw, ok := h.FormatData(ID).(*twin)
		if !ok {
			return errors.New("the host's data port is no twin")
		}
		for p, doc := range m.Docs {
			tw.storeDocument(h.Ref().ID, p, doc)
		}
		e := extension{ns: kitNamespace, name: kitName}
		for _, p := range []string{e.document(), e.page(0)} {
			if err := h.FillUpstream(context.Background(), p); err != nil {
				return err
			}
		}
		return nil
	}
}

// heldRefused writes what a remote holds of the refused version once its .vsix was stored and the upstream stopped listing it: the page
// that listed it, the .vsix's row, then the page without it, which keeps its row beside the stored file (R-REPO-079).
func heldRefused(h *formattest.Host) error {
	tw, ok := h.FormatData(ID).(*twin)
	if !ok {
		return errors.New("the host's data port is no twin")
	}
	if err := filledVSIX(kitSpec(kitRefused, ""))(h); err != nil {
		return err
	}
	e := extension{ns: kitNamespace, name: kitName}
	for _, m := range []*formattest.MemRemote{kitRemote(kitKept, kitRefused), kitRemote(kitKept)} {
		prep, err := preparePage(context.Background(), e, 0, e.page(0), m.Docs[e.page(0)])
		if err != nil {
			return err
		}
		fill, ok := prep.Data.(*pageFill)
		if !ok {
			return errors.New("no page's fill")
		}
		if err := tw.MirrorPage(context.Background(), nil, h.Ref().ID, fill.row, fill.path, fill.versions); err != nil {
			return err
		}
	}
	return nil
}

// publish sends a .vsix to a local repository as ovsx does and wants the status.
func publish(h *formattest.Host, file []byte, status int) (*formattest.Response, error) {
	rq, err := h.NewRequest(context.Background(), http.MethodPost, pathPublish, bytes.NewReader(file))
	if err != nil {
		return nil, err
	}
	rq.Header.Set("Content-Type", mediaVSIX)
	resp := h.ServeRequest(rq, false)
	if resp.Code != status {
		return resp, fmt.Errorf("the publish answers %d, want %d: %s", resp.Code, status, resp.Body)
	}
	return resp, nil
}

// publishedSpecs publishes the versions given into a local repository.
func publishedSpecs(specs ...vsxtest.Spec) func(h *formattest.Host) error {
	return func(h *formattest.Host) error {
		for _, s := range specs {
			if _, err := publish(h, vsxtest.VSIX(s), http.StatusCreated); err != nil {
				return err
			}
		}
		return nil
	}
}

// holdVSIX stores a version's .vsix as the class of the host's repository does: by a publish, or by a fill.
func holdVSIX(s vsxtest.Spec) func(h *formattest.Host) error {
	return func(h *formattest.Host) error {
		if h.Ref().Class == formats.Local {
			return publishedSpecs(s)(h)
		}
		return filledVSIX(s)(h)
	}
}

// kitReadme is the readme of the kit's local extension, a text no other member holds.
const kitReadme = "# Kit core\n\nThe wiki of the kit's extension.\n"

// localSpec is the kit's local extension with every text a .vsix has.
func localSpec(v, tp string) vsxtest.Spec {
	s := kitSpec(v, tp)
	s.DisplayName, s.Description, s.Readme = "Kit Core", "The kit's extension.", kitReadme
	s.Tags, s.Categories = []string{"kit"}, []string{"Linters"}
	return s
}

// localContent are the content cases of a local repository: every read route from its rows and its .vsix files, the readme's among them.
func localContent() []formattest.ContentCase {
	universal, linux := localSpec(kitKept, ""), localSpec(kitKept, "linux-x64")
	held := publishedSpecs(universal, linux)
	e := extension{ns: kitNamespace, name: kitName}
	serves := func(name, path string) formattest.ContentCase {
		return formattest.ContentCase{Name: "a local's " + name, Path: path, Seed: held}
	}
	whole := func(name, path string) formattest.ContentCase {
		c := serves(name, path)
		c.WikiInArtifact = "the readme inside the .vsix is a file of the artifact and read with it (H-880)"
		return c
	}
	refuses := func(name, path string) formattest.ContentCase {
		return formattest.ContentCase{Name: "a local's " + name, Path: path, Seed: held, Status: http.StatusNotFound}
	}
	return []formattest.ContentCase{
		serves("latest", "vscode/gallery/kit/core/latest"),
		whole(".vsix asset", assetPath(universal, assetVSIX)),
		serves("manifest asset", assetPath(universal, assetManifest)),
		serves("readme asset", assetPath(universal, assetDetails)),
		serves("member of a .vsix", "vscode/unpkg/kit/core/"+kitKept+"/extension/package.json"),
		serves("readme as a member of the .vsix", "vscode/unpkg/kit/core/"+kitKept+"/extension/readme.md"),
		serves("readme as a web resource", assetPath(universal, assetWebResources)+"/extension/readme.md"),
		serves("control manifest", "vscode/control"),
		serves("document", e.document()),
		serves("version's document", e.document()+"/"+kitKept),
		serves("list of versions", e.document()+"/versions"),
		serves("list of a platform's versions", e.document()+"/linux-x64/versions"),
		serves("search", "api/-/search?query=kit"),
		serves("query", "api/v2/-/query?extensionId=kit.core&includeAllVersions=true"),
		whole(".vsix", universal.VSIXPath()),
		whole(".vsix of a platform", linux.VSIXPath()),
		serves(".sha256", universal.Dir()+universal.FileName(".sha256")),
		serves("manifest", universal.Dir()+universal.FileName(".manifest")),
		serves("readme", universal.Dir()+universal.FileName(".readme")),
		serves("version of the registry", "api/version"),
		serves("size limit", pathSizeLimit+"?namespace=kit&extension=core"),
		refuses("changelog, which the .vsix does not hold", assetPath(universal, assetChangelog)),
		refuses(".sigzip, which a local version has none of", universal.Dir()+universal.FileName(".sigzip")),
		refuses("key, which a local has none of", kitKey.Path()),
		refuses("version it does not hold", e.document()+"/9.9.9"),
		refuses(".vsix it does not hold", kitSpec("9.9.9", "").VSIXPath()),
	}
}

// localChanges are the writes of a local repository: the publish, the unpublish, the trash and the restore.
func localChanges() []formattest.ChangeCase {
	one, two, linux := localSpec("1.0.0", ""), localSpec("1.1.0", ""), localSpec("1.0.0", "linux-x64")
	stored := func(s vsxtest.Spec) string {
		l, _ := parseStored(s.VSIXPath())
		return l.stored()
	}
	do := func(fn func(h *formattest.Host) error) func(context.Context, *formattest.Host) error {
		return func(_ context.Context, h *formattest.Host) error { return fn(h) }
	}
	unpublish := func(query, body string) func(context.Context, *formattest.Host) error {
		return func(ctx context.Context, h *formattest.Host) error {
			resp, err := h.Serve(ctx, http.MethodPost, "api/kit/core/delete"+query, strings.NewReader(body), false)
			if err == nil && (resp.Code != http.StatusOK || !strings.Contains(resp.Body.String(), "Deleted kit.core 1.0.0")) {
				err = fmt.Errorf("the unpublish answers %d: %s", resp.Code, resp.Body)
			}
			return err
		}
	}
	remove := func(reason string, specs ...vsxtest.Spec) func(ctx context.Context, h *formattest.Host) error {
		return func(ctx context.Context, h *formattest.Host) error {
			var paths []string
			for _, s := range specs {
				paths = append(paths, stored(s))
			}
			rq, err := h.NewRequest(ctx, http.MethodGet, "api/version", nil)
			if err != nil {
				return err
			}
			return h.Remove(ctx, rq, reason, paths...)
		}
	}
	all := publishedSpecs(one, linux, two)
	return []formattest.ChangeCase{
		{Name: "a first publish (OnCommit)", Package: "kit.core", Do: do(publishedSpecs(one))},
		{Name: "the publish of another platform (OnCommit)", Package: "kit.core", Seed: publishedSpecs(one), Do: do(publishedSpecs(linux))},
		{Name: "the publish of a second version (OnCommit)", Package: "kit.core", Seed: publishedSpecs(one), Do: do(publishedSpecs(two))},
		{Name: "an unpublish of one platform", Package: "kit.core", Seed: all, Do: unpublish("", `[{"version":"1.0.0","targetPlatform":"universal"}]`)},
		{Name: "an unpublish of a version", Package: "kit.core", Seed: all, Do: unpublish("", `[{"version":"1.0.0"}]`)},
		{Name: "an unpublish of the extension", Package: "kit.core", Seed: all, Do: unpublish("?allVersions=true", "")},
		{Name: "a version deleted for good (OnItemsRemoved)", Package: "kit.core", Seed: all, Do: remove("delete", one, linux)},
		{Name: "a version to the trash (OnItemsRemoved)", Package: "kit.core", Seed: all, Do: remove("trash", one, linux)},
		{
			Name: "the restore of a version (OnItemsRestored)", Package: "kit.core",
			Seed: func(h *formattest.Host) error {
				if err := all(h); err != nil {
					return err
				}
				return remove("trash", one, linux)(context.Background(), h)
			},
			Do: func(ctx context.Context, h *formattest.Host) error {
				return h.Restore(ctx, nil, stored(one), stored(linux))
			},
		},
	}
}

// filledDocument stores a document as the engine stores what it fetched.
func filledDocument(path string, doc []byte) func(h *formattest.Host) error {
	return func(h *formattest.Host) error {
		_, err := h.Fill(context.Background(), formats.Path{Path: path}, mediaZip, doc, nil)
		return err
	}
}

// assetPath is the gallery's asset route of a version and an asset type.
func assetPath(s vsxtest.Spec, asset string) string {
	return "vscode/asset/" + s.Namespace + "/" + s.Name + "/" + s.Version + "/" + asset
}

// kitLists are the documents that list the kit's extension's versions: the gallery's latest, the extension's document, its versions and the query.
var kitLists = []string{
	"vscode/gallery/kit/core/latest", "api/kit/core", "api/kit/core/versions", "api/-/query?extensionId=kit.core",
	"api/v2/-/query?extensionId=kit.core&includeAllVersions=true",
}

// conformance is the fixture of the kit: the reads of a remote over the kit's upstream and of a local, and the writes of a local.
func conformance() formattest.Fixture {
	up := kitRemote(kitKept, kitRefused)
	e := extension{ns: kitNamespace, name: kitName}
	remote := &formattest.ContentRemote{URL: kitUpstream, Upstream: func() *formattest.MemRemote { return kitSearching(kitKept, kitRefused) }}
	universal, linux := kitSpec(kitKept, ""), kitSpec(kitKept, "linux-x64")
	sigzipPath := universal.Dir() + universal.FileName(".sigzip")
	sha256Path := universal.Dir() + universal.FileName(".sha256")
	refuses := func(name, path string) formattest.ContentCase {
		return formattest.ContentCase{Name: name, Path: path, Remote: remote, Status: http.StatusNotFound}
	}
	other := vsxtest.Spec{Namespace: kitNamespace, Name: "other", Version: "0.1.0"}
	return formattest.Fixture{
		Host:        kitOptions,
		OptionNames: optionNames(),
		Rejects:     []string{"api", "api/kit", "api/kit/core/1.0.0/files/kit.core-1.0.0.vsix", "vscode/gallery", "vscode/unpkg/kit"},
		Paths: []formattest.PathCase{
			{Path: universal.VSIXPath(), Want: formats.PathInfo{Kind: formats.Content, Package: "kit.core", Version: kitKept}},
			{Path: linux.VSIXPath(), Want: formats.PathInfo{Kind: formats.Content, Package: "kit.core", Version: kitKept}},
			{Path: sigzipPath, Want: formats.PathInfo{Kind: formats.PathMetadata, Package: "kit.core", Version: kitKept}},
			{Path: e.document(), Want: formats.PathInfo{Kind: formats.PathMetadata, Package: "kit.core"}},
			{Path: e.page(0), Want: formats.PathInfo{Kind: formats.PathMetadata, Package: "kit.core"}},
			{Path: kitKey.Path(), Want: formats.PathInfo{Kind: formats.PathMetadata}},
		},
		Names: []formattest.NameCase{
			{Spellings: []string{"kit.core", "Kit.Core"}},
			{Spellings: []string{"redhat.vscode-yaml"}},
		},
		Remote: &formattest.RemoteFixture{
			Upstream: strings.TrimSuffix(kitUpstream, "/"),
			Docs: []formattest.RemoteDoc{
				{Name: "an extension's document", Path: e.document(), Body: up.Docs[e.document()]},
				{Name: "a version's .sha256", Path: sha256Path, Body: up.Docs[sha256Path]},
			},
			Identity: "a remote reads the upstream's documents and never serves them: its answers are rendered from the rows (R-VSX-012)",
		},
		Inspect:     formattest.InspectZip(universal.VSIXPath(), "extension.vsixmanifest"),
		WikiSamples: []string{"The wiki of the kit's extension."},
		Content: append(localContent(), []formattest.ContentCase{
			{Name: "a query that is no JSON", Method: http.MethodPost, Path: "vscode/gallery/extensionquery", Body: []byte(`[]`), Remote: remote, Status: http.StatusBadRequest},
			refuses("a member outside the extension's folder", "vscode/unpkg/kit/core/"+kitKept+"/extension.vsixmanifest"),
			{Name: "the gallery's latest", Path: "vscode/gallery/kit/core/latest", Remote: remote, Seed: storedUpstream(up)},
			refuses("the gallery's latest of an extension the upstream does not have", "vscode/gallery/kit/absent/latest"),
			{Name: "the gallery's item", Path: "vscode/item?itemName=Kit.Core", Remote: remote, Status: http.StatusFound},
			{Name: "the gallery's .vsix asset", Path: assetPath(universal, assetVSIX), Remote: remote, Seed: filledVSIX(universal)},
			{Name: "the gallery's .vsix asset of a platform", Path: assetPath(universal, assetVSIX) + "?targetPlatform=linux-x64", Remote: remote, Seed: filledVSIX(linux)},
			{Name: "the gallery's manifest asset", Path: assetPath(universal, assetManifest), Remote: remote, Seed: storedUpstream(up)},
			{
				Name: "the gallery's web resource of a stored .vsix", Path: assetPath(universal, assetWebResources) + "/extension/package.json",
				Remote: remote, Seed: filledVSIX(universal),
			},
			{Name: "a member of a stored .vsix", Path: "vscode/unpkg/kit/core/" + kitKept + "/extension/package.json", Remote: remote, Seed: filledVSIX(universal)},
			refuses("an asset the upstream does not list", assetPath(universal, assetChangelog)),
			refuses("the signature asset, which the gallery does not answer", assetPath(universal, "Microsoft.VisualStudio.Services.VsixSignature")),
			{Name: "the control manifest", Path: "vscode/control", Remote: remote},
			{Name: "the gallery's latest as VS Code builds its path", Path: "vscode/gallery/vscode/kit/core/latest", Remote: remote, Seed: storedUpstream(up)},
			{Name: "an extension's document", Path: e.document(), Remote: remote, Seed: storedUpstream(up)},
			{Name: "a version's document", Path: e.document() + "/" + kitKept, Remote: remote, Seed: storedUpstream(up)},
			{Name: "the latest version's document", Path: e.document() + "/latest", Remote: remote, Seed: storedUpstream(up)},
			{Name: "a platform's document", Path: e.document() + "/linux-x64", Remote: remote, Seed: storedUpstream(up)},
			{Name: "a platform's version document", Path: e.document() + "/linux-x64/" + kitKept, Remote: remote, Seed: storedUpstream(up)},
			{Name: "an extension's versions", Path: e.document() + "/versions", Remote: remote, Seed: storedUpstream(up)},
			{Name: "a platform's versions", Path: e.document() + "/linux-x64/versions", Remote: remote, Seed: storedUpstream(up)},
			refuses("the document of an extension the upstream does not have", "api/kit/absent"),
			refuses("the versions of an extension the upstream does not have", "api/kit/absent/versions"),
			refuses("the document of a version the upstream does not have", e.document()+"/9.9.9"),
			refuses("the pre-release of an extension that has none", e.document()+"/pre-release"),
			{Name: "a remote's stored .vsix", Path: universal.VSIXPath(), Remote: remote, Seed: filledVSIX(universal)},
			{Name: "a remote's stored .vsix, HEAD", Method: http.MethodHead, Path: universal.VSIXPath(), Remote: remote, Seed: filledVSIX(universal)},
			{Name: "a remote's stored .vsix of a platform", Path: linux.VSIXPath(), Remote: remote, Seed: filledVSIX(linux)},
			refuses("a .vsix the upstream does not have", kitSpec("9.9.9", "").VSIXPath()),
			refuses("a .vsix of a platform the upstream does not have", kitSpec("9.9.9", "linux-x64").VSIXPath()),
			{Name: "the search", Path: "api/-/search?query=kit", Remote: remote, Seed: storedUpstream(up)},
			{Name: "the search with every version", Path: "api/-/search?query=kit&includeAllVersions=true", Remote: remote, Seed: storedUpstream(up)},
			{Name: "the query", Path: "api/-/query?extensionId=kit.core", Remote: remote, Seed: storedUpstream(up)},
			{Name: "the query of v2", Path: "api/v2/-/query?extensionId=kit.core&includeAllVersions=true", Remote: remote, Seed: storedUpstream(up)},
			{Name: "the query of v2 of an extension the upstream does not have", Path: "api/v2/-/query?extensionId=kit.absent", Remote: remote},
			{Name: "a query that names no extension", Path: "api/v2/-/query?namespaceName=kit", Remote: remote, Status: http.StatusBadRequest},
			{Name: "a query of a platform Open VSX does not know", Path: "api/v2/-/query?extensionId=kit.core&targetPlatform=linux-x65", Remote: remote, Status: http.StatusBadRequest},
			{Name: "a version's manifest", Path: universal.Dir() + universal.FileName(".manifest"), Remote: remote, Seed: storedUpstream(up)},
			{Name: "a remote's key", Path: kitKey.Path(), Remote: remote},
			{Name: "a remote's key, HEAD", Method: http.MethodHead, Path: kitKey.Path(), Remote: remote},
			{Name: "a remote's .sha256", Path: universal.Dir() + universal.FileName(".sha256"), Remote: remote},
			{Name: "a remote's .sigzip", Path: sigzipPath, Remote: remote},
			{Name: "a remote's .sha256 of a platform", Path: linux.Dir() + linux.FileName(".sha256"), Remote: remote},
			{Name: "a remote's .sha256, HEAD", Method: http.MethodHead, Path: universal.Dir() + universal.FileName(".sha256"), Remote: remote},
			refuses("a file of the version under Open VSX's own name", universal.Dir()+"package.json"),
			refuses("a .sigzip the upstream does not list", linux.Dir()+linux.FileName(".sigzip")),
			{Name: "the registry's version", Path: "api/version", Remote: remote},
		}...),
		NoContent: map[string]string{
			routeQuery: "a POST, which checks 7 and 12 do not send; the integration areas vsxremote and vsxlocal hold the answers of the " +
				"query as code-server sends it",
		},
		Changes: localChanges(),
		NoRevision: map[string]string{
			routeNamespaceCreate: "a repository keeps no namespaces, so the command of Open VSX's client creates nothing (Q-VSX-27)",
			routeSizeLimit:       "a question before an upload: it changes nothing (R-VSX-027)",
		},
		OtherPackage: &formattest.OtherPackage{Name: "kit.other", Seed: holdVSIX(other)},
		View: &formattest.ViewFixture{
			Versions: viewVersions, Package: "kit.core", Prereleases: []string{"1.3.0-beta.1"}, Flagged: []string{"1.4.0"},
			NoVersionLine: "the format reads no release line: a cleanup rule names no condition over one (formats/vsx.md R-VSX-003)",
			NoDependencies: "a dependency and a pack name extensions without a range; the version's page shows them with their decisions, " +
				"and no Used by is built (formats/vsx.md R-VSX-025, H-4582)",
			RunsNothing: "nothing at the installation: an extension is the code the editor runs",
			Seed: func(h *formattest.Host) error {
				for _, v := range viewVersions {
					s := kitSpec(v, "")
					s.PreRelease = v == "1.4.0" // published for the editors' pre-release channel (Q-VSX-114)
					if err := holdVSIX(s)(h); err != nil {
						return err
					}
				}
				return nil
			},
		},
		Signatures: []formattest.SignatureCase{{
			Kind: "Open VSX registry signature", Path: sigzipPath, Body: up.Docs[sigzipPath], MediaType: mediaZip,
			Want: []formats.SignatureCandidate{{
				Object: formats.SignatureLocator{Path: sigzipPath}, SubjectPath: universal.VSIXPath(), Role: formats.SignatureRoleRegistry,
				Source: formats.SignatureSourceSibling, Location: sigzipPath, SchemeHint: formats.SignatureSchemeOpenVSXEd25519,
			}},
		}},
		GateCases: []formattest.GateCase{
			{
				Name: "a .vsix is attested and judged by no gate", Class: formats.Remote, Seed: filledVSIX(universal), Path: universal.VSIXPath(),
				Want: formats.GateNone, Attested: true,
			},
			{
				Name: "a local's .vsix is attested and judged by no gate", Class: formats.Local, Seed: publishedSpecs(universal), Path: universal.VSIXPath(),
				Want: formats.GateNone, Attested: true,
			},
			{
				Name: "a .sigzip carries a signature and is not attested", Class: formats.Remote, Seed: filledDocument(sigzipPath, up.Docs[sigzipPath]),
				Path: sigzipPath, Want: formats.GateNone,
			},
		},
		Catalogue: &formattest.CatalogueFixture{Cases: []formattest.CatalogueCase{{
			Name: "an Open VSX registry", Base: kitUpstream, Limit: 1, Documents: kitDocuments(up),
			Answers: map[string]formattest.CannedAnswer{kitSearchURL: {Status: http.StatusOK, Body: kitSearchAnswer}},
			Package: "kit.core", Absent: "kit.absent", Malformed: "kit core", Search: "kit",
		}}},
		Delivery: &formattest.DeliveryFixture{
			Remote: func() *formattest.MemRemote { return kitSearching(kitKept, kitRefused) }, Upstream: kitUpstream,
			Package: "kit.core", Refused: kitRefused, Kept: kitKept,
			Documents: kitLists,
			Listings:  []string{"api/-/search?query=kit&includeAllVersions=true"},
			Queries:   []string{"api/-/search?query=kit.core"},
			Held: &formattest.HeldFixture{
				Dropped: func() *formattest.MemRemote { return kitRemote(kitKept) },
				Hold:    heldRefused, Lists: kitLists,
			},
			Artifact: kitSpec(kitRefused, "").VSIXPath(), KeptArtifact: universal.VSIXPath(), Seed: storedUpstream(up),
			NeverStored: map[string]string{kitSpec(kitRefused, "").VSIXPath(): listGap, universal.VSIXPath(): listGap},
		},
		Probes: []string{kitSpec(kitRefused, "linux-x64").VSIXPath()},
		Merge:  virtualMerge(),
	}
}

// viewVersions are the versions the kit's view check stores, oldest arrival first: a release, a SemVer pre-release of a later one, and that
// later release.
var viewVersions = []string{"1.2.0", "1.3.0-beta.1", "1.3.0", "1.4.0"}

// TestR_VSX_001_Conformance runs the kit over the format: in memory, documents and .vsix files of under a kilobyte.
func TestR_VSX_001_Conformance(t *testing.T) {
	formattest.Run(t, New(), conformance())
}

// FuzzR_ARCH_028_Match holds Match to the kit's fuzz properties over the format's routes.
func FuzzR_ARCH_028_Match(f *testing.F) { formattest.FuzzMatch(f, New()) }
