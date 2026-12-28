//go:build integration

package condavirtual

import (
	"net/http"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats/conda/condatest"
	"github.com/guided-traffic/quader/test/condastub"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_CONDA_018_TheBuiltClassicIndex: the classic index of the virtual repository and of its remote member under a delivery rule is the
// job conda-index's build (R-CONDA-018), on one stack.
//
//   - Two concurrent first requests of the virtual repository's noarch/repodata.json wait for the build and answer the same bytes, which
//     list each name from the member R-CONDA-017 takes it from, a local member's records byte for byte as its own index lists them; a
//     revalidation with the build's ETag answers 304.
//   - A file published to the local member: the next request is answered with the old build, and the next build waits for
//     conda.virtual_index_interval (R-CONDA-018).
//   - Once the interval has passed (the build's time moved back), a request asks for the build at once and a later one lists the file.
//   - The remote member read directly answers its own build: the version its rule refuses is not listed.
//
// Integration, area condavirtual, nine packages of 600 to 900 bytes; the interval is not waited out.
func TestR_CONDA_018_TheBuiltClassicIndex(t *testing.T) {
	e := newEnv(t, func(st *testenv.Stack) {
		st.DeliveryRule(remote, testenv.VersionRule(upHello11.Name, upHello11.Version, "block"))
	})
	e.stub.SetChannel(channel, condastub.Options{CDN: true}, upHello10, upHello11, upTool, upBin, upOther, upClaimed)
	for _, s := range []condatest.Spec{hello, tool} {
		if a := e.send(http.MethodPut, all, path(s), e.admin, condatest.Build(s)); a.Status != http.StatusCreated {
			t.Fatalf("the upload of %s: %d %.300s", path(s), a.Status, a.Body)
		}
	}
	var etag string

	t.Run("two first requests wait for one build and answer its bytes", func(t *testing.T) {
		e := e.at(t)
		answers := make([]testenv.Answer, 2)
		var wg sync.WaitGroup
		for i := range answers {
			wg.Add(1)
			go func() {
				defer wg.Done()
				answers[i] = e.get(all, "noarch/repodata.json")
			}()
		}
		wg.Wait()
		if answers[0].Status != http.StatusOK || answers[1].Status != http.StatusOK || string(answers[0].Body) != string(answers[1].Body) {
			t.Fatalf("the first requests: %d and %d, equal bodies %v", answers[0].Status, answers[1].Status,
				string(answers[0].Body) == string(answers[1].Body))
		}
		want := []string{condatest.FileName(hello), condatest.FileName(upOther), condatest.FileName(tool)}
		slices.Sort(want)
		if got := classicFiles(t, answers[0]); !slices.Equal(got, want) {
			t.Errorf("the build lists %v, want %v", got, want)
		}
		own, built := classicRecords(t, e.get(local, "noarch/repodata.json")), classicRecords(t, answers[0])
		for _, f := range []string{condatest.FileName(hello), condatest.FileName(tool)} {
			if own[f] == "" || built[f] != own[f] {
				t.Errorf("the build lists %s as\n%s\nits own repository as\n%s", f, built[f], own[f])
			}
		}
		if n := e.st.Number(`SELECT count(*) FROM conda_builds b JOIN repositories r ON r.id = b.repo_id
			WHERE r.key = $1 AND b.subdir = 'noarch' AND b.blob_sha256 IS NOT NULL`, all); n != 1 {
			t.Errorf("%d builds of noarch are stored, want 1", n)
		}
		etag = answers[0].Header.Get("ETag")
		a := e.sendHeader(all, "noarch/repodata.json", "If-None-Match", etag)
		if etag == "" || a.Status != http.StatusNotModified {
			t.Errorf("a revalidation with the build's ETag %q: %d, want 304", etag, a.Status)
		}
	})

	t.Run("the old build is served while the next one waits for the interval", func(t *testing.T) {
		e := e.at(t)
		if a := e.send(http.MethodPut, all, path(fresh), e.admin, condatest.Build(fresh)); a.Status != http.StatusCreated {
			t.Fatalf("the upload of acme-fresh: %d %.300s", a.Status, a.Body)
		}
		a := e.get(all, "noarch/repodata.json")
		if got := classicFiles(t, a); slices.Contains(got, condatest.FileName(fresh)) || a.Header.Get("ETag") != etag {
			t.Errorf("the request after the publish lists %v with the ETag %q, want the old build", got, a.Header.Get("ETag"))
		}
		if n := e.st.Number(`SELECT count(*) FROM job WHERE kind = 'conda-index' AND state = 'queued' AND run_at > now() + interval '30 seconds'`); n != 1 {
			t.Errorf("%d builds wait for the interval, want 1", n)
		}
	})

	t.Run("after the interval a request builds again", func(t *testing.T) {
		e := e.at(t)
		e.st.Exec(`UPDATE conda_builds SET built_at = built_at - interval '2 minutes'
			WHERE repo_id = (SELECT id FROM repositories WHERE key = $1)`, all)
		deadline := time.Now().Add(15 * time.Second)
		for {
			got := classicFiles(t, e.get(all, "noarch/repodata.json"))
			if slices.Contains(got, condatest.FileName(fresh)) {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("the build after the interval lists %v, without acme-fresh", got)
			}
			time.Sleep(200 * time.Millisecond)
		}
	})

	t.Run("a remote's classic index under its rules is its build", func(t *testing.T) {
		e := e.at(t)
		got := classicFiles(t, e.get(remote, "noarch/repodata.json"))
		want := []string{condatest.FileName(upHello10), condatest.FileName(upOther), condatest.FileName(upClaimed)}
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Errorf("the remote's classic index lists %v, want %v without the refused %s", got, want, condatest.FileName(upHello11))
		}
		if n := e.st.Number(`SELECT count(*) FROM conda_builds b JOIN repositories r ON r.id = b.repo_id
			WHERE r.key = $1 AND b.subdir = 'noarch' AND b.blob_sha256 IS NOT NULL`, remote); n != 1 {
			t.Errorf("%d builds of the remote's noarch are stored, want 1", n)
		}
	})
}
