//go:build integration

package npm

import (
	"fmt"
	"slices"
	"sync"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// itemCount counts the live items at a path.
func (e *env) itemCount(repo, path string) int64 {
	e.t.Helper()
	return e.st.Number(`SELECT count(*) FROM items i JOIN repositories r ON r.id = i.repo_id WHERE r.key = $1 AND i.path = $2 AND i.kind = 'file'`, repo, path)
}

func (e *env) tombstones(repo, name string) int64 {
	e.t.Helper()
	return e.st.Number(`SELECT count(*) FROM npm_tombstones t JOIN repositories r ON r.id = t.repo_id WHERE r.key = $1 AND t.name = $2`, repo, name)
}

// TestR_NPM_016_DistTagWrites: tag writes through any replica, their refusals, their
// audit and the effect on the document.
func TestR_NPM_016_DistTagWrites(t *testing.T) {
	e := newEnv(t)
	a, b := e.replica("web-a"), e.replica("web-b")
	for _, v := range []string{"1.0.0", "1.1.0", "2.0.0"} {
		e.mustPublish(a, "npm-local", e.tokA, pkg{Name: "tagged", Version: v})
	}
	e.mustPublish(a, "npm-local", e.tokA, pkg{Name: "tagged", Version: "3.0.0-beta.1", Tag: "next"})
	tags := func(r *testenv.Replica) map[string]string {
		ans := e.get(r, "npm-local", "-/package/tagged/dist-tags", e.tokC)
		if ans.Status != 200 {
			t.Fatalf("%d %s", ans.Status, ans.Body)
		}
		out := map[string]string{}
		for k, v := range ans.JSON(t) {
			out[k], _ = v.(string)
		}
		return out
	}
	if got := tags(b); got["latest"] != "2.0.0" || got["next"] != "3.0.0-beta.1" || len(got) != 2 {
		t.Fatalf("tags %v", got)
	}
	t.Run("a tag is added through one replica and is in force on the other", func(t *testing.T) {
		before := e.revSeq("npm-local", "tagged")
		ans := e.send(a, "PUT", "npm-local", "-/package/tagged/dist-tags/stable", e.tokA, `"1.1.0"`)
		if ans.Status != 200 || ans.JSON(t)["ok"] != true {
			t.Fatalf("%d %s", ans.Status, ans.Body)
		}
		if tags(b)["stable"] != "1.1.0" || e.revSeq("npm-local", "tagged") != before+1 {
			t.Fatalf("tags %v rev_seq %d -> %d", tags(b), before, e.revSeq("npm-local", "tagged"))
		}
		if e.events("npm.dist_tag.set", "tagged", "") != 1 {
			t.Fatalf("npm.dist_tag.set events: %d", e.events("npm.dist_tag.set", "tagged", ""))
		}
	})
	t.Run("latest moves to an older version", func(t *testing.T) {
		if ans := e.send(b, "PUT", "npm-local", "-/package/tagged/dist-tags/latest", e.tokA, `"1.0.0"`); ans.Status != 200 {
			t.Fatalf("%d %s", ans.Status, ans.Body)
		}
		if tags(a)["latest"] != "1.0.0" {
			t.Fatalf("%v", tags(a))
		}
		e.send(b, "PUT", "npm-local", "-/package/tagged/dist-tags/latest", e.tokA, `"2.0.0"`)
	})
	t.Run("a request that changes nothing raises nothing", func(t *testing.T) {
		before := e.revSeq("npm-local", "tagged")
		events := e.events("npm.dist_tag.set", "tagged", "")
		if ans := e.send(a, "PUT", "npm-local", "-/package/tagged/dist-tags/stable", e.tokA, `"1.1.0"`); ans.Status != 200 {
			t.Fatalf("%d", ans.Status)
		}
		if e.revSeq("npm-local", "tagged") != before || e.events("npm.dist_tag.set", "tagged", "") != events {
			t.Fatal("a no-op changed the package")
		}
	})
	t.Run("the refusals", func(t *testing.T) {
		for _, c := range []struct {
			name, method, path, token string
			body                      any
			status                    int
			code                      string
		}{
			{"a tag that is a range", "PUT", "-/package/tagged/dist-tags/1.x", e.tokA, `"1.0.0"`, 400, "npm_invalid_tag"},
			{"a version that is not published", "PUT", "-/package/tagged/dist-tags/beta", e.tokA, `"9.9.9"`, 400, "npm_invalid_tag"},
			{"a version that is no version", "PUT", "-/package/tagged/dist-tags/beta", e.tokA, `"latest"`, 400, "npm_invalid_version"},
			{"an unknown package", "PUT", "-/package/nope/dist-tags/beta", e.tokA, `"1.0.0"`, 404, "not_found"},
			{"removing latest", "DELETE", "-/package/tagged/dist-tags/latest", e.tokA, nil, 400, "npm_invalid_tag"},
			{"removing a tag that is not there", "DELETE", "-/package/tagged/dist-tags/nothing", e.tokA, nil, 404, "not_found"},
			{"a caller who may only read", "PUT", "-/package/tagged/dist-tags/beta", e.tokC, `"1.0.0"`, 403, "forbidden"},
			{"a deployer who does not own the name", "PUT", "-/package/tagged/dist-tags/beta", e.tokB, `"1.0.0"`, 403, "package_owned_by_other_owner"},
			{"a deployer who does not own the name removing a tag", "DELETE", "-/package/tagged/dist-tags/stable", e.tokB, nil, 403, "package_owned_by_other_owner"},
		} {
			ans := e.send(a, c.method, "npm-local", c.path, c.token, c.body)
			if ans.Status != c.status || code(t, ans) != c.code {
				t.Errorf("%s: %d %s", c.name, ans.Status, ans.Body)
			}
		}
		if tags(a)["beta"] != "" || tags(a)["stable"] != "1.1.0" {
			t.Fatalf("a refused write changed the tags: %v", tags(a))
		}
	})
	t.Run("a tag is removed", func(t *testing.T) {
		if ans := e.send(b, "DELETE", "npm-local", "-/package/tagged/dist-tags/stable", e.tokA, nil); ans.Status != 200 {
			t.Fatalf("%d %s", ans.Status, ans.Body)
		}
		if _, ok := tags(a)["stable"]; ok || e.events("npm.dist_tag.delete", "tagged", "") != 1 {
			t.Fatalf("tags %v", tags(a))
		}
	})
}

// TestR_NPM_016_ConcurrentTagWritesPublishesAndUnpublishes: writes of all kinds through
// three replicas at once leave a package with a latest tag that points to a live
// version and no tag that points to a removed one (R-NPM-016).
func TestR_NPM_016_ConcurrentTagWritesPublishesAndUnpublishes(t *testing.T) {
	e := newEnv(t)
	reps := []*testenv.Replica{e.replica("web-a"), e.replica("web-b"), e.replica("web-c")}
	for i := range 10 {
		e.mustPublish(reps[0], "npm-local", e.tokA, pkg{Name: "mix", Version: fmt.Sprintf("1.0.%d", i)})
	}
	var wg sync.WaitGroup
	fail := make(chan string, 64)
	report := func(format string, args ...any) {
		select {
		case fail <- fmt.Sprintf(format, args...):
		default:
		}
	}
	run := func(f func()) {
		wg.Add(1)
		go func() { defer wg.Done(); f() }()
	}
	run(func() { // publishes
		for i := range 5 {
			if a := e.publish(reps[0], "npm-local", e.tokA, pkg{Name: "mix", Version: fmt.Sprintf("2.0.%d", i)}); a.Status != 201 {
				report("publish 2.0.%d: %d %s", i, a.Status, a.Body)
			}
		}
	})
	run(func() { // unpublishes of the oldest five, each with the read-modify-write of npm
		for i := range 5 {
			version := fmt.Sprintf("1.0.%d", i)
			for attempt := 0; ; attempt++ {
				ans := e.st.Do(reps[1], "GET", "/api/npm/it/npm-local/mix?write=true", e.tokA, nil)
				var doc map[string]any
				if err := jsonUnmarshal(ans.Body, &doc); err != nil || doc["versions"] == nil {
					report("read for write: %d %s", ans.Status, ans.Body)
					return
				}
				delete(doc["versions"].(map[string]any), version)
				put := e.st.Do(reps[1], "PUT", "/api/npm/it/npm-local/mix/-rev/"+doc["_rev"].(string), e.tokA, doc)
				if put.Status == 200 {
					break
				}
				if put.Status != 409 || attempt > 50 {
					report("unpublish %s: %d %s", version, put.Status, put.Body)
					return
				}
			}
		}
	})
	run(func() { // tags on versions that stay
		for i := range 10 {
			tag := fmt.Sprintf("t%d", i)
			if a := e.st.Do(reps[2], "PUT", "/api/npm/it/npm-local/-/package/mix/dist-tags/"+tag, e.tokA, fmt.Sprintf(`"1.0.%d"`, 5+i%5)); a.Status != 200 {
				report("tag %s: %d %s", tag, a.Status, a.Body)
			}
			if i%3 == 0 {
				e.st.Do(reps[2], "DELETE", "/api/npm/it/npm-local/-/package/mix/dist-tags/"+tag, e.tokA, nil)
			}
		}
	})
	run(func() { // latest moved around
		for i := range 8 {
			a := e.st.Do(reps[0], "PUT", "/api/npm/it/npm-local/-/package/mix/dist-tags/latest", e.tokA, fmt.Sprintf(`"1.0.%d"`, 5+i%5))
			if a.Status != 200 {
				report("latest: %d %s", a.Status, a.Body)
			}
		}
	})
	wg.Wait()
	close(fail)
	for f := range fail {
		t.Error(f)
	}
	if t.Failed() {
		return
	}
	doc := document(t, e.get(reps[1], "npm-local", "mix", e.tokA))
	live := versionNames(doc)
	if len(live) != 10 {
		t.Fatalf("versions %v", live)
	}
	tags := tagsOfDoc(doc)
	if tags["latest"] == "" {
		t.Fatalf("no latest: %v", tags)
	}
	for tag, v := range tags {
		if !slices.Contains(live, v) {
			t.Errorf("tag %s points to %s, which is not live", tag, v)
		}
	}
	if stored := e.tags("npm-local", "mix"); fmt.Sprint(stored) != fmt.Sprint(tags) {
		t.Fatalf("stored %v, document %v", stored, tags)
	}
	if e.tombstones("npm-local", "mix") != 5 {
		t.Fatalf("%d tombstones", e.tombstones("npm-local", "mix"))
	}
}

func scopeDefault() scope.Scope { return scope.Default() }
