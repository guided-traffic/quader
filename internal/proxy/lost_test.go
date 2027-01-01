package proxy

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"testing/iotest"
	"time"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/blob/object"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/items"
)

// lostBlobs is a BlobStore whose objects are all gone or all damaged.
type lostBlobs struct {
	err   error
	opens int
}

func (b *lostBlobs) Commit(context.Context, *blob.Spooled, blob.LinkFunc) (blob.CommitResult, error) {
	return blob.CommitResult{}, errors.New("not used")
}

func (b *lostBlobs) Open(context.Context, blob.Digest, int64, blob.OpenOptions) (io.ReadCloser, error) {
	b.opens++
	return nil, b.err
}

func (b *lostBlobs) RecheckMissing(context.Context, blob.Digest, int64) bool { return false }

// recheckItems is an item store whose recheck of a missing object finds it back or not (items.Store.Usable).
type recheckItems struct {
	ItemStore
	back  bool
	asked int
}

func (r *recheckItems) Usable(_ context.Context, it items.Item) (items.Item, error) {
	if it.ContentStatus != "missing" {
		return it, items.ContentError(context.Background(), it)
	}
	r.asked++
	if !r.back {
		return it, items.ContentError(context.Background(), it)
	}
	it.ContentStatus = "ok"
	return it, nil
}

