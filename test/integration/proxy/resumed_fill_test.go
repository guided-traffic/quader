//go:build integration

package proxy

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/fills"
	"github.com/guided-traffic/quader/internal/proxy"
	"github.com/guided-traffic/quader/internal/proxy/proxytest"
)

// A staged fill that is cut is continued by the next fill of its file (storage.md R-STOR-118). The parts are 5 MiB, the smallest S3 takes;
// a body is one or two of them and 1 KiB, the least that leaves a part behind and one to fetch.

// rangedFile is a file of an upstream that is held or broken off once, and counts what each request got.
type rangedFile struct {
	body []byte
	// ignores answers a range with the whole file.
	ignores bool
	// first is what the first request gets before it is held until open is closed; with broken its connection ends there instead.
	first  int
	broken bool
	open   chan struct{}
	once   sync.Once

	mu    sync.Mutex
	asked []string // the Range of each request
	sent  []int
}

func newRangedFile(t *testing.T, size, first int) *rangedFile {
	f := &rangedFile{body: make([]byte, size), first: first, open: make(chan struct{})}
	_, _ = rand.Read(f.body)
	t.Cleanup(f.let)
	return f
}

func (f *rangedFile) let() { f.once.Do(func() { close(f.open) }) }

func (f *rangedFile) requests() (asked []string, sent []int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.asked...), append([]int(nil), f.sent...)
}

func (f *rangedFile) route() proxytest.Route {
	return proxytest.Route{Handler: func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		n := len(f.asked)
		f.asked, f.sent = append(f.asked, r.Header.Get("Range")), append(f.sent, 0)
		f.mu.Unlock()
		write := func(b []byte) {
			m, _ := w.Write(b)
			w.(http.Flusher).Flush()
			f.mu.Lock()
			f.sent[n] += m
			f.mu.Unlock()
		}
		from, status := 0, http.StatusOK
		w.Header().Set("ETag", `"v1"`)
		w.Header().Set("Content-Type", "application/octet-stream")
		if rng := r.Header.Get("Range"); rng != "" && !f.ignores && r.Header.Get("If-Range") == `"v1"` {
			_, _ = fmt.Sscanf(rng, "bytes=%d-", &from)
			status = http.StatusPartialContent
			w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", from, len(f.body)-1, len(f.body)))
		}
		w.Header().Set("Content-Length", fmt.Sprint(len(f.body)-from))
		w.WriteHeader(status)
		if n > 0 {
			write(f.body[from:])
			return
		}
		write(f.body[:f.first])
		if f.broken {
			return // the server closes the connection short of the announced length
		}
		select {
		case <-f.open:
			write(f.body[f.first:])
		case <-r.Context().Done():
		}
	}}
}

// stages is the number of stages that wait for a fill, and the bytes they hold.
func (e *env) stages() (n, received int64) {
	return e.number("SELECT count(*) FROM upload_sessions WHERE origin = 'fill' AND fill_path IS NOT NULL AND state = 'open'"),
		e.number("SELECT COALESCE(sum(received), 0) FROM upload_sessions WHERE origin = 'fill' AND state = 'open'")
}

func staging(s *config.Storage) {
	s.Uploads.PartSize = stagedPart
	s.Spool.MaxBytes = 1 << 30
}

// askedContext closes asked when its deadline is read: the shutdown reads it to share its time out right after it has told the staged
// fills to end at their part.
type askedContext struct {
	context.Context
	asked chan struct{}
	once  sync.Once
}

func (c *askedContext) Deadline() (time.Time, bool) {
	c.once.Do(func() { close(c.asked) })
	return c.Context.Deadline()
}

// TestR_STOR_118_AFillADrainCutIsContinuedByAnotherReplica: a replica that shuts down in the second part of a client's fill ends that part
// and leaves its stage; another replica fetches the third part alone, checks the SHA-256 of the whole file and stores it.
func TestR_STOR_118_AFillADrainCutIsContinuedByAnotherReplica(t *testing.T) {
	e := newEnv(t)
	up := e.upstream()
	const path = "pkg/m/-/m-1.tgz"
	f := newRangedFile(t, 2*stagedPart+1<<10, stagedPart+64<<10)
	sum := sha256.Sum256(f.body)
	up.Set("/"+path, f.route())
	rem := e.remote("resumed", up, fiftyGB)
	verified := func(rq *proxy.Request) {
		rq.Expected, rq.AlwaysVerify = proxy.Digests{SHA256: sum[:]}, true
	}
	tra := &recordingTracker{Tracker: fills.NewTracker(fills.TrackerOptions{Replica: "a"})}
	trb := &recordingTracker{Tracker: fills.NewTracker(fills.TrackerOptions{Replica: "b"})}
	a := e.newReplica("a", replicaOpts{stager: true, storage: staging, downloads: tra})
	b := e.newReplica("b", replicaOpts{stager: true, storage: staging, downloads: trb})

	first := make(chan served, 1)
	go func() { first <- a.artifact(rem, path, verified) }()
	waitFor(t, "the fill to be in its second part", slotsBound, func() bool { return tra.read.Load() == int64(f.first) })
	quiet, told := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(quiet)
		ctx, cancel := context.WithTimeout(context.Background(), slotsBound)
		defer cancel()
		a.engine.Quiesce(&askedContext{Context: ctx, asked: told})
	}()
	next(t, "the shutdown to tell the fill to end at its part", told)
	f.let()
	if s := <-first; s.status == http.StatusOK && !s.aborted {
		t.Fatalf("the cut fill answered its client as complete: %d bytes", len(s.body))
	}
	<-quiet
	if n, received := e.stages(); n != 1 || received != 2*stagedPart {
		t.Fatalf("%d stages of %d bytes, want the two parts", n, received)
	}
	if _, outcomes := tra.seen(); len(outcomes) != 1 || outcomes[0] != proxy.DownloadCancelled {
		t.Errorf("the cut download ended %v", outcomes)
	}

	if s := b.artifact(rem, path, verified); s.status != http.StatusOK || !bytes.Equal(s.body, f.body) {
		t.Fatalf("the continued fill: %d, %d bytes, %v", s.status, len(s.body), s.err)
	}
	asked, sent := f.requests()
	if len(asked) != 2 || asked[1] != fmt.Sprintf("bytes=%d-", 2*stagedPart) || sent[1] != 1<<10 {
		t.Fatalf("the upstream was asked %q and sent %v, want the third part alone", asked, sent)
	}
	starts, outcomes := trb.seen()
	if len(starts) != 1 || starts[0].Resumed != 2*stagedPart || starts[0].Total != int64(len(f.body)) || starts[0].Restarted != "" || outcomes[0] != proxy.DownloadCompleted {
		t.Errorf("the continued download: %+v %v", starts, outcomes)
	}
	e.nothingStaged(t)
}

