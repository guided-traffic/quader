package proxy

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/remotecuration"
)

// A replica remembers that Quader refused what an upstream sent (R-REPO-040, Q-REPO-744), and a client's refused fetch is a failed
// download (R-CUR-011, Q-REPO-745), at the unit tier: a loopback upstream that counts its GETs, a real spool, bodies of 80 KiB, and a
// clock the test moves; about 0.2 s in all.

const refusedSize = 80 << 10

// refusingAdapter is a format that refuses at the step a test names: its answer's check, a reader around the body, the fill hook or a
// document's preparation.
type refusingAdapter struct {
	sharingAdapter
	accept, read, prepare error
	hook                  func() error
	streams               bool
	// reads is how many bytes of the body the answer's check reads before it answers accept.
	reads int64
}

func (a refusingAdapter) InspectsFill(string) bool { return a.hook != nil }
func (a refusingAdapter) StreamsFill(string) bool  { return a.streams }

func (a refusingAdapter) InspectFill(context.Context, string, *items.Spooled) (any, error) {
	return nil, a.hook()
}

func (a refusingAdapter) AcceptResponse(_ string, resp *http.Response) error {
	if a.read != nil {
		resp.Body = &refusingBody{ReadCloser: resp.Body, err: a.read}
	}
	if a.reads > 0 {
		_, _ = io.CopyN(io.Discard, resp.Body, a.reads)
	}
	return a.accept
}

func (a refusingAdapter) PrepareFill(context.Context, string, string, io.ReaderAt, int64) (Prepared, error) {
	return Prepared{}, a.prepare
}

// refusingBody is a format's reader that refuses a body at its end.
type refusingBody struct {
	io.ReadCloser
	err error
}

func (b *refusingBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	if err == io.EOF {
		err = b.err
	}
	return n, err
}

// refusedWorld is a [largeWorld] whose upstream counts its GETs and serves body, with a clock the test moves and the failed downloads
// the engine records.
type refusedWorld struct {
	*largeWorld
	gets   atomic.Int64
	now    time.Time
	body   []byte
	length bool
	// cut ends the connection after half of the announced body.
	cut bool
	rec *recordedFailures
	// client is the client of the last request.
	client *clientWriter
}

func newRefusedWorld(t *testing.T) *refusedWorld {
	t.Helper()
	w := &refusedWorld{now: time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC), body: bodyOf(refusedSize), length: true, rec: &recordedFailures{}}
	w.largeWorld = newLargeWorld(t, func(rw http.ResponseWriter, _ *http.Request) {
		w.gets.Add(1)
		if w.length {
			rw.Header().Set("Content-Length", strconv.Itoa(len(w.body)))
		} else {
			rw.(http.Flusher).Flush()
		}
		if w.cut {
			_, _ = rw.Write(w.body[:refusedSize/2])
			return // fewer bytes than announced: the server closes the connection
		}
		_, _ = rw.Write(w.body)
	})
	w.e.o.Now = func() time.Time { return w.now }
	w.e.o.ClientFailures = w.rec
	return w
}

// refusing is a client's request for a file whose fill hook answers err.
func (w *refusedWorld) refusing(err error) Request {
	rq := w.artifact("pkg/a.tgz")
	rq.Adapter = refusingAdapter{hook: func() error { return err }}
	return rq
}

// ask is one client's request: the error it reads, nil where it was served or its connection was cut.
func (w *refusedWorld) ask(t *testing.T, method string, rq Request) (got *errs.Error, cut bool) {
	t.Helper()
	var err error
	if rq.Kind == Metadata {
		_, err = w.e.Metadata(context.Background(), rq)
	} else {
		rq.Serve = func(context.Context, http.ResponseWriter, items.Item) error { return nil }
		w.client = &clientWriter{header: http.Header{}}
		func() {
			defer func() { cut = recover() != nil }()
			r := httptest.NewRequest(method, "/x", nil)
			rq.Arriving = arrivingAnswer(r)
			err = w.e.Artifact(context.Background(), rq, w.client, r)
		}()
	}
	got, _ = errs.As(err)
	return got, cut
}

