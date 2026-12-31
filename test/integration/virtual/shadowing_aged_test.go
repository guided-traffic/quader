//go:build integration

package virtual

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// agedRepos are the repositories of renewsTheIndexBeforeNotServed: the local one and the remote one.
var agedRepos = []string{"helm-aged-local", "helm-aged"}

// renewsTheIndexBeforeNotServed: a first publish of a chart goes by the index the upstream has now where the stored one is past its period,
// or was read with settings the remote no longer has; where the upstream fails, the index past its period decides, and the one of the former
// settings says nothing (R-REPO-048, H-5204). token is an administrator's; the charts are published by a user who may deploy and not manage.
// Five charts and an index of at most four names, under 1 s.
func renewsTheIndexBeforeNotServed(t *testing.T, st *testenv.Stack, r *testenv.Replica, token string) {
	type doc = map[string]any
	var listed atomic.Value
	var down atomic.Bool
	listed.Store([]string{"elsewhere"})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case down.Load():
			w.WriteHeader(http.StatusForbidden)
		case r.URL.Path != "/index.yaml":
			http.NotFound(w, r)
		default:
			var b strings.Builder
			b.WriteString("apiVersion: v1\nentries:\n")
			for _, n := range listed.Load().([]string) {
				b.WriteString("  " + n + ":\n  - apiVersion: v2\n    name: " + n + "\n    version: 9.0.0\n    urls: [" + n + "-9.0.0.tgz]\n")
			}
			_, _ = w.Write([]byte(b.String()))
		}
	}))
	t.Cleanup(srv.Close)
	st.CreateRepository(r, token, doc{"key": agedRepos[0], "class": "local", "format": "helm"})
	st.CreateRepository(r, token, doc{"key": agedRepos[1], "class": "remote", "format": "helm", "remote": doc{"url": srv.URL + "/"}})
	st.CreateRepository(r, token, doc{"key": "helm-aged-all", "class": "virtual", "format": "helm", "virtual": doc{"members": agedRepos}})
	p := st.User("aged-dev")
	// Over the API: a running replica does not read a policy that SQL wrote.
	if a := st.Do(r, http.MethodPost, "/api/v1/permission-policies", token, doc{
		"name": "aged-deployers", "resources": doc{"repositories": []string{testenv.DefaultProject + "/" + agedRepos[0], testenv.DefaultProject + "/" + agedRepos[1]}},
		"entries": []doc{{"principal": "user:" + p.Name, "actions": []string{"read", "deploy"}}},
	}); a.Status != http.StatusCreated {
		t.Fatalf("the policy: %d %s", a.Status, a.Body)
	}
	dev := st.Token(p, scope.Default())
	testenv.WaitFor(t, "the policy to hold", 30*time.Second, func() bool {
		return st.Do(r, http.MethodGet, "/api/v1/projects/"+testenv.DefaultProject+"/repositories/"+agedRepos[0], dev, nil).Status == http.StatusOK
	})
	publish := func(when, name string, status int, code string) {
		t.Helper()
		chart := targz(t, map[string]string{name + "/Chart.yaml": "apiVersion: v2\nname: " + name + "\nversion: 1.0.0\n"})
		a := st.Do(r, http.MethodPut, "/files/"+testenv.DefaultProject+"/"+agedRepos[0]+"/charts/"+name+"/"+name+"-1.0.0.tgz", dev, chart)
		if a.Status != status || code != "" && a.Code(t) != code {
			t.Errorf("%s, a first publish of %s: %d %.300s, want %d %s", when, name, a.Status, a.Body, status, code)
		}
	}
	gains := func(name string) { listed.Store(append(slices.Clone(listed.Load().([]string)), name)) }
	ends := func() {
		t.Helper()
		// The time of the confirmation stays: moved back, it would lie before the invalidation of another header.
		st.Exec(`UPDATE remote_cache_entries e SET expires_at = e.validated_at
			FROM repositories r WHERE r.id = e.repo_id AND r.key = $1 AND e.kind = 'metadata'`, agedRepos[1])
	}
	header := func(value string) {
		t.Helper()
		a := st.Do(r, http.MethodPatch, "/api/v1/projects/"+testenv.DefaultProject+"/repositories/"+agedRepos[1], token,
			doc{"remote": doc{"headers": []doc{{"name": "X-Team", "value": value}}}}, "Content-Type", "application/merge-patch+json", "If-Match", "*")
		if a.Status != http.StatusOK {
			t.Fatalf("another header of the remote: %d %s", a.Status, a.Body)
		}
	}

	publish("the index is read", "aged-one", http.StatusCreated, "")
	gains("aged-late")
	ends()
	publish("the index is past its period and the upstream's lists the chart", "aged-late", http.StatusForbidden, "shadows_remote_package")
	gains("aged-secret")
	header("one")
	publish("the index was read with another header and the upstream's lists the chart", "aged-secret", http.StatusForbidden, "shadows_remote_package")
	down.Store(true)
	ends()
	publish("the index is past its period and the upstream refuses", "aged-two", http.StatusCreated, "")
	header("two")
	publish("the index was read with another header and the upstream refuses", "aged-three", http.StatusServiceUnavailable, "shadow_check_unavailable")
}
