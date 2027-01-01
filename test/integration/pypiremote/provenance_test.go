//go:build integration

package pypiremote

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/pypistub"
)

// The fixtures of a remote's provenance: sampleproject 4.0.0's wheel and its provenance as pypi.org served them (4,661 and 9,060 bytes),
// whose attestation the public Sigstore root the release ships verifies at its log time. No request leaves the process.
const (
	pep740Dir   = "../../../internal/signatures/scheme/sigstore/testdata/pep740/"
	sampleWheel = "sampleproject-4.0.0-py3-none-any.whl"
	sampleSdist = "sampleproject-4.0.0.tar.gz"
)

// TestR_PYPI_029_ARemoteFetchesAFilesProvenanceAndTheWorkerChecksIt: the remote's page names the wheel's provenance at Quader's absolute
// address, not the upstream's, and the sdist's as null. A client's download of the wheel queues the fetch of its provenance: the job
// asks the integrity API once without a client asking, the provenance is stored and the worker reads its attestation valid under the
// shipped public root; a client's GET of the provenance is then answered from the store. The sdist, whose entry names none, asks
// nothing and its provenance is 404. A second remote whose upstream holds the same attestation under another repository's publisher
// statement reads it invalid by publisher_mismatch. Before all, a third remote with the signature gate on serves the installation's first
// download of the wheel once its provenance is fetched and its attestation passes under sigstore-public (R-SIG-067).
//
// Integration, area pypiremote: the two committed fixtures (about 14 KB) and an sdist of about 300 bytes through the stub, one replica
// of the role all; about 2 s with the worker's checks.
func TestR_PYPI_029_ARemoteFetchesAFilesProvenanceAndTheWorkerChecksIt(t *testing.T) {
	whl, err := os.ReadFile(pep740Dir + sampleWheel)
	if err != nil {
		t.Fatal(err)
	}
	prov, err := os.ReadFile(pep740Dir + sampleWheel + ".provenance")
	if err != nil {
		t.Fatal(err)
	}
	e := newEnv(t)
	sd := sdist(t, "sampleproject", "4.0.0")
	e.stub.SetProject("sampleproject", pypistub.File{Name: sampleWheel, Body: whl, Provenance: prov}, pypistub.File{Name: sampleSdist, Body: sd})
	e.repo("py-prov", false)
	e.repo("py-other", false)
	e.repo("py-gated", false)
	e.repo("py-order", false)
	e.st.Exec(`UPDATE repositories SET config = config || '{"signatures": {"onlyVerified": true}}'::jsonb WHERE key IN ('py-gated', 'py-order')`)
	// The release's shipped anchors, which quader migrate writes and the stack does not: the gate's trust in the attestation rests on
	// sigstore-public.
	if err := e.st.DeclareWith(func(*config.Config) {}); err != nil {
		t.Fatal(err)
	}
	e.start()
	verdicts := func(repo string) string {
		return e.st.Text(`SELECT coalesce(string_agg(s.state || ':' || coalesce(s.reason, ''), ',' ORDER BY s.id), '')
		                    FROM signatures s JOIN signature_attachments a ON a.signature_id = s.id JOIN repositories r ON r.id = a.repo_id
		                   WHERE r.key = $1 AND s.subject_sha256 = $2`, repo, digest(whl))
	}

	// why is what a wait for a verdict or a fetch prints when its time is up.
	why := func() string { return e.st.SignatureDiagnosisOf(`s.subject_sha256 = $1`, digest(whl)) }

	t.Run("the page names the provenance at Quader's address", func(t *testing.T) {
		e := e.at(t)
		a := e.get("py-prov", "simple/sampleproject/", "Accept", pypistub.MediaJSON)
		var doc struct {
			Files []struct {
				Filename   string  `json:"filename"`
				Provenance *string `json:"provenance"`
			} `json:"files"`
		}
		if a.Status != http.StatusOK || json.Unmarshal(a.Body, &doc) != nil || len(doc.Files) != 2 {
			t.Fatalf("the page: %d %.300s", a.Status, a.Body)
		}
		want := "http://" + testenv.DefaultHost + "/api/pypi/" + project + "/py-prov/packages/sampleproject/" + sampleWheel + ".provenance"
		for _, f := range doc.Files {
			switch {
			case f.Filename == sampleWheel && (f.Provenance == nil || *f.Provenance != want):
				t.Errorf("the wheel's provenance %v, want %s", f.Provenance, want)
			case f.Filename == sampleSdist && f.Provenance != nil:
				t.Errorf("the sdist names a provenance %s", *f.Provenance)
			}
		}
		if bytes.Contains(a.Body, []byte("/integrity/")) {
			t.Errorf("the upstream's address is left:\n%s", a.Body)
		}
	})

	t.Run("under the signature gate the wheel's first download waits for its provenance and then passes", func(t *testing.T) {
		e := e.at(t)
		// R-SIG-067: the installation's first download of the wheel holds its fill, prioritizes the fetch the fill queued, the check of
		// the attestation it stored and its trust under sigstore-public, and is answered once it passes, within the gate's wait.
		if a := e.get("py-gated", "packages/sampleproject/"+sampleWheel); a.Status != http.StatusOK || !bytes.Equal(a.Body, whl) {
			t.Fatalf("the wheel under the gate: %d %.300s", a.Status, a.Body)
		}
		if got := verdicts("py-gated"); got != "valid:" {
			t.Errorf("the verdicts %q, want one valid", got)
		}
	})

	t.Run("the download of the wheel fetches its provenance, which the worker reads valid", func(t *testing.T) {
		e := e.at(t)
		if a := e.get("py-prov", "packages/sampleproject/"+sampleWheel); a.Status != http.StatusOK {
			t.Fatalf("the wheel: %d %.300s", a.Status, a.Body)
		}
		var got string
		testenv.WaitForExplained(t, "the provenance's attestation checked", 20*time.Second, func() bool {
			got = verdicts("py-prov")
			return got != "" && !strings.Contains(got, "pending")
		}, why)
		if got != "valid:" {
			t.Fatalf("the verdicts %q, want one valid", got)
		}
		if n := e.requests(pypistub.KindProvenance, "/provenance"); n != 2 {
			t.Errorf("%d requests of the integrity API, want 2: the gated remote's and this one's", n)
		}
		a := e.get("py-prov", "packages/sampleproject/"+sampleWheel+".provenance")
		if a.Status != http.StatusOK || !bytes.Equal(a.Body, prov) || a.Header.Get("Content-Type") != pypistub.MediaProvenance {
			t.Fatalf("the client's GET of the provenance: %d %s", a.Status, a.Header.Get("Content-Type"))
		}
		if n := e.requests(pypistub.KindProvenance, "/provenance"); n != 2 {
			t.Errorf("the client's GET asked the upstream: %d requests of the integrity API, want 2", n)
		}
	})

	t.Run("a file whose entry names none asks nothing", func(t *testing.T) {
		e := e.at(t)
		if a := e.get("py-prov", "packages/sampleproject/"+sampleSdist); a.Status != http.StatusOK {
			t.Fatalf("the sdist: %d %.300s", a.Status, a.Body)
		}
		testenv.WaitForExplained(t, "the sdist's fetch run", 20*time.Second, func() bool {
			return e.st.Number(`SELECT count(*) FROM signature_fetches f JOIN repositories r ON r.id = f.repo_id
			                     WHERE r.key = 'py-prov' AND f.target LIKE '%.tar.gz.provenance' AND f.fetched_at IS NOT NULL`) == 1
		}, why)
		if a := e.get("py-prov", "packages/sampleproject/"+sampleSdist+".provenance"); a.Status != http.StatusNotFound {
			t.Errorf("the sdist's provenance: %d, want 404", a.Status)
		}
		if n := e.requests(pypistub.KindProvenance, "/provenance"); n != 2 {
			t.Errorf("%d requests of the integrity API, want the wheel's 2", n)
		}
	})

	t.Run("another repository's publisher statement is publisher_mismatch", func(t *testing.T) {
		e := e.at(t)
		other := bytes.Replace(prov, []byte(`"pypa/sampleproject"`), []byte(`"pypa/other"`), 1)
		if bytes.Equal(other, prov) {
			t.Fatal("the fixture's publisher names no repository pypa/sampleproject")
		}
		e.stub.SetProject("sampleproject", pypistub.File{Name: sampleWheel, Body: whl, Provenance: other}, pypistub.File{Name: sampleSdist, Body: sd})
		if a := e.get("py-other", "packages/sampleproject/"+sampleWheel); a.Status != http.StatusOK {
			t.Fatalf("the wheel: %d %.300s", a.Status, a.Body)
		}
		var got string
		testenv.WaitForExplained(t, "the provenance's attestation checked", 20*time.Second, func() bool {
			got = verdicts("py-other")
			return got != "" && !strings.Contains(got, "pending")
		}, why)
		if got != "invalid:publisher_mismatch" {
			t.Errorf("the verdicts %q, want one invalid by publisher_mismatch", got)
		}
	})

	t.Run("a provenance read before its wheel is detected again once the wheel arrives", func(t *testing.T) {
		e := e.at(t)
		// The Order of R-PYPI-029: the client's read stores the provenance while no wheel is there to attach its attestation to; the
		// wheel's fill queues the fetch, whose run finds the provenance current and detects it again, and the gate passes the wheel.
		e.stub.SetProject("sampleproject", pypistub.File{Name: sampleWheel, Body: whl, Provenance: prov}, pypistub.File{Name: sampleSdist, Body: sd})
		if a := e.get("py-order", "packages/sampleproject/"+sampleWheel+".provenance"); a.Status != http.StatusOK || !bytes.Equal(a.Body, prov) {
			t.Fatalf("the provenance before the wheel: %d %.300s", a.Status, a.Body)
		}
		if got := verdicts("py-order"); got != "" {
			t.Fatalf("the provenance attached %q before its wheel", got)
		}
		if a := e.get("py-order", "packages/sampleproject/"+sampleWheel); a.Status != http.StatusOK || !bytes.Equal(a.Body, whl) {
			t.Fatalf("the wheel under the gate after its provenance: %d %.300s", a.Status, a.Body)
		}
		if got := verdicts("py-order"); got != "valid:" {
			t.Errorf("the verdicts %q, want one valid", got)
		}
	})
}

func digest(b []byte) []byte {
	sum := sha256.Sum256(b)
	return sum[:]
}
