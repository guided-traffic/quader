package oci

import (
	"context"
	"encoding/hex"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/oci/rows"
	"github.com/guided-traffic/quader/internal/qname"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
	"github.com/guided-traffic/quader/internal/repository"
)

// The image of the exposure tests: app with the tags 1.0 and 2.0 and a cosign signature tag of each. The endpoint's rule exposes app at
// 1.0 (appAt1); the grants refuse the tag 2.0 on every endpoint (exposedAllow), and what follows a digest, the signature tag of 2.0, is
// the format's own filter (exposedMask over the image's graph).
var (
	exposedA, exposedB = digestN(0xa1), digestN(0xb2)
	sigA, sigB         = digestN(0xa3), digestN(0xb4)
	sigTagA            = "sha256-" + hex.EncodeToString(exposedA[:]) + ".sig"
	sigTagB            = "sha256-" + hex.EncodeToString(exposedB[:]) + ".sig"
	exposedTags        = []string{"1.0", "2.0", sigTagA, sigTagB}
)

// exposedGraph is the manifest graph of app that the store gives the exposure: each tag's manifest.
func exposedGraph() rows.Graph {
	return rows.Graph{
		Manifests: []rows.GraphManifest{{Digest: exposedA}, {Digest: exposedB}, {Digest: sigA}, {Digest: sigB}},
		Tags: []rows.GraphTag{
			{Tag: "1.0", Digest: exposedA}, {Tag: "2.0", Digest: exposedB}, {Tag: sigTagA, Digest: sigA}, {Tag: sigTagB, Digest: sigB},
		},
	}
}

// graphTwin is the twin with the exposure's read of an image name's graph.
type graphTwin struct {
	*twin
	graph rows.Graph
	// read counts the reads of the graph.
	read int
}

func (g *graphTwin) ExposureGraph(context.Context, int64, string, bool, int) (rows.Graph, error) {
	g.read++
	return g.graph, nil
}

// appAt1 is the endpoint's rule: app, at 1.0.
var appAt1 = authz.ExposureRuleInput{
	Name: "app", Enabled: true, Packages: authz.PatternLists{Include: []string{"app"}}, Versions: authz.VersionLists{Include: []string{"1.0"}},
	Prereleases: true,
}

// exposedAllow is the grants' answer for a tag that is a version: 2.0 is refused, as appAt1 hides it. It answers so with and without
// rules, so that what the endpoint changes is the format's own filter.
func exposedAllow(t formats.Target) error {
	if t.Path == TagPath("app", "2.0") {
		return errs.E(errs.NotFound, errs.CodeNotFound, "The resource does not exist.")
	}
	return nil
}

// exposedHost is a host of the class over graphTwin; the twin holds the tags for a local repository.
func exposedHost(class formats.Class, mods ...func(*formattest.HostOptions)) (*formattest.Host, *twin) {
	tw := newTwin()
	o := formattest.HostOptions{Class: class, Data: &graphTwin{twin: tw, graph: exposedGraph()}, Resolver: proceedResolver{}, Allow: exposedAllow}
	for _, m := range mods {
		m(&o)
	}
	h := formattest.NewHost(New(), o)
	tw.host = h
	return h, tw
}

