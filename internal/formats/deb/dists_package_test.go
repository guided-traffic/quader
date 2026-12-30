package deb

import (
	"bytes"
	"context"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/qname"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
	"github.com/guided-traffic/quader/internal/repository"
)

// recordedEntries are the rows of the recorded index (testdata/catalogue), whose archive keeps its package files below dists/.
func recordedEntries(t *testing.T) []rows.Entry {
	t.Helper()
	doc, err := os.ReadFile("testdata/catalogue/Packages")
	if err != nil {
		t.Fatal(err)
	}
	var out []rows.Entry
	for _, para := range bytes.Split(bytes.TrimSpace(doc), []byte("\n\n")) {
		e := rows.Entry{Dir: "dists/trixie", IndexPath: "stable/binary-amd64/Packages", Architecture: "amd64"}
		for _, line := range strings.Split(string(para), "\n") {
			name, value, _ := strings.Cut(line, ": ")
			switch name {
			case "Package":
				e.Package = value
			case "Version":
				e.Version = value
			case "Filename":
				e.Path = value
			}
		}
		out = append(out, e)
	}
	return out
}

// TestR_DEB_022_APackageFileBelowDistsIsDelivered: every file the recorded index lists stands below dists/<suite>/pool/. A remote delivers
// it as it delivers a pool file, held to the delivery rules, and a virtual repository by its member's path; a repository of another class
// has no such file (R-DEB-003, R-DEB-022, R-DEB-027, R-DEB-036, Q-DEB-17220).
func TestR_DEB_022_APackageFileBelowDistsIsDelivered(t *testing.T) {
	entries := recordedEntries(t)
	if len(entries) != 8 {
		t.Fatalf("%d recorded rows, want 8", len(entries))
	}
	serve := func(class formats.Class, method, path string, d *formattest.DeliveryRules) (*formattest.Response, *formattest.MemRemote) {
		t.Helper()
		tw := newTwin()
		m := &formattest.MemRemote{Artifacts: map[string][]byte{}}
		for _, e := range entries {
			tw.listed(e)
			m.Artifacts[e.Path] = []byte("deb")
		}
		o := formattest.HostOptions{Class: class, Data: twinPort{twinStore: tw}, Resolver: noShadow{}, Remote: m, Delivery: d}
		member := repository.Repository{ID: "2", Name: qname.Repo{Project: "it", Key: "docker"}, Class: repository.Remote, Format: string(ID), Lifecycle: "active"}
		if class == formats.Virtual {
			o.RepoKey, o.Resolver = "all", poolResolver{member: formats.RepoRef{ID: 2, Name: member.Name, Class: formats.Remote, Format: ID}}
		}
		h := formattest.NewHost(New(), o)
		if class == formats.Virtual {
			*h.Repo() = repository.Assemble(*h.Repo(), []repository.Repository{member}, nil, 60)
		}
		resp, err := h.Serve(context.Background(), method, path, nil, false)
		if err != nil {
			t.Fatal(err)
		}
		return resp, m
	}
	block := &formattest.DeliveryRules{Mode: rc.AllExceptBlocked, Rules: []rules.Rule{{Kind: rc.KindPackage, Name: "cagent", Effect: rc.Block}}}
	for _, e := range entries {
		if !strings.HasPrefix(e.Path, "dists/trixie/pool/") {
			t.Fatalf("%s is no path below dists/", e.Path)
		}
		if r, _ := serve(formats.Remote, http.MethodGet, e.Path, nil); r.Code != http.StatusOK || r.Header().Get("Content-Type") != MediaType {
			t.Errorf("%s: %d %q %s, want the package file", e.Path, r.Code, r.Header().Get("Content-Type"), r.Body.String())
		}
		want := http.StatusOK
		if e.Package == "cagent" {
			want = http.StatusForbidden
		}
		if r, _ := serve(formats.Remote, http.MethodGet, e.Path, block); r.Code != want {
			t.Errorf("%s under a block of cagent: %d %s, want %d", e.Path, r.Code, r.Body.String(), want)
		}
		if r, _ := serve(formats.Virtual, http.MethodGet, "members/"+formats.MemberTag(2)+"/"+e.Path, nil); r.Code != http.StatusOK {
			t.Errorf("%s through a virtual repository: %d %s, want 200", e.Path, r.Code, r.Body.String())
		}
	}
	path := entries[0].Path
	if _, m := serve(formats.Remote, http.MethodHead, path, nil); len(m.ProbesSeen()) != 1 {
		t.Errorf("a HEAD of %s told the host of %d probes, want 1", path, len(m.ProbesSeen()))
	}
	for _, class := range []formats.Class{formats.Local, formats.Virtual} {
		if r, _ := serve(class, http.MethodGet, path, nil); r.Code != http.StatusNotFound {
			t.Errorf("%s of a %s repository: %d, want 404", path, class, r.Code)
		}
	}
}
