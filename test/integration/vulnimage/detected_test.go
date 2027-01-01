//go:build integration

package vulnimage

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/registrytoken"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/vuln/evaluate"
	"github.com/guided-traffic/quader/internal/vuln/imagescan"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// cleanScanner stands for a scanner pod that finds nothing, the tokens of its calls and the database in use.
type cleanScanner struct{}

func (cleanScanner) Analyse(context.Context, imagescan.Call) (imagescan.Analysis, error) {
	return imagescan.Analysis{Gzip: []byte("analysis"), AnalyserVersion: "1", Packages: 1}, nil
}

func (cleanScanner) Detect(context.Context, imagescan.DetectCall) (imagescan.Detection, error) {
	return imagescan.Detection{Analyser: "1"}, nil
}

func (cleanScanner) IssueScan(qname.Repo, string, string, time.Time) (tok registrytoken.ScanToken, id string, err error) {
	return tok, "scan", nil
}

func (cleanScanner) InUse(context.Context) (string, error) { return dbDigest(1), nil }

// idleRun is a run of the scan job whose progress nobody reads.
type idleRun struct{}

func (idleRun) SaveProgress(context.Context, int64, int64, jobs.Unit) error { return nil }
func (idleRun) SetResult(any) error                                         { return nil }

// R-VULN-002, R-VULN-015, Q-VULN-64580: an image passes the missing-data rule by a finished detection, not by a row the scan job wrote while the
// repository's images were not scanned: after the scanning is switched on the pull is refused until the image's detection, and the same
// again after it was off. The job's service runs in the test, with a scanner that finds nothing. Integration, about 1 s past the stack, one
// image of bytes.
func TestR_VULN_015_AnImageIsHeldFromTheSwitchOnToItsDetection(t *testing.T) {
	s := newSelectionWith(t, `{"vulnerabilities":{"enabled":false,"onMissingData":"block"}}`)
	image := s.platformImage("app", "amd64")["digest"].(string)
	ctx := t.Context()
	db, err := postgres.Open(ctx, s.st.DatabaseConfig(), "vulndetected", "worker", testenv.Quiet())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	eval, err := evaluate.New(evaluate.Options{Runner: db, Repos: s.api.App.Repositories(), Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	stub := cleanScanner{}
	svc, err := imagescan.New(imagescan.Options{DB: db, Images: s.images, Evaluate: eval, Scanner: stub, Tokens: stub, Database: stub})
	if err != nil {
		t.Fatal(err)
	}
	scan := func() {
		t.Helper()
		if err := svc.RunScan(ctx, idleRun{}); err != nil {
			t.Fatal(err)
		}
		if got := s.scanRows("app"); len(got) != 1 || got[0] != image+" scanned" {
			t.Fatalf("the scan rows after a run are %q, want the image scanned", got)
		}
	}
	// set switches the scanning as the repository's settings do, and runs the rescan the save queues.
	set := func(on bool) {
		t.Helper()
		path := "/api/v1/projects/" + testenv.DefaultProject + "/repositories/" + repoKey
		body := map[bool]string{true: `{"vulnerabilities":{"enabled":true}}`, false: `{"vulnerabilities":{"enabled":false}}`}[on]
		got := s.st.Do(s.api, "GET", path, s.adm, nil)
		if a := s.st.Do(s.api, "PATCH", path, s.adm, []byte(body), "If-Match", got.Header.Get("ETag"), "Content-Type", "application/merge-patch+json"); a.Status != http.StatusOK {
			t.Fatalf("%s: %d %s", body, a.Status, a.Body)
		}
	}
	pull := func(what string, want int) {
		t.Helper()
		a := s.do("GET", v2("app")+"/manifests/"+image, nil, "Accept", manifestType)
		if a.Status != want || (want == http.StatusForbidden && !strings.Contains(string(a.Body), "has not been scanned for vulnerabilities yet")) {
			t.Errorf("the pull %s: %d %s, want %d", what, a.Status, a.Body, want)
		}
	}
	rescan := func(on bool) {
		t.Helper()
		if err := svc.Rescan(ctx, s.repoID, on); err != nil {
			t.Fatal(err)
		}
	}

	scan() // off: the row names the database in use, and nothing was detected
	set(true)
	pull("after the scanning was switched on", http.StatusForbidden)
	rescan(true)
	pull("before the image's first detection", http.StatusForbidden)
	scan()
	pull("after the detection", http.StatusOK)

	set(false)
	s.st.Exec(`DELETE FROM package_grade_due`)
	rescan(false)
	if n := s.st.Number(`SELECT count(*) FROM package_grade_due WHERE name = 'app'`); n == 0 {
		t.Error("the image's stored grade is not due although its detection no longer counts")
	}
	set(true)
	pull("after the scanning was off and on again", http.StatusForbidden)
	rescan(true)
	pull("before the next detection", http.StatusForbidden)
	scan()
	pull("after the next detection", http.StatusOK)
}
