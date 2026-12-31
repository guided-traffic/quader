package proxy

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/cluster/kv"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/limits"
	"github.com/guided-traffic/quader/internal/limits/httplimit"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// A file a client's fetch is still receiving is read as it arrives by every request of the replica that asks for it (R-REPO-026). A
// loopback upstream sends 256 KiB in two halves and waits in between, the spool keeps them in a file, and a gate holds the commit: no
// test waits for a time to pass.

const (
	arrivingSize = 256 << 10
	arrivingHalf = arrivingSize / 2
	// early is where the withheld tail begins.
	early = arrivingSize - withheldTail
)

// arrivingWorld is an engine whose upstream holds its answer after the first half.
type arrivingWorld struct {
	*largeWorld
	body []byte
	rest chan struct{} // closed: the upstream sends the second half
	// asked, when set, runs before the upstream answers a request for path.
	asked func(path string)
	// answers, when set, takes the place of the upstream's answer.
	answers http.HandlerFunc
	kept    *keepingItems
}

// keepingItems is an item store that finds what it committed.
type keepingItems struct {
	*spoolingItems
	mu   sync.Mutex
	item *items.Item
}

func (k *keepingItems) Commit(ctx context.Context, spec items.CommitSpec) (items.CommitResult, error) {
	res, err := k.spoolingItems.Commit(ctx, spec)
	if err == nil {
		k.mu.Lock()
		k.item = &res.Item
		k.mu.Unlock()
	}
	return res, err
}

func (k *keepingItems) Live(context.Context, items.RepoRef, string) (items.Item, bool, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.item == nil {
		return items.Item{}, false, nil
	}
	it := *k.item
	it.EntryStored = true
	return it, true, nil
}

func newArrivingWorld(t *testing.T) *arrivingWorld {
	t.Helper()
	w := &arrivingWorld{body: make([]byte, arrivingSize), rest: make(chan struct{})}
	for i := range w.body {
		w.body[i] = byte(i * 31 >> 3)
	}
	w.largeWorld = newLargeWorld(t, func(rw http.ResponseWriter, r *http.Request) {
		if w.asked != nil {
			w.asked(r.URL.Path)
		}
		if w.answers != nil {
			w.answers(rw, r)
			return
		}
		rw.Header().Set("Content-Length", strconv.Itoa(arrivingSize))
		_, _ = rw.Write(w.body[:arrivingHalf])
		rw.(http.Flusher).Flush()
		select {
		case <-w.rest:
			_, _ = rw.Write(w.body[arrivingHalf:])
		case <-r.Context().Done():
		}
	})
	sp, err := blob.NewSpool(config.StorageSpool{Dir: t.TempDir(), MaxBytes: 16 << 20, MemoryThreshold: 4 << 10})
	if err != nil {
		t.Fatal(err)
	}
	w.items.spool = sp
	w.items.gate, w.items.committing = make(chan struct{}), make(chan string, 4)
	w.kept = &keepingItems{spoolingItems: w.items}
	w.e.o.Items = w.kept
	return w
}

// taker is a client: what the server flushed to it is what it has.
type taker struct {
	mu      sync.Mutex
	header  http.Header
	status  int
	written bytes.Buffer
	flushed int
	// stalls makes every write end as one the client did not take before its deadline.
	stalls bool
	// takes, when set, lets no write return before it is closed: a client that reads nothing yet.
	takes chan struct{}
	// before is how much the client takes at once although takes is open.
	before int
	// wrote, when set, is told how much the client has after a write.
	wrote func(n int)
	// asked says that a write waits for takes.
	asked atomic.Bool
	// reads says that the client's request holds the arriving file and is answered from it.
	reads atomic.Bool
}

func (w *taker) Header() http.Header { return w.header }

func (w *taker) WriteHeader(status int) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.status = status
}

func (w *taker) Write(p []byte) (int, error) {
	if w.takes != nil && w.beyond(len(p)) {
		w.asked.Store(true)
		<-w.takes
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.stalls {
		return 0, os.ErrDeadlineExceeded
	}
	n, err := w.written.Write(p)
	if w.wrote != nil {
		w.wrote(w.written.Len())
	}
	return n, err
}

// beyond says that a write of n bytes brings the client more than it takes at once.
func (w *taker) beyond(n int) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.written.Len()+n > w.before
}

func (w *taker) Flush() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.flushed = w.written.Len()
}

func (w *taker) has() (status, n int) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.status, w.flushed
}

// request is a client's request and how it ended.
type request struct {
	*taker
	done <-chan answered
	// fromStore says that the stored file answered it.
	fromStore *bool
	delivered func() []Delivered
}

