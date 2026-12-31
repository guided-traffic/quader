package imagescan

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"
	"testing/iotest"
	"time"

	"github.com/guided-traffic/quader/internal/auth/registrytoken"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/vuln/store"
)

const (
	testDB       = "sha256:" + "db0000000000000000000000000000000000000000000000000000000000beef"
	testAnalyser = "0.124.0+syft.1.58.0.stereoscope.0.4.3.rpmdb.0.2.2.readers.1a2b3c4d.settings.1" // its plus sign must survive the query
)

func gzipOf(t *testing.T, b []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if _, err := zw.Write(b); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func gunzip(t *testing.T, gz []byte) []byte {
	t.Helper()
	zr, err := gzip.NewReader(bytes.NewReader(gz))
	if err != nil {
		t.Fatal(err)
	}
	b, err := io.ReadAll(zr)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// R-VULN-043, Q-VULN-198: the worker checks the scanner's analysis in Go and keeps it as answered: a document nested deeper than 32
// levels, of another bomFormat, with data after it, without a specVersion or above the bound is refused; a valid one counts its library
// and application components at any depth.
func TestR_VULN_043_TheAnalysisIsCheckedUnderLimitsAndItsPackagesCounted(t *testing.T) {
	doc := `{"bomFormat":"CycloneDX","specVersion":"1.6","unknown":{"x":[1,2,3]},
	 "metadata":{"component":{"type":"container","name":"app","components":[{"type":"library","name":"not a package of the image's list"}]}},
	 "components":[{"type":"operating-system","name":"alpine"},{"type":"library","name":"xz","components":[{"type":"application","name":"nested"}]},
	  {"type":"library","name":"zlib"}],"dependencies":[{"ref":"a"}]}`
	size, n, err := checkAnalysis(strings.NewReader(doc), answerBounds)
	if err != nil || n != 3 || size != int64(len(doc)) {
		t.Fatalf("%d packages in %d bytes, %v", n, size, err)
	}
	deep := strings.Repeat(`{"components":[`, 17) + strings.Repeat(`]}`, 17)
	for name, bad := range map[string]string{
		"a nesting of depth 33":       `{"bomFormat":"CycloneDX","specVersion":"1.6","metadata":{"component":` + deep + `}}`,
		"a bomFormat of another kind": `{"bomFormat":"SPDX","specVersion":"1.6"}`,
		"no specVersion":              `{"bomFormat":"CycloneDX"}`,
		"no JSON":                     `<bom/>`,
		"an array":                    `[{"bomFormat":"CycloneDX","specVersion":"1.6"}]`,
		"data after the document":     `{"bomFormat":"CycloneDX","specVersion":"1.6"} {}`,
		"a truncated document":        `{"bomFormat":"CycloneDX","specVersion":"1.6","components":[{"type":"library"`,
	} {
		_, _, err := checkAnalysis(strings.NewReader(bad), answerBounds)
		var se *ScanError
		if !errors.As(err, &se) || se.Code != CodeAnalyserFailed {
			t.Errorf("%s: %v", name, err)
		}
	}
	small := `{"bomFormat":"CycloneDX","specVersion":"1.6"}`
	bounds := analysisBounds{decoded: int64(len(small)), token: maxBOMToken}
	if _, _, err := checkAnalysis(strings.NewReader(small), bounds); err != nil {
		t.Errorf("at the bound of its size: %v", err)
	}
	if _, _, err := checkAnalysis(strings.NewReader(small+" "), bounds); !isCode(err, CodeReportTooLarge) {
		t.Errorf("above the bound of its size: %v", err)
	}
	for v, ok := range map[string]bool{"0.77.0": true, "0.77.0+dev_1~rc-2": true, strings.Repeat("1", 192): true, "": false, strings.Repeat("1", 193): false, "0.77 0": false, "<b>": false} {
		if ValidAnalyserVersion(v) != ok {
			t.Errorf("analyser version %q: %v", v, !ok)
		}
	}
}

// analysisWith is a document of the analysis with x as the value of one more member.
func analysisWith(x string) string {
	return `{"bomFormat":"CycloneDX","specVersion":"1.6","components":[{"type":"library","name":"xz"}],"x":` + x + `}`
}

// R-VULN-043, Q-VULN-403, Q-VULN-404: the worker checks an answer while it arrives and holds its gzip alone. The gzip is kept byte for
// byte; one above its bound is final and read no further; the document's size, each token of it and the names on the path to a value are
// bounded; the body is one whole gzip member. The bounds are lowered to kilobytes.
func TestR_VULN_043_AnAnswerIsCheckedWhileItArrivesAndItsGzipIsKeptByteForByte(t *testing.T) {
	const token = 1 << 10
	bounds := analysisBounds{stored: 64 << 10, decoded: 256 << 10, token: token}
	noise := make([]byte, 90<<10) // hexadecimal digits of it compress to about 100 KiB, in names of 512
	_, _ = rand.NewChaCha8([32]byte{1}).Read(noise)
	names := func(n int) string {
		var b strings.Builder
		for i := range n {
			b.WriteString(`{"name":"` + hex.EncodeToString(noise[i*256:(i+1)*256]) + `"},`)
		}
		return `[` + b.String() + `null]`
	}
	good := gzipOf(t, []byte(analysisWith(names(200))))
	plain := gzipOf(t, []byte(analysisWith(`1`)))

	t.Run("the gzip is kept as answered", func(t *testing.T) {
		if len(good) <= int(minPiece) {
			t.Fatalf("a gzip of %d bytes fills no second piece", len(good))
		}
		a, err := keepAnalysis(iotest.HalfReader(bytes.NewReader(good)), bounds)
		if err != nil || !bytes.Equal(a.Gzip, good) || a.Packages != 1 || a.DecodedBytes != int64(len(gunzip(t, good))) {
			t.Fatalf("%d of %d bytes kept, %d packages, %d bytes decoded, %v", len(a.Gzip), len(good), a.Packages, a.DecodedBytes, err)
		}
	})
	t.Run("a gzip above its bound is final and read no further", func(t *testing.T) {
		body := &byteCounter{r: bytes.NewReader(gzipOf(t, []byte(analysisWith(names(360)))))}
		_, err := keepAnalysis(body, bounds)
		var se *ScanError
		if !errors.As(err, &se) || se.Code != CodeReportTooLarge || !se.Terminal || body.n != bounds.stored+1 {
			t.Fatalf("%v after %d bytes, want report_too_large, terminal, after %d", err, body.n, bounds.stored+1)
		}
	})

	str := func(n int) string { return `"` + strings.Repeat("a", n) + `"` }
	path := func(n int) string { // four nested names of n bytes
		return strings.Repeat(`{`+str(n)+`:`, 4) + `1` + strings.Repeat(`}`, 4)
	}
	for _, tc := range []struct {
		name string
		body []byte
		code string // empty: accepted
	}{
		{"a document above its bound", gzipOf(t, []byte(analysisWith(`[`+strings.Repeat(`0,`, 128<<10)+`0]`))), CodeReportTooLarge},
		{"a string at the bound", gzipOf(t, []byte(analysisWith(str(token-2)))), ""},
		{"a string above the bound", gzipOf(t, []byte(analysisWith(str(token-1)))), CodeAnalyserFailed},
		{"a string of escaped quotes above the bound", gzipOf(t, []byte(analysisWith(`"`+strings.Repeat(`\",`, token/3)+`"`))), CodeAnalyserFailed},
		{"a number above the bound", gzipOf(t, []byte(analysisWith(strings.Repeat("1", token+1)))), CodeAnalyserFailed},
		{"white space above the bound", gzipOf(t, []byte(analysisWith(strings.Repeat(" ", token)+"1"))), CodeAnalyserFailed},
		{"many strings below the bound", gzipOf(t, []byte(analysisWith(`[`+strings.Repeat(str(token/2)+`,`, 20)+`1]`))), ""},
		{"names on one path below the bound together", gzipOf(t, []byte(analysisWith(path(token/5)))), ""},
		{"names on one path above the bound together", gzipOf(t, []byte(analysisWith(path(token/3)))), CodeAnalyserFailed},
		{"a second gzip member, though it is empty", append(bytes.Clone(plain), gzipOf(t, nil)...), CodeAnalyserFailed},
		{"a byte after the gzip", append(bytes.Clone(plain), 0), CodeAnalyserFailed},
		{"a gzip that ends early", plain[:len(plain)-4], CodeAnalyserFailed},
		{"no gzip", []byte(analysisWith(`1`)), CodeAnalyserFailed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := keepAnalysis(bytes.NewReader(tc.body), bounds)
			var se *ScanError
			if tc.code == "" && err != nil || tc.code != "" && (!errors.As(err, &se) || se.Code != tc.code || se.Terminal) {
				t.Fatalf("%v, want %q", err, tc.code)
			}
		})
	}
	t.Run("a connection that breaks after the document is no answer", func(t *testing.T) {
		// The document is whole and only the end of the gzip is missing.
		body := io.MultiReader(bytes.NewReader(plain[:len(plain)-8]), iotest.ErrReader(io.ErrUnexpectedEOF))
		if _, err := keepAnalysis(body, bounds); !errors.Is(err, io.ErrUnexpectedEOF) || isCode(err, CodeAnalyserFailed) {
			t.Fatalf("%v, want the connection's error", err)
		}
	})
}

func isCode(err error, code string) bool {
	var se *ScanError
	return errors.As(err, &se) && se.Code == code
}

func testDetectCall(t *testing.T) DetectCall {
	t.Helper()
	return DetectCall{
		Repository: qname.Repo{Project: "web", Key: "docker-local"}, Name: "app", Digest: "sha256:" + strings.Repeat("ab", 32),
		Database: testDB, Analyser: testAnalyser, Analysis: gzipOf(t, []byte(`{"bomFormat":"CycloneDX","specVersion":"1.6"}`)),
	}
}

// reportAnswer answers a detection as a scanner of Trivy does, with the headers given.
func reportAnswer(db, analyser, body string) func(w http.ResponseWriter, r *http.Request) {
	return toolReportAnswer(ToolTrivy, db, analyser, body, nil)
}

// toolReportAnswer answers a detection as a scanner of the tool does, with the headers given and the extra ones.
func toolReportAnswer(tool, db, analyser, body string, extra map[string]string) func(w http.ResponseWriter, r *http.Request) {
	return func(w http.ResponseWriter, _ *http.Request) {
		for k, v := range extra {
			w.Header().Set(k, v)
		}
		w.Header().Set(AnalyserHeader, tool)
		w.Header().Set("Content-Type", ReportMediaType)
		w.Header().Set("Content-Encoding", "gzip")
		w.Header().Set(DatabaseHeader, db)
		w.Header().Set(AnalyserVersionHeader, analyser)
		zw := gzip.NewWriter(w)
		_, _ = zw.Write([]byte(body))
		_ = zw.Close()
	}
}

const goodReport = `{"SchemaVersion":2,"Metadata":{"OS":{"Family":"alpine","Name":"3.12.0"}},"Results":[{"Class":"os-pkgs","Type":"alpine",
 "Vulnerabilities":[{"VulnerabilityID":"CVE-2021-1","PkgName":"xz","InstalledVersion":"5.2.5-r0","FixedVersion":"5.2.5-r1","Severity":"HIGH"}]}]}`

// R-VULN-048: each answer of a detection maps to its code, attempt and wait; the body is the stored gzip byte for byte; an answer whose
// database or analyser version differs from the call's is refused before its body is read.
func TestR_VULN_048_EveryAnswerOfADetectionMapsToItsCodeAttemptAndWait(t *testing.T) {
	cases := []struct {
		name    string
		answer  func(w http.ResponseWriter, r *http.Request)
		code    string
		spent   bool
		wait    time.Duration
		refused bool
	}{
		{"409 analysis_outdated", problem(409, CodeAnalysisOutdated, false), CodeAnalysisOutdated, true, 0, false},
		{"503 database_loading", problem(503, CodeDatabaseLoading, false), CodeDatabaseLoading, false, DatabaseLoadingWait, false},
		{"503 busy", problem(503, CodeScannerBusy, false), CodeScannerBusy, false, time.Minute, false},
		{"503 draining", problem(503, CodeScannerDraining, false), CodeScannerBusy, false, time.Minute, false},
		{"422 analyser_failed drops the analysis", problem(422, CodeAnalyserFailed, false), CodeAnalyserFailed, true, 0, true},
		{"422 timeout", problem(422, CodeTimeout, false), CodeTimeout, true, 0, false},
		{"422 report_too_large", problem(422, CodeReportTooLarge, true), CodeReportTooLarge, true, 0, false},
		{"422 spool_too_small", problem(422, CodeSpoolTooSmall, false), CodeSpoolTooSmall, false, time.Hour, false},
		{"an unknown status", problem(418, "teapot", false), CodeAnalyserFailed, true, 0, false},
		{"another database", reportAnswer("sha256:"+strings.Repeat("0", 64), testAnalyser, "not a report"), CodeAnalyserFailed, true, 0, false},
		{"another analyser version", reportAnswer(testDB, "0.78.0", "not a report"), CodeAnalyserFailed, true, 0, false},
		{"a report of another schema", reportAnswer(testDB, testAnalyser, `{"SchemaVersion":3}`), CodeAnalyserFailed, true, 0, false},
		{"a connection that breaks in the middle of the report", breaksOff(reportAnswer(testDB, testAnalyser, goodReport)), CodeScannerLost, true, 0, false},
		{"a report of another tool", toolReportAnswer(ToolGrype, testDB, testAnalyser, goodReport, nil), CodeAnalyserFailed, true, 0, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := newScannerStub(t)
			s.answer = tc.answer
			_, err := s.client(t).Detect(t.Context(), testDetectCall(t))
			var se *ScanError
			if !errors.As(err, &se) || se.Code != tc.code || se.Defer != tc.wait || (se.Defer == 0) != tc.spent || se.RefusedAnalysis != tc.refused || se.Terminal {
				t.Fatalf("%v (%+v)", err, se)
			}
		})
	}
	t.Run("a report that is no JSON media type is refused before its body is read", func(t *testing.T) {
		s := newScannerStub(t)
		s.answer = func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			w.Header().Set(AnalyserHeader, ToolTrivy)
			w.Header().Set(DatabaseHeader, testDB)
			w.Header().Set(AnalyserVersionHeader, testAnalyser)
			_, _ = w.Write([]byte(goodReport))
		}
		if _, err := s.client(t).Detect(t.Context(), testDetectCall(t)); !isCode(err, CodeAnalyserFailed) {
			t.Fatalf("%v", err)
		}
	})
	t.Run("200 is the report: the call carries the three values and the stored gzip byte for byte, and no token", func(t *testing.T) {
		s := newScannerStub(t)
		call := testDetectCall(t)
		var mu sync.Mutex
		var got *http.Request
		var body []byte
		s.answer = func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			got, body = r, nil
			body, _ = io.ReadAll(r.Body)
			mu.Unlock()
			reportAnswer(testDB, testAnalyser, goodReport)(w, r)
		}
		det, err := s.client(t).Detect(t.Context(), call)
		// The analyser's version the answer states is the one the grade names (R-VULN-051).
		if err != nil || det.OSFamily != "alpine" || len(det.Advisories) != 1 || det.Advisories[0].ID != "CVE-2021-1" || det.Analyser != testAnalyser {
			t.Fatalf("%+v %v", det, err)
		}
		mu.Lock()
		defer mu.Unlock()
		q := got.URL.Query()
		if got.Method != http.MethodPost || got.URL.Path != DetectionsPath || len(q) != 3 || q.Get(DetectQueryDatabase) != testDB ||
			q.Get(DetectQueryAnalyser) != testAnalyser || q.Get(DetectQueryDigest) != call.Digest {
			t.Fatalf("%s %s", got.Method, got.URL)
		}
		if !bytes.Equal(body, call.Analysis) || got.Header.Get("Content-Encoding") != "gzip" || got.Header.Get("Authorization") != "" {
			t.Fatalf("the body is not the stored gzip, or the call carries a credential: %v", got.Header)
		}
	})
	t.Run("a scanner of Grype: its report is read as Grype's, the end of the distribution's support from its header (R-VULN-057)", func(t *testing.T) {
		report, err := os.ReadFile("testdata/grype/alpine-3.12.report.json")
		if err != nil {
			t.Fatal(err)
		}
		s := newScannerStub(t)
		s.answer = toolReportAnswer(ToolGrype, testDB, testAnalyser, string(report), map[string]string{DistributionEOLHeader: "true"})
		c := s.client(t)
		c.o.Tool = ToolGrype
		det, err := c.Detect(t.Context(), testDetectCall(t))
		if err != nil || det.OSFamily != "alpine" || len(det.Advisories) != 21 || !det.EOSL || det.Analyser != testAnalyser {
			t.Fatalf("%+v %v", det, err)
		}
		// Trivy's report on a scanner of Grype is refused: no report is read as the other tool's.
		s.answer = toolReportAnswer(ToolGrype, testDB, testAnalyser, goodReport, nil)
		if _, err := c.Detect(t.Context(), testDetectCall(t)); !isCode(err, CodeAnalyserFailed) {
			t.Fatalf("%v", err)
		}
	})
	t.Run("422 distribution_unsupported is terminal: the analysis names a distribution the database does not know (R-VULN-057)", func(t *testing.T) {
		s := newScannerStub(t)
		s.answer = problem(422, CodeDistributionUnsupported, true)
		c := s.client(t)
		c.o.Tool = ToolGrype
		_, err := c.Detect(t.Context(), testDetectCall(t))
		var se *ScanError
		if !errors.As(err, &se) || se.Code != CodeDistributionUnsupported || !se.Terminal || se.Defer != 0 || se.RefusedAnalysis {
			t.Fatalf("%v (%+v)", err, se)
		}
	})
	t.Run("database_loading is tried three times, each on a new connection", func(t *testing.T) {
		s := newScannerStub(t)
		s.answer = problem(503, CodeDatabaseLoading, false)
		_, _ = s.client(t).Detect(t.Context(), testDetectCall(t))
		if s.calls.Load() != 3 || s.conns.Load() != 3 {
			t.Fatalf("%d calls on %d connections", s.calls.Load(), s.conns.Load())
		}
	})
	t.Run("the detection's deadline is its own", func(t *testing.T) {
		s := newScannerStub(t)
		s.answer = func(_ http.ResponseWriter, r *http.Request) { _, _ = io.Copy(io.Discard, r.Body); <-r.Context().Done() }
		c := s.client(t)
		c.o.DetectDeadline = 50 * time.Millisecond
		if _, err := c.Detect(t.Context(), testDetectCall(t)); !isCode(err, CodeTimeout) {
			t.Fatalf("%v", err)
		}
	})
}

