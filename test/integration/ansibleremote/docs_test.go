//go:build integration

package ansibleremote

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats/ansible"
	"github.com/guided-traffic/quader/test/ansiblestub"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

const docsPath = "v3/collections/acme/tools/versions/1.0.0/docs-blob/"

// jobsReplica starts a replica that also claims jobs: the documentation fetch is a job (R-ANS-042).
func (e *aenv) jobsReplica() *testenv.Replica {
	e.t.Helper()
	return e.st.Start(e.t, testenv.ReplicaOptions{Name: "all-1", Role: "all", DialOverride: e.dial})
}

func (e *aenv) docsRequests() int { return e.stub.Counts().OfKind(ansiblestub.ClassDocs, "GET") }

func (e *aenv) docsState(repo string) string {
	return e.st.Text(`SELECT COALESCE((SELECT 'available' FROM ansible_version_docs WHERE repo_id = $1),
		(SELECT state || ':' || reason FROM ansible_doc_fetches WHERE repo_id = $1), 'none')`, e.repoID(repo))
}

// TestR_ANS_035_TheUpstreamsDocumentationIsServedSanitizedAndFetchedOnce: a client's request for docs-blob/ fetches the upstream's document once however
// many times it is read, serves it without script, and writes the rows with the source upstream.
func TestR_ANS_035_TheUpstreamsDocumentationIsServedSanitizedAndFetchedOnce(t *testing.T) {
	e := newEnv(t, options{})
	r := e.jobsReplica()
	repo := e.fresh()
	var first testenv.Answer
	for i := range 3 {
		a := e.get(r, repo, docsPath)
		if a.Status != http.StatusOK {
			t.Fatalf("read %d: %d %s", i, a.Status, a.Body)
		}
		if i == 0 {
			first = a
		}
	}
	body := string(first.Body)
	for _, bad := range []string{"<script", "onerror", "javascript:"} {
		if strings.Contains(body, bad) {
			t.Errorf("the served document holds %q: %s", bad, body)
		}
	}
	for _, want := range []string{`"content_name":"ping_host"`, `"content_name":"webserver"`, ">acme.tools</h1>", `"install.md"`} {
		if !strings.Contains(body, want) {
			t.Errorf("the served document lacks %s", want)
		}
	}
	if n := e.docsRequests(); n != 1 {
		t.Errorf("the stub saw %d requests for the documentation of three reads, want 1", n)
	}
	eventually(t, 10*time.Second, "the rows of the fetched document", func() bool { return e.docsState(repo) == "available" })
	if got := e.st.Text(`SELECT source || ':' || entry_count FROM ansible_version_docs WHERE repo_id = $1`, e.repoID(repo)); got != "upstream:4" {
		t.Errorf("the rows are %q", got)
	}
	if got := e.st.Number(`SELECT count(*) FROM ansible_doc_entries WHERE repo_id = $1 AND content_type = 'role' AND readme_html LIKE '%<script>%'`, e.repoID(repo)); got != 1 {
		t.Errorf("the role README is stored as received: %d", got)
	}

	t.Run("R-ANS-045 the fill and the reads are counted by outcome, and no series names the collection", func(t *testing.T) {
		m := r.Metrics(t)
		for _, series := range []string{
			`quader_ansible_docs_fill_total{outcome="available"}`,
			`quader_ansible_docs_read_total{operation="docs_blob",outcome="ok"}`,
		} {
			if !strings.Contains(m, series) {
				t.Errorf("the metrics lack %s", series)
			}
		}
		for _, l := range strings.Split(m, "\n") {
			if strings.HasPrefix(l, "quader_ansible_docs_") && (strings.Contains(l, "acme") || strings.Contains(l, repo)) {
				t.Errorf("a series names the user's data: %s", l)
			}
		}
	})

	t.Run("R-ANS-043 the stored document goes as a cache entry does, its rows stay, and the route fetches it again", func(t *testing.T) {
		e := e.at(t)
		// The eviction of R-REPO-032 deletes the cache entry of the document; the rows are what the screens read.
		e.st.Exec(`DELETE FROM remote_cache_entries WHERE repo_id = $1 AND path = $2`, e.repoID(repo), ansible.DocsDocumentPath("acme", "tools", "1.0.0"))
		if got := e.docsState(repo); got != "available" {
			t.Errorf("the rows after the eviction: %s", got)
		}
		if a := e.get(r, repo, docsPath); a.Status != http.StatusOK {
			t.Fatalf("the route after the eviction: %d %s", a.Status, a.Body)
		}
		if n := e.docsRequests(); n != 2 {
			t.Errorf("the stub saw %d documentation requests, want the first and one after the eviction", n)
		}
	})
}

