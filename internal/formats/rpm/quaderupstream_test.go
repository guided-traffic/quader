package rpm

import (
	"bytes"
	"context"
	"net/http"
	"net/url"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// upstreamMemberPkg is a package as another Quader's virtual repository lists it: below members/<tag of its own member>/.
func upstreamMemberPkg() remotePkg {
	p := newRemotePkg("libfoo", "1.0", "1.el10", "x86_64")
	p.href = "members/" + formats.MemberTag(77) + "/" + p.href
	return p
}

// TestR_RPM_015_AMemberPathOfTheUpstreamIsAPathOfTheRemote: the merged primary of another Quader's virtual repository names its packages
// below members/<tag>/; a remote asks that path of its upstream, holds the file to its row's checksum, reads its signatures as a package's
// and serves it, and a HEAD of it is a probe of its version. Nothing else below members/ is asked. Unit, milliseconds, under 10 KB.
func TestR_RPM_015_AMemberPathOfTheUpstreamIsAPathOfTheRemote(t *testing.T) {
	a := upstreamMemberPkg()
	u, _ := url.Parse(remoteUpstream + "/")
	req, err := remoteAdapter{}.UpstreamRequest(context.Background(), formats.RemoteContext{Upstream: u}, formats.Path{Path: a.path()}, "")
	if err != nil {
		t.Errorf("UpstreamRequest: %v", err)
	} else if req.URL.String() != remoteUpstream+"/"+a.path() {
		t.Errorf("UpstreamRequest = %s", req.URL)
	}
	h, rm := remoteWorld(tree(upstreamKey(), a), keyMember(upstreamKey()))
	rm.Artifacts[a.path()] = a.body
	listed(h, a)
	rq, err := h.NewRequest(context.Background(), http.MethodGet, a.path(), nil)
	if err != nil {
		t.Fatal(err)
	}
	d, err := remoteAdapter{}.BeforeArtifact(context.Background(), h, rq, formats.Path{Path: a.path()})
	if err != nil || !bytes.Equal(d.SHA256, a.row().Checksum) {
		t.Errorf("BeforeArtifact announces %x, %v; want the row's checksum", d.SHA256, err)
	}
	if !(remoteAdapter{}).InspectsFill(formats.Path{Path: a.path()}) || !packagePath(a.path()) {
		t.Error("neither the fill nor the gate reads it as a package")
	}
	if r := serve(t, h, a.path()); r.Code != http.StatusOK || !bytes.Equal(r.Body.Bytes(), a.body) {
		t.Errorf("GET = %d %s", r.Code, r.Body.String())
	}
	if r, err := h.Serve(context.Background(), http.MethodHead, a.path(), nil, false); err != nil || r.Code != http.StatusOK {
		t.Errorf("HEAD = %+v, %v", r, err)
	}
	if got := rm.ProbesSeen(); len(got) != 1 || got[0].Name != a.name || !slices.Equal(got[0].Files, []formats.Path{{Path: a.path()}}) {
		t.Errorf("a HEAD told the probes %+v, want one of %s with its member path", got, a.name)
	}
	doc := remoteRoot + "/members/" + formats.MemberTag(77) + "/comps.xml"
	if _, err := (remoteAdapter{}).UpstreamRequest(context.Background(), formats.RemoteContext{Upstream: u}, formats.Path{Path: doc}, ""); err == nil {
		t.Errorf("the upstream is asked for %s", doc)
	}
	if r := serve(t, h, doc); r.Code != http.StatusNotFound {
		t.Errorf("GET %s = %d, want 404", doc, r.Code)
	}
}

// TestR_RPM_019_AMemberMayBeARemoteOfAnotherQuader: a virtual repository over such a remote writes members/<own tag>/members/<tag>/<href>.
// Unit, milliseconds, under 10 KB.
func TestR_RPM_019_AMemberMayBeARemoteOfAnotherQuader(t *testing.T) {
	a := upstreamMemberPkg()
	member := repository.Repository{ID: "2", Name: qname.Repo{Project: "it", Key: "rpm-remote"}, Class: repository.Remote, Format: string(ID), Lifecycle: repository.Active}
	o := hostOptions()
	o.Class, o.RepoKey = formats.Virtual, "all"
	o.Resolver = oneMember{packageResolver{member: formats.RepoRef{ID: 2, Name: member.Name, Class: formats.Remote, Format: ID}}}
	o.Remote = &formattest.MemRemote{Artifacts: map[string][]byte{a.path(): a.body}}
	h := formattest.NewHost(New(), o)
	*h.Repo() = repository.Assemble(*h.Repo(), []repository.Repository{member}, nil, 60)
	p := remoteRoot + "/members/" + formats.MemberTag(2) + "/" + a.href
	if r := serve(t, h, p); r.Code != http.StatusOK || !bytes.Equal(r.Body.Bytes(), a.body) {
		t.Errorf("GET %s = %d %s", p, r.Code, r.Body.String())
	}
	if info := New().Classify(formats.Path{Path: p}); info.Package != "libfoo" || info.Kind != formats.Content {
		t.Errorf("Classify(%s) = %+v", p, info)
	}
}
