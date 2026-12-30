package deb

import (
	"context"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_EP_018_AMemberPathCarriesTheMembersTagAndNotItsKey: the Filename of the merged index, members/<tag>/<path>, answers the member's
// file and names the member in Quader-Resolved-From alone; the member's key in place of the tag is no path of the repository, and the
// tag of a repository that is no active member is 404 (R-DEB-027). Milliseconds, bytes.
func TestR_EP_018_AMemberPathCarriesTheMembersTagAndNotItsKey(t *testing.T) {
	const pool = "pool/main/h/hello/hello_1.0-1_amd64.deb"
	member := repository.Repository{ID: "2", Name: qname.Repo{Project: "it", Key: "debian"}, Class: repository.Remote, Format: string(ID), Lifecycle: repository.Active}
	off := repository.Repository{ID: "3", Name: qname.Repo{Project: "it", Key: "off"}, Class: repository.Remote, Format: string(ID), Lifecycle: repository.Active, Disabled: true}
	res := poolResolver{member: formats.RepoRef{ID: 2, Name: member.Name, Class: formats.Remote, Format: ID}}
	h := formattest.NewHost(New(), formattest.HostOptions{
		Class: formats.Virtual, RepoKey: "all", Data: twinPort{twinStore: newTwin()}, Resolver: res,
		Remote: &formattest.MemRemote{Artifacts: map[string][]byte{pool: []byte("deb")}},
	})
	*h.Repo() = repository.Assemble(*h.Repo(), []repository.Repository{member, off}, nil, 60)
	if _, err := h.Serve(context.Background(), http.MethodGet, "members/debian/"+pool, nil, false); errs.KindOf(err) != errs.NotFound {
		t.Errorf("a path with the member's key: %v, want no route for it", err)
	}
	for who, want := range map[string]int{
		formats.MemberTag(2): http.StatusOK, formats.MemberTag(3): http.StatusNotFound, formats.MemberTag(4): http.StatusNotFound,
	} {
		resp, err := h.Serve(context.Background(), http.MethodGet, "members/"+who+"/"+pool, nil, false)
		if err != nil {
			t.Fatal(err)
		}
		if resp.Code != want {
			t.Errorf("members/%s/: %d, want %d", who, resp.Code, want)
		}
		if want == http.StatusOK && (resp.Body.String() != "deb" || resp.Header().Get(resolvedFromHeader) != "debian") {
			t.Errorf("the member path: %q from %q, want the file from debian", resp.Body.String(), resp.Header().Get(resolvedFromHeader))
		}
	}
}