type answered struct {
	err error
	cut bool
}

func (a answered) String() string { return fmt.Sprintf("{err:%v cut:%v}", a.err, a.cut) }

// ask starts a GET of the file with the headers hdr; with changes the request before it enters the engine.
func (w *arrivingWorld) ask(ctx context.Context, tk *taker, with func(*Request), hdr ...string) request {
	r := httptest.NewRequest(http.MethodGet, "/pkg/a.bin", nil).WithContext(ctx)
	for i := 0; i+1 < len(hdr); i += 2 {
		r.Header.Set(hdr[i], hdr[i+1])
	}
	tk.header = http.Header{}
	done, stored := make(chan answered, 1), new(bool)
	var (
		mu  sync.Mutex
		got []Delivered
	)
	rq := w.artifact("pkg/a.bin")
	rq.Serve = func(_ context.Context, rw http.ResponseWriter, _ items.Item) error {
		*stored = true
		http.ServeContent(rw, r, "a.bin", time.Time{}, bytes.NewReader(w.body))
		return nil
	}
	rq.Streamed = func(_ context.Context, d Delivered) {
		mu.Lock()
		defer mu.Unlock()
		got = append(got, d)
	}
	rq.Arriving = arrivingAnswer(r)
	if with != nil {
		with(&rq)
	}
	if a := rq.Arriving; a != nil {
		told := *a
		told.Serve = func(ctx context.Context, rw http.ResponseWriter, f ArrivingFile) error {
			tk.reads.Store(true)
			return a.Serve(ctx, rw, f)
		}
		rq.Arriving = &told
	}
	var rw http.ResponseWriter = tk
	if c := limits.FromContext(ctx); c != nil {
		rw = httplimit.Wrap(ctx, tk, nil, c, nil)
	}
	go func() {
		var out answered
		defer func() {
			if p := recover(); p != nil {
				out.cut = p == http.ErrAbortHandler //nolint:errorlint // a panic value
			}
			done <- out
		}()
		out.err = w.e.fetchArtifact(ctx, rq, rw, r, false)
	}()
	return request{taker: tk, done: done, fromStore: stored, delivered: func() []Delivered {
		mu.Lock()
		defer mu.Unlock()
		return append([]Delivered(nil), got...)
	}}
}

func (w *arrivingWorld) get(with func(*Request), hdr ...string) request {
	return w.ask(context.Background(), &taker{}, with, hdr...)
}

// reading waits until each of rs holds the arriving file. A request that joined its flight does not yet: when the fetch ends before it
// does, the fetch's result answers it, not the file.
func reading(t *testing.T, rs ...request) {
	t.Helper()
	for _, r := range rs {
		waitFor(t, r.reads.Load)
	}
}

// joined waits until n requests joined the flight of the file.
func (w *arrivingWorld) joined(t *testing.T, n int64) {
	t.Helper()
	waitFor(t, func() bool {
		fl := w.flightOf("pkg/a.bin")
		return fl != nil && fl.joined.Load() == n
	})
}

// flightOf is the flight of the file at path, nil for none.
func (w *arrivingWorld) flightOf(path string) *flight {
	w.e.fmu.Lock()
	defer w.e.fmu.Unlock()
	return w.e.flights[flightKeyOf(w.artifact(path))]
}

// holds waits until the client has n bytes.
func (r request) holds(t *testing.T, what string, n int) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		status, got := r.has()
		if got == n {
			return
		}
		if got > n || time.Now().After(deadline) {
			t.Fatalf("%s holds %d bytes of an answer %d, want %d", what, got, status, n)
		}
		time.Sleep(time.Millisecond)
	}
}

// whole checks the answer that ended: its status, its range and its bytes.
func (w *arrivingWorld) whole(t *testing.T, what string, r request, status, from, to int) {
	t.Helper()
	if out := within(t, what, 5*time.Second, r.done); out.err != nil || out.cut {
		t.Fatalf("%s: %+v", what, out)
	}
	if r.status != status || !bytes.Equal(r.written.Bytes(), w.body[from:to]) {
		t.Fatalf("%s: status %d with %d bytes, want %d with the bytes %d to %d", what, r.status, r.written.Len(), status, from, to)
	}
	if want := "bytes " + strconv.Itoa(from) + "-" + strconv.Itoa(to-1) + "/" + strconv.Itoa(arrivingSize); status == http.StatusPartialContent && r.header.Get("Content-Range") != want {
		t.Fatalf("%s: Content-Range %q, want %q", what, r.header.Get("Content-Range"), want)
	}
}

