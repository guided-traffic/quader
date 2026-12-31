package imagescan

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/vuln"
	"github.com/guided-traffic/quader/internal/vuln/store"
)

// R-VULN-034, Q-VULN-270: a terminal failure waits for no time. A code of reading (layer_format) names the release, a code of a bound
// (image_too_large) names the bounds, neither has a back-off; a failure that may pass (timeout) keeps its doubling back-off and names no
// judge. The run asks for the rows of the current judges. Unit, milliseconds.
func TestR_VULN_034_ATerminalFailureNamesWhatJudgedItAndWaitsForNoTime(t *testing.T) {
	judges := Judges{Limits: LimitsJudge(ContentLimits{MaxLayers: 256, MaxImageBytes: 3 << 30, MaxUncompressedBytes: 32 << 30, MaxEntries: 5_000_000}), Release: "0.123.0"}
	for _, tc := range []struct {
		err    *ScanError
		judged string
		wait   time.Duration
	}{
		{&ScanError{Code: CodeLayerFormat, Detail: "a layer is not a tar stream", Terminal: true}, "release:0.123.0", 0},
		{&ScanError{Code: CodeImageTooLarge, Detail: "too large", Terminal: true}, "limits:max_layers=256,max_image_size=3221225472,max_uncompressed_size=34359738368,max_entries=5000000", 0},
		{&ScanError{Code: CodeTimeout, Detail: "the analyser did not finish"}, "", 2 * retryBackoff},
	} {
		t.Run(tc.err.Code, func(t *testing.T) {
			r := newJobRig(t, "")
			r.svc.o.Judges = judges
			r.rows.due[0].Attempts = 1
			r.scanner.analyse = func() (Analysis, error) { return Analysis{}, tc.err }
			if err := r.svc.RunScan(t.Context(), &fakeRun{}); err != nil {
				t.Fatal(err)
			}
			if len(r.rows.failures) != 1 {
				t.Fatalf("failures %+v", r.rows.failures)
			}
			if f := r.rows.failures[0]; f.Code != tc.err.Code || f.Judged != tc.judged || f.Backoff != tc.wait {
				t.Fatalf("recorded %+v, want judged %q and a wait of %v", f, tc.judged, tc.wait)
			}
		})
	}
	want := store.Retry{Judges: []string{judges.Limits, "release:0.123.0"}, Quick: 5}
	if got := (&Service{o: Options{Judges: judges, MaxAttempts: 5}}).retry(""); !slices.Equal(got.Judges, want.Judges) || got.Quick != want.Quick {
		t.Fatalf("retry %+v, want %+v", got, want)
	}
	// Without the bounds wired a terminal failure still names a judge: an empty one would read as a failure that may pass, with no wait.
	if got := (Judges{}).judgedUnder(CodeTooManyEntries, ""); got != LimitsJudge(ContentLimits{}) {
		t.Fatalf("judged %q without bounds", got)
	}
}

// R-VULN-034: a failure that may pass doubles its wait for the quick attempts, and from the last of them on it waits a day, however many
// attempts were spent. Unit, milliseconds.
func TestR_VULN_034_AScanThatSpentItsQuickAttemptsIsTriedOnceADay(t *testing.T) {
	for spent, wait := range map[int]time.Duration{0: time.Minute, 3: 8 * time.Minute, 4: 24 * time.Hour, 40: 24 * time.Hour} {
		r := newJobRig(t, "")
		r.rows.due[0].Attempts = spent
		r.scanner.analyse = func() (Analysis, error) {
			return Analysis{}, &ScanError{Code: CodeScannerLost, Detail: "the connection broke"}
		}
		if err := r.svc.RunScan(t.Context(), &fakeRun{}); err != nil {
			t.Fatal(err)
		}
		if len(r.rows.failures) != 1 || r.rows.failures[0].Backoff != wait || r.rows.failures[0].Judged != "" {
			t.Errorf("after %d attempts recorded %+v, want a wait of %v", spent, r.rows.failures, wait)
		}
	}
}