// fakeRows are the statements of the job in memory: one row due, its stored analysis, and what the job recorded.
type fakeRows struct {
	mu       sync.Mutex
	due      []store.ImageDue
	sbom     map[[32]byte]store.StoredAnalysis
	failed   []string
	failures []store.ImageFailure
	deferred []string
	// deferredDetails are the details of the deferred rows.
	deferredDetails []string
	// started are the rows the job marked as taken for a call before it (Q-VULN-276).
	started []string
	deletes int
	// nextNew is what NextNew answers once due is empty: the wait of a discovered manifest, hasNew whether one waits.
	nextNew time.Duration
	hasNew  bool
	// missing and age are what BlobsMissing answers: the blobs of a manifest its repository does not hold yet, and since when it is
	// stored (Q-VULN-282).
	missing int
	age     time.Duration
	// layersCame counts the calls of LayersCame.
	layersCame int
}

func (f *fakeRows) LayersCame(context.Context) (int64, error) { f.layersCame++; return 1, nil }

func (f *fakeRows) BlobsMissing(context.Context, int64, string, [32]byte) (int, time.Duration, error) {
	return f.missing, f.age, nil
}

func (f *fakeRows) NextNew(context.Context) (time.Duration, bool, error) {
	return f.nextNew, f.hasNew, nil
}

