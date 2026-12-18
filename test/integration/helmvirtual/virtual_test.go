//go:build integration

package helmvirtual

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/test/helmstub"
)

// digest12 is the first twelve characters of an archive's SHA-256, as readIndex lists them.
func digest12(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])[:12]
}

// TestR_HELM_017_AVirtualRepositoryMergesItsMembersAndTakesUploads: one stack, a local member and a remote member of the stub, in steps
// that build on each other (R-HELM-017, R-HELM-018).
//
//   - A first push of a caller without manage, before anything read the remote's index, is taken: the shadowing check waits for the
//     index's fill it queued (R-REPO-048, R-HELM-015); the fill asked the stub's index once.
//   - An upload through the virtual repository, the push plugin's form to <virtual>api/charts, lands in its deploy target: the first
//     versions of the local member's charts, the one of tiny, which the remote serves too, past the shadowing check of a holder of manage
//     (R-REPO-023), and a later version; without a target it is 405, and a removal through the virtual repository is 405.
//   - The merged index names the virtual repository's path as contextPath and only relative URLs; tiny, in both members, lists the
//     local's 1.0.0 with the local's digest, the uploaded 1.5.0 and the remote's 2.0.0 and 3.0.0; acme-app, which the local member
//     claims, lists the local's 0.1.0 alone and not the stub's 99.0.0.
//   - tiny 1.0.0 is the local member's archive, tiny 2.0.0 the remote's, fetched once from the CDN host the index names.
//   - carol, who may not fill the remote, sees of it only what it stored: 2.0.0 and not 3.0.0, and gets 2.0.0 from its cache.
//   - nina, whose grants on the members name tiny alone, reads an index of tiny with carol's versions, nothing of acme-app or fresh-app
//     and an ETag of her own; carol's index after hers is the same as before (Q-HELM-43).
//
// Integration, archives of about 300 bytes, about four seconds with the stack's start.
func TestR_HELM_017_AVirtualRepositoryMergesItsMembersAndTakesUploads(t *testing.T) {
	localTiny, localAcme := chart(t, "tiny", "1.0.0", "the local tiny"), chart(t, "acme-app", "0.1.0", "the local acme-app")
	uploaded := chart(t, "tiny", "1.5.0", "tiny through the virtual repository")
	fresh := chart(t, "fresh-app", "1.0.0", "dave's first")
	e := newEnv(t)
	upstream := map[string][]byte{
		"tiny 1.0.0": chart(t, "tiny", "1.0.0", "the stub's tiny 1.0.0"), "tiny 2.0.0": chart(t, "tiny", "2.0.0", "the stub's tiny 2.0.0"),
		"tiny 3.0.0": chart(t, "tiny", "3.0.0", "the stub's tiny 3.0.0"), "acme-app 99.0.0": chart(t, "acme-app", "99.0.0", "a public acme-app"),
	}
	e.stub.SetCharts(dir,
		helmstub.Chart{Name: "acme-app", Version: "99.0.0", Body: upstream["acme-app 99.0.0"]},
		helmstub.Chart{Name: "tiny", Version: "1.0.0", Body: upstream["tiny 1.0.0"]},
		helmstub.Chart{Name: "tiny", Version: "2.0.0", Body: upstream["tiny 2.0.0"], Host: helmstub.CDNHost},
		helmstub.Chart{Name: "tiny", Version: "3.0.0", Body: upstream["tiny 3.0.0"]},
	)

	// The first step, before anything reads the remote's index: dave holds deploy and no manage, so the shadowing check of his first
	// version must decide; the check waits for the fill of the remote's index it queued, and his push is taken, not answered 503.
	t.Run("R-REPO-048 a deploy-only first push over a remote whose index was never read waits for its fill", func(t *testing.T) {
		e := e.at(t)
		if a := e.pushAs(e.dave, all, "fresh-app-1.0.0.tgz", fresh); a.Status != http.StatusCreated {
			t.Fatalf("dave's first push through the virtual repository: %d %.300s, want 201 once the remote's index is read", a.Status, a.Body)
		}
		if n := e.requests(helmstub.KindIndex, "/"+dir+"/index.yaml"); n != 1 {
			t.Errorf("the remote's index was asked %d times, want once, by the fill", n)
		}
	})

	t.Run("an upload through the virtual repository lands in its deploy target", func(t *testing.T) {
		e := e.at(t)
		for file, body := range map[string][]byte{"tiny-1.0.0.tgz": localTiny, "acme-app-0.1.0.tgz": localAcme} {
			if a := e.push(all, file, body); a.Status != http.StatusCreated {
				t.Fatalf("the first version %s through the virtual repository: %d %s, want 201", file, a.Status, a.Body)
			}
		}
		if a := e.push(all, "tiny-1.5.0.tgz", uploaded); a.Status != http.StatusCreated || string(a.Body) != `{"saved":true}` {
			t.Fatalf("the upload of tiny 1.5.0: %d %s, want 201 {\"saved\":true}", a.Status, a.Body)
		}
		if n := e.items(local, "charts/tiny/tiny-1.5.0.tgz"); n != 1 {
			t.Errorf("the deploy target holds %d items of tiny 1.5.0, want 1", n)
		}
		if n := e.items(all, "charts/tiny/tiny-1.5.0.tgz"); n != 0 {
			t.Errorf("the virtual repository holds %d items of its own, want none", n)
		}
		a := e.push(readOnly, "tiny-1.2.0.tgz", chart(t, "tiny", "1.2.0", "no target"))
		if a.Status != http.StatusMethodNotAllowed || !strings.Contains(string(a.Body), `"error"`) {
			t.Errorf("an upload without a deploy target: %d %s, want 405 in ChartMuseum's shape", a.Status, a.Body)
		}
		if a := e.send(http.MethodDelete, all, "api/charts/tiny/1.0.0", e.admin, "", nil); a.Status != http.StatusMethodNotAllowed {
			t.Errorf("a removal through the virtual repository: %d %s, want 405", a.Status, a.Body)
		}
		if n := e.items(local, "charts/tiny/tiny-1.0.0.tgz"); n != 1 {
			t.Errorf("after the refused removal the deploy target holds %d items of tiny 1.0.0, want 1", n)
		}
	})

	t.Run("the index takes each version from the first member that has it", func(t *testing.T) {
		e := e.at(t)
		got := readIndex(t, e.send(http.MethodGet, all, "index.yaml", e.admin, "", nil))
		if got.contextPath != "/api/helm/"+project+"/"+all {
			t.Errorf("contextPath is %q, want the virtual repository's path", got.contextPath)
		}
		want := map[string][]string{
			"tiny": {
				"3.0.0@" + digest12(upstream["tiny 3.0.0"]), "2.0.0@" + digest12(upstream["tiny 2.0.0"]), "1.5.0@" + digest12(uploaded),
				"1.0.0@" + digest12(localTiny),
			},
			"acme-app":  {"0.1.0@" + digest12(localAcme)},
			"fresh-app": {"1.0.0@" + digest12(fresh)},
		}
		for name, vs := range want {
			if !slices.Equal(got.versions[name], vs) {
				t.Errorf("%s lists %v, want %v", name, got.versions[name], vs)
			}
		}
		if len(got.versions) != len(want) {
			t.Errorf("the index lists %v, want %v", got.versions, want)
		}
	})

	t.Run("an archive comes from the member whose entry the index took", func(t *testing.T) {
		e := e.at(t)
		for _, c := range []struct {
			version, member string
			body            []byte
		}{{"1.0.0", local, localTiny}, {"2.0.0", remote, upstream["tiny 2.0.0"]}} {
			a := e.send(http.MethodGet, all, "charts/tiny/tiny-"+c.version+".tgz", e.admin, "", nil)
			if a.Status != http.StatusOK || !bytes.Equal(a.Body, c.body) {
				t.Fatalf("tiny %s: %d, %d bytes, want the %s member's %d", c.version, a.Status, len(a.Body), c.member, len(c.body))
			}
			if got := a.Header.Get("Quader-Resolved-From"); !strings.HasSuffix(got, "/"+c.member) {
				t.Errorf("tiny %s was resolved from %q, want %s", c.version, got, c.member)
			}
		}
		if n := e.requests(helmstub.KindArchive, "tiny-2.0.0.tgz"); n != 1 {
			t.Errorf("the stub served tiny 2.0.0 %d times, want once", n)
		}
		if n := e.requests(helmstub.KindArchive, "tiny-1.0.0.tgz"); n != 0 {
			t.Errorf("the stub served tiny 1.0.0 %d times, which the local member holds", n)
		}
	})

	t.Run("a caller who may not fill the remote sees what it stored", func(t *testing.T) {
		e := e.at(t)
		got := readIndex(t, e.send(http.MethodGet, all, "index.yaml", e.carol, "", nil))
		want := []string{"2.0.0@" + digest12(upstream["tiny 2.0.0"]), "1.5.0@" + digest12(uploaded), "1.0.0@" + digest12(localTiny)}
		if !slices.Equal(got.versions["tiny"], want) {
			t.Errorf("carol's tiny lists %v, want %v: the stored 2.0.0 and not the listed 3.0.0", got.versions["tiny"], want)
		}
		before := e.requests(helmstub.KindArchive, ".tgz")
		if a := e.send(http.MethodGet, all, "charts/tiny/tiny-2.0.0.tgz", e.carol, "", nil); a.Status != http.StatusOK ||
			!bytes.Equal(a.Body, upstream["tiny 2.0.0"]) {
			t.Errorf("carol's tiny 2.0.0: %d, want the remote's stored archive", a.Status)
		}
		if a := e.send(http.MethodGet, all, "charts/tiny/tiny-3.0.0.tgz", e.carol, "", nil); a.Status != http.StatusNotFound {
			t.Errorf("carol's tiny 3.0.0: %d, want 404", a.Status)
		}
		if n := e.requests(helmstub.KindArchive, ".tgz") - before; n != 0 {
			t.Errorf("carol's requests reached the stub %d times, want none", n)
		}
	})

	t.Run("a caller whose grants name tiny reads an index of tiny alone", func(t *testing.T) {
		e := e.at(t)
		full := e.send(http.MethodGet, all, "index.yaml", e.carol, "", nil)
		a := e.send(http.MethodGet, all, "index.yaml", e.nina, "", nil)
		got := readIndex(t, a)
		want := []string{"2.0.0@" + digest12(upstream["tiny 2.0.0"]), "1.5.0@" + digest12(uploaded), "1.0.0@" + digest12(localTiny)}
		if len(got.versions) != 1 || !slices.Equal(got.versions["tiny"], want) || bytes.Contains(a.Body, []byte("acme-app")) ||
			bytes.Contains(a.Body, []byte("fresh-app")) {
			t.Errorf("nina's index lists %v, want tiny alone with %v:\n%s", got.versions, want, a.Body)
		}
		if a.Header.Get("ETag") == full.Header.Get("ETag") {
			t.Errorf("nina's index carries carol's ETag %q", a.Header.Get("ETag"))
		}
		if again := e.send(http.MethodGet, all, "index.yaml", e.carol, "", nil); !bytes.Equal(again.Body, full.Body) {
			t.Errorf("carol's index after nina's differs:\n%s", again.Body)
		}
	})
}