// TestR_ANS_042_TheVersionDocumentQueuesTheFetchAndTheJobFillsTheRows: filling the version document queues one job, which fetches the document
// through the engine; a second fill of the same version queues nothing and the stub counts one documentation request.
func TestR_ANS_042_TheVersionDocumentQueuesTheFetchAndTheJobFillsTheRows(t *testing.T) {
	e := newEnv(t, options{})
	r := e.jobsReplica()
	repo := e.fresh()
	if a := e.get(r, repo, "v3/collections/acme/tools/versions/1.0.0/"); a.Status != http.StatusOK {
		t.Fatalf("version document: %d %s", a.Status, a.Body)
	}
	eventually(t, 30*time.Second, "the documentation job", func() bool { return e.docsState(repo) == "available" })
	e.expire(repo)
	e.get(r, repo, "v3/collections/acme/tools/versions/1.0.0/")
	if n := e.st.Number(`SELECT count(*) FROM job WHERE kind = 'ansible-docs-fill'`); n != 1 {
		t.Errorf("%d jobs ansible-docs-fill after two fills of the version document, want 1", n)
	}
	if n := e.docsRequests(); n != 1 {
		t.Errorf("the stub saw %d documentation requests, want 1", n)
	}
}

// TestR_ANS_042_AFetchThatFailedUpstreamIsQueuedAgainAfterAnHour: a fetch row unavailable with upstream_error that is older than an
// hour (the five attempts of a job spent on an upstream that failed) is queued again by the next fill of the version document, and the job
// fills the rows; one younger than an hour stays and queues nothing. About one second, one version document and one docs-blob of the stub.
func TestR_ANS_042_AFetchThatFailedUpstreamIsQueuedAgainAfterAnHour(t *testing.T) {
	e := newEnv(t, options{})
	r := e.jobsReplica()
	aged, recent := e.fresh(), e.fresh()
	for repo, age := range map[string]string{aged: "2 hours", recent: "10 minutes"} {
		e.st.Exec(`INSERT INTO ansible_doc_fetches (repo_id, name, version, state, reason, updated_at)
			VALUES ($1, 'acme.tools', '1.0.0', 'unavailable', 'upstream_error', now() - $2::interval)`, e.repoID(repo), age)
		if a := e.get(r, repo, "v3/collections/acme/tools/versions/1.0.0/"); a.Status != http.StatusOK {
			t.Fatalf("version document: %d %s", a.Status, a.Body)
		}
	}
	eventually(t, 30*time.Second, "the documentation of the version whose failure is two hours old", func() bool { return e.docsState(aged) == "available" })
	if got := e.docsState(recent); got != "unavailable:upstream_error" {
		t.Errorf("the version whose failure is ten minutes old: %s, want it kept", got)
	}
	if n := e.st.Number(`SELECT count(*) FROM job WHERE kind = 'ansible-docs-fill' AND dedup_key = $1`,
		fmt.Sprintf("ansible-docs:%d:acme.tools:1.0.0", e.repoID(recent))); n != 0 {
		t.Errorf("%d jobs for the version whose failure is ten minutes old, want none", n)
	}
	if n := e.docsRequests(); n != 1 {
		t.Errorf("the stub saw %d documentation requests, want 1", n)
	}
}

