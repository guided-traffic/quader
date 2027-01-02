package proxy

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/blob/object"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/uploads"
	"github.com/guided-traffic/quader/internal/workmem"
)

// An object store that is full passes a miss to its client as one that does not answer does (R-REPO-025 "Object store unavailable or full").
// The engine of the large-file tests; bodies of 400 KB and 4 bytes.

// storeFull is the error of a write a full object store refuses.
func storeFull() error {
	return blob.MapStoreError(&object.StoreError{Kind: object.KindFull, Connection: "main", Code: "XMinioStorageFull", Status: http.StatusInsufficientStorage})
}

// refusingItems is an item store whose every commit fails with err.
type refusingItems struct {
	*spoolingItems
	err error
}

func (r refusingItems) Commit(context.Context, items.CommitSpec) (items.CommitResult, error) {
	return items.CommitResult{}, r.err
}

// missed is what became of a client's GET of a missing artifact.
type missed struct {
	got  int   // the bytes its client has: of a refused body at most all but the withheld tail, since its client may be behind the fetch
	err  error // the answer before the status line
	cut  error // why the answer was cut, nil for a whole one
	log  *AttemptLog
	told bool // told uncounted
}

// miss runs a GET of path, with changes of the request, to its end.
func (w *largeWorld) miss(path string, with func(*Request, *http.Request)) missed {
	r := httptest.NewRequest(http.MethodGet, "/"+path, nil)
	rq := w.artifact(path)
	rq.Serve = func(context.Context, http.ResponseWriter, items.Item) error { return nil }
	rq.Arriving = arrivingAnswer(r)
	var m missed
	rq.Uncounted = func(context.Context) { m.told = true }
	if with != nil {
		with(&rq, r)
	}
	cw := &clientWriter{header: http.Header{}}
	w.reader = cw
	ctx := WithAttemptLog(context.Background())
	m.log = AttemptLogOf(ctx)
	func() {
		defer func() { _ = recover() }() // an answer that is cut ends with http.ErrAbortHandler
		m.err = w.e.fetchArtifact(ctx, rq, cw, r, false)
	}()
	m.got, _ = cw.got()
	m.cut = m.log.Cut()
	return m
}

const (
	fullBig  = 400_000
	fullTiny = 4
)

func newFullWorld(t *testing.T) *largeWorld {
	t.Helper()
	return newLargeWorld(t, func(rw http.ResponseWriter, r *http.Request) {
		n := fullBig
		if strings.HasPrefix(r.URL.Path, "/tiny") {
			n = fullTiny
		}
		rw.Header().Set("Content-Length", strconv.Itoa(n))
		_, _ = rw.Write(bodyOf(n))
	})
}

// fullPaths are a body its client reads while it arrives and one that fits in the withheld tail, which waits for the commit.
func fullPaths() map[string]int { return map[string]int{"pkg/a.tgz": fullBig, "tiny/b.txt": fullTiny} }

// storeErrors are the two ways the object store takes nothing.
func storeErrors() map[string]error {
	return map[string]error{"unavailable": blob.MapStoreError(object.ErrCircuitOpen), "full": storeFull()}
}

func TestR_REPO_025_AMissTheObjectStoreDoesNotTakeReachesItsClientWhole(t *testing.T) {
	w := newFullWorld(t)
	for path, size := range fullPaths() {
		for name, refused := range storeErrors() {
			w.e.o.Items = refusingItems{w.items, refused}
			m := w.miss(path, nil)
			if m.got != size || m.err != nil || m.cut != nil {
				t.Errorf("%s, the store %s: the client has %d of %d bytes (error %v, cut by %v)", path, name, m.got, size, m.err, m.cut)
			}
			if !errors.Is(m.log.Unstored(), refused) {
				t.Errorf("%s, the store %s: the record says %v of a file that is not stored", path, name, m.log.Unstored())
			}
		}
	}
}

