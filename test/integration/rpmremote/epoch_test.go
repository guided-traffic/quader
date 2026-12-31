//go:build integration

package rpmremote

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/formats/rpm/rpmtest"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmtest/rpmtree"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// headerVersions: a package fetched before its folder's metadata were read is stored under the version its header states, so that the file
// of a second architecture, fetched after the parse, joins it; and a version goes with its last file, one whose file's name names no
// package among them (R-RPM-016). The same versions are described from their stored files (described, R-RPM-026). Three packages of a few hundred bytes
// and a file that is none; about three seconds.
func (e *env) headerVersions() {
	e.t.Helper()
	const pkgs = "Packages/quader-epoch-1.0-1.el10."
	build := func(name, arch string) []byte {
		return rpmtest.Build(rpmtest.Spec{
			Name: name, Version: "1.0", Release: "1.el10", Arch: arch, Epoch: 2, HasEpoch: true, Summary: "Reads an epoch", License: "MIT",
			Scriptlets: []rpmtest.Scriptlet{{Name: "%post", Program: []string{"/bin/sh"}, Body: "echo ready\n"}},
			Requires:   []rpmtest.Dependency{{Name: "libc.so.6", Flags: 0x08 | 0x04, Version: "2.39"}},
			Changelog:  []rpmtest.Change{{Time: 1765000000, Name: "Quader <quader@example.invalid> - 2:1.0-1", Text: "- The first release"}},
		})
	}
	tree, err := rpmtree.Build([]rpmtree.Package{
		{Href: pkgs + "x86_64.rpm", Body: build("quader-epoch", "x86_64")}, {Href: pkgs + "aarch64.rpm", Body: build("quader-epoch", "aarch64")},
	}, nil, time.Unix(1765000000, 0), nil, nil)
	if err != nil {
		e.t.Fatal(err)
	}
	tree.Files["vendor/current.rpm"] = build("quader-vendor", "x86_64") // in no list
	const broken = "vendor/quader-broken-1.0-1.noarch.rpm"
	tree.Files[broken] = []byte("no package")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, ok := tree.Files[strings.TrimPrefix(r.URL.Path, "/")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(b)
	}))
	e.t.Cleanup(srv.Close)
	c := *e
	c.srv = srv
	const repo = "rpm-epoch"
	c.create(repo, 600)
	for i, p := range []string{pkgs + "x86_64.rpm", "vendor/current.rpm", "repodata/repomd.xml", pkgs + "aarch64.rpm", broken} {
		if a := c.get(repo, p); a.Status != http.StatusOK || string(a.Body) != string(tree.Files[p]) {
			c.t.Fatalf("GET %s: %d %.200s", p, a.Status, a.Body)
		}
		if i == 2 {
			c.parsed(repo, 2)
		}
	}
	versions := func() string {
		return c.st.Text(`SELECT COALESCE(string_agg(t.v, ' ' ORDER BY t.v), '') FROM (
			SELECT p.name || '=' || pv.version || '/' || (SELECT count(*) FROM items i WHERE i.version_id = pv.id AND i.trashed_at IS NULL) AS v
			  FROM package_versions pv JOIN packages p ON p.id = pv.package_id JOIN repositories r ON r.id = p.repo_id
			 WHERE r.key = $1 AND pv.trashed_at IS NULL) t`, repo)
	}
	if got, want := versions(), "quader-broken=1.0-1/1 quader-epoch=2:1.0-1.el10/2 quader-vendor=2:1.0-1.el10/1"; got != want {
		c.t.Errorf("the versions with their files are %q, want %q", got, want)
	}
	c.described(repo)
	remove := func(paths ...string) {
		for _, p := range paths {
			if a := c.api(http.MethodDelete, "/files/"+testenv.DefaultProject+"/"+repo+"/"+p, nil); a.Status != http.StatusNoContent {
				c.t.Fatalf("DELETE %s: %d %s", p, a.Status, a.Body)
			}
		}
	}
	// The one file left is the second architecture's: its version stays with it, and its description.
	remove(pkgs+"x86_64.rpm", "vendor/current.rpm", broken)
	if got, want := versions(), "quader-epoch=2:1.0-1.el10/1"; got != want {
		c.t.Errorf("the versions after the first files went are %q, want %q", got, want)
	}
	if n := c.descriptions(repo, ""); n != 1 {
		c.t.Errorf("%d descriptions stay after the files went, want the one of the file that is left", n)
	}
	remove(pkgs + "aarch64.rpm")
	if got, n := versions(), c.descriptions(repo, ""); got != "" || n != 0 {
		c.t.Errorf("the last file is gone and the versions %q and %d descriptions stay", got, n)
	}
}