// tagsOn answers app's tags list of h, on the endpoint customers with appAt1 when rules is set, else on one without rules.
func tagsOn(t *testing.T, h *formattest.Host, rules bool) []string {
	t.Helper()
	if rules {
		h.UseEndpoint(t, formats.EndpointFacts{Name: "customers", Rules: true, ExposureFingerprint: "fp"}, appAt1)
	} else {
		h.UseEndpoint(t, formats.EndpointFacts{})
	}
	resp, err := h.Serve(context.Background(), http.MethodGet, "app/tags/list", nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Code != http.StatusOK {
		t.Fatalf("the tags list (rules %v): %d %s", rules, resp.Code, resp.Body)
	}
	_, tags := tagsOf(t, resp)
	return tags
}

// wantExposedTags asserts that the tags list leaves out the signature tag of 2.0 on the endpoint with rules and names it without them.
func wantExposedTags(t *testing.T, h *formattest.Host) {
	t.Helper()
	if got, want := tagsOn(t, h, true), []string{"1.0", sigTagA}; !slices.Equal(got, want) {
		t.Errorf("the tags list on the endpoint with rules is %v, want %v", got, want)
	}
	if got, want := tagsOn(t, h, false), []string{"1.0", sigTagA, sigTagB}; !slices.Equal(got, want) {
		t.Errorf("the tags list without rules is %v, want %v", got, want)
	}
}

// TestR_OCI_057_ALocalTagsListNamesOnlyWhatTheEndpointExposes: a local repository's tags list on an endpoint whose rule exposes app at 1.0
// leaves out the signature tag of 2.0, whose subject no exposed tag reaches, and keeps 1.0's (R-OCI-057, R-EP-018, H-295's local class).
// Unit, the twin's tags and a graph of four manifests; milliseconds.
func TestR_OCI_057_ALocalTagsListNamesOnlyWhatTheEndpointExposes(t *testing.T) {
	h, tw := exposedHost(formats.Local)
	for _, g := range exposedGraph().Tags {
		tw.putTag("app", g.Tag, g.Digest)
	}
	wantExposedTags(t, h)
}

// TestR_OCI_057_ARemoteTagsListNamesOnlyWhatTheEndpointExposes: a remote repository's tags list, cut from the stored document of the
// upstream, is filtered as a local one's (H-295's remote class). Unit, the kit's in-memory engine and a list of four tags; milliseconds.
func TestR_OCI_057_ARemoteTagsListNamesOnlyWhatTheEndpointExposes(t *testing.T) {
	h, _ := exposedHost(formats.Remote, func(o *formattest.HostOptions) {
		o.Remote = &formattest.MemRemote{Docs: map[string][]byte{TaglistPath("app"): taglistDoc("app", exposedTags...)}}
	})
	wantExposedTags(t, h)
}

// TestR_OCI_057_AVirtualTagsListNamesOnlyWhatTheEndpointExposes: a virtual repository's merged tags list over a remote member is filtered
// on the request made for the member (H-295's virtual class). Unit, the kit's in-memory engine and a list of four tags; milliseconds.
func TestR_OCI_057_AVirtualTagsListNamesOnlyWhatTheEndpointExposes(t *testing.T) {
	member := repository.Repository{ID: "2", Name: qname.Repo{Project: "it", Key: "docker-hub"}, Class: repository.Remote, Format: string(ID), Lifecycle: "active"}
	h, _ := exposedHost(formats.Virtual, func(o *formattest.HostOptions) {
		o.RepoKey = "docker-all"
		o.Remote = &formattest.MemRemote{Docs: map[string][]byte{TaglistPath("app"): taglistDoc("app", exposedTags...)}}
		o.Resolver = remoteMemberResolver{member: formats.RepoRef{ID: 2, Name: member.Name, Class: formats.Remote, Format: ID}}
	})
	*h.Repo() = repository.Assemble(*h.Repo(), []repository.Repository{member}, nil, 60)
	wantExposedTags(t, h)
}

// TestR_EP_018_AVirtualRepositorysRefusedDocumentsNameNoMemberOnAnEndpointWithRules: the image name is blocked by the delivery rules of the
// only member; what the virtual repository answers for its referrers, its tags and a manifest names that member on an endpoint without
// rules at most, and never on one with them. Unit, the kit's in-memory engine and a list of four tags; milliseconds.
func TestR_EP_018_AVirtualRepositorysRefusedDocumentsNameNoMemberOnAnEndpointWithRules(t *testing.T) {
	member, err := repository.WithRules(
		repository.Repository{ID: "2", Name: qname.Repo{Project: "it", Key: "docker-hub"}, Class: repository.Remote, Format: string(ID), Lifecycle: "active"},
		rc.AllExceptBlocked, []rules.Rule{{Kind: rc.KindPackage, Name: "app", Effect: rc.Block}}, rules.Canon{},
	)
	if err != nil {
		t.Fatal(err)
	}
	h, _ := exposedHost(formats.Virtual, func(o *formattest.HostOptions) {
		o.RepoKey = "docker-all"
		o.Remote = &formattest.MemRemote{Docs: map[string][]byte{TaglistPath("app"): taglistDoc("app", exposedTags...)}}
		o.Resolver = remoteMemberResolver{member: formats.RepoRef{ID: 2, Name: member.Name, Class: formats.Remote, Format: ID}}
	})
	*h.Repo() = repository.Assemble(*h.Repo(), []repository.Repository{member}, nil, 60)
	h.UseEndpoint(t, formats.EndpointFacts{Name: "customers", Rules: true, ExposureFingerprint: "fp"}, appAt1)
	for path, code := range map[string]int{
		"app/referrers/" + digestText(exposedA): http.StatusForbidden, "app/manifests/1.0": http.StatusForbidden, "app/tags/list": 0,
	} {
		resp, err := h.Serve(context.Background(), http.MethodGet, path, nil, false)
		if err != nil {
			t.Fatal(err)
		}
		if code != 0 && resp.Code != code || strings.Contains(resp.Body.String(), "docker-hub") {
			t.Errorf("%s: %d %s, want %d and no member's name", path, resp.Code, resp.Body, code)
		}
	}
}

// TestR_OCI_057_AStoredPathIsExposedAsTheProtocolAnswersIt: what the raw view of the files asks of a stored path (formats.PathExposer) is
// the protocol's answer for the digest or the tag it names, a layer of a hidden tag included, from the set the protocol kept: the graph is
// read once for both. The tags list a remote stores, which names every tag, is not exposed as a file, and neither is a digest or any path
// of an image name no rule names. Unit, a graph of four manifests and two layers; milliseconds.
func TestR_OCI_057_AStoredPathIsExposedAsTheProtocolAnswersIt(t *testing.T) {
	ctx := context.Background()
	layerA, layerB := digestN(0xc1), digestN(0xc2)
	graph := exposedGraph()
	graph.Edges = []rows.GraphEdge{{From: exposedA, To: layerA, Kind: "layer"}, {From: exposedB, To: layerB, Kind: "layer"}}
	tw := newTwin()
	data := &graphTwin{twin: tw, graph: graph}
	h := formattest.NewHost(New(), formattest.HostOptions{Class: formats.Local, Data: data, Resolver: proceedResolver{}, Allow: exposedAllow})
	tw.host = h
	h.UseEndpoint(t, formats.EndpointFacts{Name: "customers", Rules: true, ExposureFingerprint: "fp"}, appAt1)
	rq, err := h.NewRequest(ctx, http.MethodGet, "app/tags/list", nil)
	if err != nil {
		t.Fatal(err)
	}
	v := viewOf(rq)
	manifest := func(d [32]byte) string { return ManifestPath("app", digestText(d)) }
	blob := func(d [32]byte) string { return BlobPath("app", digestText(d)) }
	cases := []struct {
		path, ref string // ref is what the protocol names; "" where it has no such road
		hidden    bool
	}{
		{manifest(exposedA), digestText(exposedA), false},
		{manifest(sigA), digestText(sigA), false},
		{blob(layerA), digestText(layerA), false},
		{TagPath("app", "1.0"), "1.0", false},
		{TagPath("app", sigTagA), sigTagA, false},
		{manifest(exposedB), digestText(exposedB), true},
		{manifest(sigB), digestText(sigB), true},
		{blob(layerB), digestText(layerB), true},
		{TagPath("app", sigTagB), sigTagB, true},
		{TaglistPath("app"), "", true},
		{BlobPath("other", digestText(layerA)), "", true},
		{BlobPath("app", "sha256:short"), "", true},
	}
	paths := make([]string, len(cases))
	for i, c := range cases {
		paths[i] = c.path
		if c.ref == "" {
			continue
		}
		if hidden, err := v.hiddenReference(ctx, "app", c.ref); err != nil || hidden != c.hidden {
			t.Errorf("the protocol hides %s: %v (%v), want %v", c.ref, hidden, err, c.hidden)
		}
	}
	exposer := formats.CapabilitiesOf(New()).PathExposer
	if exposer == nil {
		t.Fatal("the format implements no formats.PathExposer")
	}
	got, err := exposer.Unexposed(ctx, h, v.q, paths)
	if err != nil {
		t.Fatal(err)
	}
	for i, c := range cases {
		if got[i] != c.hidden {
			t.Errorf("the file %s is hidden: %v, want %v", c.path, got[i], c.hidden)
		}
	}
	if data.read != 1 {
		t.Errorf("the graph was read %d times, want once for both roads", data.read)
	}
}