func (w *refusedWorld) wantGets(t *testing.T, n int64, after string) {
	t.Helper()
	if got := w.gets.Load(); got != n {
		t.Errorf("%s: the upstream saw %d GETs, want %d", after, got, n)
	}
}

var (
	errRefusedContent = errs.E(errs.UpstreamFailed, errs.CodeContentRefused, "Quader refused the archive: entry \"a/x\" lies below the link \"a\".")
	errRefusedPackage = errs.E(errs.UpstreamFailed, errs.CodeUpstreamPackageMismatch, "The archive holds another package.")
	// errReaderRefused is a reader's refusal under the code a format's answer gives it.
	errReaderRefused = errs.E(errs.UpstreamFailed, errs.CodeUpstreamPackageMismatch, "The upstream served another package than the one asked for.",
		errs.WithCause(errs.E(errs.Invalid, "no_row", "a name stands twice")))
)

// R-REPO-040, R-REPO-041, R-CUR-011: of seven requests for a file Quader refused, one fetches where Quader's own rule or bound refused
// the bytes, two where another attempt repeats the refusal of the same bytes, and all seven where the refusal says nothing about the
// bytes. Every fetch that was refused is a client's failed download, a remembered answer is none.
func TestR_REPO_040_AFileQuaderRefusedIsNotFetchedAtEveryRequest(t *testing.T) {
	document := func(err error) func(*Request) {
		return func(rq *Request) { rq.Kind, rq.Adapter = Metadata, refusingAdapter{prepare: err} }
	}
	hook := func(err error) func(*Request) {
		return func(rq *Request) { rq.Adapter = refusingAdapter{hook: func() error { return err }} }
	}
	limited := func(rq *Request) {
		n := int64(refusedSize / 2)
		rq.Remote.Settings.Limits.MaxArtifactBytes = &n
	}
	wrong := sha256.Sum256([]byte("other bytes"))
	const (
		quader     = remotecuration.SideQuader
		upstreams  = remotecuration.SideUpstream
		refusedCls = remotecuration.ClassContentRefused
	)
	for _, c := range []struct {
		name     string
		set      func(*Request)
		unknown  bool // the upstream announces no length
		gets     int64
		recorded int
		class    remotecuration.FailureClass
		side     remotecuration.FailureSide
	}{
		{"a fill hook refuses the content", hook(errRefusedContent), false, 1, 1, refusedCls, quader},
		{"a fill hook refuses the content after it streamed", func(rq *Request) {
			rq.Adapter = refusingAdapter{streams: true, hook: func() error { return errRefusedContent }}
		}, false, 1, 1, refusedCls, quader},
		{"a format's reader refuses the content", func(rq *Request) { rq.Adapter = refusingAdapter{read: errRefusedContent} }, false, 1, 1, refusedCls, quader},
		{"a fill hook gives a reader's refusal a code of its own", hook(errReaderRefused), false, 1, 1, refusedCls, quader},
		{
			"a fill hook refuses by a rule of its own", hook(errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "Quader does not read this.", errs.WithOwnRule())),
			false, 1, 1, refusedCls, quader,
		},
		{"the answer's check reads the body and refuses it", func(rq *Request) {
			rq.Adapter = refusingAdapter{reads: refusedSize + 1, accept: errReaderRefused}
		}, false, 1, 1, refusedCls, quader},
		{"the answer's check refuses the body at its first bytes", func(rq *Request) {
			rq.Adapter = refusingAdapter{reads: 512, accept: errReaderRefused}
		}, false, 1, 1, refusedCls, quader},
		{"the size limit is crossed while the body is read", limited, true, 1, 1, remotecuration.ClassBound, quader},
		{"a document crosses a bound", document(errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "Too many versions.",
			errs.WithBound(errs.BoundModelLayers, 1, 2))), false, 1, 1, remotecuration.ClassBound, quader},

		{"the bytes are not the announced ones", func(rq *Request) {
			rq.Expected, rq.AlwaysVerify = Digests{SHA256: wrong[:]}, true
		}, false, 2, 2, remotecuration.ClassIntegrity, upstreams},
		{"a fill hook finds another package", hook(errRefusedPackage), false, 2, 2, remotecuration.ClassUpstreamUnexpected, upstreams},
		{"a fill hook fails with an error of no shape", hook(errors.New("no archive")), false, 2, 2, remotecuration.ClassUpstreamInvalid, upstreams},
		{"a format's reader finds another digest at the end", func(rq *Request) {
			rq.Adapter = refusingAdapter{read: errs.E(errs.UpstreamFailed, errs.CodeUpstreamIntegrityMismatch, "Not the stated SHA-256.")}
		}, false, 2, 2, remotecuration.ClassIntegrity, upstreams},
		{
			"a document the format cannot read", document(errs.E(errs.UpstreamFailed, errs.CodeNPMInvalidUpstreamDocument, "No document.")),
			false, 2, 2, remotecuration.ClassUpstreamInvalid, upstreams,
		},

		{"the answer's check reads the whole body and finds another package", func(rq *Request) {
			rq.Adapter = refusingAdapter{reads: refusedSize + 1, accept: errRefusedPackage}
		}, false, 2, 2, remotecuration.ClassUpstreamUnexpected, upstreams},
		{"the answer's check reads a part and finds another package", func(rq *Request) {
			rq.Adapter = refusingAdapter{reads: 512, accept: errRefusedPackage}
		}, false, 7, 7, remotecuration.ClassUpstreamUnexpected, upstreams},

		{
			"a fill hook cannot read a secret", hook(errs.E(errs.UpstreamFailed, errs.CodeUpstreamSecretUnavailable, "No secret.")), false, 7, 7,
			remotecuration.ClassConfiguration, quader,
		},
		{"a fill hook meets a quota", hook(errs.E(errs.UpstreamFailed, errs.CodeQuotaExceeded, "Full.")), false, 7, 7, remotecuration.ClassStorage, quader},
		{
			"a refusal that is no 502", hook(errs.E(errs.Unprocessable, "manifest_invalid", "No manifest.")), false, 7, 7,
			remotecuration.ClassUpstreamInvalid, upstreams,
		},
		{"a format's reader finds that the account has no access", func(rq *Request) {
			rq.Adapter = refusingAdapter{read: errs.E(errs.Forbidden, errs.CodeForbidden, "The model is gated.")}
		}, false, 7, 7, remotecuration.ClassUpstreamAuth, upstreams},
		{"an error inside Quader", hook(errs.E(errs.Internal, errs.CodeInternal, "x")), false, 7, 7, remotecuration.ClassInternal, quader},
		{"a fill hook cannot read the spool", hook(fmt.Errorf("read: %w", &fs.PathError{Op: "read", Path: "spool", Err: syscall.EIO})), false, 7, 7, remotecuration.ClassInternal, quader},
		{"a replica without room", hook(errs.E(errs.Unavailable, errs.CodeServerBusy, "Busy.")), false, 7, 0, "", ""},
		{
			"the format refuses the answer before its body", func(rq *Request) { rq.Adapter = refusingAdapter{accept: errRefusedContent} }, false, 7, 7,
			refusedCls, quader,
		},
		{"the answer only names another path", func(rq *Request) {
			rq.Adapter = refusingAdapter{accept: errs.E(errs.UpstreamFailed, errs.CodeUpstreamMoved, "It moved.", errs.WithCause(errs.ErrUpstreamMoved))}
		}, false, 7, 0, "", ""},
		{"the announced length is above the limit", limited, false, 7, 7, remotecuration.ClassBound, quader},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newRefusedWorld(t)
			w.length = !c.unknown
			rq := w.artifact("pkg/a.tgz")
			c.set(&rq)
			for i := range 7 {
				if got, cut := w.ask(t, http.MethodGet, rq); got == nil && !cut {
					t.Fatalf("request %d was served", i+1)
				}
			}
			w.wantGets(t, c.gets, "seven requests")
			if len(w.rec.got) != c.recorded {
				t.Fatalf("%d failed downloads, want %d", len(w.rec.got), c.recorded)
			}
			if c.recorded > 0 && (w.rec.got[0].Class != c.class || w.rec.got[0].Side != c.side) {
				t.Errorf("the failed download is of class %s, side %s; want %s, %s", w.rec.got[0].Class, w.rec.got[0].Side, c.class, c.side)
			}
			if w.items.commits.Load() != 0 {
				t.Error("a refused file was stored")
			}
		})
	}
}

