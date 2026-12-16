//go:build e2e

package e2e

// The per-second latency table of a drain under load (Q-HA-573): what k6 measured of each packages replica beside what the replica
// measured itself, second by second, in <name>-latency.csv of the artifacts. A replica's own times are in its log ("request completed",
// duration_ms); the evidence recorder keeps only the first 32 MiB of a pod's log (about 2 minutes of a packages replica under the full
// load, which logs about 20 MB a minute), so the drain reads them itself: the evicted pods' from the streams of their logs, the others'
// with `kubectl logs` before the release is settled again. Nothing here is a condition; the table is what a red latency condition is read with.

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/e2e/drainlatency"
)

// latencyWindows are the windows of R-HA-059's latency condition (drainp99): the warm-up, the drain window and the post-drain window.
type latencyWindows struct{ warmFrom, firstEviction, windowTo, postTo time.Time }

// writeLatencyTable writes <name>-latency.csv for the k6 requests of the load and every replica they reached, and logs the p99 of each
// window in both views. streams are the logs of the evicted pods; a replica without a stream is read with `kubectl logs`.
func writeLatencyTable(t *testing.T, name string, lines []npmK6Line, streams []*podLogStream, w latencyWindows) {
	t.Helper()
	k6 := make([]drainlatency.Sample, 0, len(lines))
	replicas := map[string]bool{}
	for _, l := range lines {
		k6 = append(k6, drainlatency.Sample{At: l.At, Replica: l.Replica, Took: time.Duration(l.MS) * time.Millisecond})
		// k6 writes "-" for an answer without the replica's header and "<code>:<error>" for a request that got none (k6/npm.js)
		if l.Replica != "" && l.Replica != "-" && !strings.Contains(l.Replica, ":") {
			replicas[l.Replica] = true
		}
	}
	var pod []drainlatency.Sample
	var missing []string
	for _, s := range streams {
		if !replicas[s.Pod] {
			continue
		}
		s.finish(30 * time.Second)
		got, err := readPodFile(s.File)
		if err != nil {
			missing = append(missing, fmt.Sprintf("%s: %v", s.Pod, err))
		}
		pod = append(pod, got...)
		delete(replicas, s.Pod)
	}
	since := w.warmFrom.Add(-10 * time.Second).UTC().Format(time.RFC3339)
	for r := range replicas {
		got, err := readPodLogs(r, since)
		if err != nil {
			missing = append(missing, fmt.Sprintf("%s: %v", r, err))
		}
		pod = append(pod, got...)
	}
	file := filepath.Join(cfg.out, name+"-latency.csv")
	f, err := os.Create(file)
	if err != nil {
		t.Errorf("the latency table: %v", err)
		return
	}
	defer f.Close()
	if err := drainlatency.WriteCSV(f, drainlatency.Table(k6, pod, w.warmFrom, w.postTo)); err != nil {
		t.Errorf("the latency table: %v", err)
	}
	p99 := func(s []drainlatency.Sample, from, to time.Time) string {
		d, n := drainlatency.P99(s, from, to)
		return fmt.Sprintf("%s over %d", d, n)
	}
	t.Logf("latency per second in %s: k6's p99 warm-up %s, drain window %s, after it %s; the replicas' own p99 warm-up %s, drain window %s, after it %s; replicas not read: %v",
		filepath.Base(file),
		p99(k6, w.warmFrom, w.firstEviction), p99(k6, w.firstEviction, w.windowTo), p99(k6, w.windowTo, w.postTo),
		p99(pod, w.warmFrom, w.firstEviction), p99(pod, w.firstEviction, w.windowTo), p99(pod, w.windowTo, w.postTo), missing)
}

func readPodFile(file string) ([]drainlatency.Sample, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return drainlatency.ReadPod(f)
}

// readPodLogs reads the log of a running pod since a time, as a stream: a packages replica logs about 20 MB a minute under the full
// load. A log the kubelet rotated (containerLogMaxSize, deploy/dev/kind.yaml) is read from the rotation on.
func readPodLogs(pod, since string) ([]drainlatency.Sample, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "kubectl", "--context", cfg.kubeContext, "-n", cfg.namespace, "logs", "--since-time="+since, pod)
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	samples, rerr := drainlatency.ReadPod(out)
	_, _ = io.Copy(io.Discard, out)
	if werr := cmd.Wait(); werr != nil {
		return samples, werr
	}
	return samples, rerr
}
