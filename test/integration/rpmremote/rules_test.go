//go:build integration

package rpmremote

import (
	"bytes"
	"maps"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/formats/rpm/rpmtest"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmtest/rpmtree"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// rulesByRow: the delivery rules decide a listed package by its row before the upstream is asked, and one no row lists by its header once
// it is stored, before its first byte leaves, on the protocol, for a range and on /files/; a file whose header does not read is a 404
// (R-RPM-016, R-CUR-003, Q-RPM-85330). Where nothing will read the header, for a HEAD and in a remote that stores no packages, the upstream
// is not asked. Two remotes, five files of a few hundred bytes and one of 100 KiB; under a second.
func (e *env) rulesByRow() {
	e.t.Helper()
	const (
		blocked, kept  = "Packages/tool-1.0-1.el10.noarch.rpm", "Packages/tool-2.0-1.el10.noarch.rpm"
		old, other     = "vendor/tool.rpm", "vendor/other.rpm"
		unread         = "vendor/broken.rpm"
		repo, metadata = "rpm-rules", "repodata/repomd.xml"
	)
	build := func(name, version string) []byte {
		return rpmtest.Build(rpmtest.Spec{Name: name, Version: version, Release: "1.el10", Epoch: 1, HasEpoch: true})
	}
	tree, err := rpmtree.Build([]rpmtree.Package{{Href: blocked, Body: build("tool", "1.0")}, {Href: kept, Body: build("tool", "2.0")}},
		nil, time.Unix(1765000000, 0), nil, nil)
	if err != nil {
		e.t.Fatal(err)
	}
	// More than a small body, which the engine holds whatever decides it.
	payload := make([]byte, 100<<10)
	rnd := rand.NewChaCha8([32]byte{})
	_, _ = rnd.Read(payload)
	large := rpmtest.Build(rpmtest.Spec{Name: "tool", Version: "1.0", Release: "1.el10", Epoch: 1, HasEpoch: true, Payload: payload})
	maps.Copy(tree.Files, map[string][]byte{old: large, other: build("other", "1.0"), unread: []byte("no package"), "vendor/third.rpm": build("tool", "1.0")})
	var mu sync.Mutex
	asked := map[string]int{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(r.URL.Path, "/")
		mu.Lock()
		asked[p]++
		mu.Unlock()
		b, ok := tree.Files[p]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Length", strconv.Itoa(len(b))) // a file without one is held too
		_, _ = w.Write(b)
	}))
	e.t.Cleanup(srv.Close)
	c := *e
	c.srv = srv
	c.create(repo, 600)
	rule := testenv.VersionRule("tool", "1:1.0-1.el10", "block")
	c.st.MustPutDeliveryRule(c.r, c.admin, repo, rule)
	c.st.WaitDelivered(c.t, c.r, c.admin, repo, rule.Name, rule.Version, false)
	if a := c.get(repo, metadata); a.Status != http.StatusOK {
		c.t.Fatalf("repomd.xml: %d %s", a.Status, a.Body)
	}
	c.parsed(repo, 2)
	ask := func(method, what, url, p string, status, requests int, headers ...string) {
		c.t.Helper()
		a := c.st.Do(c.r, method, url+p, c.admin, nil, headers...)
		mu.Lock()
		n := asked[p]
		mu.Unlock()
		switch {
		case a.Status != status || n != requests:
			c.t.Errorf("%s: %d after %d requests, want %d after %d: %.300s", what, a.Status, n, status, requests, a.Body)
		case status == http.StatusOK && !bytes.Equal(a.Body, tree.Files[p]):
			c.t.Errorf("%s: %d bytes, want the package", what, len(a.Body))
		case method == http.MethodHead && a.Header.Get("Cache-Control") != "no-store":
			c.t.Errorf("%s: Cache-Control %q, want no-store", what, a.Header.Get("Cache-Control"))
		case status == http.StatusForbidden && !bytes.Contains(a.Body, []byte("tool 1:1.0-1.el10 is not allowed in")):
			c.t.Errorf("%s: %s", what, a.Body)
		}
	}
	check := func(what, url, p string, status, requests int, headers ...string) {
		c.t.Helper()
		ask(http.MethodGet, what, url, p, status, requests, headers...)
	}
	const protocol, raw = "/api/rpm/" + project + "/" + repo + "/", "/files/" + project + "/" + repo + "/"
	check("the listed package the rule blocks", protocol, blocked, http.StatusForbidden, 0)
	check("another listed version", protocol, kept, http.StatusOK, 1)
	ask(http.MethodHead, "a HEAD of an unlisted file", protocol, old, http.StatusNotFound, 0)
	check("an unlisted file of the blocked version", protocol, old, http.StatusForbidden, 1)
	check("the same stored", protocol, old, http.StatusForbidden, 1)
	check("a range of it", protocol, old, http.StatusForbidden, 1, "Range", "bytes=0-9")
	check("the same on /files/", raw, old, http.StatusForbidden, 1)
	check("an unlisted file of another package", protocol, other, http.StatusOK, 1)
	check("a file whose header does not read", protocol, unread, http.StatusNotFound, 1)

	// A remote that stores no packages never reads the header of one.
	const through = "rpm-rules-through"
	c.createWith(through, map[string]any{"cache": map[string]any{"storeArtifacts": false, "metadataTtlSeconds": 600}})
	c.st.MustPutDeliveryRule(c.r, c.admin, through, rule)
	c.st.WaitDelivered(c.t, c.r, c.admin, through, rule.Name, rule.Version, false)
	check("an unlisted file of a remote that stores none", "/api/rpm/"+project+"/"+through+"/", "vendor/third.rpm", http.StatusNotFound, 0)
}