// wrappingAdapter is a format that reads the body while it arrives and gives what it meets a code of its own: in the answer's check, or,
// where it streams, in a reader around the body that hands the transfer's failure on.
type wrappingAdapter struct {
	refusingAdapter
	stream bool
}

func (a wrappingAdapter) AcceptResponse(_ string, resp *http.Response) error {
	if a.stream {
		resp.Body = &refusingBody{ReadCloser: resp.Body, err: errRefusedContent}
		return nil
	}
	if _, err := io.ReadAll(resp.Body); err != nil {
		return errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The document could not be read.", errs.WithCause(err))
	}
	return errRefusedContent
}

// R-REPO-040, R-CUR-034: a transfer that ends before the announced length is the connection's failure, whatever a format that reads the
// body says of it: the next request asks the upstream again.
func TestR_REPO_040_ATransferThatBrokeOffIsNotRemembered(t *testing.T) {
	for name, stream := range map[string]bool{"a reader around the body": true, "the answer's check": false} {
		t.Run(name, func(t *testing.T) {
			w := newRefusedWorld(t)
			w.cut = true
			rq := w.artifact("pkg/a.tgz")
			rq.Adapter = wrappingAdapter{stream: stream}
			for range 2 {
				if got, cut := w.ask(t, http.MethodGet, rq); !cut && (got == nil || got.Code != errs.CodeUpstreamBodyShort) {
					t.Errorf("the client reads %v, want %s", got, errs.CodeUpstreamBodyShort)
				}
			}
			w.wantGets(t, 2, "two requests")
			if len(w.rec.got) != 2 || w.rec.got[0].Class != remotecuration.ClassNetwork || w.rec.got[0].Step != remotecuration.StepBody {
				t.Errorf("the failed downloads are %+v", w.rec.got)
			}
			w.cut = false
			w.ask(t, http.MethodGet, rq)
			w.ask(t, http.MethodGet, rq)
			w.wantGets(t, 3, "two requests for the whole file, which Quader refuses")
		})
	}
}

