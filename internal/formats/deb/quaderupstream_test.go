package deb

import (
	"context"
	"net/http"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/qname"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_DEB_022_AMemberPathOfTheUpstreamIsAPathOfTheRemote: the index of another Quader's virtual repository names its files
// members/<tag>/pool/…. A remote serves that path, held to the digest of its index row and to the delivery rules, a HEAD of it is a probe of
// its version, and a virtual repository over the remote serves members/<own tag>/members/<tag>/pool/…; nothing else below members/ is
// asked of the upstream. Unit, milliseconds, no data.
func TestR_DEB_022_AMemberPathOfTheUpstreamIsAPathOfTheRemote(t *testing.T) {
	upstream := "members/" + formats.MemberTag(77) + "/"
	p := upstream + "pool/h/hello/hello_1.0_amd64.deb"
	host := func(class formats.Class, d *formattest.DeliveryRules) (*formattest.Host, *formattest.MemRemote) {
		tw := newTwin()
		tw.listed(rows.Entry{
			Dir: "dists/stable", IndexPath: "main/binary-amd64/Packages", Architecture: "amd64", Package: "hello", Version: "1:1.0", Path: p, SHA256: [32]byte{7},
		})
		m := &formattest.MemRemote{Artifacts: map[string][]byte{p: []byte("deb"), upstream + "InRelease": []byte("none")}}
		o := formattest.HostOptions{Class: class, Data: twinPort{twinStore: tw}, Resolver: noShadow{}, Remote: m, Delivery: d}
		member := repository.Repository{ID: "2", Name: qname.Repo{Project: "it", Key: "debian"}, Class: repository.Remote, Format: string(ID), Lifecycle: "active"}
		if class == formats.Virtual {
			o.RepoKey, o.Resolver = "all", poolResolver{member: formats.RepoRef{ID: 2, Name: member.Name, Class: formats.Remote, Format: ID}}
		}
		h := formattest.NewHost(New(), o)
		if class == formats.Virtual {
			*h.Repo() = repository.Assemble(*h.Repo(), []repository.Repository{member}, nil, 60)
		}
		return h, m
	}
	block := &formattest.DeliveryRules{Mode: rc.AllExceptBlocked, Rules: []rules.Rule{{Kind: rc.KindPackage, Name: "hello", Effect: rc.Block}}}
	for _, c := range []struct {
		name, method, path string
		class              formats.Class
		rules              *formattest.DeliveryRules
		want               int
	}{
		{"the remote", http.MethodGet, p, formats.Remote, nil, http.StatusOK},
		{"the remote whose rules block the package", http.MethodGet, p, formats.Remote, block, http.StatusForbidden},
		{"a virtual repository over the remote", http.MethodGet, "members/" + formats.MemberTag(2) + "/" + p, formats.Virtual, nil, http.StatusOK},
		{"a file below members/ that is no package", http.MethodGet, upstream + "InRelease", formats.Remote, nil, http.StatusNotFound},
		{"an index in the folder of a member's packages", http.MethodGet, upstream + "pool/main/Packages.gz", formats.Remote, nil, http.StatusNotFound},
		{"a local repository", http.MethodGet, p, formats.Local, nil, http.StatusNotFound},
	} {
		h, _ := host(c.class, c.rules)
		r, err := h.Serve(context.Background(), c.method, c.path, nil, false)
		if err != nil || r.Code != c.want {
			t.Errorf("%s: %s %s = %+v, %v; want %d", c.name, c.method, c.path, r, err, c.want)
		}
	}

	h, m := host(formats.Remote, nil)
	rq, err := h.NewRequest(context.Background(), http.MethodGet, p, nil)
	if err != nil {
		t.Fatal(err)
	}
	if d, err := h.Format().Remote().BeforeArtifact(context.Background(), h, rq, formats.Path{Path: p}); err != nil || len(d.SHA256) != 32 || d.SHA256[0] != 7 {
		t.Errorf("BeforeArtifact announces %x, %v; want the row's digest", d.SHA256, err)
	}
	if r, err := h.Serve(context.Background(), http.MethodHead, p, nil, false); err != nil || r.Code != http.StatusOK {
		t.Errorf("HEAD = %+v, %v", r, err)
	}
	if got := m.ProbesSeen(); len(got) != 1 || got[0].Name != "hello" || !slices.Equal(got[0].Files, []formats.Path{{Path: p}}) {
		t.Errorf("a HEAD told the probes %+v, want one of hello with its member path", got)
	}
}
