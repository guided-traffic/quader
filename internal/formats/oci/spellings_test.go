package oci

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/oci/rows"
	"github.com/guided-traffic/quader/internal/qname"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/rowfilter"
)

const dockerHub = "https://registry-1.docker.io"

// officialImage is a remote of Docker Hub without a namespace prefix whose upstream holds busybox:1.36 under its canonical name, a manifest
// and its layer, with the delivery rules given (nil delivers everything).
func officialImage(t *testing.T, delivery *formattest.DeliveryRules) (*fixture, string, string) {
	t.Helper()
	layer := []byte("layer")
	man := imageManifestBytes(sha([]byte("cfg")), sha(layer))
	m := &formattest.MemRemote{
		Docs: map[string][]byte{
			TaglistPath("library/busybox"):     []byte(`{"name":"library/busybox","tags":["1.36"]}`),
			TagPath("library/busybox", "1.36"): man,
		},
		Artifacts: map[string][]byte{ManifestPath("library/busybox", sha(man)): man, BlobPath("library/busybox", sha(layer)): layer},
	}
	fx := newFixture(t, formattest.HostOptions{Class: formats.Remote, RemoteURL: dockerHub, Remote: m, Delivery: delivery})
	return fx, sha(man), sha(layer)
}

// TestR_OCI_025_AnOfficialImageIsOnePackageWhicheverSpellingIsTyped: on a Docker Hub remote without a namespace prefix a read of
// `busybox` and one of `library/busybox` are decided on the one package `library/busybox` and its paths (Q-OCI-279): every rights decision
// of the request names it, so a Bastion's response carries one package (bastion.md R-BAS-081), and the read is served.
func TestR_OCI_025_AnOfficialImageIsOnePackageWhicheverSpellingIsTyped(t *testing.T) {
	fx, man, layer := officialImage(t, nil)
	for _, typed := range []string{"busybox", "library/busybox"} {
		for _, p := range []string{"/manifests/1.36", "/manifests/" + man, "/blobs/" + layer, "/tags/list"} {
			fx.wantStatus(fx.get(typed+p), http.StatusOK, "")
			ds := fx.h.Decisions()
			if len(ds) == 0 {
				t.Fatalf("%s%s: no decision", typed, p)
			}
			for _, d := range ds {
				if d.Package != "library/busybox" || !strings.HasPrefix(d.Path, "library/busybox/") {
					t.Errorf("%s%s: a decision of %q at %q, want the package library/busybox", typed, p, d.Package, d.Path)
				}
			}
		}
	}
}

// memberGraphs is the twin with the manifest graph of each repository's names, which an endpoint's exposure decides a digest over.
type memberGraphs struct {
	*twin
	graphs map[int64]map[string]rows.Graph
}

func (g *memberGraphs) ExposureGraph(_ context.Context, repoID int64, name string, _ bool, _ int) (rows.Graph, error) {
	return g.graphs[repoID][name], nil
}

// plannedMembers is the resolution of a virtual repository with the members whose own decision admits the path, each asked on the request
// derived for it, as the virtual engine asks them.
type plannedMembers struct{ proceedResolver }

func (plannedMembers) Plan(ctx context.Context, rq *formats.Request, p formats.Path, info formats.PathInfo) (*formats.VirtualPlan, error) {
	plan := &formats.VirtualPlan{Admitted: true}
	members := rq.Repo.Members()
	for i := range members {
		mrq, err := rq.Member(&members[i])
		if err != nil {
			return nil, err
		}
		if rq.Host.Authorize(ctx, mrq, formats.Target{Package: info.Package, Version: info.Version, Path: p.Path, Actions: []formats.Action{formats.ActionRead}}) != nil {
			continue
		}
		pm := formats.PlannedMember{Member: mrq.RepoRef(), Tier: formats.TierLocal, Position: i}
		if members[i].Class == repository.Remote {
			pm.Tier, pm.MayFill = formats.TierRemote, true
		}
		plan.Members = append(plan.Members, pm)
	}
	return plan, nil
}

// heldImage is one image a member holds: its name there, the tag it has beside "1", its manifest, its layer and its one referrer.
type heldImage struct {
	name, tag, manifest, layer, referrer string
}

