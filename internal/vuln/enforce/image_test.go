package enforce

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/vuln"
	"github.com/guided-traffic/quader/internal/vuln/advisory"
	"github.com/guided-traffic/quader/internal/vuln/store"
)

type imageReader struct{ v store.ImageVerdict }

func (r imageReader) Verdict(context.Context, int64, string, [32]byte, string, bool) (store.ImageVerdict, error) {
	return r.v, nil
}

// R-VULN-015, R-VULN-016: an image held by onMissingData block is told the state of its scan and what to do next, never that advisory
// data is missing; the audit event names the same cause. A refusal the scan ends is marked so, unrendered; one an administrator ends is not.
func TestR_VULN_016_AnImagesMissingDataRefusalNamesTheStateOfItsScan(t *testing.T) {
	limits, release := vuln.JudgedLimitsPrefix+"max_layers=128", vuln.JudgedReleasePrefix+"0.90.0"
	for _, tc := range []struct {
		name     string
		database bool
		v        store.ImageVerdict
		cause    vuln.MissingCause
		text     string
	}{
		{
			"no row yet", true,
			store.ImageVerdict{Image: true},
			vuln.MissingImageNotScanned,
			"the image has not been scanned for vulnerabilities yet, and the repository refuses unscanned images; try again in a minute",
		},
		{"pending", true, store.ImageVerdict{Image: true, ScanState: store.ImageScanPending}, vuln.MissingImageNotScanned, "try again in a minute"},
		{
			"failed, tried again", true,
			store.ImageVerdict{Image: true, ScanState: store.ImageScanFailed, ErrorCode: "timeout", Attempts: 4, RetryIn: 8 * time.Minute},
			vuln.MissingImageScanRetried,
			"the vulnerability scan of the image did not finish (timeout) and is tried again, and the repository refuses unscanned images; try again in a few minutes, and ask",
		},
		{
			"failed, the next quick attempt hours away", true,
			store.ImageVerdict{Image: true, ScanState: store.ImageScanFailed, ErrorCode: "timeout", Attempts: 9, RetryIn: 4 * time.Hour},
			vuln.MissingImageScanRetried,
			"(timeout) and is tried again, and the repository refuses unscanned images; try again later, and ask an administrator if it stays refused",
		},
		{
			"failed, tried again once a day", true,
			store.ImageVerdict{Image: true, ScanState: store.ImageScanFailed, ErrorCode: "timeout", Attempts: 10, RetryIn: 5 * time.Minute},
			vuln.MissingImageScanRetried,
			"(timeout) and is tried again, and the repository refuses unscanned images; try again later, and ask an administrator if it stays refused",
		},
		{
			"failed, tried again with the next database", true,
			store.ImageVerdict{Image: true, ScanState: store.ImageScanFailed, ErrorCode: "distribution_unsupported", Judged: vuln.JudgedDatabasePrefix + "sha256:1", Attempts: 1},
			vuln.MissingImageScanRetried, "try again later, and ask an administrator",
		},
		{
			"failed at a bound", true,
			store.ImageVerdict{Image: true, ScanState: store.ImageScanFailed, ErrorCode: "image_too_large", Judged: limits},
			vuln.MissingImageOverLimits, "it exceeds the scanning's limits (image_too_large), and the repository refuses unscanned images; ask an administrator",
		},
		{
			"failed reading", true,
			store.ImageVerdict{Image: true, ScanState: store.ImageScanFailed, ErrorCode: "layer_format", Judged: release},
			vuln.MissingImageUnreadable, "its content could not be read (layer_format), and the repository refuses unscanned images; ask an administrator",
		},
		{
			"worked off while the images were not scanned", true,
			store.ImageVerdict{Image: true, ScanState: store.ImageScanScanned},
			vuln.MissingImageNotScanned, "has not been scanned for vulnerabilities yet",
		},
		{
			"no database", false,
			store.ImageVerdict{Image: true, ScanState: store.ImageScanPending},
			vuln.MissingImageDatabase,
			"no vulnerability database for images has been imported yet",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t, states{advisory.EcosystemOCI: {Complete: tc.database}}, vuln.EnforceBlocks)
			tc.v.Held = true
			f.e.o.Images, f.e.o.ImageScanAttempts = imageReader{tc.v}, 10
			err := f.e.gateImage(context.Background(), imagePolicy(true), imagePull())
			e, ok := errs.As(err)
			if !ok || e.Code != errs.CodeVulnerabilityDataMissing {
				t.Fatalf("gate = %v", err)
			}
			if waits := !tc.cause.Terminal(); errs.AwaitsScan(err) != waits || errs.AwaitsScan(errs.E(errs.Forbidden, "x", "", errs.WithCause(err))) != waits {
				t.Errorf("the refusal's mark that its scan ends it is %v, want %v, also through a wrapper", errs.AwaitsScan(err), waits)
			}
			if !strings.Contains(e.Detail, tc.text) || strings.Contains(e.Detail, "advisory data") {
				t.Errorf("text = %q\nwant it to contain %q", e.Detail, tc.text)
			}
			if !strings.HasPrefix(e.Detail, "Quader blocked team/app@sha256:") || !strings.HasSuffix(e.Detail, "Details: https://quader.example.com/ui/vulnerabilities") {
				t.Errorf("text = %q", e.Detail)
			}
			var det map[string]any
			if len(f.rec.evs) != 1 || json.Unmarshal(f.rec.evs[0].Details, &det) != nil {
				t.Fatalf("events %+v", f.rec.evs)
			}
			if det["reason"] != "missing_data" || det["missingData"] != string(tc.cause) {
				t.Errorf("details %v, want missingData %s", det, tc.cause)
			}
			if got, _ := det["scanError"].(string); got != tc.v.ErrorCode {
				t.Errorf("scanError = %q, want %q", got, tc.v.ErrorCode)
			}
		})
	}
}