// idle checks that nothing of the fill is left in the spool.
func (w *arrivingWorld) idle(t *testing.T) {
	t.Helper()
	waitFor(t, func() bool { return w.items.spool.Reserved() == 0 })
}

func TestR_REPO_026_AnArrivingFileIsReadByEveryRequestOfTheReplica(t *testing.T) {
	const from, to = 1000, 3000
	part := []string{"Range", "bytes=1000-2999"}

	t.Run("R-REPO-026 a part is answered while the upstream still sends, to the request that fetches and to one that joins", func(t *testing.T) {
		w := newArrivingWorld(t)
		leader := w.get(nil, part...)
		w.whole(t, "the leader's part", leader, 206, from, to)
		follower := w.get(nil, part...)
		w.whole(t, "the follower's part", follower, 206, from, to)
		if cs := follower.header.Get("Cache-Status"); cs != (CacheStatus{Hit: true, Collapsed: true, TTL: -1}).Header() {
			t.Fatalf("the follower's Cache-Status is %q", cs)
		}
		if cs := leader.header.Get("Cache-Status"); cs != (CacheStatus{Forwarded: "uri-miss", FwdStatus: 200, Stored: true}).Header() {
			t.Fatalf("the leader's Cache-Status is %q", cs)
		}
		beyond := w.get(nil, "Range", "bytes="+strconv.Itoa(arrivingSize)+"-")
		if within(t, "the answer to a part behind the end", 3*time.Second, beyond.done); beyond.status != http.StatusRequestedRangeNotSatisfiable {
			t.Fatalf("a part behind the end is answered %d", beyond.status)
		}
		close(w.rest)
		close(w.items.gate)
		w.idle(t)
	})

	t.Run("R-REPO-026 R-REPO-041 a whole answer has every byte but the last 64 KiB before the file is stored", func(t *testing.T) {
		w := newArrivingWorld(t)
		leader := w.get(nil)
		leader.holds(t, "the leader", arrivingHalf)
		follower := w.get(nil)
		follower.holds(t, "the follower", arrivingHalf)
		close(w.rest)
		within(t, "the commit", 3*time.Second, w.items.committing)
		leader.holds(t, "the leader", early)
		follower.holds(t, "the follower", early)
		// a part that ends in the tail has what lies before it, one that lies in it nothing, not even a status line
		across := w.get(nil, "Range", "bytes="+strconv.Itoa(early-500)+"-")
		across.holds(t, "a part that ends in the tail", 500)
		inside := w.get(nil, "Range", "bytes=-100")
		reading(t, inside)
		if status, n := inside.has(); status != 0 || n != 0 {
			t.Fatalf("a part of the tail was answered %d with %d bytes before the file is stored", status, n)
		}
		if _, n := follower.has(); n != early {
			t.Fatalf("the follower holds %d bytes before the file is stored, want %d", n, early)
		}
		close(w.items.gate)
		w.whole(t, "the leader", leader, 200, 0, arrivingSize)
		w.whole(t, "the follower", follower, 200, 0, arrivingSize)
		w.whole(t, "a part that ends in the tail", across, 206, early-500, arrivingSize)
		w.whole(t, "a part of the tail", inside, 206, arrivingSize-100, arrivingSize)
		if *leader.fromStore || *follower.fromStore || *across.fromStore || *inside.fromStore {
			t.Fatal("an answer was read from the store")
		}
		if cs, n := leader.header.Get("Cache-Status"), len(leader.delivered()); n != 1 || cs != (CacheStatus{Forwarded: "uri-miss", FwdStatus: 200, Stored: true}).Header() {
			t.Fatalf("the leader's Cache-Status is %q and its answer %d downloads, want one", cs, n)
		}
		w.idle(t)
	})
}

// The pace of the first client is its own: while it takes nothing, the file is fetched and stored, the fetch gives its slot and its
// connection back, and another client has the whole file. The first one has it when it reads on.
func TestR_REPO_026_TheFirstClientOfASpooledFileDoesNotPaceItsFetch(t *testing.T) {
	w := newArrivingWorld(t)
	close(w.rest)
	slow := &taker{takes: make(chan struct{})}
	first := w.ask(context.Background(), slow, nil)
	within(t, "the commit of the file", 3*time.Second, w.items.committing)
	second := w.get(nil)
	second.holds(t, "the second client", early)
	close(w.items.gate)
	w.whole(t, "the second client", second, 200, 0, arrivingSize)
	waitFor(t, func() bool { return w.flightOf("pkg/a.bin") == nil && w.e.slots.held() == 0 })
	select {
	case out := <-first.done:
		t.Fatalf("the first client's answer ended before it took a byte: %+v", out)
	default:
	}
	if n := w.items.spool.Reserved(); n != arrivingSize {
		t.Fatalf("the spool holds %d bytes for the client that still reads, want the file's %d", n, arrivingSize)
	}
	close(slow.takes)
	w.whole(t, "the first client", first, 200, 0, arrivingSize)
	if *first.fromStore {
		t.Fatal("the first client was answered from the store")
	}
	w.idle(t)
}