// What decides before the last bytes leave decides on a full store too: a digest the gate refuses is cut, and a held fill whose gate
// answers pending gets that answer and no byte.
func TestR_MAL_013_TheGateOfABodyDecidesOnAFullStore(t *testing.T) {
	w := newFullWorld(t)
	infected := errs.E(errs.Forbidden, errs.CodeMalwareFound, "The digest is known infected.")
	pending := errs.E(errs.Unavailable, errs.CodeMalwareCheckPending, "The file is still being checked.")
	for name, refused := range storeErrors() {
		w.e.o.Items = refusingItems{w.items, refused}
		for path, size := range fullPaths() {
			m := w.miss(path, func(rq *Request, _ *http.Request) {
				rq.BodyGate = func(context.Context, [32]byte) error { return infected }
			})
			if want := max(size-withheldTail, 0); m.got > want || errs.KindOf(errors.Join(m.err, m.cut)) != errs.Forbidden {
				t.Errorf("infected, %s, the store %s: %d bytes, error %v, cut by %v; want at most %d bytes and the gate's refusal", path, name, m.got, m.err, m.cut, want)
			}
			m = w.miss(path, func(rq *Request, _ *http.Request) {
				rq.HoldFill, rq.BodyGate = true, func(context.Context, [32]byte) error { return pending }
			})
			if ee, ok := errs.As(m.err); m.got != 0 || !ok || ee.Code != errs.CodeMalwareCheckPending {
				t.Errorf("held, %s, the store %s: %d bytes and %v, want none and the gate's pending answer", path, name, m.got, m.err)
			}
		}
	}
}

// A quota and the capacity guard refuse the file itself, with the code of a full store and no error of it: nothing is passed on.
func TestR_STOR_029_ARefusalThatIsNotTheObjectStoresPassesNothingOn(t *testing.T) {
	w := newFullWorld(t)
	for _, scope := range []string{"project", "system"} {
		w.e.o.Items = refusingItems{w.items, errs.E(errs.InsufficientStorage, errs.CodeQuotaExceeded, "refused", errs.WithExtension("scope", scope))}
		for path, size := range fullPaths() {
			m := w.miss(path, nil)
			if want := max(size-withheldTail, 0); m.got > want || errs.KindOf(errors.Join(m.err, m.cut)) != errs.InsufficientStorage || m.log.Unstored() != nil {
				t.Errorf("scope %s, %s: %d bytes, error %v, cut by %v; want at most %d bytes and the refusal", scope, path, m.got, m.err, m.cut, want)
			}
		}
	}
}

// A request that only the stored file answers gets the store's own error before its first byte: the retryable 503 of an outage, or the 507
// of a full store, which no wait mends. So does the refill of a lost item.
func TestR_REPO_025_ARequestThatOnlyTheStoredFileAnswersGetsTheStoresError(t *testing.T) {
	w := newFullWorld(t)
	for name, refused := range storeErrors() {
		w.e.o.Items = refusingItems{w.items, refused}
		code, retries := errs.CodeObjectStoreUnavail, true
		if name == "full" {
			code, retries = errs.CodeQuotaExceeded, false
		}
		check := func(what string, got int, err error) {
			ee, ok := errs.As(err)
			if got != 0 || !ok || ee.Code != code || (ee.RetryAfter > 0) != retries {
				t.Errorf("%s, the store %s: %d bytes and %v, want %s, with a Retry-After: %v", what, name, got, err, code, retries)
			}
		}
		m := w.miss("pkg/a.tgz", func(rq *Request, r *http.Request) {
			r.Header.Set("Range", "bytes=0-9")
			rq.Arriving = nil
		})
		check("a part", m.got, m.err)

		r, cw := httptest.NewRequest(http.MethodGet, "/pkg/a.tgz", nil), &clientWriter{header: http.Header{}}
		rq := w.artifact("pkg/a.tgz")
		rq.Serve = func(context.Context, http.ResponseWriter, items.Item) error { return nil }
		err := w.e.refillArtifact(context.Background(), rq, cw, r, items.Item{ContentStatus: "missing"})
		got, _ := cw.got()
		check("the refill of a lost item", got, err)
	}
}