// clearedMisses says that no answer of an upstream asked before at counts, as an invalidation of scope negative or all does.
type clearedMisses struct{ at time.Time }

func (*clearedMisses) MetadataValid(int64, string, time.Time) bool { return true }
func (c *clearedMisses) NegativeValid(_ int64, _ string, sentAt time.Time) bool {
	return !c.at.After(sentAt)
}

// R-REPO-040, R-REPO-045: a remembered refusal ends five minutes after the refusal, however long the transfer took, and at once with a
// changed setting, other announced digests and an invalidation that covers the path; a background request never reads it.
func TestR_REPO_040_WhatEndsARememberedRefusal(t *testing.T) {
	t.Run("five minutes after it was decided", func(t *testing.T) {
		w := newRefusedWorld(t)
		rq := w.artifact("pkg/a.tgz")
		rq.Adapter = refusingAdapter{hook: func() error { w.now = w.now.Add(6 * time.Minute); return errRefusedContent }} // the transfer took 6 min
		w.ask(t, http.MethodGet, rq)
		w.now = w.now.Add(5*time.Minute - time.Second)
		w.ask(t, http.MethodGet, rq)
		w.wantGets(t, 1, "4 min 59 s after the refusal")
		w.now = w.now.Add(time.Second)
		w.ask(t, http.MethodGet, rq)
		w.wantGets(t, 2, "5 min after the refusal")
	})
	sum := sha256.Sum256(bodyOf(refusedSize))
	for _, c := range []struct {
		name string
		end  func(*refusedWorld, *Request)
	}{
		{"a changed setting", func(_ *refusedWorld, rq *Request) { rq.Remote.Repo.Version++ }},
		{"other announced digests", func(_ *refusedWorld, rq *Request) { rq.Expected = Digests{SHA256: sum[:]} }},
		{"an invalidation", func(w *refusedWorld, _ *Request) { w.e.o.Invalid = &clearedMisses{at: w.now.Add(time.Second)} }},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newRefusedWorld(t)
			w.e.o.Invalid = &clearedMisses{}
			rq := w.refusing(errRefusedContent)
			w.ask(t, http.MethodGet, rq)
			w.ask(t, http.MethodGet, rq)
			w.wantGets(t, 1, "before")
			c.end(w, &rq)
			w.ask(t, http.MethodGet, rq)
			w.wantGets(t, 2, "after "+c.name)
		})
	}
	t.Run("a background fill asks the upstream, and its refusal answers a client", func(t *testing.T) {
		w := newRefusedWorld(t)
		rq := w.refusing(errRefusedContent)
		bg := rq
		bg.Priority, bg.Ceiling = PriorityBackground, 1
		for n := range int64(2) {
			if _, err := w.e.Fill(context.Background(), bg); err == nil {
				t.Fatal("the refused file was filled")
			}
			w.wantGets(t, n+1, "a background fill")
		}
		if got, _ := w.ask(t, http.MethodGet, rq); got == nil || got.Code != errs.CodeContentRefused {
			t.Fatalf("the client reads %v", got)
		}
		w.wantGets(t, 2, "a client after the fill")
		if len(w.rec.got) != 0 {
			t.Errorf("%d failed downloads of a client that fetched nothing", len(w.rec.got))
		}
	})
}