func (f *fakeRows) Discover(context.Context, time.Duration, int) (int64, error) { return 0, nil }
func (f *fakeRows) Orphans(context.Context, int) ([]string, error)              { return nil, nil }
func (f *fakeRows) DueCount(context.Context, string) (int64, error)             { return int64(len(f.due)), nil }
func (f *fakeRows) PruneSBOMs(context.Context) (int64, error)                   { return 0, nil }
func (f *fakeRows) Rearm(context.Context, int64) (int64, error)                 { return 0, nil }

func (f *fakeRows) Started(_ context.Context, due []store.ImageDue) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, d := range due {
		f.started = append(f.started, d.Name)
	}
	return nil
}

func (f *fakeRows) Unanalysed(context.Context, store.Retry, int) ([]store.ImageDue, error) {
	return nil, nil
}

func (f *fakeRows) Due(context.Context, string, store.Retry, int) ([]store.ImageDue, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := f.due
	f.due = nil
	return out, nil
}

func (f *fakeRows) SBOM(_ context.Context, d [32]byte) (store.StoredAnalysis, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	a, ok := f.sbom[d]
	return a, ok, nil
}

func (f *fakeRows) PutSBOM(_ context.Context, d [32]byte, a store.StoredAnalysis) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sbom[d] = a
	return nil
}

