package proxy

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	dto "github.com/prometheus/client_model/go"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/uploads"
)

// A file that is staged in the object store is read from the window its fetch keeps in the spool (R-REPO-026, R-STOR-118): the world of
// arriving_test.go with a stager whose part is 64 KiB. 256 KiB a request; 0.2 s in all.

// windowStager stages nothing itself ([Engine.stageFill] does) and knows at most one stage.
type windowStager struct {
	partStager
	stage *uploads.Stage
}

func (windowStager) StageMaxAge() time.Duration { return time.Hour }

func (s windowStager) FindStages(context.Context, int64, string) ([]uploads.Stage, error) {
	if s.stage == nil {
		return nil, nil
	}
	return []uploads.Stage{*s.stage}, nil
}

func (windowStager) ClaimStage(_ context.Context, st uploads.Stage) (uploads.Stage, bool, error) {
	return st, true, nil
}
func (windowStager) ReleaseStage(context.Context, uploads.Stage) {}
func (windowStager) DropStage(context.Context, uploads.Stage)    {}

// hashedFill is a staged fill whose commit commits its digests.
type hashedFill struct{ sp *blob.Spooled }

func (hashedFill) Staged() bool             { return true }
func (f hashedFill) Spooled() *blob.Spooled { return f.sp }
func (hashedFill) Unstored() error          { return nil }
func (hashedFill) Keep()                    {}
func (hashedFill) Close() error             { return nil }
func (f hashedFill) Commit(ctx context.Context, commit uploads.CommitFunc) error {
	return commit(ctx, f.sp, nil)
}

// storedBlobs has the file's blob once it is committed.
type storedBlobs struct {
	BlobStore
	w    *arrivingWorld
	mu   sync.Mutex
	from []int64 // where each read began
}

// reads are the offsets the blob was read from so far.
func (b *storedBlobs) reads() []int64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	return slices.Clone(b.from)
}