// refreshed is a request for a document of two bytes that the upstream serves, asked with the stored copy held, on a store that refuses
// the write for refused.
func (w *largeWorld) refreshed(ctx context.Context, refused error, held heldCopy) (*Document, error) {
	w.e.o.Blobs = storeAway{err: refused}
	rq := Request{
		Remote: w.rem, Path: "index", Kind: Metadata, Populate: mayPopulate{},
		Adapter: chargingAdapter{prepare: func(context.Context) error { return nil }},
	}
	st := &reqState{role: roleLeader}
	res, end := w.e.collapse(ctx, rq, st)
	return w.e.metadataAnswer(ctx, rq, st, held, res, end)
}

func newDocumentWorld(t *testing.T) *largeWorld {
	t.Helper()
	return newLargeWorld(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("{}")) })
}

// A document of which nothing is stored is served when the store does not take it, and the attempt's record keeps the store's error.
func TestR_STOR_036_ADocumentTheObjectStoreDoesNotTakeIsServed(t *testing.T) {
	w := newDocumentWorld(t)
	for name, refused := range storeErrors() {
		ctx := WithAttemptLog(t.Context())
		doc, err := w.refreshed(ctx, refused, heldCopy{})
		if err != nil || doc.Status.Stored || doc.Status.Stale || doc.Bytes == nil {
			t.Fatalf("the store %s: %+v, %v; want the upstream's document, unstored", name, doc, err)
		}
		if b, err := doc.Bytes(ctx); err != nil || string(b) != "{}" {
			t.Errorf("the store %s: %q, %v", name, b, err)
		}
		want, _ := errs.As(refused)
		if ee, ok := errs.As(AttemptLogOf(ctx).Unrenewed()); !ok || ee.Code != want.Code || ee.Kind != want.Kind {
			t.Errorf("the store %s: the record says %v, want %s", name, AttemptLogOf(ctx).Unrenewed(), want.Code)
		}
	}
}

// A document past its period is the stored one on a full store, which still reads, while cache.maxStaleSeconds allows it: the rows of its
// format describe that copy. Past the bound, and in an outage, it is the upstream's, unstored. Nothing is written either way.
func TestR_STOR_036_ARefreshedDocumentOnAFullStoreIsTheStoredOne(t *testing.T) {
	w := newDocumentWorld(t)
	w.rem.Settings.Cache.MaxStaleSeconds = 60
	for _, c := range []struct {
		store  string
		past   time.Duration
		stored bool
	}{
		{"full", 30 * time.Second, true},
		{"full", 2 * time.Minute, false},
		{"unavailable", 30 * time.Second, false},
	} {
		ctx := WithAttemptLog(t.Context())
		held := heldCopy{en: entry{Kind: entryMetadata, TTL: -c.past}, found: true, doc: func(cs CacheStatus) *Document {
			return &Document{Status: cs, Stale: cs.Stale, Bytes: func(context.Context) ([]byte, error) { return []byte("stored"), nil }}
		}}
		doc, err := w.refreshed(ctx, storeErrors()[c.store], held)
		if err != nil {
			t.Fatalf("the store %s, %v past the period: %v", c.store, c.past, err)
		}
		want := "{}"
		if c.stored {
			want = "stored"
		}
		if b, _ := doc.Bytes(ctx); string(b) != want || doc.Status.Stale != c.stored || doc.Status.Stored {
			t.Errorf("the store %s, %v past the period: %q with the status %+v, want %q", c.store, c.past, b, doc.Status, want)
		}
		cause, _ := errs.As(storeErrors()[c.store])
		if ee, ok := errs.As(AttemptLogOf(ctx).Unrenewed()); !ok || ee.Code != cause.Code {
			t.Errorf("the store %s: the record says %v, want %s", c.store, AttemptLogOf(ctx).Unrenewed(), cause.Code)
		}
	}
}