// R-REPO-041: a refusal the upstream or a passing cause can end is asked again once, so a transfer damaged once is stored at the second
// request; the same bytes refused twice are remembered, also where each transfer takes minutes. A digest mismatch only the format's check
// sees is asked again at every request, since what the file is held to may have been renewed (Q-REPO-744); what the check refuses of the
// content is not.
func TestR_REPO_041_ARefusalThatMayPassIsAskedAgainOnce(t *testing.T) {
	t.Run("a transfer damaged once", func(t *testing.T) {
		w := newRefusedWorld(t)
		sum := sha256.Sum256(w.body)
		w.body[7] ^= 1
		rq := w.artifact("pkg/a.tgz")
		rq.Expected, rq.AlwaysVerify = Digests{SHA256: sum[:]}, true
		w.ask(t, http.MethodGet, rq)
		w.body[7] ^= 1
		w.ask(t, http.MethodGet, rq)
		if w.wantGets(t, 2, "the second request"); w.items.commits.Load() != 1 {
			t.Error("the whole file was not stored")
		}
	})
	t.Run("a hook that says ask again", func(t *testing.T) {
		w := newRefusedWorld(t)
		answer := error(errs.E(errs.UpstreamFailed, errs.CodeUpstreamFailed, "The listing is no longer at hand; ask again."))
		rq := w.artifact("pkg/a.tgz")
		rq.Adapter = refusingAdapter{hook: func() error { return answer }}
		w.ask(t, http.MethodGet, rq)
		answer = nil
		w.ask(t, http.MethodGet, rq)
		if w.wantGets(t, 2, "the second request"); w.items.commits.Load() != 1 {
			t.Error("the file was not stored")
		}
	})
	t.Run("a file the format holds to metadata that were renewed", func(t *testing.T) {
		w := newRefusedWorld(t)
		answer := error(errs.E(errs.UpstreamFailed, errs.CodeUpstreamIntegrityMismatch, "The file names another digest than the index."))
		rq := w.artifact("pkg/a.tgz.prov")
		rq.FormatChecked = true
		rq.Adapter = refusingAdapter{hook: func() error { return answer }}
		w.ask(t, http.MethodGet, rq)
		w.ask(t, http.MethodGet, rq)
		answer = nil
		w.ask(t, http.MethodGet, rq)
		if w.wantGets(t, 3, "the request after the metadata were renewed"); w.items.commits.Load() != 1 {
			t.Error("the file was not stored")
		}
	})
	t.Run("a file the format checks and refuses for its content", func(t *testing.T) {
		w := newRefusedWorld(t)
		rq := w.refusing(errRefusedContent)
		rq.FormatChecked = true
		w.ask(t, http.MethodGet, rq)
		w.ask(t, http.MethodGet, rq)
		w.wantGets(t, 1, "two requests")
	})
	t.Run("other bytes at every fetch", func(t *testing.T) {
		w := newRefusedWorld(t)
		rq := w.refusing(errRefusedPackage)
		for i := range 3 {
			w.body[0] = byte(i)
			w.ask(t, http.MethodGet, rq)
		}
		w.wantGets(t, 3, "three requests")
	})
	t.Run("two transfers of two minutes", func(t *testing.T) {
		w := newRefusedWorld(t)
		rq := w.artifact("pkg/a.tgz")
		rq.Adapter = refusingAdapter{hook: func() error { w.now = w.now.Add(2 * time.Minute); return errRefusedPackage }}
		for range 4 {
			w.ask(t, http.MethodGet, rq)
			w.now = w.now.Add(2 * time.Second)
		}
		w.wantGets(t, 2, "four requests")
	})
}