func (f *fakeRows) DeleteSBOM(_ context.Context, d [32]byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.sbom, d)
	f.deletes++
	return nil
}

func (f *fakeRows) Failed(_ context.Context, _ int64, _ string, _ [32]byte, fl store.ImageFailure) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.failed = append(f.failed, fl.Code)
	f.failures = append(f.failures, fl)
	return nil
}

func (f *fakeRows) Deferred(_ context.Context, _ int64, _ string, _ [32]byte, code, detail string, wait time.Duration) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.deferred = append(f.deferred, code+" "+wait.String())
	f.deferredDetails = append(f.deferredDetails, detail)
	return nil
}

// fakeScanner answers the job's calls with what the test sets.
type fakeScanner struct {
	mu       sync.Mutex
	analyses []string // the versions it answered
	detects  []string // the analyser version each detection named
	analyse  func() (Analysis, error)
	detect   func(DetectCall) (Detection, error)
}

func (f *fakeScanner) Analyse(context.Context, Call) (Analysis, error) {
	a, err := f.analyse()
	f.mu.Lock()
	f.analyses = append(f.analyses, a.AnalyserVersion)
	f.mu.Unlock()
	return a, err
}

func (f *fakeScanner) Detect(_ context.Context, c DetectCall) (Detection, error) {
	f.mu.Lock()
	f.detects = append(f.detects, c.Analyser)
	f.mu.Unlock()
	return f.detect(c)
}