// R-VULN-015, R-VULN-034: the gate of a pull reads the class of a terminal failure from what it was judged under, so every code a judge is
// written for reads back as its class: a code of a bound as over the limits, a code of reading as unreadable, a failure that may pass as
// tried again. Unit, microseconds.
func TestR_VULN_015_TheGateReadsTheClassOfAFailureFromItsJudge(t *testing.T) {
	judges := Judges{Limits: LimitsJudge(ContentLimits{MaxLayers: 256}), Release: "0.123.0"}
	for code, want := range map[string]vuln.MissingCause{
		CodeImageTooLarge: vuln.MissingImageOverLimits, CodeTooManyLayers: vuln.MissingImageOverLimits,
		CodeDecompressedSize: vuln.MissingImageOverLimits, CodeTooManyEntries: vuln.MissingImageOverLimits,
		CodeLayerFormat: vuln.MissingImageUnreadable, CodePathTraversal: vuln.MissingImageUnreadable, CodeDigestMismatch: vuln.MissingImageUnreadable,
		CodeManifestInvalid: vuln.MissingImageUnreadable, CodeReportTooLarge: vuln.MissingImageUnreadable,
	} {
		if got := vuln.ImageMissingCause(true, true, judges.judgedUnder(code, "")); got != want || !got.Terminal() {
			t.Errorf("%s: %s, want %s", code, got, want)
		}
	}
	if got := vuln.ImageMissingCause(true, true, ""); got != vuln.MissingImageScanRetried || got.Terminal() {
		t.Errorf("a failure that may pass: %s", got)
	}
}

// R-VULN-057, Q-VULN-352: a detection that ends in distribution_unsupported is terminal under the database it ran with, not under the
// release: it waits for no time, the run that still holds that database does not take it again, and the run of the next database does.
// The gate reads it as a scan that is tried again, never as one that needs an operator. Unit, milliseconds.
func TestR_VULN_057_ADistributionTheDatabaseDoesNotKnowIsTriedWithTheNextDatabase(t *testing.T) {
	r := newJobRig(t, testAnalyser)
	r.svc.o.Judges = Judges{Release: "0.123.0"}
	r.scanner.detect = func(DetectCall) (Detection, error) {
		return Detection{}, &ScanError{Code: CodeDistributionUnsupported, Detail: "the database holds no record of wolfi", Terminal: true}
	}
	if err := r.svc.RunScan(t.Context(), &fakeRun{}); err != nil {
		t.Fatal(err)
	}
	if len(r.rows.failures) != 1 {
		t.Fatalf("failures %+v", r.rows.failures)
	}
	f := r.rows.failures[0]
	if f.Judged != DatabaseJudge(testDB) || f.Backoff != 0 {
		t.Fatalf("recorded %+v, want judged under %s and no wait", f, DatabaseJudge(testDB))
	}
	if !slices.Contains(r.svc.retry(testDB).Judges, f.Judged) {
		t.Errorf("the run of the same database takes the row again: %q", r.svc.retry(testDB).Judges)
	}
	if next := "sha256:" + strings.Repeat("0", 63) + "1"; slices.Contains(r.svc.retry(next).Judges, f.Judged) {
		t.Errorf("the run of the next database does not take the row: %q", r.svc.retry(next).Judges)
	}
	if got := vuln.ImageMissingCause(true, true, f.Judged); got != vuln.MissingImageScanRetried || got.Terminal() {
		t.Errorf("the gate reads %s", got)
	}
}

// R-VULN-034, R-OPS-013: the detail a failed or a put-off scan keeps is the scanner's and the analyser's text, which the image's page
// shows; it passes the log scrubber before the row is written, so no token and no address's user information reaches it. Unit,
// milliseconds.
func TestR_VULN_034_AScansFailureDetailIsScrubbed(t *testing.T) {
	const leak = `Get "https://u:s3cr3t@scan.example/v2/": Bearer eyJhbGciOiJFUzI1NiJ9.e30.sig`
	for _, se := range []*ScanError{
		{Code: CodeAnalyserFailed, Detail: leak},
		{Code: CodeScannerUnavailable, Detail: "no scanner answered: " + leak, Defer: time.Minute},
	} {
		t.Run(se.Code, func(t *testing.T) {
			r := newJobRig(t, "")
			r.scanner.analyse = func() (Analysis, error) { return Analysis{}, se }
			if err := r.svc.RunScan(t.Context(), &fakeRun{}); err != nil {
				t.Fatal(err)
			}
			details := r.rows.deferredDetails
			for _, f := range r.rows.failures {
				details = append(details, f.Detail)
			}
			if len(details) != 1 || strings.Contains(details[0], "s3cr3t") || strings.Contains(details[0], "eyJhbGci") {
				t.Fatalf("stored details %q", details)
			}
		})
	}
}