func TestR_REPO_025_ALostItemIsAMissAndItsAnswerIs503(t *testing.T) {
	t.Run("an entry or an item whose blob is not ok is damaged; an unread status is ok", func(t *testing.T) {
		for status, want := range map[string]bool{"": false, "ok": false, "missing": true, "corrupt": true} {
			if got := (entry{ContentStatus: status}).Damaged(); got != want {
				t.Errorf("entry %q: Damaged = %v", status, got)
			}
			wantHit := hitStored
			if want {
				wantHit = hitDamaged
			}
			if got := hitOf(items.Item{ContentStatus: status}); got != wantHit {
				t.Errorf("item %q: %v", status, got)
			}
		}
	})

	t.Run("R-STOR-012 an item marked missing whose object is back is a hit again; a View asks no store", func(t *testing.T) {
		back := &recheckItems{back: true}
		e := &Engine{o: Options{Items: back}}
		if it, state := e.classify(context.Background(), items.Item{ContentStatus: "missing"}); state != hitStored || it.ContentStatus != "ok" || back.asked != 1 {
			t.Fatalf("back: %v %q, %d rechecks", state, it.ContentStatus, back.asked)
		}
		gone := &recheckItems{}
		e = &Engine{o: Options{Items: gone}}
		if _, state := e.classify(context.Background(), items.Item{ContentStatus: "missing"}); state != hitDamaged {
			t.Fatalf("gone: %v", state)
		}
		if _, state := e.classify(context.Background(), items.Item{ContentStatus: "ok"}); state != hitStored || gone.asked != 1 {
			t.Fatalf("an ok item was rechecked: %d", gone.asked)
		}
		view := &recheckItems{back: true}
		e = &Engine{o: Options{Items: view}, readOnly: true}
		if _, state := e.classify(context.Background(), items.Item{ContentStatus: "missing"}); state != hitDamaged || view.asked != 0 {
			t.Fatalf("a View: %v, %d rechecks", state, view.asked)
		}
	})

	t.Run("the cache tier's answer for a lost item is a 503 that IsLost tells apart", func(t *testing.T) {
		err := lostContent(context.Background(), "missing", "the cache cannot serve it until its upstream fills it again", errLost)
		if !IsLost(err) || !items.ContentLost(err) || err.Status() != 503 || err.RetryAfter != lostRetry {
			t.Fatalf("%v: lost %v, status %d", err, IsLost(err), err.Status())
		}
		if IsLost(lostContent(context.Background(), "missing", "x is offline", nil)) || IsLost(unrepairedError(context.Background(), time.Minute)) {
			t.Fatal("another 503 counts as the cache tier's")
		}
	})

	t.Run("an item whose fill left it lost is not fetched again on this replica for the backoff", func(t *testing.T) {
		now := time.Date(2026, 11, 6, 12, 0, 0, 0, time.UTC)
		e := &Engine{o: Options{Now: func() time.Time { return now }}}
		rq := Request{Remote: Remote{id: 7}, Path: "left-pad/-/left-pad-1.0.0.tgz"}
		if _, ok := e.backedOff(rq); ok {
			t.Fatal("a backoff before any fill")
		}
		e.noteUnrepaired(rq)
		now = now.Add(time.Minute)
		left, ok := e.backedOff(rq)
		if !ok || left != unrepairedBackoff-time.Minute {
			t.Fatalf("backoff %v %v", left, ok)
		}
		if _, ok := e.backedOff(Request{Remote: Remote{id: 7}, Path: "left-pad/-/left-pad-1.0.1.tgz"}); ok {
			t.Fatal("the backoff of one item holds another")
		}
		ee := unrepairedError(context.Background(), left)
		if ee.Status() != 503 || ee.Code != errs.CodeContentUnavailable || ee.RetryAfter != left || !errors.Is(ee, errUnrepaired) {
			t.Fatalf("%v", ee)
		}
		now = now.Add(unrepairedBackoff)
		if _, ok := e.backedOff(rq); ok {
			t.Fatal("the backoff outlived its period")
		}
	})

	t.Run("a client that cannot fill a lost item gets 503 content_unavailable with the cause's Retry-After, or 30 s", func(t *testing.T) {
		e := lostContent(context.Background(), "missing", "the upstream is assumed to be offline", circuitHold{retryAfter: 42 * time.Second}.miss())
		if e.Status() != 503 || e.Code != errs.CodeContentUnavailable || e.RetryAfter != 42*time.Second {
			t.Fatalf("%d %s %s", e.Status(), e.Code, e.RetryAfter)
		}
		if e = lostContent(context.Background(), "corrupt", "x is offline", nil); e.RetryAfter != lostRetry || e.Err != nil {
			t.Fatalf("Retry-After %s, cause %v", e.RetryAfter, e.Err)
		}
		if !items.ContentLost(e) {
			t.Fatal("the answer is not one that the item store's callers recognise")
		}
	})

	t.Run("the answer of a miss stays for an item that is not lost and for a mirror's pass", func(t *testing.T) {
		miss := offlineMiss(Remote{})
		if got := lostOr(context.Background(), Request{}, "", "offline", miss); !errors.Is(got, miss) {
			t.Fatalf("not lost: %v", got)
		}
		if got := lostOr(context.Background(), Request{Priority: PriorityBackground}, "missing", "offline", miss); !errors.Is(got, miss) {
			t.Fatalf("a pass: %v", got)
		}
		got := lostOr(context.Background(), Request{}, "missing", "offline", miss)
		if ee, ok := errs.As(got); !ok || ee.Code != errs.CodeContentUnavailable || !errors.Is(got, miss) {
			t.Fatalf("a client: %v", got)
		}
	})

	t.Run("a document's missing object is 503 content_unavailable and a damaged one 500 blob_unreadable; nothing else changes", func(t *testing.T) {
		if ee, _ := errs.As(storedObjectError(context.Background(), object.ErrNotFound)); ee == nil || ee.Status() != 503 || ee.Code != errs.CodeContentUnavailable || ee.RetryAfter != lostRetry {
			t.Fatalf("missing: %v", ee)
		}
		if ee, _ := errs.As(storedObjectError(context.Background(), blob.ErrCorrupt)); ee == nil || ee.Status() != 500 || ee.Code != errs.CodeBlobUnreadable || !items.ContentLost(ee) {
			t.Fatalf("corrupt: %v", ee)
		}
		other := errs.E(errs.Unavailable, errs.CodeObjectStoreUnavail, "outage")
		if got := storedObjectError(context.Background(), other); !errors.Is(got, other) {
			t.Fatalf("an outage became %v", got)
		}
	})

	t.Run("a stored document's lost bytes are filled again only on the request path, once per digest", func(t *testing.T) {
		bs := &lostBlobs{err: object.ErrNotFound}
		e := &Engine{o: Options{Blobs: bs}, log: slog.New(slog.DiscardHandler), throttled: map[string]time.Time{}}
		e.o.Now = time.Now
		en := entry{Digest: [32]byte{7}, Size: 10}
		for _, rq := range []Request{{Mode: CacheView}, {Mode: OnlyIfCached}} {
			_, err := e.storedDocument(rq, time.Time{}, en, CacheStatus{}).Bytes(context.Background())
			if ee, ok := errs.As(err); !ok || ee.Status() != 503 || ee.Code != errs.CodeContentUnavailable {
				t.Fatalf("mode %d: %v", rq.Mode, err)
			}
		}
		// Under the refill of the same digest the bytes are not filled again; another digest's still are (a discovery
		// document the flight reads), which this engine without a database cannot do, so it is not called here.
		ctx := context.WithValue(context.Background(), refillKey{}, en.Digest)
		if !refilling(ctx, en.Digest) || refilling(ctx, [32]byte{8}) || refilling(context.Background(), en.Digest) {
			t.Fatal("the refill mark is not the digest's")
		}
		if _, err := e.storedDocument(Request{}, time.Time{}, en, CacheStatus{}).Bytes(ctx); !items.ContentLost(err) {
			t.Fatalf("under its own refill: %v", err)
		}
		// An outage of the store is no lost object: it is answered as it is, and nothing is filled.
		bs.err = errs.E(errs.Unavailable, errs.CodeObjectStoreUnavail, "outage")
		if _, err := e.storedDocument(Request{}, time.Time{}, en, CacheStatus{}).Bytes(context.Background()); items.ContentLost(err) {
			t.Fatalf("an outage: %v", err)
		}
	})
}