// TestR_ANS_035_AFailureOfTheUpstreamIsTheStateUnavailableAndAnAbsentDocumentIsNone: docs_500 is a 503 (a gateway failure on a Galaxy route, Q-BAS-451) and unavailable upstream_error, a
// document above the bound too_large, one with an item without a name invalid_document, and a 404 the state none.
func TestR_ANS_035_AFailureOfTheUpstreamIsTheStateUnavailableAndAnAbsentDocumentIsNone(t *testing.T) {
	e := newEnv(t, options{})
	r := e.jobsReplica()
	for mode, tc := range map[string]struct {
		status int
		state  string
	}{
		ansiblestub.DocsError:    {http.StatusServiceUnavailable, "unavailable:upstream_error"},
		ansiblestub.DocsHuge:     {http.StatusServiceUnavailable, "unavailable:too_large"},
		ansiblestub.DocsInvalid:  {http.StatusServiceUnavailable, "unavailable:invalid_document"},
		ansiblestub.DocsNotFound: {http.StatusNotFound, "none:"},
	} {
		if err := e.stub.SetMode(ansiblestub.Mode{Docs: mode}); err != nil {
			t.Fatal(err)
		}
		repo := e.fresh()
		a := e.get(r, repo, docsPath)
		if a.Status != tc.status {
			t.Errorf("%s: status %d %s, want %d", mode, a.Status, a.Body, tc.status)
		}
		if got := e.docsState(repo); got != tc.state {
			t.Errorf("%s: the state is %q, want %q", mode, got, tc.state)
		}
		if got := e.st.Number(`SELECT count(*) FROM ansible_doc_entries WHERE repo_id = $1`, e.repoID(repo)); got != 0 {
			t.Errorf("%s: %d entry rows of a refused document", mode, got)
		}
	}
}

// TestR_ANS_035_ARepositoryThatDoesNotFetchDocumentationAsksTheStubNothing: with ansible.fetchDocumentation false the route answers 404 and the
// version document queues no job.
func TestR_ANS_035_ARepositoryThatDoesNotFetchDocumentationAsksTheStubNothing(t *testing.T) {
	e := newEnv(t, options{})
	r := e.jobsReplica()
	if a := e.get(r, rDocsOff, docsPath); a.Status != http.StatusNotFound {
		t.Errorf("docs-blob: %d %s", a.Status, a.Body)
	}
	if a := e.get(r, rDocsOff, "v3/collections/acme/tools/versions/1.0.0/"); a.Status != http.StatusOK {
		t.Errorf("version document: %d %s", a.Status, a.Body)
	}
	time.Sleep(time.Second)
	if n := e.docsRequests(); n != 0 {
		t.Errorf("the stub saw %d documentation requests, want none", n)
	}
	if n := e.st.Number(`SELECT count(*) FROM job WHERE kind = 'ansible-docs-fill'`); n != 0 {
		t.Errorf("%d documentation jobs", n)
	}
}

// TestR_ANS_035_AnHrefOnAnotherHostIsNotFetched: a version document whose href is on another host gives no address for the documentation:
// the stub counts no request for it and the state is none.
func TestR_ANS_035_AnHrefOnAnotherHostIsNotFetched(t *testing.T) {
	e := newEnv(t, options{})
	r := e.jobsReplica()
	if err := e.stub.SetMode(ansiblestub.Mode{DocsForeignHref: true}); err != nil {
		t.Fatal(err)
	}
	repo := e.fresh()
	if a := e.get(r, repo, "v3/collections/acme/tools/versions/1.0.0/"); a.Status != http.StatusOK {
		t.Fatalf("version document: %d %s", a.Status, a.Body)
	}
	eventually(t, 10*time.Second, "the fetch row", func() bool { return e.docsState(repo) == "none:" })
	if a := e.get(r, repo, docsPath); a.Status != http.StatusNotFound {
		t.Errorf("docs-blob: %d %s", a.Status, a.Body)
	}
	if n := e.docsRequests(); n != 0 {
		t.Errorf("the stub saw %d documentation requests, want none", n)
	}
}
