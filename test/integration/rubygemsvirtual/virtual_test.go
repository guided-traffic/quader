//go:build integration

package rubygemsvirtual

import (
	"bytes"
	"crypto/md5" //nolint:gosec // the compact index names an info file by its MD5
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats/rubygems/gemtest"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/rubygemsstub"
)

func md5hex(b []byte) string {
	sum := md5.Sum(b) //nolint:gosec // the compact index names an info file by its MD5
	return hex.EncodeToString(sum[:])
}

// TestR_GEMS_020_TheVirtualIndex: one installation, the stub as rubygems.org, the virtual repository gems-all over gems-local (its deploy
// target), gems-other and gems-remote. The subtests run in order, each on what the one before stored.
//
// Integration, area rubygemsvirtual: four gems pushed and six files upstream, each .gem of a few kilobytes; versions of a few hundred
// bytes.
func TestR_GEMS_020_TheVirtualIndex(t *testing.T) {
	// acme-remote has a file at its content address beside its pure one (R-GEMS-003).
	native := rubygemsstub.Version{Version: "1.0.0", BuiltFor: "arm64-darwin", Body: gemtest.Gem(gemtest.Spec{Name: "acme-remote", Version: "1.0.0", Platform: "arm64-darwin"})}
	sum := sha256.Sum256(native.Body)
	native.Part = hex.EncodeToString(sum[:4])
	e := newEnv(t, func(s *rubygemsstub.Server) {
		s.Publish("rack", version("rack", "2.2.0"), version("rack", "3.0.0"), version("rack", "3.1.0"))
		s.Publish("shared", version("shared", "1.0.0"))
		s.Publish(claimed, version(claimed, "1.0.0"))
		s.Publish("acme-remote", version("acme-remote", "1.0.0"), native)
	})
	shared := gemtest.Spec{Name: "shared", Version: "9.0.0"}
	status(t, e.push(all, shared), http.StatusOK, "the push of shared through the virtual repository")
	status(t, e.push(other, gemtest.Spec{Name: "acme-other", Version: "1.0.0"}), http.StatusOK, "the push of acme-other")
	if n := e.st.Number(`SELECT count(*) FROM items i JOIN repositories r ON r.id = i.repo_id
		WHERE r.key = $1 AND i.path = 'gems/shared-9.0.0.gem' AND i.trashed_at IS NULL`, local); n != 1 {
		t.Fatalf("the push through the virtual repository stored %d .gem in its deployment target, want 1", n)
	}
	var built testenv.Answer

	// R-GEMS-020: the first request asks for the build, and the job builds it; its 503 while none is there is a unit test's.
	t.Run("the first request is served the build", func(t *testing.T) {
		e := e.at(t)
		built = e.versionsUntil("shared 9.0.0 ")
		if built.Header.Get("ETag") == "" || built.Header.Get("Repr-Digest") == "" {
			t.Errorf("the build without its validators: %v", built.Header)
		}
	})

	// R-GEMS-019: each name whole from its first member: shared from the local alone, claimed from no member (the local claims it and
	// holds it not), rack and acme-remote from the remote, although the local claims acme-remote-* (R-CUR-002), acme-other from the
	// second local; MD5s the members'.
	t.Run("each name is served whole from its first member", func(t *testing.T) {
		e := e.at(t)
		info := func(repo, name string) []byte {
			a := e.get(repo, "info/"+name)
			status(t, a, http.StatusOK, repo+" info/"+name)
			return a.Body
		}
		want := "---\nacme-other 1.0.0 " + md5hex(info(other, "acme-other")) + "\nacme-remote 1.0.0,1.0.0-" + native.Part + " " + md5hex(e.stub.Info("acme-remote")) +
			"\nrack 2.2.0,3.0.0,3.1.0 " + md5hex(e.stub.Info("rack")) + "\nshared 9.0.0 " + md5hex(info(local, "shared")) + "\n"
		if !strings.HasSuffix(string(built.Body), want) {
			t.Errorf("versions:\n%s\nwant the lines\n%s", built.Body, want)
		}
		a := e.get(all, "info/shared")
		if status(t, a, http.StatusOK, "info/shared"); !bytes.Equal(a.Body, info(local, "shared")) || a.Header.Get("Quader-Resolved-From") == "" {
			t.Errorf("info/shared through the virtual repository is not the local's: %q %v", a.Body, a.Header)
		}
		if !bytes.Equal(info(all, "rack"), e.stub.Info("rack")) {
			t.Errorf("info/rack through the virtual repository is not the upstream's")
		}
		if !bytes.Equal(info(all, "acme-remote"), e.stub.Info("acme-remote")) {
			t.Errorf("info/acme-remote through the virtual repository is not the upstream's")
		}
		status(t, e.get(all, "info/"+claimed), http.StatusNotFound, "info/"+claimed)
		g := e.get(all, "gems/shared-9.0.0.gem")
		if status(t, g, http.StatusOK, "the local's .gem"); !bytes.Equal(g.Body, gemtest.Gem(shared)) {
			t.Errorf("the local's .gem differs from the pushed one")
		}
		status(t, e.get(all, "gems/shared-1.0.0.gem"), http.StatusNotFound, "the remote's .gem of a name the local serves")
		g = e.get(all, "gems/rack-3.1.0.gem")
		if status(t, g, http.StatusOK, "the remote's .gem"); !bytes.Equal(g.Body, version("rack", "3.1.0").Body) {
			t.Errorf("the remote's .gem differs from the upstream's")
		}
		g = e.get(all, "gems/acme-remote-1.0.0-"+native.Part+".gem")
		if status(t, g, http.StatusOK, "the remote's .gem at its content address"); !bytes.Equal(g.Body, native.Body) {
			t.Errorf("the remote's .gem at its content address differs from the upstream's")
		}
	})

	// R-GEMS-020, R-GEMS-021: a push through the virtual repository is served by the old build until the build after the interval, which
	// appends one line; a Bundler-shaped Range reads only that line, and the Repr-Digest is the whole file's.
	t.Run("a push appends one line that a Range reads", func(t *testing.T) {
		e := e.at(t)
		old := e.get(all, "versions")
		status(t, e.push(all, gemtest.Spec{Name: "acme-new", Version: "1.0.0"}), http.StatusOK, "the push of acme-new")
		if a := e.get(all, "versions"); a.Header.Get("ETag") != old.Header.Get("ETag") {
			t.Errorf("the request after the push is not the old build")
		}
		e.backdate(all)
		now := e.versionsUntil("acme-new 1.0.0 ")
		line := "acme-new 1.0.0 " + md5hex(e.get(local, "info/acme-new").Body) + "\n"
		if string(now.Body) != string(old.Body)+line {
			t.Fatalf("the build after the push:\n%s\nwant the old one and %q", now.Body, line)
		}
		a := e.get(all, "versions", "Range", "bytes="+strconv.Itoa(len(old.Body)-1)+"-")
		sum := sha256.Sum256(now.Body)
		if a.Status != http.StatusPartialContent || string(a.Body) != "\n"+line ||
			a.Header.Get("Repr-Digest") != "sha-256=:"+base64.StdEncoding.EncodeToString(sum[:])+":" {
			t.Errorf("Bundler's range: %d %q %v", a.Status, a.Body, a.Header)
		}
		status(t, e.get(all, "versions", "If-None-Match", now.Header.Get("ETag")), http.StatusNotModified, "a revalidation")
	})

	// R-GEMS-021: a yank through the virtual repository yanks in its deployment target, and the next build appends the removal.
	t.Run("a yank through the virtual repository", func(t *testing.T) {
		e := e.at(t)
		a := e.send(http.MethodDelete, all, "api/v1/gems/yank", e.admin, []byte("gem_name=acme-new&version=1.0.0"),
			"Content-Type", "application/x-www-form-urlencoded")
		status(t, a, http.StatusOK, "the yank")
		status(t, e.get(local, "info/acme-new"), http.StatusNotFound, "the deployment target's info of the yanked gem")
		e.backdate(all)
		e.versionsUntil("acme-new -1.0.0 ")
	})

	// R-REPO-016, R-GEMS-020, Q-REPO-681: a reindex of the virtual repository answers 202 with the job rubygems-index, which writes the
	// build anew: the next versions holds no line of acme-new, whose push and yank the runs before appended; the remote without rules
	// answers 400. GET …/reindex, the read that makes the settings offer the rebuild (R-UI-291, Q-UI-2407), answers the virtual one with
	// that job and refuses the remote as the POST does.
	t.Run("a reindex writes the build anew", func(t *testing.T) {
		e := e.at(t)
		path := "/api/v1/projects/" + project + "/repositories/"
		status(t, e.st.Do(e.r, http.MethodPost, path+remote+"/reindex", e.admin, nil), http.StatusUnprocessableEntity, "the reindex of the remote")
		a := e.st.Do(e.r, http.MethodPost, path+all+"/reindex", e.admin, nil)
		var ref struct {
			Job struct{ ID, Kind string } `json:"job"`
		}
		if status(t, a, http.StatusAccepted, "the reindex"); json.Unmarshal(a.Body, &ref) != nil || ref.Job.Kind != "rubygems-index" {
			t.Fatalf("the reindex's job: %s", a.Body)
		}
		testenv.WaitFor(t, "the reindex's job to succeed", 15*time.Second, func() bool {
			return e.st.Text(`SELECT state::text FROM job WHERE id = $1`, ref.Job.ID) == "succeeded"
		})
		var latest struct {
			Job *struct{ ID, State string } `json:"job"`
		}
		g := e.st.Do(e.r, http.MethodGet, path+all+"/reindex", e.admin, nil)
		if status(t, g, http.StatusOK, "the newest reindex"); json.Unmarshal(g.Body, &latest) != nil || latest.Job == nil ||
			latest.Job.ID != ref.Job.ID || latest.Job.State != "succeeded" {
			t.Errorf("GET …/reindex of the virtual repository = %s, want the reindex's job, succeeded", g.Body)
		}
		status(t, e.st.Do(e.r, http.MethodGet, path+remote+"/reindex", e.admin, nil), http.StatusUnprocessableEntity, "the newest reindex of the remote")
		v := e.get(all, "versions")
		if status(t, v, http.StatusOK, "versions after the reindex"); strings.Contains(string(v.Body), "acme-new") ||
			!strings.Contains(string(v.Body), "\nshared 9.0.0 ") {
			t.Errorf("versions after the reindex is not written anew:\n%s", v.Body)
		}
	})

	// R-GEMS-020, H-4238: narrow reads acme-* of the members: versions and names without the other names, without validators; no specs.
	t.Run("a filtered caller", func(t *testing.T) {
		e := e.at(t)
		for _, p := range []string{"versions", "names"} {
			a := e.send(http.MethodGet, all, p, e.narrow, nil)
			body := string(a.Body)
			if a.Status != http.StatusOK || !strings.Contains(body, "acme-other") || !strings.Contains(body, "acme-remote") ||
				strings.Contains(body, "rack") || strings.Contains(body, "shared") || a.Header.Get("ETag") != "" {
				t.Errorf("narrow's %s: %d %v %s", p, a.Status, a.Header, body)
			}
		}
		status(t, e.send(http.MethodGet, all, "specs.4.8.gz", e.narrow, nil), http.StatusNotFound, "narrow's specs")
	})

	// R-GEMS-026: on the endpoint customers a rule exposes rack ~> 3.0 of the virtual repository: versions lists rack's 3.0.0 and 3.1.0
	// alone, with the MD5 no file has, and info/rack the two lines.
	t.Run("an endpoint that exposes rack ~> 3.0", func(t *testing.T) {
		e := e.at(t)
		rule := e.st.Do(e.r, http.MethodPost, "/api/v1/endpoints/customers/exposure-rules", e.admin, []byte(`{"name":"rack","repository":"`+
			project+`/`+all+`","packages":{"include":["rack"]},"versions":{"range":"~> 3.0"},"prereleases":false}`))
		status(t, rule, http.StatusCreated, "the rule")
		get := func(p string) testenv.Answer {
			t.Helper()
			return e.st.DoAt(e.r.Addr("customers"), customersHost, http.MethodGet, "/api/rubygems/"+project+"/"+all+"/"+p, e.acme, nil,
				"Quader-Authz-Min-Epoch", rule.Header.Get("Quader-Authz-Epoch"))
		}
		if a := get("versions"); a.Status != http.StatusOK || !strings.HasSuffix(string(a.Body), "---\nrack 3.0.0,3.1.0 00000000000000000000000000000000\n") {
			t.Errorf("versions on customers: %d %q", a.Status, a.Body)
		}
		a := get("info/rack")
		lines := strings.Split(strings.TrimSuffix(string(a.Body), "\n"), "\n")
		if a.Status != http.StatusOK || len(lines) != 3 || !strings.HasPrefix(lines[1], "3.0.0 ") || !strings.HasPrefix(lines[2], "3.1.0 ") {
			t.Errorf("info/rack on customers: %d %q", a.Status, a.Body)
		}
	})

	// R-GEMS-021: a virtual repository without a deployment target answers a push 405 with RubyGems' sentence.
	t.Run("a push to a virtual repository without a deployment target", func(t *testing.T) {
		e := e.at(t)
		a := e.push(bare, gemtest.Spec{Name: "acme-lost", Version: "1.0.0"})
		if a.Status != http.StatusMethodNotAllowed || !strings.Contains(string(a.Body), project+"/"+bare+" has no deployment target; push to a local repository.") {
			t.Errorf("the push: %d %s", a.Status, a.Body)
		}
	})
}