// sameNamedImages is a virtual repository over a local repository that holds busybox and library/busybox, two images, and a remote of
// Docker Hub whose upstream holds the official image; every image has the tag 1 and one tag of its own.
func sameNamedImages(t *testing.T) (*fixture, map[string]heldImage) {
	t.Helper()
	cat := catalog.NewRegistry()
	cat.Register(formats.CatalogEntry(New()))
	build := func(id int64, key string, class repository.Class, cfg string) repository.Repository {
		r, err := repository.Build(id, 1, qname.Repo{Project: "it", Key: key}, class, string(ID), []byte(cfg), cat)
		if err != nil {
			t.Fatal(err)
		}
		r.ID, r.Lifecycle = strconv.FormatInt(id, 10), repository.Active
		return r
	}
	images := map[string]heldImage{}
	graphs := map[int64]map[string]rows.Graph{2: {}, 3: {}}
	hold := func(origin string, repo int64, name string) (heldImage, []byte, []byte) {
		layer := []byte("layer of " + origin)
		man := imageManifestBytes(sha([]byte("{}")), sha(layer))
		img := heldImage{name: name, tag: origin, manifest: sha(man), layer: sha(layer), referrer: sha([]byte("signature of " + origin))}
		images[origin] = img
		d, _ := digestFromText(img.manifest)
		c, _ := digestFromText(sha([]byte("{}")))
		l, _ := digestFromText(img.layer)
		s, _ := digestFromText(img.referrer)
		graphs[repo][name] = rows.Graph{
			Manifests: []rows.GraphManifest{{Digest: d}, {Digest: s, Subject: &d}},
			Edges:     []rows.GraphEdge{{From: d, To: c, Kind: rows.KindBlob}, {From: d, To: l, Kind: rows.KindBlob}},
			Tags:      []rows.GraphTag{{Tag: "1", Digest: d}, {Tag: origin, Digest: d}},
		}
		return img, man, layer
	}
	official, man, layer := hold("official", 2, "library/busybox")
	mem := &formattest.MemRemote{
		Docs: map[string][]byte{
			TaglistPath(official.name):  []byte(`{"name":"library/busybox","tags":["1","official"]}`),
			TagPath(official.name, "1"): man, TagPath(official.name, "official"): man,
		},
		Artifacts: map[string][]byte{ManifestPath(official.name, official.manifest): man, BlobPath(official.name, official.layer): layer},
		Queries: func(_ context.Context, _ *formats.Request, q formats.Query) (*formats.QueryResult, error) {
			list := ""
			if q.Path.Path == official.name+"/"+wordReferrers+"/"+official.manifest {
				list = `{"mediaType":"` + ctImage + `","digest":"` + official.referrer + `","size":2}`
			}
			return &formats.QueryResult{Body: []byte(`{"schemaVersion":2,"mediaType":"` + ctIndex + `","manifests":[` + list + `]}`)}, nil
		},
	}
	tw := newTwin()
	h := formattest.NewHost(New(), formattest.HostOptions{
		Class: formats.Virtual, RepoKey: "docker-all", Remote: mem, Resolver: plannedMembers{}, Data: &memberGraphs{twin: tw, graphs: graphs},
		Members: []repository.Repository{
			build(3, "docker-own", repository.Local, `{}`), build(2, "docker-hub", repository.Remote, `{"remote":{"url":"`+dockerHub+`"}}`),
		},
	})
	tw.host = h
	fx := &fixture{t: t, f: New(), h: h, twin: tw}
	for origin, name := range map[string]string{"short": "busybox", "full": "library/busybox"} {
		img, man, layer := hold(origin, 3, name)
		fx.blob(name, []byte("{}"))
		fx.blob(name, layer)
		h.PutItem(ManifestPath(name, img.manifest), ctImage, man)
		d, _ := digestFromText(img.manifest)
		for _, tag := range []string{"1", origin} {
			h.PutItem(TagPath(name, tag), ctImage, man)
			tw.putTag(name, tag, d)
		}
		s, _ := digestFromText(img.referrer)
		tw.manifests[mkey{3, name, d}] = rows.Manifest{Name: name, Digest: d, MediaType: ctImage, Size: int64(len(man))}
		tw.manifests[mkey{3, name, s}] = rows.Manifest{Name: name, Digest: s, MediaType: ctImage, Subject: &d, Size: 2}
	}
	return fx, images
}

