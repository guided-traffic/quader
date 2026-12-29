package mirror

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/repository"
)

// changeAt lets the repository change when the pass first sends a request of the kind, and refuses each request for another version than
// the one the reader of the rig holds, as the remote engine does (Q-REPO-8400). It returns the versions asked, by kind.
func changeAt(g *rig, kind string, change func()) (asked func() []string) {
	var mu sync.Mutex
	var log []string
	changed := false
	first := g.repo.Version
	g.host.sent = func(what string, repo repository.Repository) error {
		mu.Lock()
		defer mu.Unlock()
		if what == kind && !changed {
			changed = true
			change()
		}
		now, err := g.repos.ByID(g.t.Context(), rigRepoID)
		held := err == nil && now.Version == repo.Version
		log = append(log, fmt.Sprintf("%s+%d", what, repo.Version-first))
		if !held {
			return fmt.Errorf("%w: %w", ErrRepositoryChanged, errs.E(errs.Unavailable, errs.CodeUnavailable, "changed"))
		}
		return nil
	}
	return func() []string {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(log)
	}
}

// TestR_REPO_033_APassGoesOnWithTheStoredVersion: a request of a mirror pass that is refused because another version of the repository is
// stored makes the pass read the repository again and send the request once more with it, whichever request it is; it is no failure of a
// package and no attempt of it. A repository that is gone, disabled, paused or no mirror any more ends the pass as it does between two
// packages, and a change the pass cannot go on with ends the attempt and leaves the pass due at once (Q-REPO-8400). Unit tier, fakes,
// milliseconds.
func TestR_REPO_033_APassGoesOnWithTheStoredVersion(t *testing.T) {
	small := func(t *testing.T) *rig {
		g := newRig(t, nil, "")
		g.names("a", "b")
		g.plan("a", "1.0.0")
		g.plan("b", "1.0.0")
		return g
	}
	for _, kind := range []string{"methods", "names", "plan", "fill"} {
		t.Run("the "+kind+" are asked again with the stored version", func(t *testing.T) {
			g := small(t)
			asked := changeAt(g, kind, func() { g.update(nil, `{"concurrency":1}`) })
			res, err := g.run()
			if err != nil {
				t.Fatal(err)
			}
			mustEqual(t, "outcome", fmt.Sprint(res.get("outcome")), "complete")
			mustEqual(t, "packagesFailed", res.get("packagesFailed"), any(float64(0)))
			mustContain(t, "stored", g.host.stored(), g.paths("a", "b")...)
			sent := asked()
			i := slices.Index(sent, kind+"+0")
			if i < 0 || sent[i+1] != kind+"+1" || slices.ContainsFunc(sent[i+1:], func(s string) bool { return strings.HasSuffix(s, "+0") }) {
				t.Fatalf("the requests: %v", sent)
			}
		})
	}

	disabled := func(g *rig) {
		r := buildRepo(g.t, "npm-mirror", rigRepoID, mirrorDoc(g.t, nil, ""))
		r.Disabled = true
		g.repos.set(r)
	}
	for _, tc := range []struct {
		name   string
		change func(*rig)
		keeps  bool
	}{
		{"gone", func(g *rig) { g.repos.remove(qr("npm-mirror")) }, false},
		{"disabled", disabled, true},
		{"paused", func(g *rig) { g.update(nil, `{"concurrency":1,"paused":true}`) }, true},
	} {
		t.Run("a repository that is "+tc.name+" ends the pass", func(t *testing.T) {
			g := small(t)
			asked := changeAt(g, "plan", func() { tc.change(g) })
			res, err := g.run()
			if err != nil {
				t.Fatal(err)
			}
			mustEqual(t, "outcome", fmt.Sprint(res.get("outcome")), "stopped")
			mustEqual(t, "packagesFailed", res.get("packagesFailed"), any(float64(0)))
			sent := asked()
			if sent[len(sent)-1] != "plan+0" || g.store.state(rigRepoID).InProgress() != tc.keeps {
				t.Fatalf("the requests %v, the state %+v", sent, g.store.state(rigRepoID))
			}
		})
	}

	t.Run("a version that stays refused ends the attempt, and the pass is due at once", func(t *testing.T) {
		g := small(t)
		refuse := true
		g.host.sent = func(what string, _ repository.Repository) error {
			if refuse && what == "plan" {
				return ErrRepositoryChanged
			}
			return nil
		}
		res, err := g.run()
		if err != nil {
			t.Fatal(err)
		}
		st := g.store.state(rigRepoID)
		if fmt.Sprintf("%v %v", res.get("outcome"), res.get("reason")) != "stopped configuration_changed" || !st.InProgress() || st.NextPassAt.After(g.clock.Now()) {
			t.Fatalf("%+v, next %v", res.v, st.NextPassAt)
		}
		refuse = false
		if res, err = g.run(); err != nil {
			t.Fatal(err)
		}
		mustEqual(t, "outcome", fmt.Sprint(res.get("outcome")), "complete")
		mustContain(t, "stored", g.host.stored(), g.paths("a", "b")...)
	})

	t.Run("the read of an index goes on after a change that keeps the URL", func(t *testing.T) {
		g, l := indexRig(t, "")
		l.gets = true
		asked := changeAt(g, "get", func() { g.update(nil, "") })
		res, err := g.run()
		if err != nil {
			t.Fatal(err)
		}
		mustEqual(t, "outcome", fmt.Sprint(res.get("outcome")), "complete")
		if n := strings.Count(strings.Join(asked(), " "), "get+"); n != 4 {
			t.Fatalf("%d requests for three indexes and one refusal: %v", n, asked())
		}
	})

	t.Run("a change of the URL while the indexes are read makes the step again", func(t *testing.T) {
		g, l := indexRig(t, "")
		l.gets = true
		moved := func() {
			doc := strings.Replace(string(mirrorDoc(t, nil, "")), "registry.example.org", "registry.example.net", 1)
			g.repo = buildRepo(t, "npm-mirror", rigRepoID, []byte(doc))
			g.repos.set(g.repo)
		}
		changeAt(g, "get", moved)
		res, err := g.run()
		if err != nil || fmt.Sprintf("%v %v", res.get("outcome"), res.get("reason")) != "stopped configuration_changed" {
			t.Fatalf("%+v, %v", res.v, err)
		}
		if res, err = g.run(); err != nil {
			t.Fatal(err)
		}
		mustEqual(t, "outcome", fmt.Sprint(res.get("outcome")), "complete")
		mustContain(t, "the reads", l.reads, "one", "two", "three")
	})
}
