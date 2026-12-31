package proxy

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/workmem"
)

// TestR_ARCH_005_AStoredDocumentTheCacheDoesNotKeepIsCharged: a stored document read whole counts against the replica's memory, by the
// bytes cache where it keeps it and else by the reader's ticket, before the store is asked. A cache of 8 KiB, documents of 512 bytes and
// 4 KiB; microseconds.
func TestR_ARCH_005_AStoredDocumentTheCacheDoesNotKeepIsCharged(t *testing.T) {
	w := newLargeWorld(t, func(http.ResponseWriter, *http.Request) {})
	w.e.o.Config.MetadataCacheBytes = config.ByteSize(8 << 10)
	read := func(ctx context.Context, size int) (*rangeOpened, []byte, error) {
		bs := &rangeOpened{rangeBlobs: rangeBlobs{data: bytes.Repeat([]byte{'x'}, size)}}
		w.e.o.Blobs = bs
		b, err := w.e.storedDocument(Request{}, time.Time{}, entry{Digest: [32]byte{byte(size >> 8)}, Size: int64(size)}, CacheStatus{}).Bytes(ctx)
		return bs, b, err
	}
	for size, held := range map[int]int64{4 << 10: 4 << 10, 512: 0} {
		var l formattest.WorkLedger
		if _, b, err := read(l.In(context.Background()), size); err != nil || len(b) != size || l.Held != held {
			t.Errorf("a document of %d bytes: read %d, held %d, %v; want %d held", size, len(b), l.Held, err, held)
		}
	}
	w.e.mdBytes.Flush("test")
	l := formattest.WorkLedger{Refuse: true}
	if bs, _, err := read(l.In(context.Background()), 4<<10); !isServerBusy(err) || bs.opened != 0 {
		t.Errorf("without room: %v, and the store was asked %d times", err, bs.opened)
	}
}

// rangeOpened is rangeBlobs with a count of its opens.
type rangeOpened struct {
	rangeBlobs
	opened int
}

func (b *rangeOpened) Open(ctx context.Context, d blob.Digest, size int64, o blob.OpenOptions) (io.ReadCloser, error) {
	b.opened++
	return b.rangeBlobs.Open(ctx, d, size, o)
}

// TestR_ARCH_005_AQuerysAnswerIsChargedWhileItIsRead: an upstream's answer to a pass-through query is charged in steps while it arrives,
// and a refusal is the replica's own: 503 server_busy, counted at no circuit. An answer of 200 KiB in chunks from a loopback upstream;
// milliseconds.
func TestR_ARCH_005_AQuerysAnswerIsChargedWhileItIsRead(t *testing.T) {
	w := newQueryWorld(t, func(rw http.ResponseWriter, _ *http.Request) {
		for range 25 {
			_, _ = rw.Write(make([]byte, 8<<10))
			rw.(http.Flusher).Flush()
		}
	})
	l := formattest.WorkLedger{Refuse: true, Grants: 1}
	if err := w.ask(l.In(context.Background()), t); !isServerBusy(err) || errs.KindOf(err) != errs.Unavailable {
		t.Errorf("without room: %v", err)
	}
	if n := w.failures(); n != 0 || l.Held != 0 {
		t.Errorf("the refusal counted %d failures and left %d bytes charged", n, l.Held)
	}
	l = formattest.WorkLedger{}
	if err := w.ask(l.In(context.Background()), t); err != nil || l.Charged < 200<<10 {
		t.Errorf("with room: %v, charged %d", err, l.Charged)
	}
}