// TestR_VULN_015_ABlockIsRecordedOfAManifestTheRepositoryHolds: a refusal that awaits the scan of a manifest the repository does not
// hold leaves its count and its event to the caller that lets it stand, which then writes one of each; every other block, one no scan ends and
// one only reported too, is counted and recorded at once. The event says whether the manifest is stored. Unit, milliseconds, no data.
func TestR_VULN_015_ABlockIsRecordedOfAManifestTheRepositoryHolds(t *testing.T) {
	failed := store.ImageVerdict{Image: true, ScanState: store.ImageScanFailed, ErrorCode: "layer_format", Judged: vuln.JudgedReleasePrefix + "0.90.0"}
	for _, tc := range []struct {
		name           string
		mode           vuln.Enforcement
		v              store.ImageVerdict
		held           bool
		refused, waits bool
		recorded       int // by the gate itself
	}{
		{"held", vuln.EnforceBlocks, store.ImageVerdict{Image: true}, true, true, true, 1},
		{"not held", vuln.EnforceBlocks, store.ImageVerdict{Image: true}, false, true, true, 0},
		{"held, in report mode", vuln.EnforceReport, store.ImageVerdict{Image: true}, true, false, false, 1},
		{"not held, in report mode", vuln.EnforceReport, store.ImageVerdict{Image: true}, false, false, false, 1},
		{"not held, its scan failed for good", vuln.EnforceBlocks, failed, false, true, false, 1},
		{"not held, with a finding", vuln.EnforceBlocks, store.ImageVerdict{Image: true, Row: malRow()}, false, true, false, 1},
	} {
		f := newFixture(t, states{advisory.EcosystemOCI: {Complete: true}}, tc.mode)
		tc.v.Held = tc.held
		f.e.o.Images = imageReader{tc.v}
		p := imagePolicy(true)
		p.Enforcement = tc.mode
		err := f.e.gateImage(context.Background(), p, imagePull())
		if (err != nil) != tc.refused || errs.AwaitsScan(err) != tc.waits {
			t.Errorf("%s: gate = %v, awaits its scan %v; want refused %v, %v", tc.name, err, errs.AwaitsScan(err), tc.refused, tc.waits)
		}
		mode, reason := "enforce", "missing_data"
		if tc.mode == vuln.EnforceReport {
			mode = "report"
		}
		if tc.v.Row.FindingID != "" {
			reason = "malicious"
		}
		if got := counter(t, f.m.DownloadsBlocked.WithLabelValues("oci", reason, mode)); len(f.rec.evs) != tc.recorded || got != float64(tc.recorded) {
			t.Errorf("%s: %d events and a count of %v, want %d of each", tc.name, len(f.rec.evs), got, tc.recorded)
		}
		record := errs.Unrecorded(err)
		if (record != nil) != (tc.recorded == 0) {
			t.Errorf("%s: left to the caller to record: %v", tc.name, record != nil)
		}
		if record != nil {
			record()
			if got := counter(t, f.m.DownloadsBlocked.WithLabelValues("oci", reason, mode)); len(f.rec.evs) != 1 || got != 1 {
				t.Errorf("%s: %d events and a count of %v once it stands, want one of each", tc.name, len(f.rec.evs), got)
			}
		}
		for _, ev := range f.rec.evs {
			var det map[string]any
			if err := json.Unmarshal(ev.Details, &det); err != nil || det["stored"] != tc.held {
				t.Errorf("%s: details %v, %v, want stored %v", tc.name, det, err, tc.held)
			}
		}
	}
}