type fakeTokens struct{}

func (fakeTokens) IssueScan(qname.Repo, string, string, time.Time) (registrytoken.ScanToken, string, error) {
	return registrytoken.ScanToken{}, "sid", nil
}

type fakeDB struct{ digest string }

func (f fakeDB) InUse(context.Context) (string, error) { return f.digest, nil }

type noTx struct{}

func (noTx) InTx(_ context.Context, fn func(meta.Tx) error) error { return fn(nil) }

type fakeRun struct{ result any }

func (r *fakeRun) SaveProgress(context.Context, int64, int64, jobs.Unit) error { return nil }
func (r *fakeRun) SetResult(v any) error                                       { r.result = v; return nil }

// rig is the job over the fakes, with one manifest due whose analysis of version stored is kept, and the applied detections counted.
type rig struct {
	svc      *Service
	rows     *fakeRows
	scanner  *fakeScanner
	enqueued []time.Duration
	applied  []Detection
	packages []int
	// scoped says of each applied detection whether its findings were written, and off whether the repository's scanning is switched off.
	scoped []bool
	off    bool
}

func newJobRig(t *testing.T, stored string) *rig {
	t.Helper()
	d := store.ImageDue{RepoID: 1, Name: "app", Repo: qname.Repo{Project: "web", Key: "docker-local"}}
	d.Digest[0] = 0xab
	rows := &fakeRows{due: []store.ImageDue{d}, sbom: map[[32]byte]store.StoredAnalysis{}}
	if stored != "" {
		rows.sbom[d.Digest] = store.StoredAnalysis{SBOM: gzipOf(t, []byte(`{"bomFormat":"CycloneDX","specVersion":"1.6"}`)), Analyser: stored, Packages: 7}
	}
	r := &rig{rows: rows, scanner: &fakeScanner{}}
	r.svc = &Service{log: slog.Default(), o: Options{
		DB: noTx{}, Images: rows, Scanner: r.scanner, Tokens: fakeTokens{}, Database: fakeDB{testDB}, Concurrency: 1, MaxAttempts: 5, Now: time.Now,
		Enqueue: func(_ context.Context, _ meta.Tx, delay time.Duration) error {
			r.enqueued = append(r.enqueued, delay)
			return nil
		},
	}}
	r.svc.scope = func(context.Context, meta.Tx, int64) (bool, error) { return !r.off, nil }
	r.svc.apply = func(_ context.Context, _ meta.Tx, _ ImageRef, det Detection, a store.StoredAnalysis, digest string, scoped bool) error {
		if digest != testDB {
			t.Errorf("the detection was recorded under %q", digest)
		}
		r.applied, r.packages, r.scoped = append(r.applied, det), append(r.packages, a.Packages), append(r.scoped, scoped)
		return nil
	}
	return r
}

