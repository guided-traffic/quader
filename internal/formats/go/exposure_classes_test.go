package gomod

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// exposedModule is the module of the exposure tests: the endpoint's rule exposes it with v1.0.0 alone.
const exposedModule = "git.example.com/acme/lib"

// oneVersion is the rule of the endpoint customers: exposedModule at v1.0.0, and nothing else.
var oneVersion = authz.ExposureRuleInput{
	Name: "lib", Enabled: true, Packages: authz.PatternLists{Include: []string{exposedModule}}, Versions: authz.VersionLists{Include: []string{"v1.0.0"}},
}

// listOn answers the module's @v/list of h, on the endpoint customers with the rule oneVersion when rules is set, else on one without
// rules.
func listOn(t *testing.T, h *formattest.Host, rules bool) string {
	t.Helper()
	if rules {
		h.UseEndpoint(t, formats.EndpointFacts{Name: "customers", Rules: true, ExposureFingerprint: "fp"}, oneVersion)
	} else {
		h.UseEndpoint(t, formats.EndpointFacts{})
	}
	p, _ := listPath(exposedModule)
	resp, err := h.Serve(context.Background(), http.MethodGet, p, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Code != http.StatusOK {
		t.Fatalf("the list (rules %v): %d %s", rules, resp.Code, resp.Body)
	}
	return resp.Body.String()
}

// wantExposedList asserts that the list names v1.0.0 alone on the endpoint with rules and both versions without them.
func wantExposedList(t *testing.T, h *formattest.Host) {
	t.Helper()
	if got := listOn(t, h, true); got != "v1.0.0\n" {
		t.Errorf("the list on the endpoint with rules is %q, want v1.0.0 alone", got)
	}
	if got := listOn(t, h, false); got != "v1.0.0\nv1.1.0\n" {
		t.Errorf("the list without rules is %q, want both versions", got)
	}
}

// TestR_GO_021_ALocalListNamesOnlyWhatTheEndpointExposes: a local repository's @v/list on an endpoint whose rule exposes v1.0.0 of the
// module leaves out v1.1.0, which the same list names without rules (R-GO-021, R-EP-018, H-295's local class). Unit, the kit's
// in-memory host, two zips of a few hundred bytes; milliseconds.
func TestR_GO_021_ALocalListNamesOnlyWhatTheEndpointExposes(t *testing.T) {
	h := formattest.NewHost(New(), hostOptions())
	for _, v := range []string{"v1.0.0", "v1.1.0"} {
		if err := publish(exposedModule, v)(h); err != nil {
			t.Fatal(err)
		}
	}
	wantExposedList(t, h)
}

// TestR_GO_021_ARemoteListNamesOnlyWhatTheEndpointExposes: a remote repository's @v/list, the upstream's list of v1.0.0 and v1.1.0, names
// v1.0.0 alone on the endpoint with rules (H-295's remote class). Unit, the kit's in-memory engine, a list of two lines; milliseconds.
func TestR_GO_021_ARemoteListNamesOnlyWhatTheEndpointExposes(t *testing.T) {
	p, _ := listPath(exposedModule)
	h := remoteHost(&formattest.MemRemote{Docs: map[string][]byte{p: []byte("v1.0.0\nv1.1.0\n")}})
	wantExposedList(t, h)
}

// mergedList is the resolver of a virtual repository whose one member, it/go-local, lists v1.0.0 and v1.1.0 in the merged list.
type mergedList struct{ proceedResolver }

func (mergedList) Metadata(context.Context, *formats.Request, formats.Path, formats.PathInfo, string) (*formats.Merged, error) {
	b, err := json.Marshal(vlist{Versions: []vversion{{Version: "v1.0.0", Member: "it/go-local"}, {Version: "v1.1.0", Member: "it/go-local"}}})
	return &formats.Merged{Bytes: b}, err
}

// TestR_GO_021_AVirtualListNamesOnlyWhatTheEndpointExposes: a virtual repository's merged @v/list is filtered on the request made for
// the member each version comes from, so on the endpoint with rules it names v1.0.0 alone (H-295's virtual class). Unit, the kit's
// in-memory host and a merged list of two versions; milliseconds.
func TestR_GO_021_AVirtualListNamesOnlyWhatTheEndpointExposes(t *testing.T) {
	o := hostOptions()
	o.Class, o.RepoKey, o.Resolver = formats.Virtual, "go-all", mergedList{}
	h := formattest.NewHost(New(), o)
	member := repository.Repository{ID: "2", Name: qname.Repo{Project: "it", Key: "go-local"}, Class: repository.Local, Format: string(ID), Lifecycle: "active"}
	*h.Repo() = repository.Assemble(*h.Repo(), []repository.Repository{member}, nil, 60)
	wantExposedList(t, h)
	if strings.Contains(listOn(t, h, true), "go-local") {
		t.Error("the list on the endpoint with rules names the member")
	}
}