// A first client that leaves before its file is offered leaves nothing of it behind: the fetch goes on and stores it.
func TestR_REPO_026_AFirstClientThatLeavesHoldsNoFile(t *testing.T) {
	w := newArrivingWorld(t)
	asked, answers := make(chan struct{}), make(chan struct{})
	w.asked = func(string) { close(asked); <-answers }
	ctx, leave := context.WithCancel(context.Background())
	first := w.ask(ctx, &taker{}, nil)
	within(t, "the upstream's request", 3*time.Second, asked)
	leave()
	if out := within(t, "the end of the client that left", 3*time.Second, first.done); !errors.Is(out.err, context.Canceled) {
		t.Fatalf("the client that left ended %+v", out)
	}
	close(answers)
	close(w.rest)
	close(w.items.gate)
	within(t, "the commit", 3*time.Second, w.items.committing)
	w.idle(t)
}

// What only the stored file answers makes the first client wait for it: no fetch into the spool goes at its pace, whatever its headers.
// Where the object store takes nothing, it has the file from the spool, whole, and is told that nothing counts it (Q-BAS-576).
func TestR_REPO_026_AFirstClientThatOnlyTheStoredFileAnswersWaitsForIt(t *testing.T) {
	for _, down := range []bool{false, true} {
		w := newArrivingWorld(t)
		if down {
			w.e.o.Items = lateDownItems{downItems{w.items}, t, func() bool { w.items.committing <- ""; <-w.items.gate; return true }}
		}
		uncounted := false
		leader := w.get(func(rq *Request) { rq.Uncounted = func(context.Context) { uncounted = true } }, "If-Modified-Since", "Sat, 26 Dec 2026 12:00:00 GMT")
		close(w.rest)
		within(t, "the commit", 3*time.Second, w.items.committing)
		if status, n := leader.has(); status != 0 || n != 0 {
			t.Fatalf("answered %d with %d bytes before the file is stored", status, n)
		}
		close(w.items.gate)
		w.whole(t, "the first client", leader, 200, 0, arrivingSize)
		if *leader.fromStore == down || uncounted != down {
			t.Fatalf("the object store down %v: answered from it %v, told as uncounted %v", down, *leader.fromStore, uncounted)
		}
		w.idle(t)
	}
}

// Where the address fixes the digest, the last bytes leave once they are checked, before the commit (R-REPO-078 rule 2), under the ETag of
// the digest.
func TestR_REPO_078_AReaderHasACheckedFileBeforeItsCommitWhenTheAddressFixesTheDigest(t *testing.T) {
	w := newArrivingWorld(t)
	w.rem.Settings.Integrity.ChecksumPolicy = repository.ChecksumVerifyIfAvailable
	sum := sha256.Sum256(w.body)
	etag := `"` + hex.EncodeToString(sum[:]) + `"`
	fixed := func(rq *Request) { rq.Expected, rq.DigestFixed = Digests{SHA256: sum[:]}, true }
	leader := w.get(fixed, "Range", "bytes=0-", "If-Range", etag)
	leader.holds(t, "the leader", arrivingHalf)
	close(w.rest)
	within(t, "the commit", 3*time.Second, w.items.committing)
	leader.holds(t, "the leader", arrivingSize)
	if got := leader.header.Get("ETag"); got != etag {
		t.Fatalf("the ETag is %q, want %q", got, etag)
	}
	close(w.items.gate)
	w.whole(t, "the leader", leader, 206, 0, arrivingSize)
	w.idle(t)
}

// lostItems is a store whose path was taken by another fetch with other bytes.
type lostItems struct{ *keepingItems }

func (l lostItems) Commit(ctx context.Context, spec items.CommitSpec) (items.CommitResult, error) {
	if _, err := l.keepingItems.Commit(ctx, spec); err != nil {
		return items.CommitResult{}, err
	}
	return items.CommitResult{}, errDigestChanged
}