// analysisOf answers a document as the client does: read and checked.
func analysisOf(version, doc string) func() (Analysis, error) {
	return func() (Analysis, error) {
		var gz bytes.Buffer
		zw := gzip.NewWriter(&gz)
		_, _ = zw.Write([]byte(doc))
		_ = zw.Close()
		a, err := keepAnalysis(&gz, answerBounds)
		a.AnalyserVersion = version
		return a, err
	}
}

// R-VULN-048, Q-VULN-201: a detection the scanners answer database_loading ends the run, which runs again after 30 s; no row changes.
func TestR_VULN_048_WhileTheScannersLoadTheDatabaseTheRunEndsAndNoRowChanges(t *testing.T) {
	r := newJobRig(t, testAnalyser)
	r.scanner.detect = func(DetectCall) (Detection, error) {
		return Detection{}, &ScanError{Code: CodeDatabaseLoading, Defer: DatabaseLoadingWait}
	}
	run := &fakeRun{}
	if err := r.svc.RunScan(t.Context(), run); err != nil {
		t.Fatal(err)
	}
	res, _ := json.Marshal(run.result)
	if !strings.Contains(string(res), CodeDatabaseLoading) || len(r.enqueued) != 1 || r.enqueued[0] != DatabaseLoadingWait {
		t.Fatalf("result %s, enqueued %v", res, r.enqueued)
	}
	if len(r.rows.failed)+len(r.rows.deferred)+len(r.applied) != 0 || len(r.scanner.analyses) != 0 {
		t.Fatalf("a row changed: failed %v, deferred %v, applied %d, analyses %v", r.rows.failed, r.rows.deferred, len(r.applied), r.scanner.analyses)
	}
}

// R-VULN-050, R-VULN-034: the scanner is not called for a manifest whose blobs the repository does not hold. While they may be on their way
// the row is put off by the scan delay without an attempt; stored longer ago than the wait, the scan ends layer_missing, which is due again.
// A stored analysis needs no blob and is detected at once. Unit, milliseconds.
func TestR_VULN_050_AnImageWhoseBlobsAreOnTheirWayIsScannedAfterThem(t *testing.T) {
	const delay = 30 * time.Second
	for _, c := range []struct {
		name             string
		stored           string
		age              time.Duration
		called           bool
		failed, deferred string
	}{
		{"blobs on their way", "", time.Minute, false, "[]", "[blobs_pending 30s]"},
		{"stored longer ago than the wait", "", blobsWait + time.Second, false, "[{layer_missing the repository does not hold 2 blobs of the image 1m0s }]", "[]"},
		{"an analysis is stored already", testAnalyser, time.Minute, true, "[]", "[]"},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newJobRig(t, c.stored)
			r.svc.o.Delay = delay
			r.rows.missing, r.rows.age = 2, c.age
			r.scanner.analyse = analysisOf(testAnalyser, `{"bomFormat":"CycloneDX","specVersion":"1.6"}`)
			r.scanner.detect = func(DetectCall) (Detection, error) { return Detection{}, nil }
			if err := r.svc.RunScan(t.Context(), &fakeRun{}); err != nil {
				t.Fatal(err)
			}
			called := len(r.scanner.analyses)+len(r.scanner.detects) > 0
			if called != c.called || fmt.Sprint(r.rows.failures) != c.failed || fmt.Sprint(r.rows.deferred) != c.deferred {
				t.Fatalf("called %v, failed %v, deferred %v; want %v, %s, %s", called, r.rows.failures, r.rows.deferred, c.called, c.failed, c.deferred)
			}
		})
	}
}

