//go:build integration

package pypiremote

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/pypistub"
)

// The mirror of a remote (formats/pypi.md R-PYPI-016), in the installation of TestR_PYPI_013_ARemoteServesAnUpstreamIndex: a second
// installation would cost seven seconds. The remote py-mirror lists by the stub's project list and mirrors what its scope mir* admits,
// the project mirrored of one wheel with its core metadata and one sdist of about 300 bytes. The list's parse, the paging and the plan's order are the unit
// tests' (internal/formats/pypi/mirror_test.go).

// mirrorRepo is the stub's project that only the mirror reads.
const mirrorRepo, mirroredProject = "py-mirror", "mirrored"

// mirrorSetup gives the stub the project mirrored and writes the remote py-mirror in mode mirror with the scope mir*, before the replica
// starts. Its state holds the next pass an hour away, so the dispatch at the start of the replica starts none; the run of mirrorPass
// starts it.
func mirrorSetup(t *testing.T, e *tenv) []pypistub.File {
	t.Helper()
	mirrored := files(t, mirroredProject, "1.0")
	e.stub.SetProject(mirroredProject, mirrored...)
	e.repo(mirrorRepo, false)
	section, err := json.Marshal(map[string]any{"mode": "mirror", "mirror": map[string]any{"include": []string{"mir*"}, "concurrency": 1}})
	if err != nil {
		t.Fatal(err)
	}
	e.st.Exec(`UPDATE repositories SET config = jsonb_set(config, '{remote}', (config->'remote') || $2::text::jsonb) WHERE key = $1`, mirrorRepo, string(section))
	e.st.Exec(`INSERT INTO mirror_state (repo_id, next_pass_at) SELECT id, now() + interval '1 hour' FROM repositories WHERE key = $1`, mirrorRepo)
	return mirrored
}

// mirrorPass runs one pass of py-mirror and holds what it asked the stub to what it stored: the list once, the page of the one project the
// scope admits once, each of its two files and the wheel's core metadata once, no other project's page; a client's read of a file
// afterwards asks the stub nothing. Then the stub stops, as an upstream that is unreachable: the stored core metadata is served with the
// digest the page announces (R-PYPI-016). It stops last, as the subtests before it need the stub.
func mirrorPass(t *testing.T, e *tenv, mirrored []pypistub.File) {
	t.Helper()
	at := e.st.Text(`SELECT clock_timestamp()::text`)
	pages := func() int { return e.stub.Counts().OfKind(pypistub.KindPage, http.MethodGet) }
	pagesBefore := pages()
	run := e.st.Do(e.r, http.MethodPost, "/api/v1/projects/"+project+"/repositories/"+mirrorRepo+"/mirror/run", e.admin, nil)
	if run.Status != http.StatusAccepted {
		t.Fatalf("the run: %d %s", run.Status, run.Body)
	}
	testenv.WaitFor(t, "the mirror's pass", 60*time.Second, func() bool {
		n, err := e.st.TryNumber(`SELECT count(*) FROM job WHERE kind = 'mirror-pass' AND state IN ('succeeded', 'failed') AND created_at > $1::timestamptz`, at)
		return err == nil && n == 1
	})
	var last map[string]any
	if err := json.Unmarshal([]byte(e.st.Text(`SELECT COALESCE(s.last_pass::text, '{}') FROM mirror_state s JOIN repositories r ON r.id = s.repo_id WHERE r.key = $1`, mirrorRepo)), &last); err != nil {
		t.Fatal(err)
	}
	if last["outcome"] != "complete" || last["method"] != "listing" || last["packages"] != float64(1) || last["itemsStored"] != float64(3) {
		t.Errorf("the pass: %v, want complete by listing, one project and its two files and a core metadata stored", last)
	}
	for _, f := range mirrored {
		if n := e.items(mirrorRepo, "packages/"+mirroredProject+"/"+f.Name); n != 1 {
			t.Errorf("%s: %d items stored, want one", f.Name, n)
		}
		if n := e.requests(pypistub.KindFile, "/"+f.Name); n != 1 {
			t.Errorf("the stub was asked for %s %d times, want once", f.Name, n)
		}
	}
	if l, p, m := e.requests(pypistub.KindList, "/simple/"), e.requests(pypistub.KindPage, "/simple/"+mirroredProject+"/"),
		e.requests(pypistub.KindMetadata, "/"+mirrored[0].Name+".metadata"); l != 1 || p != 1 || m != 1 {
		t.Errorf("the stub was asked for its list %d, the page %d and the core metadata %d times, want once each", l, p, m)
	}
	if n := e.items(mirrorRepo, "packages/"+mirroredProject+"/"+mirrored[0].Name+".metadata"); n != 1 {
		t.Errorf("the wheel's core metadata: %d items stored, want one", n)
	}
	if n := pages() - pagesBefore; n != 1 {
		t.Errorf("the pass asked %d pages, want the one of the project its scope admits", n)
	}
	before := e.stub.Counts().Total()
	if a := e.get(mirrorRepo, "packages/"+mirroredProject+"/"+mirrored[0].Name); a.Status != http.StatusOK || len(a.Body) != len(mirrored[0].Body) {
		t.Errorf("the mirrored wheel: %d, %d bytes", a.Status, len(a.Body))
	}
	if n := e.stub.Counts().Total() - before; n != 0 {
		t.Errorf("a read of a mirrored file asked the stub %d times", n)
	}
	if err := e.run.Close(); err != nil {
		t.Fatal(err)
	}
	announced := coreMetadataDigest(t, e.get(mirrorRepo, "simple/"+mirroredProject+"/", "Accept", pypistub.MediaJSON), mirrored[0].Name)
	m := e.get(mirrorRepo, "packages/"+mirroredProject+"/"+mirrored[0].Name+".metadata")
	if sum := sha256.Sum256(m.Body); m.Status != http.StatusOK || hex.EncodeToString(sum[:]) != announced {
		t.Errorf("the core metadata with the upstream unreachable: %d, digest %x, want 200 with the page's %s", m.Status, sum, announced)
	}
}

// coreMetadataDigest is the SHA-256 a page in PEP 691's JSON announces for a file's core metadata, "" for none.
func coreMetadataDigest(t *testing.T, a testenv.Answer, filename string) string {
	t.Helper()
	var doc struct {
		Files []struct {
			Filename     string            `json:"filename"`
			CoreMetadata map[string]string `json:"core-metadata"`
		} `json:"files"`
	}
	if a.Status != http.StatusOK || json.Unmarshal(a.Body, &doc) != nil {
		t.Fatalf("the page: %d %.300s", a.Status, a.Body)
	}
	for _, f := range doc.Files {
		if f.Filename == filename {
			return f.CoreMetadata["sha256"]
		}
	}
	return ""
}
