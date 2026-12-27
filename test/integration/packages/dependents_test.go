//go:build integration

package packages

import (
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// dependents is the answer of GET /api/v1/packages/{packageId}/versions/{version}/dependents.
type dependents struct {
	Items []struct {
		Name      string `json:"name"`
		Version   string `json:"version"`
		Relations []struct {
			Kind, Range, Via, Holds string
		} `json:"relations"`
	} `json:"items"`
	Total int64 `json:"total"`
	Whole bool  `json:"whole"`
}

// TestR_API_086_UsedByListsThePackagesTheCallerMayReadThatDependOnAPackage: the npm publishes write who depends on what in their commit;
// the read of a version on a replica of the role api lists each dependent once, by its newest version whose range holds that version,
// else by its newest that depends, with the kind, the range and whether it holds as npm reads it (Q-API-490); a dependent in a
// repository the caller may not read is neither listed nor counted, a version the caller may not read answers 404; the package list's
// filter dependsOn keeps the same packages; and the task describe writes the rows of versions stored without them, from the stored
// manifests. Integration, area packages, eleven npm publishes of a few hundred bytes, one run of the task; about two seconds.
func TestR_API_086_UsedByListsThePackagesTheCallerMayReadThatDependOnAPackage(t *testing.T) {
	e := newEnv(t)
	e.seed()
	deps := func(kind string, m map[string]string) map[string]any { return map[string]any{kind: m} }
	// npm-local (bob and erin read it) holds @team-a/ui 1.3.0, 1.4.0 and 2.0.0-beta.1, npm-team (erin, not bob) 1.4.0 and 1.5.0. In
	// npm-local app-a depends on it in its newest version too, with another range; app-c's 1.0.0 asks for ~1.3.0, its 2.0.0 for ^1.5.0;
	// app-d asks for the dist-tag latest. In npm-team tool-b needs it for its development only; left-pad depends on nothing.
	e.publish("npm-local", spec{Name: "app-a", Version: "1.0.0", Extra: deps("dependencies", map[string]string{"@team-a/ui": "^1.3.0"})})
	e.publish("npm-local", spec{Name: "app-a", Version: "1.1.0", Extra: map[string]any{
		"dependencies": map[string]string{"@team-a/ui": "^1.4.0", "left-pad": "1.x"}, "peerDependencies": map[string]string{"@team-a/ui": ">=1"},
	}})
	e.publish("npm-local", spec{Name: "app-c", Version: "1.0.0", Extra: deps("dependencies", map[string]string{"@team-a/ui": "~1.3.0"})})
	e.publish("npm-local", spec{Name: "app-c", Version: "2.0.0", Extra: deps("dependencies", map[string]string{"@team-a/ui": "^1.5.0"})})
	e.publish("npm-local", spec{Name: "app-d", Version: "1.0.0", Extra: deps("dependencies", map[string]string{"@team-a/ui": "latest"})})
	e.publish("npm-team", spec{Name: "tool-b", Version: "0.1.0", Extra: deps("devDependencies", map[string]string{"@team-a/ui": "*"})})
	// An operator who runs the task; bound before the replica of the role api starts, which reads the bindings at its start.
	ops := e.st.User("ops")
	e.st.Bind("admin", ops)
	tok := e.st.Token(ops, scope.Scope{Inherit: true, Admin: true})
	api := e.st.Start(t, testenv.ReplicaOptions{Name: "api-a", Role: "api"})
	id := e.idOf(e.tokE, "@team-a/ui")
	read := func(token, path string) dependents {
		t.Helper()
		a := e.st.Do(api, http.MethodGet, path, token, nil)
		if a.Status != http.StatusOK {
			t.Fatalf("GET %s: %d %s", path, a.Status, a.Body)
		}
		var d dependents
		mustJSON(t, a.Body, &d)
		return d
	}
	line := func(d dependents) string {
		var parts []string
		for _, it := range d.Items {
			var rel []string
			for _, r := range it.Relations {
				rel = append(rel, r.Kind+" "+r.Range+" "+r.Holds)
			}
			parts = append(parts, it.Name+"@"+it.Version+" ("+strings.Join(rel, ", ")+")")
		}
		return strings.Join(parts, "; ")
	}

	at := func(v string) string {
		return "/api/v1/packages/" + id + "/versions/" + url.PathEscape(v) + "/dependents"
	}
	const appA = "app-a@1.1.0 (dependencies ^1.4.0 yes, peerDependencies >=1 yes)"
	t.Run("a reader of both repositories sees every dependent, each by its newest version that holds the version, marked", func(t *testing.T) {
		d := read(e.tokE, at("1.4.0"))
		want := appA + "; app-c@2.0.0 (dependencies ^1.5.0 no); app-d@1.0.0 (dependencies latest unknown); tool-b@0.1.0 (devDependencies * yes)"
		if got := line(d); got != want || d.Total != 4 || d.Whole {
			t.Fatalf("got %q total %d whole %v, want %q total 4", got, d.Total, d.Whole, want)
		}
	})
	t.Run("an older version of a dependent stands where its range holds the version and the newest's does not", func(t *testing.T) {
		want := "app-a@1.1.0 (dependencies ^1.4.0 no, peerDependencies >=1 yes); app-c@1.0.0 (dependencies ~1.3.0 yes); " +
			"app-d@1.0.0 (dependencies latest unknown); tool-b@0.1.0 (devDependencies * yes)"
		if got := line(read(e.tokE, at("1.3.0"))); got != want {
			t.Fatalf("1.3.0: %q, want %q", got, want)
		}
		if got := line(read(e.tokE, at("1.5.0"))); !strings.Contains(got, "app-c@2.0.0 (dependencies ^1.5.0 yes)") {
			t.Fatalf("1.5.0: %q", got)
		}
		// A pre-release holds no range without a pre-release of its own release (npm's rule): the newest that depends stands.
		want = "app-a@1.1.0 (dependencies ^1.4.0 no, peerDependencies >=1 no); app-c@2.0.0 (dependencies ^1.5.0 no); " +
			"app-d@1.0.0 (dependencies latest unknown); tool-b@0.1.0 (devDependencies * no)"
		if got := line(read(e.tokE, at("2.0.0-beta.1"))); got != want {
			t.Fatalf("2.0.0-beta.1: %q, want %q", got, want)
		}
	})
	t.Run("a dependent in a repository the caller may not read is neither listed nor counted", func(t *testing.T) {
		e := e.at(t)
		d := read(e.tokB, at("1.4.0"))
		if got := line(d); got != appA+"; app-c@2.0.0 (dependencies ^1.5.0 no); app-d@1.0.0 (dependencies latest unknown)" || d.Total != 3 {
			t.Fatalf("got %q total %d", got, d.Total)
		}
		for _, c := range []struct{ token, version string }{{e.tokD, "1.4.0"}, {e.tokB, "1.5.0"}, {e.tokE, "9.9.9"}} {
			if a := e.st.Do(api, http.MethodGet, at(c.version), c.token, nil); a.Status != http.StatusNotFound {
				t.Errorf("a version the caller may not read (%s): %d %s", c.version, a.Status, a.Body)
			}
		}
	})
	t.Run("a project narrows the dependents as the package list does", func(t *testing.T) {
		if d := read(e.tokE, at("1.4.0")+"?project=nothing"); d.Total != 0 {
			t.Fatalf("%+v", d)
		}
		if d := read(e.tokE, at("1.4.0")+"?project=it"); d.Total != 4 {
			t.Fatalf("%+v", d)
		}
	})
	t.Run("the list filtered by dependsOn keeps the same packages, and needs one format with dependencies", func(t *testing.T) {
		e := e.at(t)
		q := "/api/v1/packages?format=npm&dependsOn=" + url.QueryEscape("@team-a/ui")
		if got := names(e.all(e.tokE, q)); !slices.Equal(got, []string{"app-a", "app-c", "app-d", "tool-b"}) {
			t.Fatalf("erin: %v", got)
		}
		if got := names(e.all(e.tokB, q)); !slices.Equal(got, []string{"app-a", "app-c", "app-d"}) {
			t.Fatalf("bob: %v", got)
		}
		if got := names(e.all(e.tokE, "/api/v1/packages?format=npm&dependsOn=left-pad")); !slices.Equal(got, []string{"app-a"}) {
			t.Fatalf("left-pad: %v", got)
		}
		for _, bad := range []string{"/api/v1/packages?dependsOn=left-pad", "/api/v1/packages?format=generic&dependsOn=left-pad"} {
			if a := e.get(e.tokE, bad); a.Status != http.StatusUnprocessableEntity {
				t.Errorf("%s: %d %s", bad, a.Status, a.Body)
			}
		}
	})
	t.Run("the task describe writes the rows of versions stored without them, from the stored manifests", func(t *testing.T) {
		e := e.at(t)
		e.st.Exec(`DELETE FROM package_dependency_reads`)
		e.st.Exec(`DELETE FROM package_dependencies`)
		if d := read(e.tokE, at("1.4.0")); d.Total != 0 {
			t.Fatalf("before the task: %+v", d)
		}
		testenv.WaitFor(t, "the task to be idle", 60*time.Second, func() bool {
			return e.st.Number(`SELECT count(*) FROM job WHERE kind = 'describe' AND state IN ('queued', 'running')`) == 0
		})
		// A replica of the role worker claims the job of the maintenance queue; its start queues a run, as versions are left to read, and
		// the operator's run is that one (409) or its own.
		e.st.Start(t, testenv.ReplicaOptions{Name: "worker-a", Role: "worker"})
		if a := e.st.Do(api, http.MethodPost, "/api/v1/system/tasks/describe/run", tok, nil); a.Status != http.StatusAccepted && a.Status != http.StatusConflict {
			t.Fatalf("run: %d %s", a.Status, a.Body)
		}
		t.Cleanup(func() {
			if t.Failed() {
				t.Logf("jobs: %s", e.st.Text(`SELECT COALESCE(string_agg(kind || ' ' || state || ' ' || COALESCE(error::text, '') || ' ' || COALESCE(result::text, ''), E'\n'), '') FROM job WHERE kind = 'describe'`))
			}
		})
		testenv.WaitFor(t, "the rows of the versions stored before", 60*time.Second, func() bool {
			return read(e.tokE, at("1.4.0")).Total == 4
		})
		if n := e.st.Number(`SELECT count(*) FROM package_versions pv WHERE NOT EXISTS
		                     (SELECT 1 FROM package_dependency_reads r WHERE r.version_id = pv.id)`); n != 0 {
			t.Errorf("%d versions are not marked read", n)
		}
	})
}