// TestR_STOR_118_APreemptedBackgroundFillIsContinuedByTheClient: a client that asks for the file a worker downloads in the background takes
// the download over (R-REPO-055) and fetches only what the worker had not staged. The download holds just before its end, so the client
// first waits the two seconds of R-REPO-078 rule 1 for it.
func TestR_STOR_118_APreemptedBackgroundFillIsContinuedByTheClient(t *testing.T) {
	e := newEnv(t)
	up := e.upstream()
	const path = "pkg/model/-/model-1.tgz"
	f := newRangedFile(t, stagedPart+1<<10, stagedPart+512)
	up.Set("/"+path, f.route())
	rem := e.remote("taken", up, fiftyGB)
	worker := e.newReplica("worker", replicaOpts{signals: true, stager: true, storage: staging})
	clients := e.newReplica("clients", replicaOpts{signals: true, stager: true, storage: staging})

	background := make(chan error, 1)
	go func() { _, err := worker.fill(rem, path, 1); background <- err }()
	waitFor(t, "the first part to be staged", slotsBound, func() bool { _, received := e.stages(); return received == stagedPart })

	w := newStreamed()
	rq := clients.request(rem, path, proxy.Artifact, func(rq *proxy.Request) { rq.Serve = clients.serveFunc() })
	if err := clients.engine.Artifact(context.Background(), rq, w, httptest.NewRequest(http.MethodGet, "/"+path, nil)); err != nil {
		t.Fatal(err)
	}
	if err := <-background; !errors.Is(err, proxy.ErrPreempted) {
		t.Fatalf("the worker's fill returned %v, want a pre-emption", err)
	}
	if w.code != http.StatusOK || !bytes.Equal(w.body.Bytes(), f.body) {
		t.Fatalf("the client: %d, %d bytes", w.code, w.body.Len())
	}
	if asked, sent := f.requests(); len(asked) != 2 || sent[1] != 1<<10 {
		t.Fatalf("the upstream was asked %q and sent %v, want the rest alone", asked, sent)
	}
	e.nothingStaged(t)
}

// TestR_STOR_118_AnUpstreamWithoutRangesStartsTheFileAgain: an upstream that answers the request of the rest with the whole file gets its
// file fetched from the first byte; the download and the metric say why, and the dropped stage is gone.
func TestR_STOR_118_AnUpstreamWithoutRangesStartsTheFileAgain(t *testing.T) {
	e := newEnv(t)
	up := e.upstream()
	const path = "pkg/r/-/r-1.tgz"
	f := newRangedFile(t, stagedPart+1<<10, stagedPart+512)
	f.ignores, f.broken = true, true
	up.Set("/"+path, f.route())
	rem := e.remote("again", up, fiftyGB)
	tr := &recordingTracker{Tracker: fills.NewTracker(fills.TrackerOptions{Replica: "a"})}
	r := e.newReplica("a", replicaOpts{stager: true, storage: staging, downloads: tr})

	if s := r.artifact(rem, path); s.status == http.StatusOK && !s.aborted {
		t.Fatalf("a cut body was answered as complete: %d bytes", len(s.body))
	}
	if n, received := e.stages(); n != 1 || received != stagedPart {
		t.Fatalf("%d stages of %d bytes after the connection broke, want one part", n, received)
	}
	if s := r.artifact(rem, path); s.status != http.StatusOK || !bytes.Equal(s.body, f.body) {
		t.Fatalf("the fill from the first byte: %d, %d bytes, %v", s.status, len(s.body), s.err)
	}
	if asked, sent := f.requests(); len(asked) != 2 || !strings.HasPrefix(asked[1], "bytes=") || sent[1] != len(f.body) {
		t.Fatalf("the upstream was asked %q and sent %v", asked, sent)
	}
	starts, _ := tr.seen()
	if len(starts) != 2 || starts[1].Resumed != 0 || starts[1].Restarted != proxy.RestartRangeIgnored {
		t.Errorf("the downloads: %+v", starts)
	}
	e.nothingStaged(t)
}