// R-REPO-026: a fetch that lost its path to another one completes nobody with its bytes; who has none yet is answered with the stored file.
func TestR_REPO_026_AFileThatLostToAnotherFetchIsCompletedByNoReader(t *testing.T) {
	w := newArrivingWorld(t)
	w.e.o.Items = lostItems{w.kept}
	leader := w.get(nil, "Range", "bytes=0-")
	leader.holds(t, "the leader", arrivingHalf)
	inside := w.get(nil, "Range", "bytes=-100")
	reading(t, inside)
	close(w.rest)
	close(w.items.gate)
	if out := within(t, "the leader", 5*time.Second, leader.done); !out.cut || leader.written.Len() > early || len(leader.delivered()) != 0 {
		t.Fatalf("the leader ended %+v with %d bytes", out, leader.written.Len())
	}
	w.whole(t, "the reader without a byte", inside, 206, arrivingSize-100, arrivingSize)
	if !*inside.fromStore {
		t.Fatal("the reader without a byte was not answered with the stored file")
	}
	w.idle(t)
}

// A refusal cuts who has begun and answers the others with its reason; the spool is empty afterwards.
func TestR_REPO_041_ARefusedFileIsCompletedByNoReader(t *testing.T) {
	w := newArrivingWorld(t)
	w.rem.Settings.Integrity.ChecksumPolicy = repository.ChecksumVerifyIfAvailable
	announced := func(rq *Request) { rq.Expected = Digests{SHA512: make([]byte, 64)} } // of other bytes
	leader := w.get(announced, "Range", "bytes=0-")
	leader.holds(t, "the leader", arrivingHalf)
	follower := w.get(announced)
	follower.holds(t, "the follower", arrivingHalf)
	inside := w.get(announced, "Range", "bytes=-100")
	reading(t, inside)
	close(w.rest)
	for what, r := range map[string]request{"the leader": leader, "the follower": follower} {
		if out := within(t, what, 5*time.Second, r.done); !out.cut {
			t.Fatalf("%s was not cut: %+v", what, out)
		}
		if r.written.Len() > early {
			t.Fatalf("%s got %d bytes of a refused file, want at most %d", what, r.written.Len(), early)
		}
		if n := len(r.delivered()); n != 0 {
			t.Fatalf("%s is a download %d times", what, n)
		}
	}
	out := within(t, "the reader without a byte", 5*time.Second, inside.done)
	if ee, ok := errs.As(out.err); !ok || ee.Code != errs.CodeUpstreamIntegrityMismatch || inside.status != 0 {
		t.Fatalf("the reader without a byte: %+v with status %d, want the reason of the refusal", out, inside.status)
	}
	w.idle(t)
}

// An answer that has begun reaches its client with its status line and its first bytes, however soon the fetch fails after them: a client
// gets those or the reason of the failure, never a connection that closes without an answer. The fetch ends here between the first bytes
// and the status line. The client has what was flushed to it, and nothing of a second piece that arrived in between; 2,000 bytes a request.
func TestR_REPO_026_AnAnswerThatHasBegunReachesItsClientWhenTheFetchFails(t *testing.T) {
	const piece = 1000
	staged := func(t *testing.T) *arrivingWorld { return newWindowWorld(t, arrivingSize, nil) }
	for _, c := range []struct {
		name         string
		world        func(*testing.T) *arrivingWorld
		status, from int
		hdr          []string
	}{
		{"the first client of a staged file", staged, http.StatusOK, 0, nil},
		{"a part of a staged file", staged, http.StatusPartialContent, 100, []string{"Range", "bytes=100-"}},
		{"a spooled file", newArrivingWorld, http.StatusOK, 0, nil},
	} {
		t.Run("R-REPO-026 "+c.name, func(t *testing.T) {
			w, fails := c.world(t), make(chan struct{})
			w.answers = func(rw http.ResponseWriter, _ *http.Request) {
				rw.Header().Set("Content-Length", strconv.Itoa(arrivingSize))
				_, _ = rw.Write(w.body[:piece])
				rw.(http.Flusher).Flush()
				<-fails
				_, _ = rw.Write(w.body[piece : 2*piece])
				rw.(http.Flusher).Flush()
				panic(http.ErrAbortHandler)
			}
			r := w.get(func(rq *Request) {
				ofAlice(rq)
				serve := rq.Arriving.Serve
				rq.Arriving.Serve = func(ctx context.Context, rw http.ResponseWriter, f ArrivingFile) error {
					open := f.Open
					f.Open = func(offset, length int64) (io.ReadCloser, error) {
						body, err := open(offset, length)
						fl := w.flightOf("pkg/a.bin")
						close(fails)
						<-fl.done
						return body, err
					}
					return serve(ctx, rw, f)
				}
			}, c.hdr...)
			out := within(t, "the end of the answer", 5*time.Second, r.done)
			status, n := r.has()
			if !out.cut || status != c.status || n == 0 || n > piece-c.from {
				t.Fatalf("the answer ended %+v, its client with the status %d and %d bytes; want it cut after the status %d and 1 to %d bytes", out, status, n, c.status, piece-c.from)
			}
			if got := r.written.Bytes(); n != len(got) || !bytes.Equal(got, w.body[c.from:c.from+n]) {
				t.Fatalf("the client has %d of the %d bytes written, or others than the file's", n, len(got))
			}
			w.idle(t)
		})
	}
}

