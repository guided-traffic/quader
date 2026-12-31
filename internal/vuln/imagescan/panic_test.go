package imagescan

import (
	"context"
	"log/slog"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/vuln/store"
)

// R-ARCH-028, R-VULN-034: a panic in one manifest's scan is that manifest's failed scan, with an attempt and the back-off of any other
// failure that may pass; the other manifests of the batch are scanned. A record that panics as well ends the run with an error, not the
// process. Unit tier, under 0.01 s, no data.
func TestR_ARCH_028_APanicInAScanIsThatManifestsFailure(t *testing.T) {
	three := func(t *testing.T) *rig {
		r := newJobRig(t, testAnalyser)
		first := r.rows.due[0]
		for i, name := range []string{"second", "third"} {
			d := store.ImageDue{RepoID: 1, Name: name, Repo: qname.Repo{Project: "web", Key: "docker-local"}, Attempts: i}
			d.Digest[0] = byte(i + 1)
			r.rows.sbom[d.Digest] = r.rows.sbom[first.Digest]
			r.rows.due = append(r.rows.due, d)
		}
		r.scanner.detect = func(c DetectCall) (Detection, error) {
			if c.Name == "second" {
				panic("a defect of the detection")
			}
			return Detection{}, nil
		}
		apply := r.svc.apply
		r.svc.apply = func(ctx context.Context, tx meta.Tx, ref ImageRef, det Detection, a store.StoredAnalysis, digest string, scoped bool) error {
			r.rows.mu.Lock()
			defer r.rows.mu.Unlock()
			return apply(ctx, tx, ref, det, a, digest, scoped)
		}
		return r
	}
	t.Run("the manifest fails, the others are scanned", func(t *testing.T) {
		r := three(t)
		if err := r.svc.RunScan(t.Context(), &fakeRun{}); err != nil {
			t.Fatal(err)
		}
		if len(r.rows.failures) != 1 || r.rows.failures[0].Code != "scan_error" || r.rows.failures[0].Backoff != retryBackoff || len(r.applied) != 2 {
			t.Fatalf("failures %+v, %d applied; want one scan_error due after %s and two scans", r.rows.failures, len(r.applied), retryBackoff)
		}
	})
	t.Run("a record that panics as well is the run's error", func(t *testing.T) {
		r := three(t)
		r.svc.o.Images = panickingRecord{r.rows}
		if err := r.svc.RunScan(t.Context(), &fakeRun{}); err == nil || !strings.Contains(err.Error(), "panic in ") {
			t.Fatalf("err = %v, want the contained panic of the record", err)
		}
	})
}

// panickingRecord panics where a failed scan is recorded.
type panickingRecord struct{ *fakeRows }

func (panickingRecord) Failed(context.Context, int64, string, [32]byte, store.ImageFailure) error {
	panic("a defect of the record")
}

// R-ARCH-028, R-VULN-036: a watch of an analyser's writes that panics stops the analyser, for nothing measures them any more. Unit tier,
// under 0.1 s.
func TestR_ARCH_028_AWatchOfTheWritesThatPanicsStopsTheAnalyser(t *testing.T) {
	old := writeWatch
	writeWatch = -1 // no ticker takes it: time.NewTicker panics
	t.Cleanup(func() { writeWatch = old })
	started := time.Now()
	err := writing(t, Limits{Timeout: time.Minute, WriteBytes: 128 << 10}, 0, 0, 30)
	if !isCode(err, CodeAnalyserFailed) || time.Since(started) > 10*time.Second {
		t.Fatalf("%v after %s, want analyser_failed at once", err, time.Since(started))
	}
}

// R-ARCH-028, R-VULN-036: the reader of a detector's lines that panics reads as the detector's end and stops the detector. The process is
// a sleep. Unit tier, under 0.1 s.
func TestR_ARCH_028_ADetectorWhoseReaderPanicsIsStopped(t *testing.T) {
	cmd := exec.Command("sleep", "30")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	p := &detectorProc{cmd: cmd, work: t.TempDir(), stdin: stdin, lines: make(chan []byte, 1), done: make(chan struct{})}
	p.watch(slog.New(slog.DiscardHandler), panickingReader{})
	if _, err := p.next(t.Context(), 10*time.Second); !isCode(err, CodeAnalyserFailed) {
		t.Fatalf("%v, want the detector ended", err)
	}
	select {
	case <-p.done:
	case <-time.After(10 * time.Second):
		t.Fatal("the detector runs on")
	}
}

type panickingReader struct{}

func (panickingReader) Read([]byte) (int, error) { panic("a defect of the reader") }
