package rpm

import (
	"bytes"
	"context"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// oneMember plans the member as packageResolver does; no member holds a file by the virtual repository's own path.
type oneMember struct{ packageResolver }

func (oneMember) Artifact(context.Context, *formats.Request, formats.Path, formats.PathInfo, http.ResponseWriter) error {
	return errs.NotFoundBecause("no member holds the file")
}

// TestR_EP_018_AMemberPathCarriesTheMembersTagAndNotItsKey: the path of the merged primary, members/<tag>/<href> below the root, answers
// the member's bytes, and names the member in Quader-Resolved-From on an endpoint without rules alone; the member's key in place of the
// tag, and the tag of a repository that is no active member, are 404 (R-RPM-019, Q-RPM-66). Milliseconds; one package of a few hundred
// bytes.
func TestR_EP_018_AMemberPathCarriesTheMembersTagAndNotItsKey(t *testing.T) {
	a := newRemotePkg("libfoo", "1.0", "1.el10", "x86_64")
	member := repository.Repository{ID: "2", Name: qname.Repo{Project: "it", Key: "rpm-remote"}, Class: repository.Remote, Format: string(ID), Lifecycle: repository.Active}
	off := repository.Repository{ID: "3", Name: qname.Repo{Project: "it", Key: "rpm-off"}, Class: repository.Remote, Format: string(ID), Lifecycle: repository.Active, Disabled: true}
	ref := formats.RepoRef{ID: 2, Name: member.Name, Class: formats.Remote, Format: ID}
	for _, rules := range []bool{false, true} {
		o := hostOptions()
		o.Class, o.RepoKey, o.Resolver = formats.Virtual, "all", oneMember{packageResolver{member: ref}}
		o.Remote = &formattest.MemRemote{Artifacts: map[string][]byte{a.path(): a.body}}
		from := "rpm-remote"
		if rules {
			from = ""
			o.Endpoint = formats.EndpointFacts{Name: "customers", Rules: true, ExposureFingerprint: "fp"}
			o.ExposureRules = rangeRules("libfoo", ">=0")
		}
		h := formattest.NewHost(New(), o)
		*h.Repo() = repository.Assemble(*h.Repo(), []repository.Repository{member, off}, nil, 60)
		for who, want := range map[string]int{
			formats.MemberTag(2): http.StatusOK, "rpm-remote": http.StatusNotFound, formats.MemberTag(3): http.StatusNotFound,
			formats.MemberTag(4): http.StatusNotFound,
		} {
			resp, err := h.Serve(context.Background(), http.MethodGet, remoteRoot+"/members/"+who+"/"+a.href, nil, false)
			if err != nil {
				t.Fatal(err)
			}
			if resp.Code != want {
				t.Errorf("members/%s/, rules %v: %d, want %d", who, rules, resp.Code, want)
			}
			if want == http.StatusOK && (!bytes.Equal(resp.Body.Bytes(), a.body) || resp.Header().Get(resolvedFromHeader) != from) {
				t.Errorf("rules %v: %d bytes from %q, want the package from %q", rules, resp.Body.Len(), resp.Header().Get(resolvedFromHeader), from)
			}
		}
	}
}