// The cut of an answer reaches its client once the fetch has ended: a transfer damaged once heals at the client's next request, however
// soon it comes, and the spooled file is let go before. A client that leaves waits for nothing. The flight's release takes its time here,
// as a slow Valkey's would; 256 KiB a request, 0.1 s.
func TestR_REPO_041_ACutClientsNextRequestFetchesAnew(t *testing.T) {
	damaged := func(t *testing.T, release func(w *arrivingWorld)) (w *arrivingWorld, announced func(*Request)) {
		w = newArrivingWorld(t)
		w.rem.Settings.Integrity.ChecksumPolicy = repository.ChecksumVerifyIfAvailable
		w.e.o.Flights = &grantingFlights{hold: new(kv.FlightHold)}
		w.e.releaseHold = func(*kv.FlightHold, kv.Outcome) { release(w) }
		close(w.items.gate)
		sum := sha256.Sum256(w.body)
		w.body[7] ^= 1
		return w, func(rq *Request) { rq.Expected = Digests{SHA256: sum[:]} }
	}
	t.Run("R-REPO-041 the next request", func(t *testing.T) {
		var asked atomic.Int64
		w, announced := damaged(t, func(w *arrivingWorld) {
			for end := time.Now().Add(3 * time.Second); w.items.spool.Reserved() != 0; time.Sleep(time.Millisecond) {
				if time.Now().After(end) {
					t.Error("the client's request holds the spooled file while it waits for the end of the fetch")
					break
				}
			}
			time.Sleep(50 * time.Millisecond)
		})
		w.asked = func(string) { asked.Add(1) }
		first := w.get(announced)
		first.holds(t, "the first request", arrivingHalf)
		close(w.rest)
		if out := within(t, "the first request", 5*time.Second, first.done); !out.cut {
			t.Fatalf("the first request was not cut: %+v", out)
		}
		w.body[7] ^= 1
		second := w.get(announced)
		out := within(t, "the second request", 5*time.Second, second.done)
		if n, stored := asked.Load(), w.items.commits.Load(); out.err != nil || out.cut || n != 2 || stored != 1 {
			t.Fatalf("the second request ended with %v, cut %v; the upstream was asked %d times and %d files were stored, want 2 and 1", out.err, out.cut, n, stored)
		}
		if !bytes.Equal(second.written.Bytes(), w.body) {
			t.Fatalf("the second request got %d bytes, want the file's %d", second.written.Len(), arrivingSize)
		}
		w.idle(t)
	})
	t.Run("R-REPO-041 a client that leaves", func(t *testing.T) {
		releasing, released := make(chan struct{}), make(chan struct{})
		w, announced := damaged(t, func(*arrivingWorld) { close(releasing); <-released })
		ctx, leave := context.WithCancel(context.Background())
		defer leave()
		r := w.ask(ctx, &taker{}, announced)
		r.holds(t, "the client", arrivingHalf)
		close(w.rest)
		within(t, "the refusal", 3*time.Second, releasing)
		leave()
		within(t, "the end of the client that left", 3*time.Second, r.done)
		if w.flightOf("pkg/a.bin") == nil {
			t.Fatal("the fetch ended before the client that left")
		}
		close(released)
		w.idle(t)
	})
}

// The gate of a body without a verdict of its own is asked for every reader (R-MAL-013).
func TestR_MAL_013_AReaderOfAnArrivingFilePassesTheGateOfItsBody(t *testing.T) {
	w := newArrivingWorld(t)
	refused := func(rq *Request) {
		rq.BodyGate = func(context.Context, [32]byte) error {
			return errs.E(errs.Forbidden, errs.CodeForbidden, "The gate refuses the body.")
		}
	}
	leader := w.get(nil)
	w.joined(t, 0)
	begun, inside := w.get(refused), w.get(refused, "Range", "bytes=-100")
	begun.holds(t, "the refused reader", arrivingHalf)
	reading(t, inside)
	close(w.rest)
	close(w.items.gate)
	w.whole(t, "the leader", leader, 200, 0, arrivingSize)
	if out := within(t, "the refused reader", 5*time.Second, begun.done); !out.cut || begun.written.Len() > early {
		t.Fatalf("the refused reader ended %+v with %d bytes", out, begun.written.Len())
	}
	if within(t, "the refused reader without a byte", 5*time.Second, inside.done); !*inside.fromStore {
		t.Fatal("the refused reader without a byte was not left to the serve point of the stored file")
	}
	w.idle(t)
}