// R-REPO-040, R-REPO-047: the remembered answer is the refusal's own, with a sentence that says that it is an earlier fetch's and when
// the upstream is asked again, without a Retry-After; a HEAD gets it too, and a client whose first transfer was cut reads the reason.
func TestR_REPO_040_TheRememberedAnswerSaysWhatItIs(t *testing.T) {
	w := newRefusedWorld(t)
	rq := w.artifact("pkg/a.tgz")
	first := errs.E(errs.UpstreamFailed, errs.CodeContentRefused, errRefusedContent.Detail, errs.WithRetryAfter(time.Second), errs.WithCause(errors.New("why")))
	rq.Adapter = refusingAdapter{streams: true, hook: func() error {
		waitFor(t, func() bool { n, _ := w.client.got(); return n > 0 }) // the client has begun when the refusal comes
		return first
	}}
	if got, cut := w.ask(t, http.MethodGet, rq); !cut {
		t.Fatalf("the streamed transfer was not cut: %v", got)
	}
	w.now = w.now.Add(40 * time.Second)
	for _, method := range []string{http.MethodGet, http.MethodHead} {
		got, _ := w.ask(t, method, rq)
		if got == nil {
			t.Fatalf("%s: no refusal", method)
		}
		want := errRefusedContent.Detail + " This is the answer of a fetch 40 s ago; Quader asks the upstream again in 4 min 20 s."
		if got.Status() != http.StatusBadGateway || got.Code != errs.CodeContentRefused || got.Detail != want || got.RetryAfter != 0 {
			t.Errorf("%s: %d %s, Retry-After %s, %q", method, got.Status(), got.Code, got.RetryAfter, got.Detail)
		}
		if cs := got.Headers["Cache-Status"]; cs != "quader; hit; detail=refused" {
			t.Errorf("%s: Cache-Status %q", method, cs)
		}
	}
	w.wantGets(t, 1, "a GET and a HEAD after the refusal")
}

// lostStore is an item store whose one item's object is lost.
type lostStore struct{ *spoolingItems }

func (lostStore) Live(context.Context, items.RepoRef, string) (items.Item, bool, error) {
	return items.Item{Path: "pkg/a.tgz", ContentStatus: "missing", EntryStored: true}, true, nil
}

func (lostStore) Usable(ctx context.Context, it items.Item) (items.Item, error) {
	return it, items.ContentError(ctx, it)
}

