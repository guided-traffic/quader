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
	"slices"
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
	// R-GEMS-020: the creation of a virtual repository enqueues its first build, which fetches the versions of a remote member that stored
	// none; no request is sent before the build is there.
	t.Run("a new virtual repository is built without a request", func(t *testing.T) {
		e := e.at(t)
		e.manage(http.MethodPost, "", "", http.StatusCreated, map[string]any{
			"key": fresh, "class": "virtual", "format": "rubygems", "virtual": map[string]any{"members": []string{other, remote}},
		})
		e.builtUntil(fresh, "the first build", "acme-remote "+remote, claimed+" "+remote, "rack "+remote, "shared "+remote)
	})
	shared := gemtest.Spec{Name: "shared", Version: "9.0.0"}
	status(t, e.push(all, shared), http.StatusOK, "the push of shared through the virtual repository")
	status(t, e.push(other, gemtest.Spec{Name: "acme-other", Version: "1.0.0"}), http.StatusOK, "the push of acme-other")
	if n := e.st.Number(`SELECT count(*) FROM items i JOIN repositories r ON r.id = i.repo_id
		WHERE r.key = $1 AND i.path = 'gems/shared-9.0.0.gem' AND i.trashed_at IS NULL`, local); n != 1 {
		t.Fatalf("the push through the virtual repository stored %d .gem in its deployment target, want 1", n)
	}
	var built testenv.Answer

	// R-GEMS-020: the pushes built the index, in one run or in two; a request that finds none waits for the first build, and its 503 is a
	// unit test's.
	t.Run("the first request is served the build", func(t *testing.T) {
		e := e.at(t)
		e.versionsUntil("shared 9.0.0 ")
		built = e.versionsUntil("acme-other 1.0.0 ")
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
		want := []string{
			"acme-other 1.0.0 " + md5hex(info(other, "acme-other")),
			"acme-remote 1.0.0,1.0.0-" + native.Part + " " + md5hex(e.stub.Info("acme-remote")),
			"rack 2.2.0,3.0.0,3.1.0 " + md5hex(e.stub.Info("rack")), "shared 9.0.0 " + md5hex(info(local, "shared")),
		}
		_, body, _ := strings.Cut(string(built.Body), "---\n")
		lines := strings.Split(strings.TrimSuffix(body, "\n"), "\n")
		if slices.Sort(lines); !slices.Equal(lines, want) {
			t.Errorf("versions:\n%s\nwant the lines\n%s", built.Body, strings.Join(want, "\n"))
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

	// R-GEMS-020, R-GEMS-021: a push through the virtual repository enqueues its build, which appends one line although the last build is
	// younger than rubygems.virtual_index_interval; a Bundler-shaped Range reads only that line, and the Repr-Digest is the whole file's.
	t.Run("a push appends one line that a Range reads", func(t *testing.T) {
		e := e.at(t)
		old := e.get(all, "versions")
		status(t, e.push(all, gemtest.Spec{Name: "acme-new", Version: "1.0.0"}), http.StatusOK, "the push of acme-new")
		now := e.versionsUntil("acme-new 1.0.0 ")
		status(t, e.get(all, "gems/acme-new-1.0.0.gem"), http.StatusOK, "the pushed .gem through the virtual repository")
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

	// R-GEMS-021: a yank through the virtual repository yanks in its deployment target, and the build it enqueues appends the removal.
	t.Run("a yank through the virtual repository", func(t *testing.T) {
		e := e.at(t)
		a := e.send(http.MethodDelete, all, "api/v1/gems/yank", e.admin, []byte("gem_name=acme-new&version=1.0.0"),
			"Content-Type", "application/x-www-form-urlencoded")
		status(t, a, http.StatusOK, "the yank")
		status(t, e.get(local, "info/acme-new"), http.StatusNotFound, "the deployment target's info of the yanked gem")
		e.versionsUntil("acme-new -1.0.0 ")
		// R-GEMS-020: versions names the gem in the line of its removal, and its info is the empty document until the file is written anew.
		info := e.get(all, "info/acme-new")
		if status(t, info, http.StatusOK, "the info of the gem versions still names"); string(info.Body) != "---\n" || unserved(e) != "acme-new" {
			t.Errorf("info/acme-new after the yank: %q; the names without a member: %q", info.Body, unserved(e))
		}

		// A withdrawal of one platform's build is followed alone.
		for _, platform := range []string{"", "x86_64-linux"} {
			status(t, e.push(all, gemtest.Spec{Name: "acme-built", Version: "1.0.0", Platform: platform}), http.StatusOK, "the push of acme-built "+platform)
		}
		e.versionsUntil("1.0.0-x86_64-linux ")
		a = e.send(http.MethodDelete, all, "api/v1/gems/yank", e.admin, []byte("gem_name=acme-built&version=1.0.0&platform=x86_64-linux"),
			"Content-Type", "application/x-www-form-urlencoded")
		status(t, a, http.StatusOK, "the yank of one platform")
		e.versionsUntil("acme-built -1.0.0-x86_64-linux ")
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
		status(t, e.get(all, "info/acme-new"), http.StatusNotFound, "the info of the gem the new versions does not name")
		if got := unserved(e); got != "" {
			t.Errorf("the names without a member after the reindex: %q", got)
		}
	})

	// R-GEMS-020: narrow reads acme-* of the members: versions and names without the other names, kept for its reads with an ETag that is
	// not the whole file's; no specs.
	t.Run("a filtered caller", func(t *testing.T) {
		e := e.at(t)
		for _, p := range []string{"versions", "names"} {
			a := e.send(http.MethodGet, all, p, e.narrow, nil)
			body := string(a.Body)
			if a.Status != http.StatusOK || !strings.Contains(body, "acme-other") || !strings.Contains(body, "acme-remote") ||
				strings.Contains(body, "rack") || strings.Contains(body, "shared") || a.Header.Get("ETag") == "" {
				t.Errorf("narrow's %s: %d %v %s", p, a.Status, a.Header, body)
			}
			status(t, e.send(http.MethodGet, all, p, e.narrow, nil, "If-None-Match", a.Header.Get("ETag")), http.StatusNotModified, "narrow's "+p+" again")
			status(t, e.get(all, p, "If-None-Match", a.Header.Get("ETag")), http.StatusOK, p+" with narrow's ETag")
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

	// R-GEMS-020: every change of a member, of its rules and claims and of the virtual repository's members enqueues the build in its
	// transaction, less than rubygems.virtual_index_interval after the last one; no request is sent in between. acme-other is the push
	// before the first subtest.
	t.Run("each change is built without a request", func(t *testing.T) {
		e := e.at(t)
		status(t, e.push(other, gemtest.Spec{Name: "shared", Version: "8.0.0"}), http.StatusOK, "the push of shared to "+other)
		e.builtUntil(fresh, "the build of a push that takes a name over",
			"acme-other "+other, "acme-remote "+remote, claimed+" "+remote, "rack "+remote, "shared "+other)
		status(t, e.st.PutDeliveryRule(e.r, e.admin, project+"/"+remote, testenv.Rule{Kind: "package", Name: "rack", Effect: "block"}),
			http.StatusCreated, "the rule")
		e.builtUntil(fresh, "the build of a rule", "acme-other "+other, "acme-remote "+remote, claimed+" "+remote, "shared "+other)
		if n := e.st.Number(`SELECT count(*) FROM job j JOIN repositories r ON r.id::text = j.target_key
			WHERE j.kind = 'rubygems-index' AND r.key = $1`, remote); n == 0 {
			t.Error("the rule enqueued no build of the remote itself")
		}
		e.manage(http.MethodPut, "/"+other, "/claims", http.StatusOK, map[string]any{"claims": []any{map[string]any{"pattern": claimed}}}, "If-Match", "*")
		e.builtUntil(fresh, "the build of a claim", "acme-other "+other, "acme-remote "+remote, "shared "+other)
		// A claim of a repository that is no member is none of the build's (Q-GEMS-38880), a global one is: the first version of a name in
		// gems-local takes a claim and leaves the build current for the next read.
		e.idle()
		status(t, e.push(local, gemtest.Spec{Name: "acme-elsewhere", Version: "1.0.0"}), http.StatusOK, "the push to a repository that is no member")
		if n := e.st.Number(`SELECT count(*) FROM namespace_claims WHERE pattern = 'acme-elsewhere' AND source = 'auto'`); n != 1 {
			t.Fatalf("the push took %d claims, want 1", n)
		}
		status(t, e.get(fresh, "versions"), http.StatusOK, "versions after a claim elsewhere")
		if n := e.st.Number(`SELECT count(*) FROM job j JOIN repositories r ON r.id::text = j.target_key
			WHERE j.kind = 'rubygems-index' AND j.state IN ('queued', 'running') AND r.key = $1`, fresh); n != 0 {
			t.Error("a claim of a repository that is no member made the read ask for a build")
		}
		own := []any{map[string]any{"pattern": claimed}, map[string]any{"pattern": beside}}
		global := map[string]any{"pattern": "acme-remote", "scope": "global"}
		e.manage(http.MethodPut, "/"+local, "/claims", http.StatusOK, map[string]any{"claims": append(slices.Clone(own), global)}, "If-Match", "*")
		e.builtUntil(fresh, "the build of a global claim elsewhere", "acme-other "+other, "shared "+other)
		e.manage(http.MethodPut, "/"+local, "/claims", http.StatusOK, map[string]any{"claims": own}, "If-Match", "*")
		e.builtUntil(fresh, "the build of its withdrawal", "acme-other "+other, "acme-remote "+remote, "shared "+other)
		e.manage(http.MethodPatch, "/"+fresh, "", http.StatusOK, map[string]any{"virtual": map[string]any{"members": []string{other}}},
			"Content-Type", "application/merge-patch+json", "If-Match", "*")
		e.builtUntil(fresh, "the build of a change of the members", "acme-other "+other, "shared "+other)
	})

	// R-GEMS-020, Q-GEMS-19940: a read that finds the state moved on asks for a build after rubygems.virtual_index_interval; a push moves
	// that build to now. A build made before a remote member's versions were stored (its cursor taken away here) is not served: the read
	// waits for the next one.
	t.Run("a read keeps the interval and a push does not", func(t *testing.T) {
		e := e.at(t)
		waits := func() bool {
			return e.st.Number(`SELECT count(*) FROM job j JOIN repositories r ON r.id::text = j.target_key
				WHERE j.kind = 'rubygems-index' AND j.state = 'queued' AND j.run_at > now() + interval '20 seconds' AND r.key = $1`, all) == 1
		}
		state := func() string {
			return e.st.Text(`SELECT b.fingerprint FROM rubygems_builds b JOIN repositories r ON r.id = b.repo_id WHERE r.key = $1`, all)
		}
		age := func(set string) {
			e.st.Exec(`UPDATE rubygems_builds SET `+set+` WHERE repo_id = (SELECT id FROM repositories WHERE key = $1)`, all)
		}
		e.idle()
		age(`fingerprint = 'older', built_at = now()`)
		status(t, e.get(all, "versions"), http.StatusOK, "versions of an older state")
		if !waits() || state() != "older" {
			t.Fatalf("the read's build does not wait for the interval: state %q", state())
		}
		status(t, e.push(local, gemtest.Spec{Name: "acme-new", Version: "2.0.0"}), http.StatusOK, "the push")
		e.versionsUntil("acme-new 2.0.0 ")
		// A push after a build that took an hour is built when the interval has passed, the longest pause (Q-GEMS-38890): the run enqueued
		// behind the pushes asks for that one itself. A push after a short build is built at once, as above.
		e.idle()
		age(`took_ms = 3600000, built_at = now()`)
		last := state()
		status(t, e.push(local, gemtest.Spec{Name: "acme-new", Version: "2.1.0"}), http.StatusOK, "the push after a long build")
		testenv.WaitFor(t, "the run that waits for the pause to pass", 15*time.Second, waits)
		if n := e.st.Number(`SELECT count(*) FROM job WHERE kind = 'rubygems-index' AND state = 'queued' AND run_at > now() + interval '60 seconds'`); n != 0 || state() != last {
			t.Errorf("the run waits past the interval (%d) or has built: state %q, before %q", n, state(), last)
		}
		age(`took_ms = 0`)
		status(t, e.push(local, gemtest.Spec{Name: "acme-new", Version: "2.2.0"}), http.StatusOK, "the push after a short build")
		e.versionsUntil("acme-new 2.1.0,2.2.0 ")
		e.idle()
		if n := e.st.Number(`SELECT took_ms FROM rubygems_builds b JOIN repositories r ON r.id = b.repo_id WHERE r.key = $1`, all); n <= 0 {
			t.Errorf("the build says it took %d ms", n)
		}
		age(`fingerprint = 'older', cursors = '[]'`)
		if status(t, e.get(all, "versions"), http.StatusOK, "versions of a build without the remote"); state() == "older" {
			t.Error("the read was served the build made before the remote's versions were stored")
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
