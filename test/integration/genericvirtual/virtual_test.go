//go:build integration

package genericvirtual

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/integration/testenv"
)

// listing is the JSON of a folder at /files/: its entries' names and members, and the cursor of the next page.
type listing struct {
	Items []struct {
		Path         string `json:"path"`
		ResolvedFrom string `json:"resolvedFrom"`
	} `json:"items"`
	NextCursor *string `json:"nextCursor"`
}

func (l listing) entries() []string {
	var out []string
	for _, it := range l.Items {
		out = append(out, it.Path+"@"+it.ResolvedFrom)
	}
	return out
}

func (e *tenv) list(t *testing.T, token, query string) listing {
	t.Helper()
	a := e.st.Do(e.r, http.MethodGet, "/files/"+project+"/"+gAll+"/a/"+query, token, nil)
	if a.Status != http.StatusOK {
		t.Fatalf("the listing of a/%s: %d %s", query, a.Status, a.Body)
	}
	var l listing
	if err := json.Unmarshal(a.Body, &l); err != nil {
		t.Fatal(err)
	}
	return l
}

// problemCode is the code of a problem answer.
func problemCode(a testenv.Answer) string {
	var p struct{ Code string }
	_ = json.Unmarshal(a.Body, &p)
	return p.Code
}

// TestR_GENERIC_010_AGenericVirtualRepositoryOverMembersOfEveryFormat: generic-all over generic-local, npm-local and generic-remote (a
// counting stub), created through the management API without a warning (Q-GENERIC-33). Each file is served by the member that has it
// and named in Quader-Resolved-From; a member is decided by its own format and the caller's grant there; a write lands in the deploy
// target; a folder lists the members' folders merged and is redirected to without its slash; a checksum file comes from the member that
// serves its file; the item information is the serving member's; a HEAD of a moving name asks the name and downloads its target.
//
// Integration, area genericvirtual: one replica, files of 64 bytes, two npm tarballs of a few hundred bytes.
func TestR_GENERIC_010_AGenericVirtualRepositoryOverMembersOfEveryFormat(t *testing.T) {
	e := newEnv(t)
	x, yLocal, yUp, z := bytesOf("x ", 64), bytesOf("y local ", 64), bytesOf("y upstream ", 64), bytesOf("z ", 64)
	tLocal, tUp, only := bytesOf("t local ", 64), bytesOf("t upstream ", 64), bytesOf("only ", 64)
	e.put(gLocal, "a/x", x)
	e.put(gLocal, "a/y", yLocal)
	e.put(gLocal, "t.bin", tLocal)
	gate, leftPad := tarball(t, "@acme/gate", "1.0.0"), tarball(t, "left-pad", "1.0.0")
	e.put(nLocal, "@acme/gate/-/gate-1.0.0.tgz", gate)
	e.put(nLocal, "left-pad/-/left-pad-1.0.0.tgz", leftPad)
	e.stub.file("a/y", yUp)
	e.stub.file("a/z", z)
	e.stub.file("only.bin", only)
	e.stub.file("t.bin", tUp)
	e.stub.file("t.bin.sha256", []byte(strings.Repeat("0", 64)+"  t.bin\n"))

	t.Run("R-GENERIC-010 each file is served by the member that has it, a path only the upstream has fetched once", func(t *testing.T) {
		e := e.at(t)
		servedFrom(t, "a file of generic-local", e.do(e.admin, http.MethodGet, gAll, "a/x", nil), gLocal, x)
		servedFrom(t, "the tarball of npm-local", e.do(e.admin, http.MethodGet, gAll, "@acme/gate/-/gate-1.0.0.tgz", nil), nLocal, gate)
		for range 2 {
			servedFrom(t, "a file only the stub has", e.do(e.admin, http.MethodGet, gAll, "only.bin", nil), gRemote, only)
		}
		if n := e.stub.requests("only.bin"); n != 1 {
			t.Errorf("the stub was asked for only.bin %d times, want once", n)
		}
	})

	t.Run("R-GENERIC-010 a local member's file wins over an upstream's in either member order", func(t *testing.T) {
		e := e.at(t)
		servedFrom(t, "t.bin through generic-rev", e.do(e.admin, http.MethodGet, gRev, "t.bin", nil), gLocal, tLocal)
		servedFrom(t, "a/y through generic-all", e.do(e.admin, http.MethodGet, gAll, "a/y", nil), gLocal, yLocal)
		if n := e.stub.requests("t.bin") + e.stub.requests("a/y"); n != 0 {
			t.Errorf("the stub was asked %d times for files a local member has, want never", n)
		}
	})

	t.Run("R-GENERIC-027 a member is decided by its own format and the caller's grant there", func(t *testing.T) {
		e := e.at(t)
		servedFrom(t, "carol's @acme tarball", e.do(e.carol, http.MethodGet, gAll, "@acme/gate/-/gate-1.0.0.tgz", nil), nLocal, gate)
		if a := e.do(e.carol, http.MethodGet, gAll, "left-pad/-/left-pad-1.0.0.tgz", nil); a.Status != http.StatusNotFound {
			t.Errorf("carol's left-pad tarball, outside her grant on npm-local: %d %s, want 404", a.Status, a.Header.Get(resolved))
		}
		a := e.st.Do(e.r, http.MethodGet, "/api/v1/projects/"+project+"/repositories/"+gAll+"/resolution?path="+
			url.QueryEscape("left-pad/-/left-pad-1.0.0.tgz"), e.carol, nil)
		var res struct {
			Members []struct {
				Key      string `json:"key"`
				Decision string `json:"decision"`
			} `json:"members"`
			Unreadable int `json:"unreadableMembers"`
		}
		if err := json.Unmarshal(a.Body, &res); a.Status != http.StatusOK || err != nil {
			t.Fatalf("carol's resolution of left-pad: %d %s", a.Status, a.Body)
		}
		// npm-local outside the grant and generic-remote, which carol may not read, are counted and not named.
		if res.Unreadable != 2 || len(res.Members) != 1 || res.Members[0].Key != gLocal {
			t.Errorf("carol's resolution of left-pad: %s, want generic-local named and two unreadable members", a.Body)
		}
	})

	t.Run("R-GENERIC-028 a write lands in the deploy target, under the target's permissions", func(t *testing.T) {
		e := e.at(t)
		up := bytesOf("up ", 64)
		a := e.do(e.admin, http.MethodPut, gAll, "up/x.bin", up)
		if a.Status != http.StatusCreated || !strings.HasSuffix(a.Header.Get("Location"), "/files/"+project+"/"+gLocal+"/up/x.bin") {
			t.Fatalf("the upload through generic-all: %d, Location %q, %s", a.Status, a.Header.Get("Location"), a.Body)
		}
		servedFrom(t, "the uploaded file", e.do(e.admin, http.MethodGet, gAll, "up/x.bin", nil), gLocal, up)
		if a := e.do(e.carol, http.MethodPut, gAll, "up/carol.bin", up); a.Status != http.StatusForbidden {
			t.Errorf("carol's upload, deploy on generic-all and not on generic-local: %d %s, want 403", a.Status, a.Body)
		}
		if a := e.do(e.admin, http.MethodPut, gAll, "up/x.bin.sha256", []byte(strings.Repeat("0", 64))); a.Status != http.StatusConflict ||
			problemCode(a) != "checksum_mismatch" {
			t.Errorf("a checksum file of a wrong digest: %d %s, want 409 checksum_mismatch", a.Status, a.Body)
		}
		if a := e.do(e.admin, http.MethodPut, gRev, "up/y.bin", up); a.Status != http.StatusMethodNotAllowed || problemCode(a) != "no_deploy_target" {
			t.Errorf("an upload without a deploy target: %d %s, want 405 no_deploy_target", a.Status, a.Body)
		}
		if n := e.stored(gLocal, "up/carol.bin") + e.stored(gLocal, "up/y.bin"); n != 0 {
			t.Errorf("%d refused uploads were stored", n)
		}
	})

	t.Run("R-GENERIC-029 a folder lists its members' folders merged, in pages, for what the caller may read", func(t *testing.T) {
		e := e.at(t)
		servedFrom(t, "a/z, cached by generic-remote", e.do(e.admin, http.MethodGet, gAll, "a/z", nil), gRemote, z)
		want := []string{"x@" + gLocal, "y@" + gLocal, "z@" + gRemote}
		if got := e.list(t, e.admin, "").entries(); !slices.Equal(got, want) {
			t.Errorf("the merged folder a/: %v, want %v", got, want)
		}
		first := e.list(t, e.admin, "?limit=2")
		if first.NextCursor == nil || !slices.Equal(first.entries(), want[:2]) {
			t.Fatalf("the first page of two: %v, cursor %v", first.entries(), first.NextCursor)
		}
		if got := e.list(t, e.admin, "?limit=2&cursor="+url.QueryEscape(*first.NextCursor)).entries(); !slices.Equal(got, want[2:]) {
			t.Errorf("the second page: %v, want %v", got, want[2:])
		}
		if got := e.list(t, e.carol, "").entries(); !slices.Equal(got, want[:2]) {
			t.Errorf("carol's folder a/, without read on generic-remote: %v, want %v", got, want[:2])
		}
	})

	t.Run("R-GENERIC-029 a folder asked without its slash is redirected to its listing", func(t *testing.T) {
		e := e.at(t)
		status, location := e.noFollow("/files/" + project + "/" + gAll + "/a")
		if status != http.StatusMovedPermanently || location != "/files/"+project+"/"+gAll+"/a/" {
			t.Errorf("a without its slash: %d, Location %q", status, location)
		}
		if a := e.do(e.admin, http.MethodGet, gAll, "nothing", nil); a.Status != http.StatusNotFound {
			t.Errorf("a name no member has: %d, want 404", a.Status)
		}
	})

	t.Run("R-GENERIC-030 a checksum file comes from the member that serves its file", func(t *testing.T) {
		e := e.at(t)
		sum := sha256.Sum256(tLocal)
		a := e.do(e.admin, http.MethodGet, gAll, "t.bin.sha256", nil)
		if a.Status != http.StatusOK || !strings.HasPrefix(string(a.Body), hex.EncodeToString(sum[:])) || a.Header.Get(resolved) != gLocal {
			t.Errorf("t.bin.sha256: %d from %q, %q; want generic-local's digest", a.Status, a.Header.Get(resolved), a.Body)
		}
		if n := e.stub.requests("t.bin.sha256"); n != 0 {
			t.Errorf("the stub was asked for t.bin.sha256 %d times, want never", n)
		}
		zsum := sha256.Sum256(z)
		if a := e.do(e.admin, http.MethodGet, gAll, "a/z.sha256", nil); a.Status != http.StatusOK ||
			!strings.HasPrefix(string(a.Body), hex.EncodeToString(zsum[:])) || a.Header.Get(resolved) != gRemote {
			t.Errorf("a/z.sha256: %d from %q, %q; want generic-remote's digest", a.Status, a.Header.Get(resolved), a.Body)
		}
		if a := e.do(e.admin, http.MethodGet, gAll, "nothing.sha256", nil); a.Status != http.StatusNotFound {
			t.Errorf("the checksum file of a file no member serves: %d, want 404", a.Status)
		}
	})

	t.Run("R-STOR-016 the item information through the virtual repository is the serving member's", func(t *testing.T) {
		e := e.at(t)
		item := func(token, p string) (int, string, string) {
			a := e.st.Do(e.r, http.MethodGet, "/api/v1/projects/"+project+"/repositories/"+gAll+"/items?path="+url.QueryEscape(p), token, nil)
			var it struct {
				Repository   string `json:"repository"`
				ResolvedFrom string `json:"resolvedFrom"`
			}
			_ = json.Unmarshal(a.Body, &it)
			return a.Status, it.Repository, it.ResolvedFrom
		}
		for p, member := range map[string]string{"a/x": gLocal, "a/z": gRemote, "@acme/gate/-/gate-1.0.0.tgz": nLocal} {
			if st, repo, from := item(e.admin, p); st != http.StatusOK || repo != project+"/"+member || from != member {
				t.Errorf("the item %s: %d, repository %q, resolvedFrom %q; want %s", p, st, repo, from, member)
			}
		}
		if st, _, _ := item(e.carol, "a/z"); st != http.StatusNotFound {
			t.Errorf("carol's item a/z, only generic-remote has it: %d, want 404", st)
		}
	})

	t.Run("R-REPO-065 a HEAD of a moving name asks the name and downloads its target", func(t *testing.T) {
		e := e.at(t)
		m := bytesOf("moving ", 64)
		e.stub.file("v1/m", m)
		e.stub.moved("latest/m", "v1/m")
		if a := e.do(e.admin, http.MethodHead, gAll, "latest/m", nil); a.Status != http.StatusOK || a.Header.Get(resolved) != gRemote {
			t.Fatalf("the HEAD of latest/m: %d from %q", a.Status, a.Header.Get(resolved))
		}
		testenv.WaitFor(t, "the background download of v1/m", 30*time.Second, func() bool { return e.stored(gRemote, "v1/m") == 1 })
		if n := e.stored(gRemote, "latest/m"); n != 0 {
			t.Errorf("the name latest/m is stored as a file")
		}
		servedFrom(t, "a GET of the name after the HEAD", e.do(e.admin, http.MethodGet, gAll, "latest/m", nil), gRemote, m)
	})
	t.Run("R-GENERIC-021 a file the upstream replaced is the present one through the virtual repository", func(t *testing.T) {
		e := e.at(t)
		first, second := bytesOf("first ", 64), bytesOf("second ", 60)
		e.stub.file("nightly.bin", first)
		get := func() testenv.Answer { return e.do(e.admin, http.MethodGet, gFollow, "nightly.bin", nil) }
		servedFrom(t, "the first GET", get(), gNow, first)
		servedFrom(t, "the stored file", get(), gNow, first)
		e.stub.file("nightly.bin", second)
		servedFrom(t, "a GET after the upstream replaced the file", get(), gNow, second)
	})
}