// R-REPO-025: what is stored goes before a remembered refusal. An expired document answers stale within cache.maxStaleSeconds, and a file
// whose stored copy is lost keeps its 503, which says that Quader refused the upstream's copy; neither asks the upstream.
func TestR_REPO_025_ARememberedRefusalAndTheStoredCopy(t *testing.T) {
	t.Run("an expired document", func(t *testing.T) {
		w := newRefusedWorld(t)
		rq := w.artifact("index")
		rq.Kind, rq.Adapter = Metadata, refusingAdapter{prepare: errs.E(errs.UpstreamFailed, errs.CodeContentRefused, "Refused.")}
		w.ask(t, http.MethodGet, rq)
		held := heldCopy{found: true, en: entry{TTL: -time.Minute}, doc: func(cs CacheStatus) *Document { return &Document{Stale: cs.Stale, Status: cs} }}
		rq.Remote.Settings.Cache.MaxStaleSeconds = 3600
		doc, done, err := w.e.beforeFetch(context.Background(), rq, held)
		if !done || err != nil || !doc.Stale || doc.Status.Header() != "quader; hit; detail=served-stale" {
			t.Fatalf("within maxStaleSeconds: %+v, %v, %v", doc, done, err)
		}
		// A request that waited for the refused flight reads the same.
		res, ok, err := w.e.recheck(context.Background(), rq, &reqState{})
		if !ok || err != nil || res.err == nil {
			t.Fatalf("the recheck: %+v, %v, %v", res, ok, err)
		}
		if doc, err = w.e.metadataAnswer(context.Background(), rq, &reqState{}, held, res, endDone); err != nil || !doc.Stale {
			t.Fatalf("after a flight: %+v, %v", doc, err)
		}
		rq.Remote.Settings.Cache.MaxStaleSeconds = 30
		_, done, err = w.e.beforeFetch(context.Background(), rq, held)
		if ee, _ := errs.As(err); !done || ee == nil || ee.Status() != http.StatusBadGateway {
			t.Fatalf("past maxStaleSeconds: %v, %v", done, err)
		}
		w.wantGets(t, 1, "the reads after the refusal")
	})
	t.Run("a file whose stored copy is lost", func(t *testing.T) {
		w := newRefusedWorld(t)
		w.e.o.Items = lostStore{w.items}
		// The code is the upstream's; the class, from the bound in the cause, is Quader's.
		rq := w.refusing(errs.E(errs.UpstreamFailed, errs.CodeUpstreamPackageMismatch, "Too many entries.",
			errs.WithCause(errs.E(errs.TooLarge, errs.CodeTooLarge, "x", errs.WithBound(errs.BoundModelLayers, 1, 2)))))
		for i := range 3 {
			got, _ := w.ask(t, http.MethodGet, rq)
			if got == nil || got.Status() != http.StatusServiceUnavailable || got.Code != errs.CodeContentUnavailable ||
				!strings.Contains(got.Detail, "failed in Quader (Too many entries") {
				t.Fatalf("request %d: %v", i+1, got)
			}
		}
		w.wantGets(t, 1, "three requests")
	})
}

// R-REPO-029: an upstream that says a document lies under another name now has answered, so the copy stored before the move is not served
// stale, however long cache.maxStaleSeconds allows a stale answer; without a bound a failure of the upstream still is. The refusal is no
// failure to remember: the next request asks again. Unit tier, two GETs of 80 KiB at a loopback upstream.
func TestR_REPO_029_AMovedDocumentIsNotAnsweredStale(t *testing.T) {
	w := newRefusedWorld(t)
	moved := errs.E(errs.UpstreamFailed, errs.CodeUpstreamPackageRenamed, "The upstream moved it.", errs.WithCause(errs.ErrUpstreamMoved))
	rq := w.artifact("index")
	rq.Kind, rq.Adapter = Metadata, refusingAdapter{accept: moved}
	rq.Remote.Settings.Cache.MaxStaleSeconds = 0
	for range 2 {
		if got, _ := w.ask(t, http.MethodGet, rq); got == nil || got.Code != errs.CodeUpstreamPackageRenamed {
			t.Fatalf("the moved document: %v", got)
		}
	}
	w.wantGets(t, 2, "two requests")
	held := heldCopy{found: true, en: entry{TTL: -time.Minute}, doc: func(cs CacheStatus) *Document { return &Document{Stale: cs.Stale, Status: cs} }}
	if doc, err := w.e.metadataAnswer(context.Background(), rq, &reqState{}, held, flightResult{err: moved}, endDone); !errors.Is(err, errs.ErrUpstreamMoved) {
		t.Errorf("a moved document with a stored copy: %+v, %v", doc, err)
	}
	failed := errs.E(errs.UpstreamFailed, errs.CodeUpstreamUnreachable, "x")
	if doc, err := w.e.metadataAnswer(context.Background(), rq, &reqState{}, held, flightResult{err: failed}, endDone); err != nil || !doc.Stale {
		t.Errorf("a failed refresh with a stored copy: %+v, %v", doc, err)
	}
}
