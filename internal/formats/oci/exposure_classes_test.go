package oci

import (
	"context"
	"encoding/hex"
	"net/http"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/oci/rows"
	"github.com/guided-traffic/quader/internal/qname"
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
}

func (g *graphTwin) ExposureGraph(context.Context, int64, string, bool, int) (rows.Graph, error) {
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