func TestR_REPO_026_AReaderThatStallsLetsTheFileGo(t *testing.T) {
	w := newArrivingWorld(t)
	leader := w.get(nil)
	w.joined(t, 0)
	stalled := w.ask(context.Background(), &taker{stalls: true}, nil)
	if out := within(t, "the stalled reader", 5*time.Second, stalled.done); !out.cut {
		t.Fatalf("the stalled reader ended %+v, want it cut", out)
	}
	gone, leave := context.WithCancel(context.Background())
	left := w.ask(gone, &taker{}, nil)
	left.holds(t, "the reader that leaves", arrivingHalf)
	leave()
	within(t, "the end of the reader that left", 5*time.Second, left.done)
	close(w.rest)
	close(w.items.gate)
	w.whole(t, "the leader", leader, 200, 0, arrivingSize)
	w.idle(t)
}

// openLimits is a limits engine that bounds nobody: the returned function begins the charge of a user's request.
func openLimits() func(user string) (context.Context, *limits.Charge) {
	x := limits.NewIndex(limits.Snapshot{
		Profiles: []limits.Profile{{ID: "p-open", Key: "open", Name: "open"}},
		Rules:    []limits.Rule{{ID: "r-users", Place: limits.InstancePlace(), WhoKind: limits.WhoEvery, WhoRef: limits.EveryUser, Profile: "open"}},
		Settings: limits.Settings{Mode: limits.ModeEnforce, BlockSeconds: 900, Version: 1},
	})
	le := limits.NewEngine(limits.Options{Store: kv.NewMemoryLimits(), Index: func() *limits.Index { return x }, Replica: "r1", Share: func() int { return 1 }})
	return func(user string) (context.Context, *limits.Charge) {
		c := le.Begin(limits.Caller{Kind: limits.CallerUser, PrincipalID: user, TokenID: "tok-" + user}, qname.Repo{Project: "it", Key: "r"})
		return limits.WithCharge(context.Background(), c), c
	}
}

// R-LIM-006 and R-STOR-015: the request that fetches pays what the upstream sent, and beside it only a part it was sent; a reader pays
// what it was sent; an answer from the first byte is one download of the stored item, a part from the middle none.
func TestR_LIM_006_AReaderOfAnArrivingFilePaysItsOwnBytes(t *testing.T) {
	w := newArrivingWorld(t)
	charged := openLimits()
	lctx, lc := charged("leader")
	leader := w.ask(lctx, &taker{}, nil, "Range", "bytes=0-999")
	w.whole(t, "the leader's part", leader, 206, 0, 1000)
	fctx, fc := charged("follower")
	follower := w.ask(fctx, &taker{}, nil)
	follower.holds(t, "the follower", arrivingHalf) // it reads the arriving file: a later one would fetch the file itself
	mctx, mc := charged("middle")
	middle := w.ask(mctx, &taker{}, nil, "Range", "bytes=1000-1099")
	w.whole(t, "the part from the middle", middle, 206, 1000, 1100)
	if n := len(leader.delivered()); n != 0 {
		t.Fatalf("a part of a file that is not stored yet is a download already, %d times", n)
	}
	wctx, wc := charged("whole")
	whole := w.ask(wctx, &taker{}, func(rq *Request) { rq.Path = "pkg/b.bin" })
	whole.holds(t, "the leader of a whole answer", arrivingHalf)
	close(w.rest)
	close(w.items.gate)
	w.whole(t, "the follower", follower, 200, 0, arrivingSize)
	w.whole(t, "the leader of a whole answer", whole, 200, 0, arrivingSize)
	w.idle(t)
	if n := w.items.commits.Load(); n != 2 {
		t.Fatalf("%d commits, want one of each file: a request that was to read the arriving file fetched it again", n)
	}
	for _, c := range []struct {
		name             string
		c                *limits.Charge
		cached, uncached int64
		r                request
		downloads        int
	}{
		{"the leader", lc, 1000, arrivingSize, leader, 1},
		{"the follower", fc, arrivingSize, 0, follower, 1},
		{"the part from the middle", mc, 100, 0, middle, 0},
		{"the leader of a whole answer", wc, 0, arrivingSize, whole, 1},
	} {
		if cached, uncached := c.c.Totals(); cached != c.cached || uncached != c.uncached {
			t.Errorf("%s pays %d cached and %d uncached bytes, want %d and %d", c.name, cached, uncached, c.cached, c.uncached)
		}
		got := c.r.delivered()
		if len(got) != c.downloads || len(got) == 1 && (!got[0].Stored || got[0].Item.Size != arrivingSize) {
			t.Errorf("%s is recorded as %+v, want %d downloads of the stored file", c.name, got, c.downloads)
		}
	}
}