// TestR_REPO_025_AnUntakenDocumentCarriesTheRefusalOfWhatItsRowsWouldSay: the document that is served unstored and the stored copy that
// answers in its place both carry it: on a full store 507 quota_exceeded without Retry-After, in an outage 503 object_store_unavailable
// with one of 5 s, for the walk of a virtual repository a member's failure; a document that was stored carries none. Unit, milliseconds,
// two bytes.
func TestR_REPO_025_AnUntakenDocumentCarriesTheRefusalOfWhatItsRowsWouldSay(t *testing.T) {
	w := newDocumentWorld(t)
	w.rem.Settings.Cache.MaxStaleSeconds = 60
	held := heldCopy{en: entry{Kind: entryMetadata, TTL: -time.Second}, found: true, doc: func(cs CacheStatus) *Document { return &Document{Status: cs} }}
	for name, c := range map[string]struct {
		store string
		held  heldCopy
		kind  errs.Kind
		code  string
		retry time.Duration
	}{
		"full, nothing stored":        {"full", heldCopy{}, errs.InsufficientStorage, errs.CodeQuotaExceeded, 0},
		"full, a stored copy":         {"full", held, errs.InsufficientStorage, errs.CodeQuotaExceeded, 0},
		"unavailable, nothing stored": {"unavailable", heldCopy{}, errs.Unavailable, errs.CodeObjectStoreUnavail, 5 * time.Second},
	} {
		doc, err := w.refreshed(t.Context(), storeErrors()[c.store], c.held)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		e, ok := errs.As(doc.NotStored)
		if !ok || e.Kind != c.kind || e.Code != c.code || e.RetryAfter != c.retry || !errs.IsMemberFailure(doc.NotStored) || !strings.Contains(e.Detail, "could not store the document") {
			t.Errorf("%s: %+v, want %s", name, e, c.code)
		}
	}
	if d := w.e.fetchedDocument(t.Context(), Request{Remote: w.rem}, &reqState{}, held, flightResult{doc: &Document{}}); d.NotStored != nil {
		t.Errorf("a stored document carries %v", d.NotStored)
	}
}

// TestR_REPO_043_TheAddressesOfAnUnstoredDocumentAreWrittenOnceAMinute: a replica that recorded the addresses of a document the object store
// did not take writes them again after a minute, for another digest, and for another address of the repository at once, and remembers a
// bounded number of documents. Unit, microseconds.
func TestR_REPO_043_TheAddressesOfAnUnstoredDocumentAreWrittenOnceAMinute(t *testing.T) {
	var a addedMaps
	now, k := time.Now(), addedMap{repo: 1, upstream: "https://a.example.org/", path: "index"}
	a.learn(k, now)
	other, moved := k, k
	other.digest[0], moved.upstream = 1, "https://b.example.org/"
	if !a.known(k, now.Add(addedMapPeriod-1)) || a.known(k, now.Add(addedMapPeriod)) || a.known(other, now) || a.known(moved, now) {
		t.Error("the addresses are known for another time or document than they were recorded for")
	}
	for i := range maxAddedMaps + 1 {
		a.learn(addedMap{repo: int64(i)}, now)
	}
	if len(a.at) > maxAddedMaps {
		t.Errorf("%d documents are remembered", len(a.at))
	}
}

// roomFor is the memory guard of a request that has room for n bytes.
type roomFor struct {
	n, held int64
	refused error
}

func (r *roomFor) ChargeWork(_ context.Context, n int64) (func(), error) {
	if r.held+n > r.n {
		return nil, r.refused
	}
	r.held += n
	return func() { r.held -= n }, nil
}

