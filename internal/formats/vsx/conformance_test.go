package vsx

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/vsx/rows"
	"github.com/guided-traffic/quader/internal/formats/vsx/vsxtest"
)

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
		if k := signer(s); k != nil {
			m.Docs[s.Dir()+s.FileName(".sigzip")] = k.Sigzip(file)
		}
	}
	m.Docs[kitKey.Path()] = kitKey.PEM()
	return m
}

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

// filledDocument stores a document as the engine stores what it fetched.
func filledDocument(path string, doc []byte) func(h *formattest.Host) error {
	return func(h *formattest.Host) error {
		_, err := h.Fill(context.Background(), formats.Path{Path: path}, mediaZip, doc, nil)
		return err
	}
}

// conformance is the fixture of the kit over the class remote, the only class of the format until VSX-11 and VSX-12.
func conformance() formattest.Fixture {
	up := kitRemote(kitKept, kitRefused)
	e := extension{ns: kitNamespace, name: kitName}
	remote := &formattest.ContentRemote{URL: kitUpstream, Upstream: func() *formattest.MemRemote { return kitRemote(kitKept, kitRefused) }}
	universal, linux := kitSpec(kitKept, ""), kitSpec(kitKept, "linux-x64")
	sigzipPath := universal.Dir() + universal.FileName(".sigzip")
	sha256Path := universal.Dir() + universal.FileName(".sha256")
	refuses := func(name, path string) formattest.ContentCase {
		return formattest.ContentCase{Name: name, Path: path, Remote: remote, Status: http.StatusNotFound}
	}
	other := vsxtest.Spec{Namespace: kitNamespace, Name: "other", Version: "0.1.0"}
	return formattest.Fixture{
		Host:    hostOptions,
		Rejects: []string{"api", "api/kit", "api/kit/core/1.0.0/files/kit.core-1.0.0.vsix", "vscode/gallery", "vscode/unpkg/kit"},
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
		Inspect: formattest.InspectZip(universal.VSIXPath(), "extension.vsixmanifest"),
		Content: []formattest.ContentCase{
			{Name: "the gallery's query", Method: http.MethodPost, Path: "vscode/gallery/extensionquery", Body: []byte(`{}`), Remote: remote, Status: http.StatusNotFound},
			refuses("the gallery's latest", "vscode/gallery/kit/core/latest"),
			refuses("the gallery's item", "vscode/item"),
			refuses("the gallery's .vsix asset", "vscode/asset/kit/core/"+kitKept+"/"+assetVSIX),
			refuses("a web resource", "vscode/unpkg/kit/core/"+kitKept+"/extension/package.json"),
			refuses("the control document", "vscode/control"),
			refuses("an extension's document", e.document()),
			refuses("a version's document", e.document()+"/"+kitKept),
			refuses("a platform's document", e.document()+"/linux-x64"),
			refuses("a platform's version document", e.document()+"/linux-x64/"+kitKept),
			{Name: "a remote's stored .vsix", Path: universal.VSIXPath(), Remote: remote, Seed: filledVSIX(universal)},
			{Name: "a remote's stored .vsix, HEAD", Method: http.MethodHead, Path: universal.VSIXPath(), Remote: remote, Seed: filledVSIX(universal)},
			{Name: "a remote's stored .vsix of a platform", Path: linux.VSIXPath(), Remote: remote, Seed: filledVSIX(linux)},
			refuses("a .vsix the upstream does not have", kitSpec("9.9.9", "").VSIXPath()),
			refuses("a .vsix of a platform the upstream does not have", kitSpec("9.9.9", "linux-x64").VSIXPath()),
			refuses("the search", "api/-/search"),
			refuses("the query", "api/-/query"),
			refuses("the query of v2", "api/v2/-/query"),
			{Name: "a remote's key", Path: kitKey.Path(), Remote: remote},
			{Name: "a remote's key, HEAD", Method: http.MethodHead, Path: kitKey.Path(), Remote: remote},
			{Name: "a remote's .sha256", Path: universal.Dir() + universal.FileName(".sha256"), Remote: remote},
			{Name: "a remote's .sigzip", Path: sigzipPath, Remote: remote},
			{Name: "a remote's .sha256 of a platform", Path: linux.Dir() + linux.FileName(".sha256"), Remote: remote},
			{Name: "a remote's .sha256, HEAD", Method: http.MethodHead, Path: universal.Dir() + universal.FileName(".sha256"), Remote: remote},
			refuses("a file read from the .vsix", universal.Dir()+"package.json"),
			refuses("a .sigzip the upstream does not list", linux.Dir()+linux.FileName(".sigzip")),
			refuses("the registry's version", "api/version"),
		},
		NoContent: map[string]string{
			routeQuery:            "the gallery's query answers from the rows with VSX-4",
			routeGalleryLatest:    "the gallery's latest answers from the rows with VSX-4",
			routeItem:             "the gallery's item answers with VSX-4",
			routeAsset:            "the gallery's assets answer with VSX-4",
			routeUnpkg:            "a file inside a .vsix answers with VSX-4",
			routeControl:          "the control document answers with VSX-7",
			routeExtension:        "the extension's document answers from the rows with VSX-5",
			routeExtensionVersion: "the extension's document answers from the rows with VSX-5",
			routeExtensionTarget:  "the extension's document answers from the rows with VSX-5",
			routeTargetVersion:    "the extension's document answers from the rows with VSX-5",
			routeSearch:           "the search answers from the rows with VSX-5",
			routeQueryV1:          "the query answers from the rows with VSX-5",
			routeQueryV2:          "the query answers from the rows with VSX-5",
			routeVersion:          "the registry's version answers with VSX-5",
		},
		Changes: []formattest.ChangeCase{
			{Name: "a remote's fill of a .vsix (OnCommit)", Package: "kit.core", Do: func(_ context.Context, h *formattest.Host) error {
				return filledVSIX(universal)(h)
			}},
			{
				Name: "a remote's fill of the .vsix of another platform (OnCommit)", Package: "kit.core", Seed: filledVSIX(universal),
				Do: func(_ context.Context, h *formattest.Host) error { return filledVSIX(linux)(h) },
			},
		},
		NoRevision: map[string]string{
			"OnItemsRemoved": "a removed .vsix leaves the version to the core's rows; the format keeps no rows of its own that a removal changes",
		},
		OtherPackage: &formattest.OtherPackage{Name: "kit.other", Seed: filledVSIX(other)},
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
				Name: "a .sigzip carries a signature and is not attested", Class: formats.Remote, Seed: filledDocument(sigzipPath, up.Docs[sigzipPath]),
				Path: sigzipPath, Want: formats.GateNone,
			},
		},
		Catalogue: &formattest.CatalogueFixture{Cases: []formattest.CatalogueCase{{
			Name: "an Open VSX registry", Base: kitUpstream, Limit: 1, Documents: kitDocuments(up),
			Package: "kit.core", Absent: "kit.absent", Malformed: "kit core", Search: "kit",
		}}},
		Delivery: &formattest.DeliveryFixture{
			Remote: func() *formattest.MemRemote { return kitRemote(kitKept, kitRefused) }, Upstream: kitUpstream,
			Package: "kit.core", Refused: kitRefused, Kept: kitKept,
			NoLists:  "the extension's documents and queries answer from the rows with VSX-4 and VSX-5; until then a remote answers the .vsix alone",
			Artifact: kitSpec(kitRefused, "").VSIXPath(), KeptArtifact: universal.VSIXPath(), Seed: storedUpstream(up),
		},
		Probes: []string{kitSpec(kitRefused, "linux-x64").VSIXPath()},
		Skip: map[formattest.Check]string{
			formattest.CheckMerge: "no virtual class yet: the merge of the gallery's and Open VSX's answers comes with VSX-12",
			formattest.CheckView:  "no package view yet: the extension's page and its versions come with VSX-9 (R-VSX-025)",
			formattest.CheckWiki:  "no wiki content yet: the README is read with the extension's page (formats/vsx.md R-VSX-025, package VSX-9)",
			formattest.CheckSetup: "no clients yet: the setup snippets of the editors are R-VSX-026's (package VSX-9)",
			formattest.CheckWriteRefusals: "no write yet: a .vsix enters a repository through a remote's fill alone until the class local's " +
				"publish (VSX-11)",
		},
	}
}

// TestR_VSX_001_Conformance runs the kit over the format: in memory, documents and .vsix files of under a kilobyte.
func TestR_VSX_001_Conformance(t *testing.T) {
	formattest.Run(t, New(), conformance())
}

// FuzzR_ARCH_028_Match holds Match to the kit's fuzz properties over the format's routes.
func FuzzR_ARCH_028_Match(f *testing.F) { formattest.FuzzMatch(f, New()) }
