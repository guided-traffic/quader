//go:build integration

package deblocal

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/openpgp"
)

const release = "deb-release"

// TestR_DEB_006_ACopiedVersionIsPublishedInTheTargetSignedWithItsKey: hello 2.10-3 in deb-local, listed in stable/main and
// testing/contrib, is copied through the version route into deb-release, which has neither suite (R-STOR-119, Q-DEB-158): the target
// lists the file in the source's suites and components, the copy queues the target's index build, and the published generation lists
// the package in stable's Packages.gz under an InRelease that the target's own key signs and the source's does not. A move of a second
// version through /content/move takes it out of the source with deb.package.deleted (Q-DEB-159). In process, one replica, two generated
// packages of a few hundred bytes; about 2 s past the stack, most of it the target's index delay of 1 s.
func TestR_DEB_006_ACopiedVersionIsPublishedInTheTargetSignedWithItsKey(t *testing.T) {
	e := newEnvOpts(t, envOpts{seed: func(e *env) {
		e.st.Repository(release, "local", "deb", "{}")
		e.st.Policy("deb-release-writers", []string{"read", "deploy", "delete"}, []string{release}, e.alice)
	}})
	keys := "/api/v1/projects/" + project + "/repositories/" + release + "/signing-keys"
	for _, step := range []struct{ path string }{{keys}, {keys + "/promote"}} {
		var body any
		if step.path == keys {
			body = map[string]any{"generate": true}
		}
		if a := e.st.Do(e.r, "POST", step.path, e.tokAdmin, body); a.Status/100 != 2 {
			t.Fatalf("the target's key: %d %s", a.Status, a.Body)
		}
	}
	e.mustUpload(e.tokA, "hello_2.10-3_amd64.deb", build(t, "hello", "2.10-3", nil), 201, []string{"stable"})
	e.mustUpload(e.tokA, "hello_2.10-3_amd64.deb", build(t, "hello", "2.10-3", nil), 200, []string{"testing"}, "contrib")

	route := "/api/v1/projects/" + project + "/repositories/" + repo + "/packages/hello/versions/2.10-3/copy"
	a := e.st.Do(e.r, "POST", route, e.tokA, map[string]any{"target": project + "/" + release})
	var res struct {
		Files    int
		Messages []struct{ Code, Path string }
	}
	if a.Status != 200 || json.Unmarshal(a.Body, &res) != nil || res.Files != 1 || len(res.Messages) != 0 {
		t.Fatalf("the copy: %d %s", a.Status, a.Body)
	}
	got := e.st.Text(`SELECT COALESCE(string_agg(c.suite || '/' || c.component, ',' ORDER BY c.suite, c.component), '')
		FROM deb_coordinates c JOIN repositories r ON r.id = c.repo_id JOIN items i ON i.id = c.item_id
		WHERE r.key = $1 AND i.path = $2 AND i.trashed_at IS NULL`, release, poolHello)
	if got != "stable/main,testing/contrib" {
		t.Errorf("the target lists the file in %q, want the source's stable/main,testing/contrib", got)
	}
	seq := e.st.Number(`SELECT s.change_seq FROM deb_suites s JOIN repositories r ON r.id = s.repo_id WHERE r.key = $1 AND s.suite = 'stable'`, release)
	if n := e.st.Number(`SELECT count(*) FROM job j JOIN repositories r ON j.dedup_key = 'index:' || r.id WHERE j.kind = 'deb-index' AND r.key = $1`, release); n == 0 {
		t.Fatal("the copy queued no index build of the target")
	}

	// The target publishes the copy under its own key.
	waitPath := "/api/v1/projects/" + project + "/repositories/" + release + "/index?waitFor=stable:" + strconv.FormatInt(seq, 10)
	published := false
	for i := 0; i < 20 && !published; i++ {
		var st struct {
			Suites []suiteState `json:"units"`
		}
		w := e.st.Do(e.r, "GET", waitPath, e.tokA, nil)
		if w.Status != 200 || json.Unmarshal(w.Body, &st) != nil {
			t.Fatalf("the target's index state: %d %s", w.Status, w.Body)
		}
		for _, s := range st.Suites {
			published = published || (s.Distribution == "stable" && s.PublishedSeq >= seq)
		}
	}
	if !published {
		t.Fatalf("the target's stable did not publish change %d", seq)
	}
	base := "/api/deb/" + project + "/" + release + "/"
	certsOf := func(prefix string) []openpgp.Certificate {
		k := e.st.Do(e.r, "GET", prefix+"signing-key.asc", e.tokA, nil)
		cs, err := openpgp.ParseCertificates(k.Body, e.dbNow(), openpgp.DefaultLimits())
		if k.Status != 200 || err != nil {
			t.Fatalf("signing-key.asc of %s: %d %v", prefix, k.Status, err)
		}
		return cs
	}
	in := e.st.Do(e.r, "GET", base+"dists/stable/InRelease", e.tokA, nil)
	if _, _, err := openpgp.VerifyClear(in.Body, certsOf(base), e.dbNow(), openpgp.DefaultLimits()); in.Status != 200 || err != nil {
		t.Fatalf("the target's InRelease: %d, does not verify with the target's key: %v", in.Status, err)
	}
	if _, _, err := openpgp.VerifyClear(in.Body, certsOf(e.base()), e.dbNow(), openpgp.DefaultLimits()); err == nil {
		t.Error("the target's InRelease verifies with the source's key")
	}
	pk := e.st.Do(e.r, "GET", base+"dists/stable/main/binary-amd64/Packages.gz", e.tokA, nil)
	ps := paragraphs(t, gunzip(t, pk.Body))
	if pk.Status != 200 || len(ps) != 1 || ps[0].Value("Package") != "hello" || ps[0].Value("Filename") != poolHello {
		t.Fatalf("the target's Packages.gz of stable: %d %v", pk.Status, ps)
	}

	// A move takes the second version out of the source and journals it there.
	e.mustUpload(e.tokA, "hello_2.10-4_amd64.deb", build(t, "hello", "2.10-4", nil), 201, []string{"stable"})
	moved := "pool/h/hello/hello_2.10-4_amd64.deb"
	m := e.st.Do(e.r, "POST", "/api/v1/content/move", e.tokA, map[string]any{
		"source": map[string]string{"repository": project + "/" + repo, "path": moved},
		"target": map[string]string{"repository": project + "/" + release, "path": moved},
	})
	if m.Status != 200 || !strings.Contains(string(m.Body), `"files":1`) {
		t.Fatalf("the move: %d %s", m.Status, m.Body)
	}
	if n := e.events("deb.package.deleted"); n != 1 {
		t.Errorf("the source journaled %d deletions, want the move's", n)
	}
	if e.st.Number(`SELECT count(*) FROM deb_binaries b JOIN repositories r ON r.id = b.repo_id JOIN items i ON i.id = b.item_id
		WHERE r.key = $1 AND i.path = $2`, release, moved) != 1 {
		t.Error("the target holds no row of the moved file")
	}
}
