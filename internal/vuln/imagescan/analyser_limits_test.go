package imagescan

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

// helperMarker makes the test binary act as an analyser that writes: `<marker> <files> <bytes each> <seconds to wait after>`.
const helperMarker = "--quader-writing-analyser"

// TestHelperWritingAnalyser is the analyser of the tests below when the test binary is started with helperMarker; otherwise it does
// nothing.
func TestHelperWritingAnalyser(t *testing.T) {
	args := os.Args
	for i, a := range args {
		if a != helperMarker || len(args) < i+4 {
			continue
		}
		files, _ := strconv.Atoi(args[i+1])
		size, _ := strconv.Atoi(args[i+2])
		wait, _ := strconv.Atoi(args[i+3])
		for n := range files {
			if err := os.WriteFile(filepath.Join(os.Getenv("TMPDIR"), "f"+strconv.Itoa(n)), make([]byte, size), 0o600); err != nil {
				os.Exit(3)
			}
		}
		time.Sleep(time.Duration(wait) * time.Second)
		os.Exit(0)
	}
}

func writing(t *testing.T, lim Limits, files, size, wait int) error {
	t.Helper()
	tr := &Trivy{Binary: os.Args[0]}
	_, err := tr.run(context.Background(), t.TempDir(), lim, []string{
		"-test.run=^TestHelperWritingAnalyser$", "--", helperMarker, strconv.Itoa(files), strconv.Itoa(size), strconv.Itoa(wait),
	})
	return err
}

// R-VULN-036: what the analyser writes is held to the spool margin the scanner holds for it, measured in its working directory and
// enforced by killing the run; within the margin the run finishes. Data: 64 KiB to 256 KiB in a temporary directory.
func TestR_VULN_036_TheAnalysersWritesAreHeldToTheMargin(t *testing.T) {
	old := writeWatch
	writeWatch = 20 * time.Millisecond
	t.Cleanup(func() { writeWatch = old })
	lim := Limits{Timeout: time.Minute, WriteBytes: 128 << 10}
	if err := writing(t, lim, 1, 64<<10, 0); err != nil {
		t.Fatalf("a run within the margin: %v", err)
	}
	started := time.Now()
	err := writing(t, lim, 4, 64<<10, 30)
	var se *ScanError
	if !errors.As(err, &se) || se.Code != CodeAnalyserFailed || !strings.Contains(se.Detail, "wrote more than") {
		t.Fatalf("a run past the margin: %v, want analyser_failed for its writes", err)
	}
	if d := time.Since(started); d > 10*time.Second {
		t.Fatalf("the run past the margin was ended after %s", d)
	}
}

// R-VULN-036: on Linux no single file of the analyser passes Limits.FileBytes (RLIMIT_FSIZE); a file within it is written.
func TestR_VULN_036_AFileOfTheAnalyserCannotPassFileBytes(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("RLIMIT_FSIZE of another process is set on Linux only")
	}
	lim := Limits{Timeout: time.Minute, FileBytes: 128 << 10}
	if err := writing(t, lim, 1, 64<<10, 0); err != nil {
		t.Fatalf("a file within the bound: %v", err)
	}
	var se *ScanError
	if err := writing(t, lim, 1, 256<<10, 0); !errors.As(err, &se) || se.Code != CodeAnalyserFailed {
		t.Fatalf("a file past the bound: %v, want analyser_failed", err)
	}
}

// R-VULN-043, Q-VULN-64180: the settings of Trivy's analysis stand under their revision, which its version carries, so that a change of them
// has the stored images analysed again. Unit tier, microseconds, no data.
func TestR_VULN_043_AnotherAnalysisOfTrivyHasAnotherRevision(t *testing.T) {
	const fingerprint = "901c2db23707e474af6be679f4221cc76a0168231e639cc0db770266a165fc50"
	args := strings.Join(analyseArgs("/layout", "/sbom.json", "/scratch", time.Minute), "\n")
	sum := sha256.Sum256([]byte(strconv.Itoa(trivyAnalysisRevision) + "\n" + args))
	if got := hex.EncodeToString(sum[:]); got != fingerprint {
		t.Errorf("the arguments of the analysis changed (fingerprint %s, trivyAnalysisRevision %d):\n%s\nRaise trivyAnalysisRevision by one if an "+
			"image could now yield another package list, else keep it; then set the fingerprint of this test to the new one", got, trivyAnalysisRevision, args)
	}
	bin := filepath.Join(t.TempDir(), "trivy")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\necho '{\"Version\": \"0.77.0\"}'\n"), 0o700); err != nil { //nolint:gosec // an executable of the test
		t.Fatal(err)
	}
	tr, err := NewTrivy(t.Context(), bin)
	if err != nil {
		t.Fatal(err)
	}
	if want := "0.77.0+settings." + strconv.Itoa(trivyAnalysisRevision); tr.Version() != want || !ValidAnalyserVersion(tr.Version()) {
		t.Errorf("the version is %q, want %s, an analyser version", tr.Version(), want)
	}
}
