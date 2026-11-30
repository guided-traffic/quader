//go:build e2e

package e2e

// The endpoint-removal time of the edge under load (R-HA-059 rule 4, Q-HA-110). A replica fails readiness at SIGTERM and
// keeps serving for health.shutdown_drain_delay; the delay must exceed the time the edge needs to stop sending requests
// to it. The harness measures that time for every evicted api and packages pod from the pod's own log: the line
// "shutting down" is the readiness flip (Shutdown sets the drain state right after it), the "request completed" lines of
// the client listeners are the requests the edge sent, each stamped at its completion with the duration, so the time it
// arrived is the stamp minus the duration. Both come from the same pod and the same clock, so nothing has to be aligned
// between the pod, the node and the edge, and the measurement needs no access log of the edge (which names the backend
// server by an index, not by the pod).
//
// The sample of a pod is the rule of test/e2e/drainsample: the last request after the flip, or, for a steady flow that stopped
// before the flip (the edge followed the pod's deletion ahead of the kubelet's SIGTERM), the distance of the last request
// before it, negative (Q-HA-113). A pod without a sample is no failure; only a run that measured nothing at all is one,
// because then the rule was not tested.

import (
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/e2e/drainsample"
)

// drainSilence is the quiet time the edge must leave before the listener closes: the last request after the flip has to
// arrive at least this long before the delay ends. A delay that is too short shows up as requests until its very end (the
// listener accepts until then), so "the last request is before the delay" alone could not fail.
const drainSilence = drainsample.Silence

// podLogStream is `kubectl logs -f` of one pod into a file, so that the log outlives the pod.
type podLogStream struct {
	Pod  string
	File string
	cmd  *exec.Cmd
	f    *os.File
	done chan struct{}
	once sync.Once
}

// streamPodLogs starts a stream per pod. The pods' last ten minutes are read first, so the stream holds the load before
// the eviction as well; a stream ends by itself when its container does.
func streamPodLogs(t testing.TB, prefix string, pods []pod) []*podLogStream {
	var out []*podLogStream
	for _, p := range pods {
		file := filepath.Join(cfg.out, prefix+p.Name+".log")
		f, err := os.Create(file)
		if err != nil {
			t.Fatal(err)
		}
		s := &podLogStream{Pod: p.Name, File: file, f: f, done: make(chan struct{})}
		s.cmd = exec.Command("kubectl", "--context", cfg.kubeContext, "-n", cfg.namespace, "logs", "-f", "--since=10m", p.Name)
		s.cmd.Stdout, s.cmd.Stderr = f, f
		if err := s.cmd.Start(); err != nil {
			t.Fatal(err)
		}
		go func() { _ = s.cmd.Wait(); close(s.done) }()
		t.Cleanup(func() { s.finish(0) })
		out = append(out, s)
	}
	return out
}

// finish waits up to wait for the stream to end by itself, then stops it and closes the file.
func (s *podLogStream) finish(wait time.Duration) {
	s.once.Do(func() {
		select {
		case <-s.done:
		case <-time.After(wait):
			_ = s.cmd.Process.Kill()
			<-s.done
		}
		_ = s.f.Close()
	})
}

// readDrainSample applies the sample rule of drainsample to one pod's log file.
func readDrainSample(file string) (drainsample.Sample, bool, string, error) {
	f, err := os.Open(file)
	if err != nil {
		return drainsample.Sample{}, false, "", err
	}
	defer f.Close()
	return drainsample.Read(f)
}

// checkEndpointRemoval ends the streams, measures every pod that served requests, writes the samples to
// <name>-endpoint-removal.json and the test log, and fails when a configured delay does not exceed the longest measured
// time by drainSilence. It returns the longest time measured and the delay it was measured against (0 and 0 without a sample).
func checkEndpointRemoval(t testing.TB, name string, streams []*podLogStream) (time.Duration, time.Duration) {
	t.Helper()
	var samples []drainsample.Sample
	var skipped, why []string
	for _, s := range streams {
		s.finish(30 * time.Second)
		smp, ok, reason, err := readDrainSample(s.File)
		if err != nil {
			t.Errorf("reading the log of %s: %v", s.Pod, err)
			continue
		}
		if !ok {
			skipped = append(skipped, s.Pod)
			why = append(why, s.Pod+": "+reason)
			continue
		}
		samples = append(samples, smp)
	}
	sort.Slice(samples, func(i, j int) bool { return samples[i].Pod < samples[j].Pod })
	var longest, delay time.Duration
	var worst string
	failed := false
	for i, s := range samples {
		last, d := time.Duration(s.LastAfterFlipMS)*time.Millisecond, time.Duration(s.DelayMS)*time.Millisecond
		if s.StoppedBeforeFlip {
			t.Logf("endpoint removal of %s (%s): %s, no request after the readiness flip, a steady flow until the last request %s before it (requests per %s before that one: %v), drain delay %s",
				s.Pod, s.Role, last, -last, drainsample.Window, s.BeforeFlipWindows, d)
		} else {
			t.Logf("endpoint removal of %s (%s): the last of %d requests after the readiness flip arrived %s after it, drain delay %s", s.Pod, s.Role, s.Requests, last, d)
		}
		if i == 0 || last > longest {
			longest, delay, worst = last, d, s.Pod
		}
		if last+drainSilence > d {
			failed = true
		}
	}
	if len(skipped) > 0 {
		t.Logf("nothing to measure: %s", strings.Join(why, "; "))
	}
	noteResult(t, name+"-endpoint-removal", map[string]any{
		"samples": samples, "skipped": skipped, "skipped_why": why, "longest_ms": longest.Milliseconds(), "longest_pod": worst,
		"required_silence_ms": drainSilence.Milliseconds(),
	})
	if len(samples) == 0 {
		t.Errorf("R-HA-059 rule 4: no drained pod showed requests after its readiness flip or a steady flow that stopped before it in %d logs, so the endpoint-removal time was not measured", len(streams))
		return 0, 0
	}
	if failed {
		t.Errorf("R-HA-059 rule 4: health.shutdown_drain_delay (%s) does not exceed the edge's endpoint-removal time (%s, pod %s) by the required %s of silence", delay, longest, worst, drainSilence)
	}
	return longest, delay
}