// R-VULN-015: what the missing-data rule does not hold passes the image gate: a manifest whose detection has finished, one that is no
// image to scan, and an image of a repository that is not covered.
func TestR_VULN_015_TheImageGatePassesWhatTheMissingDataRuleDoesNotHold(t *testing.T) {
	for _, tc := range []struct {
		name    string
		covered bool
		v       store.ImageVerdict
	}{
		{"detected", true, store.ImageVerdict{Image: true, ScanState: store.ImageScanPending, Detected: true}},
		{"no image to scan", true, store.ImageVerdict{}},
		{"not covered", false, store.ImageVerdict{Image: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t, states{advisory.EcosystemOCI: {Complete: true}}, vuln.EnforceBlocks)
			f.e.o.Images = imageReader{tc.v}
			if err := f.e.gateImage(context.Background(), imagePolicy(tc.covered), imagePull()); err != nil {
				t.Errorf("gate = %v", err)
			}
		})
	}
}

// R-VULN-016: a package held by onMissingData block is told that its ecosystem's advisory data is not there yet, by the ecosystem's name.
func TestR_VULN_016_APackagesMissingDataRefusalNamesTheAdvisoryDataOfItsEcosystem(t *testing.T) {
	f := newFixture(t, states{}, vuln.EnforceBlocks)
	p := scanned
	p.OnMissingData = vuln.MissingBlock
	m := Miss{Repo: repository.Repository{Name: qr("npm-remote"), Format: "npm"}, Package: "left-pad", Version: "1.3.0"}
	_, err := f.e.gate(context.Background(), p, m)
	e, ok := errs.As(err)
	if !ok || e.Code != errs.CodeVulnerabilityDataMissing || errs.AwaitsScan(err) {
		t.Fatalf("gate = %v, marked as ended by a scan: %v", err, errs.AwaitsScan(err))
	}
	want := "Quader blocked left-pad@1.3.0 in it/npm-remote: no advisory data for npm has been imported yet, and the repository refuses what it " +
		"cannot check; try again later, and ask an administrator if it stays refused. Details: https://quader.example.com/ui/vulnerabilities"
	if e.Detail != want {
		t.Errorf("text = %q\nwant   %q", e.Detail, want)
	}
	var det map[string]any
	if len(f.rec.evs) != 1 || json.Unmarshal(f.rec.evs[0].Details, &det) != nil || det["missingData"] != "advisory_data" {
		t.Errorf("events %+v", f.rec.evs)
	}
	if _, has := det["scanError"]; has {
		t.Errorf("a package's event names a scan error: %v", det)
	}
}

func imagePolicy(covered bool) vuln.Policy {
	return vuln.Policy{
		Ecosystem: advisory.EcosystemOCI, Enabled: true, Covered: covered, Enforcement: vuln.EnforceBlocks, BlockMalicious: true,
		OnMissingData: vuln.MissingBlock,
	}
}

func imagePull() ImagePull {
	return ImagePull{
		Repo: repository.Repository{ID: "3", Name: qr("oci-local"), Format: "oci"}, Addressed: "team/oci-local", Name: "team/app",
		Digest: [32]byte{1}, Path: "team/app/manifests/sha256:01", Source: audit.Source{ClientAddr: "10.0.0.1"},
	}
}