// TestR_OCI_027_AnOfficialImageAndALocalImageOfTheSameNameThroughAVirtualRepository (Q-OCI-29060, endpoints.md R-EP-013): a local member
// holds busybox and library/busybox, a Docker Hub member the official image. A rule of the virtual repository is read in the names of the
// member it decides: the local repository's two images are two packages, the official image is one under both names. The table names the
// images that a pull of each typed name finds, the one the tag 1 is served from first; the manifest by digest, the layer, the tags list
// and the referrers come from the same members, and an image the rule hides is answered as one no member holds. The kit's host in memory, bodies of bytes, milliseconds.
func TestR_OCI_027_AnOfficialImageAndALocalImageOfTheSameNameThroughAVirtualRepository(t *testing.T) {
	include := func(p string) authz.PatternLists { return authz.PatternLists{Include: []string{p}} }
	exclude := func(p string) authz.PatternLists {
		return authz.PatternLists{Include: []string{"**"}, Exclude: []string{p}}
	}
	for _, c := range []struct {
		rule        string
		packages    authz.PatternLists
		short, full []string
	}{
		{"everything", include("**"), []string{"short", "official"}, []string{"full", "official"}},
		{"include busybox", include("busybox"), []string{"short", "official"}, []string{"official"}},
		{"include library/busybox", include("library/busybox"), []string{"official"}, []string{"full", "official"}},
		{"exclude busybox", exclude("busybox"), nil, []string{"full"}},
		{"exclude library/busybox", exclude("library/busybox"), []string{"short"}, nil},
	} {
		t.Run(c.rule, func(t *testing.T) {
			fx, images := sameNamedImages(t)
			fx.h.UseEndpoint(t, formats.EndpointFacts{Name: "customers", Rules: true}, authz.ExposureRuleInput{Name: "r", Enabled: true, Packages: c.packages, Prereleases: true})
			for typed, found := range map[string][]string{"busybox": c.short, "library/busybox": c.full} {
				fx.wantImages(typed, images, found)
			}
		})
	}
}

// wantImages asserts that every pull of the name finds the images of found and no other, the tag 1 from the first of them.
func (fx *fixture) wantImages(typed string, images map[string]heldImage, found []string) {
	fx.t.Helper()
	tag, list := fx.get(typed+"/manifests/1"), fx.get(typed+"/tags/list")
	if len(found) == 0 {
		fx.wantStatus(tag, http.StatusNotFound, "")
		fx.wantStatus(list, http.StatusNotFound, "")
	} else {
		fx.wantStatus(tag, http.StatusOK, "")
		if got := sha(tag.Body.Bytes()); got != images[found[0]].manifest {
			fx.t.Errorf("%s:1 is %s, want the image %s", typed, got, found[0])
		}
		var doc tagsDoc
		if err := json.Unmarshal(list.Body.Bytes(), &doc); err != nil {
			fx.t.Fatal(err)
		}
		if want := append([]string{"1"}, slices.Sorted(slices.Values(found))...); !slices.Equal(doc.Tags, want) {
			fx.t.Errorf("the tags of %s are %v, want %v", typed, doc.Tags, want)
		}
	}
	for origin, img := range images {
		status := http.StatusNotFound
		if slices.Contains(found, origin) {
			status = http.StatusOK
		}
		for _, p := range []string{"/manifests/" + img.manifest, "/blobs/" + img.layer} {
			if resp := fx.get(typed + p); resp.Code != status {
				fx.t.Errorf("%s%s of the image %s: %d, want %d: %s", typed, p, origin, resp.Code, status, resp.Body)
			} else if none := fx.get(typed + p[:strings.LastIndex(p, "/")+1] + sha([]byte("nothing"))); status != http.StatusOK && none.Body.String() != resp.Body.String() {
				fx.t.Errorf("%s%s of the image %s is answered %s, a digest no member holds %s", typed, p, origin, resp.Body, none.Body)
			}
		}
		refs := fx.get(typed + "/referrers/" + img.manifest)
		if got := strings.Contains(refs.Body.String(), img.referrer); got != (status == http.StatusOK) {
			fx.t.Errorf("%s: the referrers of the image %s name its signature: %v, want %v: %d %s", typed, origin, got, status == http.StatusOK, refs.Code, refs.Body)
		}
	}
}