// The bytes of a document that is not stored are in memory, so whoever reads them is charged the document's size as for a stored one:
// a request without room gets the guard's refusal. A stream gives its charge back when it is closed.
func TestR_STOR_036_AnUnstoredDocumentIsChargedToItsReader(t *testing.T) {
	w := newDocumentWorld(t)
	doc, err := w.refreshed(t.Context(), storeFull(), heldCopy{})
	if err != nil {
		t.Fatal(err)
	}
	refused := errs.E(errs.Unavailable, errs.CodeServerBusy, "no room")
	reads := map[string]func(context.Context) (io.ReadCloser, error){
		"Bytes": func(ctx context.Context) (io.ReadCloser, error) {
			b, err := doc.Bytes(ctx)
			return io.NopCloser(bytes.NewReader(b)), err
		},
		"Open":      doc.Open,
		"OpenRange": func(ctx context.Context) (io.ReadCloser, error) { return doc.OpenRange(ctx, 1, 1) },
	}
	for name, read := range reads {
		if _, err := read(workmem.With(t.Context(), &roomFor{n: 1, refused: refused})); !errors.Is(err, refused) {
			t.Errorf("%s without room: %v, want the guard's refusal", name, err)
		}
		room := &roomFor{n: 2, refused: refused}
		rc, err := read(workmem.With(t.Context(), room))
		if err != nil || room.held != 2 {
			t.Errorf("%s with room: %v, %d bytes charged, want 2", name, err, room.held)
			continue
		}
		if b, err := io.ReadAll(rc); err != nil || !strings.HasSuffix("{}", string(b)) || len(b) == 0 {
			t.Errorf("%s: %q, %v", name, b, err)
		}
		if _ = rc.Close(); name != "Bytes" && room.held != 0 {
			t.Errorf("%s: %d bytes are charged after the close", name, room.held)
		}
	}
}

// A body whose length the upstream does not announce is held until it is stored, so nobody has it where the store does not take it: its
// client gets the store's error, and the download's record does not say that the file went anywhere.
func TestR_OPS_049_ABodyOfUnknownLengthTheStoreDoesNotTakeIsNotSaidToBeDelivered(t *testing.T) {
	w := newLargeWorld(t, func(rw http.ResponseWriter, _ *http.Request) {
		_ = http.NewResponseController(rw).Flush()
		_, _ = rw.Write(bodyOf(fullTiny))
	})
	var failure *remotecuration.Failure
	w.e.o.Downloads = endingTracker{func(_ string, f *remotecuration.Failure) { failure = f }}
	for name, refused := range storeErrors() {
		w.e.o.Items = refusingItems{w.items, refused}
		m, want := w.miss("pkg/a.tgz", nil), errs.CodeObjectStoreUnavail
		if name == "full" {
			want = errs.CodeQuotaExceeded
		}
		if ee, ok := errs.As(m.err); m.got != 0 || !ok || ee.Code != want || m.log.Unstored() != nil {
			t.Errorf("the store %s: %d bytes and %v, a file passed on for %v; want the store's error alone", name, m.got, m.err, m.log.Unstored())
		}
		if failure == nil || failure.Code != want || strings.Contains(failure.Detail, "client") {
			t.Errorf("the store %s: recorded with %+v, want the store's refusal, which names no client", name, failure)
		}
	}
}

// A background fill exists to store: on a full store it ends with the store's 507, which its queue does not repeat, and no gate is asked.
func TestR_REPO_025_ABackgroundFillOnAFullStoreIsNotRepeated(t *testing.T) {
	w := newFullWorld(t)
	w.e.o.Items = refusingItems{w.items, storeFull()}
	var failure *remotecuration.Failure
	ended := make(chan struct{})
	w.e.o.Downloads = endingTracker{func(_ string, f *remotecuration.Failure) { failure = f; close(ended) }}
	rq := w.artifact("pkg/a.tgz")
	rq.Priority, rq.Ceiling = PriorityBackground, 1
	rq.BodyGate = func(context.Context, [32]byte) error { t.Error("the gate was asked"); return nil }
	_, err := w.e.Fill(context.Background(), rq)
	if ee, ok := errs.As(err); !ok || ee.Status() != http.StatusInsufficientStorage || ee.Code != errs.CodeQuotaExceeded || ee.RetryAfter != 0 {
		t.Fatalf("the fill returned %v, want the 507 of the full store", err)
	}
	if d := Describe(context.Background(), err); d.Recourse(false) != remotecuration.RetryRepeats || d.Class != remotecuration.ClassStorage {
		t.Fatalf("the failure %+v is repeated", d)
	}
	<-ended
	if failure == nil || failure.Code != errs.CodeQuotaExceeded || strings.Contains(failure.Detail, "client") {
		t.Fatalf("the download is recorded with %+v, want the store's refusal, which names no client", failure)
	}
}

