package conan

import (
	"context"
	"crypto/sha256"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conan/conantest"
	"github.com/guided-traffic/quader/internal/formats/conan/manifest"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// manifestGap is what a remote answers for a file whose revision's manifest could not be stored (kit check 43).
const manifestGap = "503 unavailable: the fill check reads the manifest the object store did not take (remote-repositories.md H-5309)"

// The kit's upstream of the class remote (R-CONAN-017 to R-CONAN-019): a Conan remote in ConanCenter's form that holds one package with the
// version the delivery checks keep and the one they refuse, a recipe revision of a few hundred bytes each and one binary.

const (
	kitUpstream = "https://conan.kit.test/"
	kitPackage  = "kit_core"
	kitKept     = "1.2.0"
	kitRefused  = "1.9.7"
	kitTime     = "2026-12-01T10:00:00.250+0000"
)

func kitRecipe(v string) conantest.Revision { return conantest.Recipe(kitPackage+"/"+v, "one") }

func kitReference(v string) string { return "v2/conans/" + kitPackage + "/" + v + "/_/_" }

// kitRemote is the fake upstream, whose search names the versions given; the files and the answers of both versions stay.
func kitRemote(versions ...string) *formattest.MemRemote {
	m := &formattest.MemRemote{Docs: map[string][]byte{}, Artifacts: map[string][]byte{}}
	hold := func(dir string, d conantest.Dated, r conantest.Revision) {
		m.Docs[dir+"/latest"], m.Docs[dir+"/revisions"] = conantest.LatestJSON(d), conantest.RevisionsJSON(d)
		m.Docs[r.Dir()+"/files"] = conantest.FilesJSON(r)
		for _, f := range r.Files {
			m.Artifacts[r.Stored(f.Name)] = f.Data
		}
	}
	for _, v := range []string{kitKept, kitRefused} {
		r := kitRecipe(v)
		hold(kitReference(v), conantest.Dated{Revision: r.RRev, Time: kitTime}, r)
		b := conantest.Binary(r, "Linux", "one")
		hold(r.Dir()+"/packages/"+b.PkgID, conantest.Dated{Revision: b.PRev, Time: kitTime}, b)
		m.Docs[r.Dir()+"/search"], m.Docs[kitReference(v)+"/search"] = conantest.BinariesJSON(b), conantest.BinariesJSON(b)
	}
	refs := make([]string, len(versions))
	for i, v := range versions {
		refs[i] = kitPackage + "/" + v
	}
	m.Queries = func(context.Context, *formats.Request, formats.Query) (*formats.QueryResult, error) {
		return &formats.QueryResult{ContentType: mediaJSON, Body: conantest.ResultsJSON(refs...)}, nil
	}
	// The search of the name, as a mirror pass reads it (the package's document, which UpstreamRequest asks as q=<name>/*).
	m.Docs[pathSearch+"/"+kitPackage] = conantest.ResultsJSON(refs...)
	return m
}

// droppedRemote is the fake upstream after it dropped the refused version: the search does not name it and its answers are 404.
func droppedRemote() *formattest.MemRemote {
	m := kitRemote(kitKept)
	for p := range m.Docs {
		if strings.HasPrefix(p, kitReference(kitRefused)+"/") {
			delete(m.Docs, p)
		}
	}
	return m
}

// storedUpstream tells the twin what the remote's blobs hold once the engine stored it: the upstream's documents and its files, which the
// fill of a file reads its revision's time and manifest from.
func storedUpstream(m *formattest.MemRemote) func(h *formattest.Host) error {
	return func(h *formattest.Host) error {
		tw, ok := h.FormatData(ID).(*twin)
		if !ok {
			return errors.New("the host's data port is no twin")
		}
		tw.mu.Lock()
		defer tw.mu.Unlock()
		for p, b := range m.Docs {
			tw.documents[p] = b
		}
		for p, b := range m.Artifacts {
			tw.contents[p] = b
		}
		return nil
	}
}

// storedDocuments is storedUpstream without a file, for a remote that stores none (R-REPO-044).
func storedDocuments(m *formattest.MemRemote) func(h *formattest.Host) error {
	return storedUpstream(&formattest.MemRemote{Docs: m.Docs})
}

// holdRefused stores what the remote holds of the refused version once an install fetched its recipe.
func holdRefused(h *formattest.Host) error {
	ctx := context.Background()
	r := kitRecipe(kitRefused)
	st := h.FormatData(ID).(*twin)
	key := location{ref: r.Ref, rrev: r.RRev}.key(h.Ref().ID)
	row, err := st.TakeRevision(ctx, nil, key)
	if err != nil {
		return err
	}
	const item = 1 << 40 // of no other file of the host
	f := r.File(manifest.FileName)
	sum := sha256.Sum256(f.Data)
	st.note(item, r.Stored(f.Name), sum[:], int64(len(f.Data)))
	if err := st.PutFile(ctx, nil, row.ID, item, f.Name); err != nil {
		return err
	}
	at, _ := parseTime(kitTime)
	return st.Complete(ctx, nil, row.ID, at, nil, nil)
}

// remoteConformance adds the class remote's fixtures to the kit's: check 4 (a document stored as it came), 22 (the lookup by exact name and the search of a part of a name), 23 and
// 24 (the delivery rules and a held version over the recipe search) and 28 (what a download ahead stores of a version).
func remoteConformance(fx *formattest.Fixture) {
	up := kitRemote(kitKept, kitRefused)
	search := pathSearch + "?q=" + url.QueryEscape(kitPackage+"/*")
	latest := kitReference(kitKept) + "/latest"
	recipe, refused := kitRecipe(kitKept), kitRecipe(kitRefused)
	fx.Remote = &formattest.RemoteFixture{
		Upstream: kitUpstream,
		Identity: "the remote serves no upstream answer as it came: the handlers render each anew with what the remote holds (R-CONAN-017)",
		Docs:     []formattest.RemoteDoc{{Name: "a reference's latest revision", Path: latest, Body: up.Docs[latest]}},
	}
	fx.Probes = []string{refused.Path("conanfile.py")}
	fx.Catalogue = &formattest.CatalogueFixture{Cases: []formattest.CatalogueCase{{
		Name: "a Conan remote", Base: kitUpstream, Limit: 1, Documents: up.Docs, Package: kitPackage, Absent: "kit_absent", Malformed: "Kit Core",
		Search: "kit",
		Answers: map[string]formattest.CannedAnswer{
			kitUpstream + search: {
				Body: conantest.ResultsJSON(kitPackage+"/1.0.0", kitPackage+"/"+kitKept, kitPackage+"/"+kitRefused), Header: http.Header{"Content-Type": {mediaJSON}},
			},
			// The search of a part of a name: the references of three names, in the upstream's order.
			kitUpstream + pathSearch + "?q=%2Akit%2A": {
				Body:   conantest.ResultsJSON("kitchen/0.3.0", kitPackage+"/1.0.0", kitPackage+"/"+kitKept, "kit_extras/2.1.0@acme/stable"),
				Header: http.Header{"Content-Type": {mediaJSON}},
			},
		},
	}}}
	fx.Delivery = &formattest.DeliveryFixture{
		Remote:   func() *formattest.MemRemote { return kitRemote(kitKept, kitRefused) },
		Upstream: kitUpstream, Package: kitPackage, Refused: kitRefused, Kept: kitKept,
		Listings: []string{search}, Queries: []string{search, pathSearch + "?q=" + kitPackage}, Seed: storedUpstream(up), PassSeed: storedDocuments(up),
		Artifact: refused.Path("conanfile.py"), KeptArtifact: recipe.Path("conanfile.py"),
		Held: &formattest.HeldFixture{
			Dropped: droppedRemote, Hold: holdRefused, Lists: []string{search},
			Gone: kitReference(kitRefused) + "/latest",
		},
		NeverStored: map[string]string{
			refused.Path("conanfile.py"): manifestGap, recipe.Path("conanfile.py"): manifestGap,
		},
	}
	remote := &formattest.ContentRemote{URL: kitUpstream, Upstream: func() *formattest.MemRemote { return kitRemote(kitKept, kitRefused) }}
	binary := conantest.Binary(recipe, "Linux", "one")
	content := func(name, path string, status int) formattest.ContentCase {
		return formattest.ContentCase{Name: "a remote's " + name, Path: path, Remote: remote, Seed: storedUpstream(up), Status: status}
	}
	fx.Content = append(fx.Content,
		content("recipe search", search, 0), content("latest recipe revision", latest, 0),
		content("recipe revisions", kitReference(kitKept)+"/revisions", 0), content("files of a recipe revision", recipe.Dir()+"/files", 0),
		content("binaries", recipe.Dir()+"/search", 0), content("binaries of a reference", kitReference(kitKept)+"/search", 0),
		content("latest package revision", recipe.Dir()+"/packages/"+binary.PkgID+"/latest", 0),
		content("files of a package revision", binary.Dir()+"/files", 0),
		content("revisions of a reference the upstream does not have", "v2/conans/kit_core/9.9.9/_/_/revisions", http.StatusNotFound),
	)
}