// TestR_OCI_038_ARuleOfEitherSpellingDecidesAnOfficialImage: a delivery rule written for `busybox` or for `library/busybox`, a package
// rule or a section, admits or refuses the official image in both spellings (Q-OCI-279), its manifest, tags list and layer alike:
// a block of the short name refuses a pull of the canonical one, and an allow-list that names the short name delivers a pull of either.
func TestR_OCI_038_ARuleOfEitherSpellingDecidesAnOfficialImage(t *testing.T) {
	for _, c := range []struct {
		name   string
		rules  *formattest.DeliveryRules
		status int
	}{
		{"a block of the short name", &formattest.DeliveryRules{Mode: rc.AllExceptBlocked, Rules: []rules.Rule{{Kind: rc.KindPackage, Name: "busybox", Effect: rc.Block}}}, http.StatusForbidden},
		{"a block of the canonical name", &formattest.DeliveryRules{Mode: rc.AllExceptBlocked, Rules: []rules.Rule{{Kind: rc.KindPackage, Name: "library/busybox", Effect: rc.Block}}}, http.StatusForbidden},
		{"a blocking section of the short name", &formattest.DeliveryRules{Mode: rc.AllExceptBlocked, Rules: []rules.Rule{{Kind: rc.KindSection, Pattern: "busy*", Effect: rc.Block}}}, http.StatusForbidden},
		{"an allow-list of the short name", &formattest.DeliveryRules{Mode: rc.OnlyAllowed, Rules: []rules.Rule{{Kind: rc.KindPackage, Name: "busybox", Effect: rc.Allow}}}, http.StatusOK},
		{"an allowing section of the short name", &formattest.DeliveryRules{Mode: rc.OnlyAllowed, Rules: []rules.Rule{{Kind: rc.KindSection, Pattern: "busy*", Effect: rc.Allow}}}, http.StatusOK},
	} {
		t.Run(c.name, func(t *testing.T) {
			fx, _, layer := officialImage(t, c.rules)
			for _, typed := range []string{"busybox", "library/busybox"} {
				for _, p := range []string{"/manifests/1.36", "/tags/list", "/blobs/" + layer} {
					if resp := fx.get(typed + p); resp.Code != c.status {
						t.Errorf("%s%s: %d %s, want %d", typed, p, resp.Code, resp.Body, c.status)
					}
				}
			}
		})
	}
}

// Mechanism of R-OCI-025: the two spellings of a name and the canonical one, on Docker Hub without a namespace prefix only.
func TestNameSpellingsNameTheCanonicalSpellingFirst(t *testing.T) {
	f := New()
	for _, c := range []struct{ url, name, canonical, other string }{
		{dockerHub, "busybox", "library/busybox", "busybox"},
		{dockerHub, "library/busybox", "library/busybox", "busybox"},
		{dockerHub, "bitnami/redis", "bitnami/redis", ""},
		{dockerHub, "library/team/app", "library/team/app", ""},
		{dockerHub + "/bitnami", "redis", "redis", ""},
		{"https://ghcr.io", "busybox", "busybox", ""},
	} {
		canonical, other := f.NameSpellings(c.url, c.name)
		if canonical != c.canonical || other != c.other {
			t.Errorf("NameSpellings(%q, %q) = %q, %q; want %q, %q", c.url, c.name, canonical, other, c.canonical, c.other)
		}
	}
}

// TestR_OCI_025_TheRulesOfTheOtherSpellingGiveWhatNameSpellingsGives: the rules a listing's statement applies (NameSpellingRewrite,
// api-and-ui.md Q-API-489) give every name the other spelling NameSpellings gives it, on Docker Hub without and with a namespace prefix,
// on another upstream and on none.
func TestR_OCI_025_TheRulesOfTheOtherSpellingGiveWhatNameSpellingsGives(t *testing.T) {
	f := &Format{}
	for _, up := range []string{dockerHub, dockerHub + "/bitnami", "https://ghcr.io", ""} {
		rules := rowfilter.Repo{Spelling: f.NameSpellingRewrite(up)}
		if rules.Spelling == nil {
			t.Fatalf("%q: no rules", up)
		}
		for _, name := range []string{"busybox", "library/busybox", "library/a/b", "acme/tool", "library", "a.b-c_d"} {
			canonical, other := f.NameSpellings(up, name)
			want := other
			if other != "" && name != canonical {
				want = canonical
			}
			got, _ := rules.OtherSpelling(name)
			if got != want {
				t.Errorf("%q on %q: the rules give %q, NameSpellings %q", name, up, got, want)
			}
		}
	}
}