// What only the stored file answers waits for it as before: nothing is written before the commit, and the stored file answers.
func TestR_REPO_026_WhatWaitsForTheStoredFile(t *testing.T) {
	for _, c := range []struct {
		name   string
		leader func(*Request)
		with   func(*Request)
		hdr    []string
	}{
		{"several ranges", nil, nil, []string{"Range", "bytes=0-1,5-6"}},
		{"a tag, for a file no digest is announced of", nil, nil, []string{"Range", "bytes=0-9", "If-Range", `"a"`}},
		{"a reader a gate holds", nil, func(rq *Request) { rq.HoldFill = true }, nil},
		{"a fetch a gate holds", func(rq *Request) { rq.HoldFill = true }, nil, nil},
		{"a format whose hook reads the file first", func(rq *Request) { rq.Adapter = holdingAdapter{} }, nil, nil},
		{"a host that does not offer it", nil, func(rq *Request) { rq.Arriving = nil }, nil},
	} {
		t.Run("R-REPO-026 "+c.name, func(t *testing.T) {
			w := newArrivingWorld(t)
			leader := w.get(c.leader)
			w.joined(t, 0)
			follower := w.get(c.with, c.hdr...)
			w.joined(t, 1)
			close(w.rest)
			within(t, "the commit", 3*time.Second, w.items.committing)
			if status, n := follower.has(); status != 0 || n != 0 {
				t.Fatalf("answered %d with %d bytes before the file is stored", status, n)
			}
			close(w.items.gate)
			within(t, "the leader", 5*time.Second, leader.done)
			if out := within(t, "the follower", 5*time.Second, follower.done); out.err != nil || out.cut || !*follower.fromStore {
				t.Fatalf("the follower: %+v, from the store %v", out, *follower.fromStore)
			}
			w.idle(t)
		})
	}
}

// A file the object store cannot take reaches the readers whole, as it reaches the first client (R-STOR-036).
func TestR_STOR_036_AFileThatCannotBeStoredReachesItsReaders(t *testing.T) {
	w := newArrivingWorld(t)
	w.e.o.Items = downItems{w.items}
	uncounted := false
	leader := w.get(func(rq *Request) { rq.Uncounted = func(context.Context) { uncounted = true } }, "Range", "bytes=-100")
	w.joined(t, 0)
	follower := w.get(nil)
	follower.holds(t, "the follower", arrivingHalf)
	close(w.rest)
	w.whole(t, "the follower", follower, 200, 0, arrivingSize)
	w.whole(t, "the leader's part", leader, 206, arrivingSize-100, arrivingSize)
	if got := follower.delivered(); len(got) != 1 || got[0].Stored || !uncounted {
		t.Fatalf("recorded as %+v, the part told as uncounted: %v; want one download of a file that is not stored", got, uncounted)
	}
	w.idle(t)
}

// Q-STOR-21860: an answer that is cut while its client reads the arriving file names why its fetch ended, to a caller inside the process
// that has an attempt log (a copy's fetch): to the request that fetches and to one that joined it.
func TestR_STOR_019_ACutAnswerOfAnArrivingFileNamesWhyItsFetchEnded(t *testing.T) {
	w := newArrivingWorld(t)
	w.rem.Settings.Integrity.ChecksumPolicy = repository.ChecksumVerifyIfAvailable
	announced := func(rq *Request) { rq.Expected = Digests{SHA512: make([]byte, 64)} } // of other bytes
	leads, joins := WithAttemptLog(context.Background()), WithAttemptLog(context.Background())
	leader := w.ask(leads, &taker{}, announced)
	leader.holds(t, "the leader", arrivingHalf)
	follower := w.ask(joins, &taker{}, announced)
	follower.holds(t, "the follower", arrivingHalf)
	close(w.rest)
	for what, r := range map[string]struct {
		request
		ctx context.Context
	}{"the leader": {leader, leads}, "the follower": {follower, joins}} {
		if out := within(t, what, 5*time.Second, r.done); !out.cut {
			t.Fatalf("%s was not cut: %+v", what, out)
		}
		if ee, ok := errs.As(AttemptLogOf(r.ctx).Cut()); !ok || ee.Code != errs.CodeUpstreamIntegrityMismatch {
			t.Fatalf("%s was cut by %v, want the reason of the refusal", what, AttemptLogOf(r.ctx).Cut())
		}
	}
	w.idle(t)
}
