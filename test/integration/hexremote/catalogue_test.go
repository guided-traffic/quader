//go:build integration

package hexremote

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/mirror"
	"github.com/guided-traffic/quader/test/hexstub"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// The cases of R-HEX-018 that only the stack shows, run in the installation of remote_test.go: the connection test's stages over the stub
// with the keys the form holds, the search over the upstream's names through the management API, and one pass of a mirror over the three
// names the stub signs. Every verdict of the stages, the search's order, the pages and the plan are the unit tests' (internal/formats/hex).

// mirrored is the mirror over the stub's repository catalogue.
const mirrored = "hex-mirror"

// stage is a stage of a connection test's result.
type stage struct {
	Name   string `json:"name"`
	State  string `json:"state"`
	Reason string `json:"reason"`
	Detail string `json:"detail"`
	Facts  []struct {
		Name  string `json:"name"`
		Value string `json:"value"`
	} `json:"facts"`
	Exchange *struct {
		URL    string `json:"url"`
		Status int    `json:"status"`
	} `json:"exchange"`
}

// facts are the stage's facts by name.
func (s stage) facts() map[string]string {
	out := map[string]string{}
	for _, f := range s.Facts {
		out[f.Name] = f.Value
	}
	return out
}

// connectionTest runs the connection test of a remote that is not saved, with the stub's root keys in the form, and returns its stages by
// name, read from the event done of its stream (R-UI-288).
func (e *env) connectionTest(upstream string) map[string]stage {
	e.t.Helper()
	a := e.st.Do(e.r, http.MethodPost, "/api/v1/projects/"+project+"/upstream-tests", e.admin, map[string]any{
		"format": "hex", "settings": map[string]any{"upstreamRootKeys": e.stub.Keys.RootKeysPEM()},
		"remote": map[string]any{"url": e.run.URL(upstream), "outboundProxy": map[string]any{"mode": "direct"}},
	})
	_, done, ok := strings.Cut(string(a.Body), "event: done\ndata: ")
	var res struct{ Stages []stage }
	if a.Status != http.StatusOK || !ok || json.Unmarshal([]byte(strings.SplitN(done, "\n", 2)[0]), &res) != nil {
		e.t.Fatalf("the connection test of %s: %d %.500s", upstream, a.Status, a.Body)
	}
	out := map[string]stage{}
	for _, s := range res.Stages {
		out[s.Name] = s
	}
	return out
}

// catalogueCases are the subtests of R-HEX-018.
func catalogueCases(t *testing.T, e *env) {
	e.stub.Add("catalogue", release("acme_one", "1.0.0"), release("acme_one", "1.1.0"), release("acme_two", "0.1.0"), release("tool_one", "2.0.0"))

	t.Run("the connection test checks the upstream's names with the keys of the form", func(t *testing.T) {
		e := e.at(t)
		got := e.connectionTest("catalogue")
		names := got["names"].facts()
		if got["keys"].State != "passed" || got["names"].State != "passed" || names["packages"] != "3" || names["repositoryNamed"] != "hexpm" ||
			names["verifiedBy"] != "upstream_root_keys" || names["currentUntil"] == "" {
			t.Errorf("the test of the stub: %+v", got)
		}
		got = e.connectionTest("absent")
		if s := got["format"]; s.State != "failed" || s.Reason != "hex_no_names" || got["names"].State != "not_reached" {
			t.Errorf("the test of an address without names: %+v", got)
		}
		e.stub.Fault("broken", hexstub.FaultSignature)
		s := e.connectionTest("broken")["names"]
		if s.State != "failed" || s.Reason != "hex_names_unverified" || s.facts()["expectedKey"] != "upstream_root_keys" ||
			s.Exchange == nil || !strings.HasSuffix(s.Exchange.URL, "/broken/names") || s.Exchange.Status != http.StatusOK {
			t.Errorf("the test of names another key signed: %+v, want it failed with the request and the answer", s)
		}
	})

	t.Run("a mirror finds the three names the upstream signs and stores their newest releases, and the search reads them", func(t *testing.T) {
		e := e.at(t)
		e.create(mirrored, "catalogue", map[string]any{"upstreamRootKeys": e.stub.Keys.RootKeysPEM()}, map[string]any{
			"mode": "mirror", "mirror": map[string]any{"concurrency": 1, "maxVersionsPerPackage": 1},
		})
		a := e.st.Do(e.r, http.MethodGet, repos+"/"+mirrored+"/upstream/search?q=ONE", e.admin, nil)
		var found struct {
			Hits []struct{ Name string } `json:"hits"`
		}
		if err := json.Unmarshal(a.Body, &found); err != nil || a.Status != http.StatusOK || len(found.Hits) != 2 || found.Hits[0].Name != "acme_one" {
			t.Errorf("the search: %d %.400s, want acme_one and tool_one", a.Status, a.Body)
		}
		id := e.repoID(mirrored)
		if _, err := e.r.App.Queue().EnqueueNow(context.Background(), jobs.EnqueueSpec{Kind: mirror.KindDispatch}); err != nil {
			t.Fatal(err)
		}
		testenv.WaitFor(t, "the pass to end", 60*time.Second, func() bool {
			n, err := e.st.TryNumber(`SELECT count(*) FROM mirror_state WHERE repo_id = $1 AND last_pass->>'outcome' IS NOT NULL`, id)
			return err == nil && n == 1
		})
		if o := e.st.Text(`SELECT last_pass->>'outcome' FROM mirror_state WHERE repo_id = $1`, id); o != mirror.OutcomeComplete {
			t.Errorf("the pass ended %q: %s", o, e.st.Text(`SELECT last_pass::text FROM mirror_state WHERE repo_id = $1`, id))
		}
		const want = "acme_one 1.1.0,acme_two 0.1.0,tool_one 2.0.0"
		if got := e.st.Text(`SELECT coalesce(string_agg(name || ' ' || version, ',' ORDER BY name, version), '') FROM hex_releases
		                       WHERE repo_id = $1 AND item_id IS NOT NULL`, id); got != want {
			t.Errorf("the mirror stored %q, want %q", got, want)
		}
	})
}