// R-VULN-034: a detection is recorded under the settings of the moment it is recorded in. Switched off while the scanner detected, it writes
// no finding and none of its facts, and the row is scanned, as one that was off from the start. Switched on after the run had passed the
// image over, the row is not recorded as scanned and stays due. Unit, milliseconds.
func TestR_VULN_034_ADetectionIsRecordedUnderTheSettingsOfThatMoment(t *testing.T) {
	found := Detection{OSFamily: "alpine", Advisories: []Advisory{{ID: "CVE-2026-0001"}}}
	for _, c := range []struct {
		name                string
		offBefore, offAfter bool
		want                string
	}{
		{"on", false, false, "[true] alpine 7"},
		{"switched off meanwhile", false, true, "[false]  0"},
		{"off", true, true, "[false]  0"},
		{"switched on meanwhile", true, false, "[]"},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newJobRig(t, testAnalyser)
			r.off = c.offBefore
			reads := 0
			r.svc.scope = func(context.Context, meta.Tx, int64) (bool, error) {
				if reads++; reads > 1 {
					r.off = c.offAfter
				}
				return !r.off, nil
			}
			r.scanner.detect = func(DetectCall) (Detection, error) { return found, nil }
			if err := r.svc.RunScan(t.Context(), &fakeRun{}); err != nil {
				t.Fatal(err)
			}
			got := fmt.Sprint(r.scoped)
			if len(r.applied) == 1 {
				got += fmt.Sprintf(" %s %d", r.applied[0].OSFamily, r.packages[0])
			}
			if got != c.want || len(r.rows.failed)+len(r.rows.deferred) != 0 || (len(r.scanner.detects) > 0) == c.offBefore {
				t.Fatalf("recorded %q, failed %v, deferred %v, %d detections; want %q", got, r.rows.failed, r.rows.deferred, len(r.scanner.detects), c.want)
			}
		})
	}
}

// R-VULN-034, Q-VULN-3850: the run of the task looks once for the failed scans whose layers came and then scans; a run a push wakes does
// not look.
func TestR_VULN_034_OnlyTheTasksRunLooksForLayersThatCame(t *testing.T) {
	r := newJobRig(t, testAnalyser)
	r.scanner.detect = func(DetectCall) (Detection, error) { return Detection{}, nil }
	if err := r.svc.RunScan(t.Context(), &fakeRun{}); err != nil || r.rows.layersCame != 0 {
		t.Fatalf("a woken run: %v, %d looks", err, r.rows.layersCame)
	}
	if err := r.svc.RunTask(t.Context(), &fakeRun{}); err != nil || r.rows.layersCame != 1 {
		t.Fatalf("the task's run: %v, %d looks", err, r.rows.layersCame)
	}
	if len(r.applied) == 0 {
		t.Fatal("the task's run scanned nothing")
	}
}

// R-VULN-039, Q-VULN-276: the job marks the rows of a batch as taken before it calls the scanner, so that a list says "Scanning" of them
// while the call runs; the record of the result clears the mark (the statements of the store).
func TestR_VULN_039_ABatchIsMarkedAsBeingScannedBeforeItsCalls(t *testing.T) {
	r := newJobRig(t, testAnalyser)
	var marked []string
	r.scanner.detect = func(DetectCall) (Detection, error) {
		r.rows.mu.Lock()
		marked = append(marked, r.rows.started...)
		r.rows.mu.Unlock()
		return Detection{}, nil
	}
	if err := r.svc.RunScan(t.Context(), &fakeRun{}); err != nil {
		t.Fatal(err)
	}
	if len(marked) != 1 || marked[0] != "app" {
		t.Fatalf("the rows marked when the scanner was called: %v, want [app]", marked)
	}
}

// R-VULN-034, Q-VULN-268: a run that finds nothing due while a discovered manifest waits out its scan delay hands it to a job at the
// time it becomes due; with none waiting it enqueues nothing and the task's schedule stays the only next run.
func TestR_VULN_034_ARunWithNothingDueRunsAgainWhenADiscoveredManifestBecomesDue(t *testing.T) {
	t.Run("a manifest waits out its delay", func(t *testing.T) {
		r := newJobRig(t, testAnalyser)
		r.rows.due, r.rows.nextNew, r.rows.hasNew = nil, 20*time.Second, true
		run := &fakeRun{}
		if err := r.svc.RunScan(t.Context(), run); err != nil {
			t.Fatal(err)
		}
		res, _ := json.Marshal(run.result)
		if len(r.enqueued) != 1 || r.enqueued[0] != 20*time.Second || !strings.Contains(string(res), `"next":"20s"`) {
			t.Fatalf("result %s, enqueued %v, want one job in 20s", res, r.enqueued)
		}
	})
	t.Run("nothing waits", func(t *testing.T) {
		r := newJobRig(t, testAnalyser)
		r.rows.due = nil
		run := &fakeRun{}
		if err := r.svc.RunScan(t.Context(), run); err != nil {
			t.Fatal(err)
		}
		if len(r.enqueued) != 0 || run.result == nil {
			t.Fatalf("result %v, enqueued %v, want a result and no job", run.result, r.enqueued)
		}
	})
}