// lostAndAway is lostBlobs behind an object store that takes nothing: what is fetched again is answered and not stored.
type lostAndAway struct{ *lostBlobs }

func (lostAndAway) Commit(ctx context.Context, sp *blob.Spooled, link blob.LinkFunc) (blob.CommitResult, error) {
	return storeAway{}.Commit(ctx, sp, link)
}

// noFill is a populate check that refuses every fill.
type noFill struct{ mayPopulate }

func (noFill) May(context.Context) bool { return false }

// TestR_REPO_025_AReadOfALostDocumentAnswersItsOwnRequest: what a read of a stored document answers when its object is lost is marked as
// the reading request's own (errs.IsOwn), whichever step of that request answered it, and reads as it did without the mark. An error of
// the object store that is no loss is not marked: it is anyone's. A loopback upstream, bodies of bytes; milliseconds.
func TestR_REPO_025_AReadOfALostDocumentAnswersItsOwnRequest(t *testing.T) {
	w := newRefusedWorld(t)
	w.body = []byte("{}")
	bs := &lostBlobs{err: object.ErrNotFound}
	w.e.o.Blobs = lostAndAway{bs}
	en := entry{Digest: [32]byte{7}, Size: 2}
	ctx := context.Background()
	request := func(set func(*Request)) Request {
		rq := w.artifact("pkg/index.json")
		rq.Kind, rq.Adapter = Metadata, refusingAdapter{}
		if set != nil {
			set(&rq)
		}
		return rq
	}
	reads := map[string]func(*Document) error{
		"Bytes": func(d *Document) error { _, err := d.Bytes(ctx); return err },
		"Open":  func(d *Document) error { _, err := d.Open(ctx); return err },
		"OpenRange": func(d *Document) error {
			_, err := d.OpenRange(ctx, 0, 1)
			return err
		},
	}
	for _, c := range []struct {
		name   string
		rq     Request
		err    error
		status int
		code   string
		retry  time.Duration
		shared bool
	}{
		{"a request answered from the cache alone", request(func(rq *Request) { rq.Mode = OnlyIfCached }), object.ErrNotFound, 503, errs.CodeContentUnavailable, lostRetry, false},
		{"one that finds every copy damaged", request(func(rq *Request) { rq.Mode = CacheView }), blob.ErrCorrupt, 500, errs.CodeBlobUnreadable, 0, false},
		{"a caller who may not fill", request(func(rq *Request) { rq.Populate = noFill{} }), object.ErrNotFound, 403, errs.CodePopulateNotPermitted, 0, false},
		{"an upstream that serves another document now", request(nil), object.ErrNotFound, 503, errs.CodeContentUnavailable, changedRetry, false},
		{"an object store that does not answer", request(nil), errs.E(errs.Unavailable, errs.CodeObjectStoreUnavail, "outage", errs.WithRetryAfter(time.Second)), 503, errs.CodeObjectStoreUnavail, time.Second, true},
	} {
		for how, read := range reads {
			bs.err = c.err
			err := read(w.e.storedDocument(c.rq, time.Time{}, en, CacheStatus{}))
			if ee, ok := errs.As(err); !ok || ee.Status() != c.status || ee.Code != c.code || ee.RetryAfter != c.retry {
				t.Errorf("%s, %s: %v, want %d %s after %s", c.name, how, err, c.status, c.code, c.retry)
			}
			if errs.IsOwn(err) == c.shared {
				t.Errorf("%s, %s: own %t", c.name, how, errs.IsOwn(err))
			}
		}
	}

	// A copy found damaged while it is read; the end of a whole one is no error of anybody.
	for at, own := range map[error]bool{blob.ErrCorrupt: true, io.EOF: false, errs.E(errs.Unavailable, errs.CodeObjectStoreUnavail, "outage"): false} {
		s := &storedStream{ctx: ctx, rc: io.NopCloser(iotest.ErrReader(at))}
		if _, err := s.Read(make([]byte, 1)); errs.IsOwn(err) != own || !errors.Is(err, at) || at == io.EOF && err != io.EOF { //nolint:errorlint // a reader ends with io.EOF itself
			t.Errorf("a stream that ends with %v: %v, own %t", at, err, errs.IsOwn(err))
		}
	}
}