func (b *storedBlobs) Open(ctx context.Context, d blob.Digest, size int64, o blob.OpenOptions) (io.ReadCloser, error) {
	it, found, _ := b.w.kept.Live(ctx, items.RepoRef{}, "")
	if !found || it.Digest != d || size != int64(len(b.w.body)) || o.Range == nil {
		return nil, errors.New("no such blob")
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.from = append(b.from, o.Range.Offset)
	return io.NopCloser(bytes.NewReader(b.w.body[o.Range.Offset : o.Range.Offset+o.Range.Length])), nil
}

// newWindowWorld is an arrivingWorld whose files are staged, with a window of size bytes. stage, when set, is what an earlier fill left.
func newWindowWorld(t *testing.T, size int64, stage *uploads.Stage) *arrivingWorld {
	t.Helper()
	w := newArrivingWorld(t)
	w.e.o.Spool, w.e.o.Blobs = w.items.spool, &storedBlobs{w: w}
	w.e.o.Config.StagedFills.ReadWindow = config.ByteSize(size)
	w.e.o.Stager = windowStager{partStager{part: 64 << 10}, stage}
	w.e.stageFill = func(_ context.Context, body io.Reader, _ uploads.FillOptions) (stagedFill, error) {
		h := blob.NewHasher()
		if stage != nil {
			_, _ = h.Write(w.body[:stage.Received])
		}
		if _, err := io.Copy(h, body); err != nil {
			return nil, err
		}
		return hashedFill{blob.Hashed(h.Digests())}, nil
	}
	return w
}

// counted checks quader_remote_staged_window_readers_total.
func (w *arrivingWorld) counted(t *testing.T, want map[string]float64) {
	t.Helper()
	for _, o := range []string{windowRead, windowContinued, windowStored, windowNone} {
		var m dto.Metric
		if err := w.e.m.stagedWindow.WithLabelValues(o).Write(&m); err != nil {
			t.Fatal(err)
		}
		if got := m.GetCounter().GetValue(); got != want[o] {
			t.Errorf("%s was counted %v times, want %v", o, got, want[o])
		}
	}
}

// streams waits until the first client's stream, which holds the last 64 KiB of what arrived, has written n bytes.
func (r request) streams(t *testing.T, n int) {
	t.Helper()
	waitFor(t, func() bool {
		r.mu.Lock()
		defer r.mu.Unlock()
		return r.written.Len() == n
	})
}

// waits checks that r has no answer yet.
func (r request) waits(t *testing.T, what string) {
	t.Helper()
	if status, n := r.has(); status != 0 || n != 0 {
		t.Fatalf("%s was answered %d with %d bytes before the file is stored", what, status, n)
	}
}

func TestR_REPO_026_APartOfAStagedFileIsReadWhileItArrives(t *testing.T) {
	w := newWindowWorld(t, 128<<10, nil)
	part := []string{"Range", "bytes=1000-2999"}
	leader := w.get(nil, part...)
	w.whole(t, "the leader's part", leader, 206, 1000, 3000)
	follower := w.get(nil, part...)
	w.whole(t, "the follower's part", follower, 206, 1000, 3000)
	if cs := follower.header.Get("Cache-Status"); cs != (CacheStatus{Hit: true, Collapsed: true, TTL: -1}).Header() {
		t.Fatalf("the follower's Cache-Status is %q", cs)
	}
	ahead := w.get(nil, "Range", "bytes=140000-149999")
	across := w.get(nil, "Range", "bytes="+strconv.Itoa(early-500)+"-")
	inside := w.get(nil, "Range", "bytes=-100")
	reading(t, ahead, across, inside)
	ahead.waits(t, "a part the fetch has not reached")
	close(w.rest)
	within(t, "the commit", 3*time.Second, w.items.committing)
	w.whole(t, "the part the fetch had not reached", ahead, 206, 140000, 150000)
	across.holds(t, "a part that ends in the last 64 KiB", 500)
	inside.waits(t, "a part of the last 64 KiB")
	close(w.items.gate)
	w.whole(t, "a part that ends in the last 64 KiB", across, 206, early-500, arrivingSize)
	w.whole(t, "a part of the last 64 KiB", inside, 206, arrivingSize-100, arrivingSize)
	if *leader.fromStore || *follower.fromStore || *ahead.fromStore || *across.fromStore || !*inside.fromStore {
		t.Fatal("want the part that had no byte at the commit, and no other, answered with the stored file")
	}
	w.idle(t)
	w.counted(t, map[string]float64{windowRead: 4})
}

func TestR_REPO_026_ASecondClientOfAStagedFileReadsAlong(t *testing.T) {
	w := newWindowWorld(t, 128<<10, nil)
	first := w.get(by("alice", "pkg/a.bin"))
	first.holds(t, "the first client", arrivingHalf)
	second := w.get(nil)
	second.holds(t, "the second client", arrivingHalf)
	close(w.rest)
	within(t, "the commit", 3*time.Second, w.items.committing)
	second.holds(t, "the second client", early)
	close(w.items.gate)
	w.whole(t, "the first client", first, 200, 0, arrivingSize)
	w.whole(t, "the second client", second, 200, 0, arrivingSize)
	if got := second.delivered(); *second.fromStore || len(got) != 1 || !got[0].Stored {
		t.Fatalf("the second client: from the store %v, recorded as %+v", *second.fromStore, got)
	}
	if n := w.items.commits.Load(); n != 1 {
		t.Fatalf("%d files were stored", n)
	}
	w.idle(t)
	w.counted(t, map[string]float64{windowRead: 1})
}

// The spool holds nothing of a stored file's window, whatever its readers do: one that takes nothing until then has its rest from the blob.
func TestR_STOR_118_TheWindowOfAStoredFileIsGoneWithTheCommit(t *testing.T) {
	w := newWindowWorld(t, arrivingSize, nil)
	first := w.get(by("alice", "pkg/a.bin"))
	first.holds(t, "the first client", arrivingHalf)
	gates, slow := 0, &taker{takes: make(chan struct{})}
	second := w.ask(context.Background(), slow, func(rq *Request) {
		rq.BodyGate = func(context.Context, [32]byte) error { gates++; return nil }
	})
	waitFor(t, slow.asked.Load)
	if n := w.items.spool.Reserved(); n != arrivingSize {
		t.Fatalf("the spool holds %d bytes while the file arrives, want the window's %d", n, arrivingSize)
	}
	close(w.rest)
	within(t, "the commit", 3*time.Second, w.items.committing)
	close(w.items.gate)
	w.whole(t, "the first client", first, 200, 0, arrivingSize)
	waitFor(t, func() bool { return w.flightOf("pkg/a.bin") == nil })
	left, err := os.ReadDir(w.items.spool.Dir())
	if n := w.items.spool.Reserved(); n != 0 || err != nil || len(left) != 0 {
		t.Fatalf("the file is stored and the spool holds %d bytes and %d files for a reader, %v", n, len(left), err)
	}
	close(slow.takes)
	w.whole(t, "the second client", second, 200, 0, arrivingSize)
	if *second.fromStore || gates != 1 {
		t.Fatalf("answered anew with the stored file: %v; the gate was asked %d times", *second.fromStore, gates)
	}
	w.counted(t, map[string]float64{windowRead: 1})
}

// A body of alice's that needs her share takes the window from her reader alone: bob, who leads, reads on.
func TestR_STOR_118_ACallerShortOfItsShareLeavesTheWindowToTheOthers(t *testing.T) {
	const from, to, begun = 100000, 180000, arrivingHalf - 100000
	w := newWindowWorld(t, 128<<10, nil)
	sp, err := blob.NewSpool(config.StorageSpool{Dir: t.TempDir(), MaxBytes: 4 * arrivingSize, MaxPrincipalPercent: 50, MemoryThreshold: 4 << 10})
	if err != nil {
		t.Fatal(err)
	}
	w.items.spool, w.e.o.Spool = sp, sp
	part := []string{"Range", "bytes=" + strconv.Itoa(from) + "-" + strconv.Itoa(to-1)}
	bob := w.get(by("bob", "pkg/a.bin"), part...)
	bob.holds(t, "bob's part", begun)
	alice := w.get(by("alice", "pkg/a.bin"), part...)
	alice.holds(t, "alice's part", begun)

	const n = 2*arrivingSize - 64<<10 // her share is twice the file's size, of which the window holds 128 KiB
	body, err := sp.Ingest(context.Background(), bytes.NewReader(make([]byte, n)), blob.IngestOptions{ContentLength: n, Caller: "alice"})
	if err != nil {
		t.Fatal(err)
	}
	close(w.rest)
	within(t, "the commit", 3*time.Second, w.items.committing)
	w.whole(t, "bob's part, before the file is stored", bob, 206, from, to)
	if _, got := alice.has(); got != begun {
		t.Fatalf("alice has %d bytes before the file is stored, want the %d she had", got, begun)
	}
	close(w.items.gate)
	w.whole(t, "alice's part", alice, 206, from, to)
	if *alice.fromStore {
		t.Fatal("alice's part was answered anew with the stored file")
	}
	_ = body.Close()
	w.idle(t)
	w.counted(t, map[string]float64{windowRead: 1, windowContinued: 1})
}

// resumes lets the reader take what it was sent, and returns how many bytes that are once it waits for more, with them in its client's
// hands.
func (r request) resumes(t *testing.T) (n int) {
	t.Helper()
	close(r.takes)
	waitFor(t, func() bool {
		r.mu.Lock()
		defer r.mu.Unlock()
		n = r.flushed
		return n > 0 && n == r.written.Len()
	})
	return n
}

// Two readers the fetch has passed: one that has begun and takes nothing until the file has arrived, and one that asks then.
func TestR_REPO_026_AReaderTheFetchPassedIsAnsweredFromTheStoredFile(t *testing.T) {
	const from = 40000 // in the window of 96 KiB with the first half, whose end is behind the window at the file's end
	begin := func(t *testing.T, w *arrivingWorld, with func(*Request)) (begun, late request) {
		t.Helper()
		slow := &taker{takes: make(chan struct{})}
		begun = w.ask(context.Background(), slow, with, "Range", "bytes="+strconv.Itoa(from)+"-")
		waitFor(t, slow.asked.Load)
		close(w.rest)
		waitFor(t, func() bool {
			a := w.flightOf("pkg/a.bin").arriving.Load()
			return a != nil && a.body.Arrived() == arrivingSize
		})
		late = w.get(with, "Range", "bytes=0-999")
		reading(t, late)
		return begun, late
	}

	for _, fixed := range []bool{false, true} { // by the address: the last bytes leave before the commit, and the store has the file after it
		t.Run("R-REPO-026 the address fixes the digest: "+strconv.FormatBool(fixed), func(t *testing.T) {
			w := newWindowWorld(t, 96<<10, nil)
			gates := 0
			begun, late := begin(t, w, func(rq *Request) {
				if fixed {
					sum := sha256.Sum256(w.body)
					rq.Expected, rq.DigestFixed, rq.AlwaysVerify = Digests{SHA256: sum[:]}, true, true
				}
				rq.BodyGate = func(context.Context, [32]byte) error { gates++; return nil }
			})
			within(t, "the commit", 3*time.Second, w.items.committing)
			begun.resumes(t)
			late.waits(t, "the reader that asks behind the fetch")
			close(w.items.gate)
			w.whole(t, "the reader that has begun", begun, 206, from, arrivingSize)
			w.whole(t, "the reader that asks behind the fetch", late, 206, 0, 1000)
			if !*late.fromStore || *begun.fromStore || gates != 1 {
				t.Fatalf("answered with the stored file: %v and %v; the gate was asked %d times", *late.fromStore, *begun.fromStore, gates)
			}
			w.idle(t)
			w.counted(t, map[string]float64{windowContinued: 1, windowStored: 1})
		})
	}

	t.Run("R-REPO-026 a refused file completes nobody", func(t *testing.T) {
		w := newWindowWorld(t, 96<<10, nil)
		w.rem.Settings.Integrity.ChecksumPolicy = repository.ChecksumVerifyIfAvailable
		release, stage := make(chan struct{}), w.e.stageFill
		w.e.stageFill = func(ctx context.Context, body io.Reader, o uploads.FillOptions) (stagedFill, error) {
			f, err := stage(ctx, body, o)
			<-release
			return f, err
		}
		begun, late := begin(t, w, func(rq *Request) { rq.Expected = Digests{SHA512: make([]byte, 64)} }) // of other bytes
		had := begun.resumes(t)
		close(release)
		if out := within(t, "the reader that has begun", 5*time.Second, begun.done); !out.cut || begun.written.Len() != had {
			t.Fatalf("the reader that has begun ended %+v with %d bytes", out, begun.written.Len())
		}
		out := within(t, "the other reader", 5*time.Second, late.done)
		if ee, ok := errs.As(out.err); !ok || ee.Code != errs.CodeUpstreamIntegrityMismatch || late.status != 0 {
			t.Fatalf("the other reader: %+v with status %d, want the reason of the refusal", out, late.status)
		}
		w.idle(t)
	})

	t.Run("R-STOR-036 a file the store did not take completes who is in the window alone", func(t *testing.T) {
		w := newWindowWorld(t, 96<<10, nil)
		w.e.o.Items = lateDownItems{downItems{w.items}, t, func() bool { w.items.committing <- ""; <-w.items.gate; return true }}
		begun, late := begin(t, w, nil)
		had := begun.resumes(t)
		inside := w.get(nil, "Range", "bytes=-100")
		reading(t, inside)
		close(w.items.gate)
		if out := within(t, "the reader that has begun", 5*time.Second, begun.done); !out.cut || begun.written.Len() != had {
			t.Fatalf("the reader that has begun ended %+v with %d bytes", out, begun.written.Len())
		}
		w.whole(t, "the reader in the window", inside, 206, arrivingSize-100, arrivingSize)
		if out := within(t, "the other reader", 5*time.Second, late.done); errs.KindOf(out.err) != errs.Unavailable || late.status != 0 {
			t.Fatalf("the other reader: %+v with status %d", out, late.status)
		}
		w.idle(t)
	})
}

// Without a window a staged fill is as it was: the first client's stream, and everybody else waits for the stored file.
func TestR_STOR_118_AFillWithoutAWindowIsAsBefore(t *testing.T) {
	for name, c := range map[string]struct {
		window, held, later int64 // of the spool's 16 MiB, before the fetch and while it runs
		none                float64
	}{
		"the setting keeps none":   {},
		"the spool has no room":    {window: 128 << 10, held: 16 << 20, none: 1},
		"the spool needs its room": {window: 128 << 10, later: 16 << 20},
	} {
		t.Run("R-STOR-118 "+name, func(t *testing.T) {
			w := newWindowWorld(t, c.window, nil)
			hold := func(n int64) *blob.Hold {
				h, err := w.items.spool.Hold(n)
				if err != nil {
					t.Fatal(err)
				}
				return h
			}
			before := hold(c.held)
			first := w.get(nil)
			first.streams(t, arrivingHalf-withheldTail)
			later := hold(c.later)
			second := w.get(nil)
			w.joined(t, 1)
			close(w.rest)
			within(t, "the commit", 3*time.Second, w.items.committing)
			second.waits(t, "the second client")
			close(w.items.gate)
			w.whole(t, "the first client", first, 200, 0, arrivingSize)
			w.whole(t, "the second client", second, 200, 0, arrivingSize)
			if !*second.fromStore {
				t.Fatal("the second client was not answered with the stored file")
			}
			before.Release()
			later.Release()
			w.idle(t)
			w.counted(t, map[string]float64{windowNone: c.none})
		})
	}
}

// A continued fill's window begins where the stage ends: a part behind it is read as it arrives, one before it waits.
func TestR_STOR_118_APartBehindTheStagedBytesIsReadWhileTheRestArrives(t *testing.T) {
	const staged = 64 << 10
	stage := &uploads.Stage{Received: staged, Facts: uploads.StageFacts{ETag: `"v1"`, Length: arrivingSize}}
	w := newWindowWorld(t, 128<<10, stage)
	base, err := url.Parse(w.rem.Settings.URL + "pkg/a.bin")
	if err != nil {
		t.Fatal(err)
	}
	stage.Facts.Source = sourceKey(w.rem.Settings, base)
	w.answers = func(rw http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Range"); got != "bytes="+strconv.Itoa(staged)+"-" {
			t.Errorf("the upstream was asked for %q", got)
		}
		rw.Header().Set("ETag", `"v1"`)
		rw.Header().Set("Content-Length", strconv.Itoa(arrivingSize-staged))
		rw.Header().Set("Content-Range", "bytes "+strconv.Itoa(staged)+"-"+strconv.Itoa(arrivingSize-1)+"/"+strconv.Itoa(arrivingSize))
		rw.WriteHeader(http.StatusPartialContent)
		_, _ = rw.Write(w.body[staged:arrivingHalf])
		rw.(http.Flusher).Flush()
		select {
		case <-w.rest:
			_, _ = rw.Write(w.body[arrivingHalf:])
		case <-r.Context().Done():
		}
	}
	first := w.get(by("alice", "pkg/a.bin"))
	w.joined(t, 0)
	behind := w.get(nil, "Range", "bytes=70000-79999")
	w.whole(t, "a part behind the stage", behind, 206, 70000, 80000)
	before := w.get(nil, "Range", "bytes=0-999")
	reading(t, before)
	close(w.rest)
	within(t, "the commit", 3*time.Second, w.items.committing)
	before.waits(t, "a part of the staged bytes")
	first.waits(t, "the first client")
	close(w.items.gate)
	w.whole(t, "a part of the staged bytes", before, 206, 0, 1000)
	w.whole(t, "the first client", first, 200, 0, arrivingSize)
	w.idle(t)
	w.counted(t, map[string]float64{windowRead: 1, windowStored: 2})
}
