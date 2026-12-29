package formats_test

import (
	"testing"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/formats/oci"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// openView is an exposure view that knows no members.
type openView struct{}

func (openView) Package(string) bool         { return true }
func (openView) Version(string, string) bool { return true }

// TestR_EP_018_AMembersRequestCarriesTheMembersView (formats/oci.md Q-OCI-29060): the request derived for a member of a virtual repository
// reads the endpoint's rules in the member's names, the virtual repository's own request keeps its view, and a view that knows no members
// is passed on as it is. In memory, no data, microseconds.
func TestR_EP_018_AMembersRequestCarriesTheMembersView(t *testing.T) {
	reg := catalog.NewRegistry()
	reg.Register(formats.CatalogEntry(oci.New()))
	own := repository.Repository{ID: "1", Name: qname.Repo{Project: "it", Key: "own"}, Class: repository.Local, Format: "oci"}
	hub := repository.Repository{ID: "2", Name: qname.Repo{Project: "it", Key: "hub"}, Class: repository.Remote, Format: "oci"}
	v := repository.Assemble(repository.Repository{ID: "3", Name: qname.Repo{Project: "it", Key: "all"}, Class: repository.Virtual, Format: "oci"}, []repository.Repository{own, hub}, nil, 0)
	exposed, err := authz.NewRepositoryExposure(reg, authz.ExposedRepository{Name: v.Name, Class: "virtual", Format: "oci", Members: []authz.ExposedRepository{
		{Name: own.Name, Class: "local", Format: "oci"},
		{Name: hub.Name, Class: "remote", Format: "oci", UpstreamURL: "https://registry-1.docker.io"},
	}}, []authz.ExposureRuleInput{{Name: "rule", Enabled: true, Packages: authz.PatternLists{Include: []string{"library/busybox"}}}})
	if err != nil {
		t.Fatal(err)
	}
	rq := &formats.Request{Repo: &v, Endpoint: formats.EndpointFacts{Name: "customers", Rules: true, Exposure: exposed.View()}}
	for _, c := range []struct {
		member *repository.Repository
		want   bool
	}{{&own, false}, {&hub, true}} {
		m, err := rq.Member(c.member)
		if err != nil {
			t.Fatal(err)
		}
		if got := m.Endpoint.Exposure.Package("busybox"); got != c.want {
			t.Errorf("a rule for library/busybox exposes busybox of %s: %v, want %v", c.member.Name, got, c.want)
		}
	}
	if !rq.Endpoint.Exposure.Package("busybox") {
		t.Error("the virtual repository's own request no longer admits what the Docker Hub member could serve")
	}
	rq.Endpoint.Exposure = openView{}
	if m, err := rq.Member(&own); err != nil || m.Endpoint.Exposure != (openView{}) {
		t.Errorf("a view without members became %v, %v", m.Endpoint.Exposure, err)
	}
	rq.Endpoint.Exposure = nil
	if m, err := rq.Member(&own); err != nil || m.Endpoint.Exposure != nil {
		t.Errorf("an endpoint without rules has the view %v, %v", m.Endpoint.Exposure, err)
	}
}