// unstoredFill is a staged fill whose body was read to its end past a part the object store did not take for err.
type unstoredFill struct {
	hashedFill
	err  error
	kept bool
	ends *stageEnds
}

func (f *unstoredFill) Unstored() error                                  { return f.err }
func (f *unstoredFill) Commit(context.Context, uploads.CommitFunc) error { return f.err }
func (f *unstoredFill) Keep()                                            { f.ends.keeping(); f.kept = true }

func (f *unstoredFill) Close() error { f.ends.kept <- f.kept; return nil }

// stageEnds is what became of the stages of a world's unstored fills: whether each was kept when it was closed, in their order. keeping
// runs while one is being kept, and begun once the first part has arrived, before the one the store refuses.
type stageEnds struct {
	kept           chan bool
	keeping, begun func()
}

// stagesRefused makes w stage files above 64 KiB, with a window of window bytes, in a store that refuses the second part for refused, as
// [uploads.Service.StageFill] then ends.
func (w *largeWorld) stagesRefused(window int64, refused error) *stageEnds {
	ends := &stageEnds{kept: make(chan bool, 16), keeping: func() {}, begun: func() {}}
	w.e.o.Spool, w.e.o.Config.StagedFills.ReadWindow = w.items.spool, config.ByteSize(window)
	w.e.o.Stager = windowStager{partStager{part: 64 << 10}, nil}
	w.e.stageFill = func(_ context.Context, body io.Reader, o uploads.FillOptions) (stagedFill, error) {
		h := blob.NewHasher()
		if _, err := io.CopyN(h, body, 64<<10); err != nil {
			return nil, err
		}
		ends.begun()
		if _, err := io.CopyN(h, body, 64<<10); err != nil {
			return nil, err
		}
		if !o.ReadOn {
			return nil, refused
		}
		if _, err := io.Copy(h, body); err != nil {
			return nil, err
		}
		return &unstoredFill{hashedFill: hashedFill{blob.Hashed(h.Digests())}, err: refused, ends: ends}, nil
	}
	return ends
}