// TestR_ARCH_005_AQuerysAnswerIsGivenBackWhereTheCacheTookIt: the answer of a query with a period stays charged until the request ends
// where the query cache does not take it, and is the cache's where it does; the entry the cache keeps holds nothing of the request that
// asked. An answer of 4 KiB from a loopback upstream, caches of 1 and 8 KiB; milliseconds.
func TestR_ARCH_005_AQuerysAnswerIsGivenBackWhereTheCacheTookIt(t *testing.T) {
	const size = 4 << 10
	for budget, held := range map[config.ByteSize]int64{1 << 10: size, 8 << 10: 0} {
		w := newQueryWorld(t, func(rw http.ResponseWriter, _ *http.Request) {
			rw.Header().Set("Content-Length", strconv.Itoa(size))
			_, _ = rw.Write(make([]byte, size))
		})
		reg, err := cache.NewRegistry(nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		w.e.o.Caches, w.e.o.Config.QueryCacheBytes = reg, budget
		w.e.registerQueries()
		var l formattest.WorkLedger
		if _, err := w.e.Query(l.In(context.Background()), w.search(time.Minute)); err != nil || l.Charged != size || l.Held != held {
			t.Errorf("a cache of %d bytes: %v, charged %d, held %d; want %d held", budget, err, l.Charged, l.Held, held)
		}
		var kept []queryKey
		w.e.queries.InvalidateFunc(func(k queryKey) bool { kept = append(kept, k); return false })
		if (len(kept) == 1) != (held == 0) {
			t.Fatalf("a cache of %d bytes keeps %d answers", budget, len(kept))
		}
		for _, k := range kept {
			if ent, ok := w.e.queries.Get(k); !ok || ent.room != nil {
				t.Errorf("a cache of %d bytes keeps what the answer was charged with", budget)
			}
		}
	}
}

// commitSees is a store whose commit calls seen and stores nothing.
type commitSees struct {
	storeAway
	seen func()
}

func (s commitSees) Commit(ctx context.Context, sp *blob.Spooled, link blob.LinkFunc) (blob.CommitResult, error) {
	s.seen()
	return s.storeAway.Commit(ctx, sp, link)
}

// TestR_ARCH_005_WhatAFetchKeepsForItsCommitIsHeldUntilItEnds: what a format holds of a fetched document for its commit (workmem.Hold)
// is charged while the document is stored, and the end of the fetch gives it back. A loopback upstream, a document of two bytes, a
// ledger; milliseconds.
func TestR_ARCH_005_WhatAFetchKeepsForItsCommitIsHeldUntilItEnds(t *testing.T) {
	const held = 3 << 10
	w := newLargeWorld(t, func(rw http.ResponseWriter, _ *http.Request) { _, _ = rw.Write([]byte("{}")) })
	var (
		l    formattest.JobLedger
		seen int64
	)
	ended := make(chan struct{})
	w.e.o.Detach = func(ctx context.Context) (context.Context, func()) {
		ctx, end := workmem.Scope(l.In(ctx))
		return ctx, func() { end(); close(ended) }
	}
	w.e.o.Blobs = commitSees{seen: func() { seen = l.Held }}
	hold := func(ctx context.Context) error {
		if workmem.Last(ctx) != nil {
			t.Error("the fetch has the place for what the work that started it was handed last")
		}
		return workmem.Hold(ctx, held)
	}
	rq := Request{Remote: w.rem, Path: "index", Kind: Metadata, Adapter: chargingAdapter{prepare: hold}, Populate: mayPopulate{}}
	if _, err := w.e.Metadata(workmem.WithLast(l.In(context.Background())), rq); err != nil {
		t.Fatal(err)
	}
	<-ended
	if seen != held || l.Held != 0 {
		t.Errorf("held %d at the commit and %d after the fetch, want %d and 0", seen, l.Held, held)
	}
}

// TestR_ARCH_005_TheAnswerOfABackgroundRequestIsChargedWhileItIsRead (Q-ARCH-192350): the answer of a request of a mirror or a catalogue is
// charged at once where its length is announced, else in steps while it arrives, stays charged when it is handed out, and a refusal is the
// replica's own: 503 server_busy, with nothing left charged. An answer without a body is charged nothing. An answer of 200 KiB from a loopback upstream; milliseconds.
func TestR_ARCH_005_TheAnswerOfABackgroundRequestIsChargedWhileItIsRead(t *testing.T) {
	const size = 200 << 10
	w := newQueryWorld(t, func(rw http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/announced":
			rw.Header().Set("Content-Length", strconv.Itoa(size))
		case "/empty":
			rw.Header().Set("Content-Length", "0")
			return
		}
		for range size >> 13 {
			_, _ = rw.Write(make([]byte, 8<<10))
			rw.(http.Flusher).Flush()
		}
	})
	get := func(l *formattest.WorkLedger, method, path string) (*GetResult, error) {
		u, err := url.Parse(w.rem.Settings.URL)
		if err != nil {
			t.Fatal(err)
		}
		return w.e.Get(l.In(context.Background()), Get{Remote: w.rem, URL: u.JoinPath(path), Method: method})
	}
	for path, grants := range map[string]int{"announced": 0, "streamed": 1} {
		l := formattest.WorkLedger{Refuse: true, Grants: grants}
		if _, err := get(&l, "", path); !isServerBusy(err) || errs.KindOf(err) != errs.Unavailable || l.Held != 0 {
			t.Errorf("%s without room: %v, %d bytes left charged", path, err, l.Held)
		}
		l = formattest.WorkLedger{}
		res, err := get(&l, "", path)
		if err != nil || len(res.Body) != size || l.Held < size {
			t.Errorf("%s with room: %v, held %d", path, err, l.Held)
		}
		if path == "announced" && (l.Held != size || l.Asked != 1) {
			t.Errorf("an announced answer of %d bytes was charged %d in %d steps", size, l.Held, l.Asked)
		}
	}
	for _, bodyless := range [][2]string{{http.MethodHead, "announced"}, {http.MethodHead, "streamed"}, {"", "empty"}} {
		l := formattest.WorkLedger{}
		if _, err := get(&l, bodyless[0], bodyless[1]); err != nil || l.Asked != 0 {
			t.Errorf("an answer without a body, %v: %v, charged %d", bodyless, err, l.Charged)
		}
	}
}