// TestR_STOR_036_AStoredDocumentsReadTheStoreBreaksOffIsTheStoresOutage: a transport error in the middle of a stored document's read is
// 503 object_store_unavailable with Retry-After, the store's and not the reading request's own, whole or as a stream; an error that has a
// kind, and the end of the request, stay what they are. Milliseconds, no data.
func TestR_STOR_036_AStoredDocumentsReadTheStoreBreaksOffIsTheStoresOutage(t *testing.T) {
	ctx := context.Background()
	broke := errors.New("read tcp: connection reset by peer")
	reads := map[string]func(error) error{
		"read whole": func(at error) error { return storedBytesError(ctx, at) },
		"as a stream": func(at error) error {
			_, err := (&storedStream{ctx: ctx, rc: io.NopCloser(iotest.ErrReader(at))}).Read(make([]byte, 1))
			return err
		},
	}
	for how, read := range reads {
		err := read(broke)
		ee, ok := errs.As(err)
		if !ok || ee.Status() != 503 || ee.Code != errs.CodeObjectStoreUnavail || ee.RetryAfter <= 0 || !errors.Is(err, broke) || errs.IsOwn(err) {
			t.Errorf("%s: %v, want 503 object_store_unavailable with Retry-After", how, err)
		}
		for _, stays := range []error{context.Canceled, context.DeadlineExceeded, errs.E(errs.Unavailable, errs.CodeServerBusy, "busy")} {
			if got := read(stays); got != stays { //nolint:errorlint // the error itself, not one that wraps it
				t.Errorf("%s: %v became %v", how, stays, got)
			}
		}
	}
}