// A file above one part goes on to its client when a part is refused: written by the fetch, or read from the window. The gate decides
// before the last bytes leave, also where the address fixes the digest; a part is answered from the window, and without one, as a held
// file, by the store's own error before its first byte. The stage stays for the next fill only of a body that passed, and is seen to once the
// client has all of it, since a store that does not answer takes its time; one refused for its digest or by the gate is left to be aborted.
func TestR_STOR_118_AStagedFileAPartOfWhichIsRefusedReachesItsClientWhole(t *testing.T) {
	sum := sha256.Sum256(bodyOf(fullBig))
	infected := errs.E(errs.Forbidden, errs.CodeMalwareFound, "The digest is known infected.")
	for name, refused := range storeErrors() {
		for _, window := range []int64{0, 128 << 10} {
			w := newFullWorld(t)
			ends := w.stagesRefused(window, refused)
			ends.keeping = func() {
				waitFor(t, func() bool { n, _ := w.reader.got(); return n == fullBig })
			}
			var failure *remotecuration.Failure
			w.e.o.Downloads = endingTracker{func(_ string, f *remotecuration.Failure) { failure = f }}
			for _, fixed := range []bool{false, true} {
				with := func(gate error) func(*Request, *http.Request) {
					return func(rq *Request, _ *http.Request) {
						if fixed {
							rq.Expected, rq.DigestFixed, rq.AlwaysVerify = Digests{SHA256: sum[:]}, true, true
						}
						rq.BodyGate = func(context.Context, [32]byte) error { return gate }
					}
				}
				m := w.miss("pkg/a.tgz", with(nil))
				if m.got != fullBig || m.err != nil || m.cut != nil || !errors.Is(m.log.Unstored(), refused) {
					t.Errorf("the store %s, a window of %d: %d of %d bytes (error %v, cut by %v, unstored for %v)", name, window, m.got, fullBig, m.err, m.cut, m.log.Unstored())
				}
				if !<-ends.kept {
					t.Errorf("the store %s, a window of %d: the stage of an accepted body is not kept", name, window)
				}
				if want, _ := errs.As(refused); failure == nil || failure.Code != want.Code || !strings.Contains(failure.Detail, "went to its client unstored.") {
					t.Errorf("the store %s, a window of %d: recorded with %+v", name, window, failure)
				}
				m = w.miss("pkg/a.tgz", with(infected))
				if m.got > fullBig-withheldTail || errs.KindOf(errors.Join(m.err, m.cut)) != errs.Forbidden {
					t.Errorf("infected, the store %s, a window of %d: %d bytes, error %v, cut by %v", name, window, m.got, m.err, m.cut)
				}
				if <-ends.kept {
					t.Errorf("infected, the store %s, a window of %d: the stage is kept", name, window)
				}
			}
			m := w.miss("pkg/a.tgz", func(rq *Request, _ *http.Request) {
				other := sha256.Sum256(nil)
				rq.Expected, rq.DigestFixed, rq.AlwaysVerify = Digests{SHA256: other[:]}, true, true
			})
			if m.got > fullBig-withheldTail || errs.KindOf(errors.Join(m.err, m.cut)) != errs.UpstreamFailed || <-ends.kept {
				t.Errorf("another digest, the store %s, a window of %d: %d bytes, error %v, cut by %v; want a refusal and no stage kept", name, window, m.got, m.err, m.cut)
			}
			ends.keeping = func() {}
			for what, with := range map[string]func(*Request, *http.Request){
				"a part": func(rq *Request, r *http.Request) {
					r.Header.Set("Range", "bytes=0-999")
					rq.Arriving = arrivingAnswer(r)
				},
				"a held file": func(rq *Request, _ *http.Request) { rq.HoldFill = true },
			} {
				ends.begun = func() {}
				if what == "a part" && window > 0 { // who comes after the window has passed gets the store's error
					ends.begun = func() {
						waitFor(t, func() bool { n, _ := w.reader.got(); return n == 1000 })
					}
				}
				m := w.miss("pkg/a.tgz", with)
				if what == "a part" && window > 0 {
					<-ends.kept // the stage has ended, so its hook asks this reader alone
					if m.got != 1000 || m.err != nil || m.cut != nil {
						t.Errorf("a part from the window, the store %s: %d bytes, error %v, cut by %v", name, m.got, m.err, m.cut)
					}
					continue
				}
				got, _ := errs.As(m.err)
				if want, _ := errs.As(refused); m.got != 0 || got == nil || got.Code != want.Code || got.RetryAfter != want.RetryAfter {
					t.Errorf("%s, the store %s, a window of %d: %d bytes and %v, want none and the store's error", what, name, window, m.got, m.err)
				}
			}
		}
	}
}

// A background fill of a file above one part ends at the part a full store refuses: the flight keeps no failure, so a client that waited
// fetches for itself. A client's fill nobody reads ends with the store's error.
func TestR_REPO_025_ABackgroundFillEndsAtThePartAFullStoreRefuses(t *testing.T) {
	w, refused := newFullWorld(t), storeFull()
	w.stagesRefused(0, refused)
	rq := w.artifact("pkg/a.tgz")
	rq.Priority, rq.Ceiling = PriorityBackground, 1
	if _, err := w.e.Fill(context.Background(), rq); !object.IsFull(err) {
		t.Errorf("the background fill ended with %v", err)
	}
	if res := (&fetcher{e: w.e, rq: rq}).bodyFailure(context.Background(), refused, new(atomic.Bool)); res.err != nil || res.unstored == nil || res.sent {
		t.Errorf("a background fill's flight ends %+v", res)
	}
	if res := (&fetcher{e: w.e, rq: w.artifact("pkg/a.tgz")}).bodyFailure(context.Background(), refused, new(atomic.Bool)); !object.IsFull(res.err) {
		t.Errorf("a client's flight ends %+v", res)
	}
}