// R-VULN-048, Q-VULN-199: a scanner of another version refuses the stored analysis: the image is analysed again, the new analysis
// replaces the stored one, and the detection runs once more with it; a second refusal of the cycle puts the row off a minute.
func TestR_VULN_048_AnOutdatedAnalysisIsAnalysedAgainOnceAndASecondRefusalPutsTheRowOff(t *testing.T) {
	t.Run("the new analysis is kept as answered and detected", func(t *testing.T) {
		r := newJobRig(t, "0.75.0")
		doc := `{"bomFormat":"CycloneDX","specVersion":"1.6","components":[{"type":"library","name":"xz"},{"type":"library","name":"zlib"}]}`
		r.scanner.analyse = analysisOf(testAnalyser, doc)
		r.scanner.detect = func(c DetectCall) (Detection, error) {
			if c.Analyser != testAnalyser {
				return Detection{}, &ScanError{Code: CodeAnalysisOutdated}
			}
			return Detection{OSFamily: "alpine"}, nil
		}
		if err := r.svc.RunScan(t.Context(), &fakeRun{}); err != nil {
			t.Fatal(err)
		}
		if len(r.scanner.analyses) != 1 || strings.Join(r.scanner.detects, ",") != "0.75.0,"+testAnalyser || len(r.applied) != 1 || r.packages[0] != 2 {
			t.Fatalf("analyses %v, detections %v, applied %d, packages %v", r.scanner.analyses, r.scanner.detects, len(r.applied), r.packages)
		}
		for _, a := range r.rows.sbom {
			if a.Analyser != testAnalyser || a.Packages != 2 || string(gunzip(t, a.SBOM)) != doc {
				t.Fatalf("stored %s %d %s, want the answer byte for byte", a.Analyser, a.Packages, gunzip(t, a.SBOM))
			}
		}
	})
	t.Run("a second analysis_outdated of the cycle puts the row off a minute without an attempt", func(t *testing.T) {
		r := newJobRig(t, "0.75.0")
		r.scanner.analyse = analysisOf("0.75.1", `{"bomFormat":"CycloneDX","specVersion":"1.6"}`)
		r.scanner.detect = func(DetectCall) (Detection, error) { return Detection{}, &ScanError{Code: CodeAnalysisOutdated} }
		if err := r.svc.RunScan(t.Context(), &fakeRun{}); err != nil {
			t.Fatal(err)
		}
		if len(r.scanner.detects) != 2 || len(r.rows.deferred) != 1 || r.rows.deferred[0] != CodeScannerVersionsDiffer+" 1m0s" || len(r.rows.failed) != 0 {
			t.Fatalf("detections %v, deferred %v, failed %v", r.scanner.detects, r.rows.deferred, r.rows.failed)
		}
	})
}

// Q-VULN-202: a detection the analyser refused spends an attempt and deletes the stored analysis, so that the next attempt analyses the
// image again; an analysis the worker's check refuses is not stored.
func TestR_VULN_048_ARefusedDetectionDropsTheStoredAnalysis(t *testing.T) {
	r := newJobRig(t, testAnalyser)
	r.scanner.detect = func(DetectCall) (Detection, error) {
		return Detection{}, &ScanError{Code: CodeAnalyserFailed, RefusedAnalysis: true}
	}
	if err := r.svc.RunScan(t.Context(), &fakeRun{}); err != nil {
		t.Fatal(err)
	}
	if r.rows.deletes != 1 || len(r.rows.sbom) != 0 || len(r.rows.failed) != 1 || r.rows.failed[0] != CodeAnalyserFailed {
		t.Fatalf("deletes %d, stored %d, failed %v", r.rows.deletes, len(r.rows.sbom), r.rows.failed)
	}

	r = newJobRig(t, "")
	r.scanner.analyse = analysisOf(testAnalyser, `{"bomFormat":"SPDX"}`)
	r.scanner.detect = func(DetectCall) (Detection, error) {
		t.Fatal("a refused analysis was detected")
		return Detection{}, nil
	}
	if err := r.svc.RunScan(t.Context(), &fakeRun{}); err != nil {
		t.Fatal(err)
	}
	if len(r.rows.sbom) != 0 || len(r.rows.failed) != 1 || r.rows.failed[0] != CodeAnalyserFailed {
		t.Fatalf("stored %d, failed %v", len(r.rows.sbom), r.rows.failed)
	}
}