// rulesUnheld: where the checksum policy compares nothing, the row's checksum says nothing of a package's bytes, so a package the rules
// deliver by its row waits for its own header, and the rules decide it by that one before its first byte leaves (R-RPM-016, Q-RPM-85330).
// One remote, two packages of 100 KiB, which is more than a small body the engine holds anyway; under a second.
func (e *env) rulesUnheld() {
	e.t.Helper()
	const other, same, repo = "Packages/extra-1.0-1.el10.noarch.rpm", "Packages/tool-2.0-1.el10.noarch.rpm", "rpm-rules-unheld"
	const unread = "Packages/extra-2.0-1.el10.noarch.rpm"
	payload := make([]byte, 100<<10)
	rnd := rand.NewChaCha8([32]byte{})
	_, _ = rnd.Read(payload)
	build := func(name, version string) []byte {
		return rpmtest.Build(rpmtest.Spec{Name: name, Version: version, Release: "1.el10", Epoch: 1, HasEpoch: true, Payload: payload})
	}
	served := []rpmtree.Package{{Href: other, Body: build("tool", "1.0")}, {Href: same, Body: build("tool", "2.0")}, {Href: unread, Body: []byte("no package")}}
	rows := map[string][]byte{other: build("extra", "1.0"), unread: build("extra", "2.0")}
	tree, err := rpmtree.Build(served, nil, time.Unix(1765000000, 0), nil, func(href string) []byte { return rows[href] })
	if err != nil {
		e.t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, ok := tree.Files[strings.TrimPrefix(r.URL.Path, "/")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Length", strconv.Itoa(len(b))) // a file without one is held whatever decides it
		_, _ = w.Write(b)
	}))
	e.t.Cleanup(srv.Close)
	c := *e
	c.srv = srv
	c.createWith(repo, map[string]any{"cache": map[string]any{"metadataTtlSeconds": 600}, "integrity": map[string]any{"checksumPolicy": "ignore"}})
	rule := testenv.VersionRule("tool", "1:1.0-1.el10", "block")
	c.st.MustPutDeliveryRule(c.r, c.admin, repo, rule)
	c.st.WaitDelivered(c.t, c.r, c.admin, repo, rule.Name, rule.Version, false)
	if a := c.get(repo, "repodata/repomd.xml"); a.Status != http.StatusOK {
		c.t.Fatalf("repomd.xml: %d %s", a.Status, a.Body)
	}
	c.parsed(repo, 3)
	for _, what := range []string{"fetched", "stored"} {
		if a := c.get(repo, unread); a.Status != http.StatusNotFound || a.Header.Get("Cache-Control") != "no-store" {
			c.t.Errorf("%s, a listed file that is no package: %d %q with %d bytes, want 404 no-store", what, a.Status, a.Header.Get("Cache-Control"), len(a.Body))
		}
		if a := c.get(repo, other); a.Status != http.StatusForbidden || !bytes.Contains(a.Body, []byte("tool 1:1.0-1.el10 is not allowed in")) {
			c.t.Errorf("%s, a package of another header than its row: %d with %d bytes, want 403 in the header's version", what, a.Status, len(a.Body))
		}
		if a := c.get(repo, same); a.Status != http.StatusOK || !bytes.Equal(a.Body, tree.Files[same]) {
			c.t.Errorf("%s, a package as its row says it: %d with %d bytes, want the package", what, a.Status, len(a.Body))
		}
	}
}
