//go:build integration

package mirror

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/integration/testenv"
)

// Clients first across processes (E6b.4; R-REPO-055): a client-serving replica and a process that claims the queue mirror, the real
// engine, the real pass, the signal mirror_yield on the stack's Valkey, and the stub that counts the fetches it is serving.

// fetchResult is the answer of a client fetch started by startFetch.
type fetchResult struct {
	path   string
	status int
	bytes  int
	err    error
}

// startFetch sends a client GET with the token, without failing the test from the goroutine; the answer arrives on the channel. It
// waits as long as the stub may hold a tarball.
func (r *rig) startFetch(rep *testenv.Replica, token, path string, out chan<- fetchResult) {
	go func() {
		res := fetchResult{path: path}
		req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "http://"+rep.Addr("default")+"/api/"+r.format+"/"+testenv.DefaultProject+"/"+repoKey+"/"+path, nil)
		if err != nil {
			res.err = err
			out <- res
			return
		}
		req.Host = testenv.DefaultHost
		req.Header.Set("Authorization", "Bearer "+token)
		client := http.Client{Transport: testenv.Client.Transport, Timeout: holdBound}
		resp, err := client.Do(req)
		if err != nil {
			res.err = err
			out <- res
			return
		}
		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		res.status, res.bytes, res.err = resp.StatusCode, len(body), err
		out <- res
	}()
}

// The stub holds every tarball after the pass's first until the test lets them go, after it saw what it waits for: how fast the host is
// decides how long the test runs and nothing else.
func TestR_REPO_055_AClientFetchThatHasToWaitPreemptsThePassOfAnotherProcess(t *testing.T) {
	const (
		slots   = 8 // limits.maxConcurrentFetches: the client-serving replica's slots, and B = min(4, 8/4) = 2
		share   = 2
		pass    = 10
		clients = 9
	)
	include := []string{"@acme/*"}
	for i := range pass {
		include = append(include, fmt.Sprintf("@acme/p%03d", i))
	}
	r := newRig(t, rigOptions{
		valkey: true, include: include, mirror: settings{"concurrency": 4, "discovery": "names"},
		remote: map[string]any{
			"limits":        map[string]any{"maxArtifactBytes": nil, "maxMetadataBytes": nil, "maxConcurrentFetches": slots},
			"readTimeoutMs": 2 * holdBound.Milliseconds(), // a held tarball is no upstream that stopped answering
		},
	})
	r.publishMany("@acme", pass)
	for i := range clients {
		r.publish(fmt.Sprintf("@acme/c%03d", i), "1.0.0")
	}
	// The window of a pass starts at 1 and doubles after a success: after the first tarball the pass fetches two at a time.
	release := r.traf.hold(t, 1)
	run, web := r.runner("runner"), r.web("web")
	preempted := func(r *rig) float64 { return r.metric(run, "quader_mirror_preempted_total") }
	r.pass(run)
	testenv.WaitFor(t, "the pass to have two background fetches at the stub", passWithin, func() bool { return r.traf.inflight() >= share })

	// Two callers, since one holds six of the eight slots at most (R-REPO-040).
	callers := []string{r.reader, r.second}
	results := make(chan fetchResult, clients)
	t.Run("R-REPO-055 eight client fetches take the client-serving replica's eight slots beside the pass's two fetches", func(t *testing.T) {
		r := r.at(t)
		for i := range slots {
			r.startFetch(web, callers[i%len(callers)], tarballPath(fmt.Sprintf("@acme/c%03d", i), "1.0.0"), results)
		}
		// Nothing is let go, so a fetch that found no slot would not arrive, and it would have pre-empted the pass.
		testenv.WaitFor(t, "the eight client fetches to reach the stub", passWithin, func() bool { return r.traf.inflight() >= share+slots })
		if got := r.traf.inflight(); got != share+slots {
			t.Errorf("%d tarball fetches at the stub, want the 2 of the pass and the 8 of the clients", got)
		}
		if got := preempted(r); got != 0 {
			t.Errorf("quader_mirror_preempted_total = %v before a client fetch had to wait", got)
		}
	})

	before := r.traf.mark()
	ninth := tarballPath(fmt.Sprintf("@acme/c%03d", slots), "1.0.0")
	t.Run("R-REPO-055 a ninth waits, the process that runs the pass pre-empts both background fetches and starts none while the clients press", func(t *testing.T) {
		r := r.at(t)
		start := time.Now()
		r.startFetch(web, r.second, ninth, results)
		testenv.WaitFor(t, "the pass's process to pre-empt the background fetches", passWithin, func() bool { return preempted(r) >= share })
		testenv.WaitFor(t, "the stub to have the eight client fetches alone", passWithin, func() bool { return r.traf.inflight() <= slots })
		t.Logf("both background fetches ended %s after the ninth client fetch began", time.Since(start).Round(time.Millisecond))
		// A pass that went on would ask for its next tarball within this second; a slow host makes the look weaker, never red.
		time.Sleep(time.Until(start.Add(time.Second)))
		if hits := tarballHits(r.traf.since(before)); len(hits) != 0 || r.traf.inflight() != slots {
			t.Errorf("%d tarball fetches at the stub, %d new since the ninth began: want the 8 of the clients and none new", r.traf.inflight(), len(hits))
		}
		if got := preempted(r); got != share {
			t.Errorf("quader_mirror_preempted_total = %v, want 2", got)
		}
		if got := r.metric(run, "quader_mirror_items_total", "result", "preempted"); got != share {
			t.Errorf("quader_mirror_items_total{result=preempted} = %v, want 2", got)
		}
	})

	t.Run("R-REPO-055 every client fetch succeeds once the stub answers, the ninth included", func(t *testing.T) {
		r := r.at(t)
		release()
		for range clients {
			select {
			case res := <-results:
				if res.err != nil || res.status != http.StatusOK || res.bytes == 0 {
					t.Errorf("client fetch of %s: %d, %d bytes, %v", res.path, res.status, res.bytes, res.err)
				}
			case <-time.After(holdBound):
				t.Fatal("a client fetch did not return")
			}
		}
		if got := r.traf.peak(); got != share+slots {
			t.Errorf("the stub served %d fetches at once, want the 8 slots and the share B", got)
		}
	})
}
