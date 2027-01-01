package conda

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conda/condapkg"
	"github.com/guided-traffic/quader/internal/formats/conda/condatest"
	"github.com/guided-traffic/quader/internal/formats/conda/repodata"
	"github.com/guided-traffic/quader/internal/formats/conda/rows"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
	"github.com/guided-traffic/quader/internal/workmem"
)

// chargeLog is a request's ticket of the memory guard that lists each charge and refuses those of refuse bytes.
type chargeLog struct {
	charges      []int64
	held, refuse int64
	// waiting counts the charges whose context would have let them wait for room.
	waiting int
}

func (l *chargeLog) ChargeWork(ctx context.Context, n int64) (func(), error) {
	l.charges = append(l.charges, n)
	if ctx.Err() == nil {
		l.waiting++
	}
	if n == l.refuse {
		return nil, errs.E(errs.Unavailable, errs.CodeServerBusy, "full")
	}
	l.held += n
	return func() { l.held -= n }, nil
}

// TestR_CONDA_008_ACommitsShardIsCharged: an upload charges what its commit holds of the name's records, those stored and its own, before
// the commit's transaction begins, and gives it back at the end; a replica without room answers 503 and stores nothing. Unit tier, the
// twin, three builds of under a kilobyte, milliseconds.
func TestR_CONDA_008_ACommitsShardIsCharged(t *testing.T) {
	h := formattest.NewHost(New(), hostOptions())
	tw := twinOf(h)
	upload := func(build string, l *chargeLog) int {
		t.Helper()
		s := condatest.Spec{Name: "acme-a", Version: "1.0", Build: build, Subdir: "linux-64"}
		body := condatest.Build(s)
		r, err := h.Serve(workmem.With(t.Context(), l), http.MethodPut, "linux-64/"+condatest.FileName(s), bytes.NewReader(body), false,
			func(r *http.Request) { r.ContentLength = int64(len(body)) })
		if err != nil {
			t.Fatal(err)
		}
		return r.Code
	}
	var want int64
	for i, build := range []string{"h0_0", "h1_0"} {
		var l chargeLog
		inCommit := int64(-1)
		tw.now = func() time.Time { inCommit = max(inCommit, l.held); return time.Now() }
		if code := upload(build, &l); code != http.StatusCreated {
			t.Fatalf("the upload of %s: %d", build, code)
		}
		files, size, err := tw.NameSize(t.Context(), nil, h.Ref().ID, "linux-64", "acme-a")
		if err != nil || files != int64(i+1) {
			t.Fatalf("%d files, %v", files, err)
		}
		want = shardCharge(files, size)
		if len(l.charges) == 0 || l.charges[len(l.charges)-1] != want || inCommit != want || l.held != 0 {
			t.Errorf("build %d: charged %v, %d held in the commit, %d after it; want %d last and in the commit, and none after", i, l.charges, inCommit, l.held, want)
		}
	}
	tw.now = nil
	_, stored, _ := tw.NameSize(t.Context(), nil, h.Ref().ID, "linux-64", "acme-a")
	full := chargeLog{refuse: shardCharge(3, stored+stored/2)} // every record is as long as the others
	if code := upload("h2_0", &full); code != http.StatusServiceUnavailable {
		t.Errorf("a replica without room answered %d", code)
	}
	if n, _, _ := tw.NameSize(t.Context(), nil, h.Ref().ID, "linux-64", "acme-a"); n != 2 || full.held != 0 {
		t.Errorf("%d files after the refused upload, %d bytes held", n, full.held)
	}
}

// TestR_CONDA_010_TheCompressorOfAStreamedIndexIsCharged: every classic index a request compresses while it is sent, or whole, charges
// what the compressor holds until the answer ends, and a replica without room answers before the status line. The plain form and a HEAD
// charge nothing for it. Unit tier, indexes of under a kilobyte, milliseconds.
func TestR_CONDA_010_TheCompressorOfAStreamedIndexIsCharged(t *testing.T) {
	spec := condatest.Spec{Name: "acme-a", Version: "1.0", Build: "py_0", Noarch: "python"}
	stored := condatest.NewChannel([]condatest.Spec{spec}, condatest.ChannelOptions{Relations: json.RawMessage(`{"base":"../sib"}`)}).
		Docs[noarch+"/"+FileRepodataZst]
	doc := &formats.RemoteDocument{Digest: [32]byte{1}, Size: int64(len(stored)), Open: func(context.Context) (io.ReadCloser, error) {
		return io.NopCloser(bytes.NewReader(stored)), nil
	}}
	every := func(condapkg.FileName) bool { return true }
	stream, whole := repodata.CompressorBytes(-1), repodata.CompressorBytes(0)
	type answer func(ctx context.Context, method string, zst bool, w http.ResponseWriter) error
	kind := func(zst bool) (string, pathKind) {
		if zst {
			return FileRepodataZst, kindRepodataZst
		}
		return FileRepodata, kindRepodata
	}
	local := func(held int) answer {
		return func(ctx context.Context, method string, zst bool, w http.ResponseWriter) error {
			f, h, _ := fiveHost(t, false)
			f.bounds.HeldIndex = held
			name, k := kind(zst)
			rq, err := h.NewRequest(ctx, method, "linux-64/"+name, nil)
			if err != nil {
				return err
			}
			st, _ := hostPort(rq.Host)
			x := &indexAnswer{rq: rq, w: w, st: st, all: true, cp: condaPath{subdir: "linux-64", kind: k}, key: formats.RenditionKey{Repo: rq.RepoRef()}}
			return x.classic(ctx, held)
		}
	}
	for _, c := range []struct {
		name string
		want int64
		run  answer
	}{
		{"a local index past the bound", stream, local(100)},
		{"a local index held whole", whole, local(heldIndexBytes)},
		{"a remote's index without its relations", stream, func(ctx context.Context, method string, zst bool, w http.ResponseWriter) error {
			return New().serveClassic(ctx, &formats.Request{Request: &http.Request{Method: method, Header: http.Header{}}}, w, doc, true, zst)
		}},
		{"a remote's index filtered for the caller", stream, func(ctx context.Context, method string, zst bool, w http.ResponseWriter) error {
			_, k := kind(zst)
			return filteredDoc(doc, true, condaPath{subdir: noarch, kind: k}, every).stream(ctx, method, w, "")
		}},
		{"a virtual's index merged for the caller", stream, func(ctx context.Context, method string, zst bool, w http.ResponseWriter) error {
			open := func(ctx context.Context) (io.ReadCloser, error) { return openDoc(ctx, doc, true) }
			return filteredIndex{subdir: noarch, members: []repodata.Member{{Open: open}}, zst: zst}.stream(ctx, method, w, `"etag"`)
		}},
		{"a build filtered for the caller", stream, func(ctx context.Context, method string, zst bool, w http.ResponseWriter) error {
			h, tw := newHost(t)
			tw.storeDocument(h.Ref().ID, "build", stored)
			docs, err := tw.RemoteIndexes(ctx, h.Ref().ID)
			if err != nil {
				return err
			}
			name, k := kind(zst)
			rq, err := h.NewRequest(ctx, method, noarch+"/"+name, nil)
			if err != nil {
				return err
			}
			st, err := hostPort(rq.Host)
			if err != nil {
				return err
			}
			return filteredBuild(st, rows.Build{Doc: docs[0]}, condaPath{subdir: noarch, kind: k}, every).stream(ctx, method, w, "")
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			for _, x := range []struct {
				method string
				zst    bool
			}{{http.MethodGet, true}, {http.MethodGet, false}, {http.MethodHead, true}} {
				var l chargeLog
				r := httptest.NewRecorder()
				if err := c.run(workmem.With(t.Context(), &l), x.method, x.zst, r); err != nil {
					t.Fatal(err)
				}
				// The local index held whole is made for a HEAD as well: its length and its rendition are the answer's.
				want := x.zst && (x.method == http.MethodGet || c.want == whole)
				if got := slices.Contains(l.charges, c.want); got != want || l.held != 0 {
					t.Errorf("%s, zst %v: charged %v, %d still held; want %d among them: %v", x.method, x.zst, l.charges, l.held, c.want, want)
				}
			}
			full := chargeLog{refuse: c.want}
			r := httptest.NewRecorder()
			err := c.run(workmem.With(t.Context(), &full), http.MethodGet, true, r)
			if e, ok := errs.As(err); !ok || e.Code != errs.CodeServerBusy || r.Body.Len() != 0 || r.Header().Get("ETag") != "" || full.held != 0 {
				t.Errorf("without room: %v, %d bytes sent, headers %v, %d held", err, r.Body.Len(), r.Header(), full.held)
			}
		})
	}
}

// openedStore counts the stored documents it opens.
type openedStore struct {
	*twin
	opened int
}

func (s *openedStore) OpenDocument(ctx context.Context, d rows.StoredDocument) (io.ReadCloser, error) {
	s.opened++
	return s.twin.OpenDocument(ctx, d)
}

// dated gives every revision and shard the twin holds one fixed time: an index carries the time of what it lists, to the second, so two
// fixtures give the same bytes whenever they were made.
func (t *twin) dated() {
	t.mu.Lock()
	defer t.mu.Unlock()
	at := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	for id, r := range t.revs {
		r.ChangedAt = at
		t.revs[id] = r
	}
	for i := range t.shards {
		t.shards[i].writtenAt = at
	}
}

// TestR_CONDA_010_WhatAShardIndexHoldsIsCharged: every road that reads or writes a shard index charges what it holds before it reads the
// stored bytes, gives all back once the index is made, and gives the bytes it gives without a guard; a replica without room answers 503
// server_busy. Unit tier, indexes of at most three names, milliseconds.
func TestR_CONDA_010_WhatAShardIndexHoldsIsCharged(t *testing.T) {
	path := noarch + "/" + FileShardIndex
	writes := repodata.CompressorBytes(0)
	blocked := []rules.Rule{{Kind: rc.KindPackage, Name: "acme-blocked", Effect: rc.Block}}
	// A road is made anew for every run, with what it does not read or write itself in the caches; reads counts how often it read stored bytes.
	type road func(ctx context.Context) (body []byte, err error)
	served := func(h *formattest.Host) road {
		return func(ctx context.Context) ([]byte, error) {
			rq, err := h.NewRequest(ctx, http.MethodGet, path, nil)
			if err != nil {
				return nil, err
			}
			w := httptest.NewRecorder()
			err = New().handleShardIndex(ctx, rq, w)
			return w.Body.Bytes(), err
		}
	}
	for _, c := range []struct {
		name string
		most int64
		road func(t *testing.T, reads *int) road
	}{
		{"a remote's index", writes, func(t *testing.T, reads *int) road {
			h, remote := viewHost(t, false, heldIndexBytes, &formattest.Reader{})
			remote.read = func() error { *reads++; return nil }
			return served(h)
		}},
		{"a remote's index under rules", writes, func(t *testing.T, reads *int) road {
			h, remote := viewHost(t, true, heldIndexBytes, &formattest.Reader{})
			remote.read = func() error { *reads++; return nil }
			return served(h)
		}},
		{"a shard the rules filter", writes, func(t *testing.T, reads *int) road {
			remote := &sourceRemote{MemRemote: kitRemote(kitKept, kitRefused)}
			o := hostOptions()
			o.Class, o.RemoteURL, o.Remote = formats.Remote, kitUpstream, remote
			o.Delivery = &formattest.DeliveryRules{Mode: rc.AllExceptBlocked, Rules: []rules.Rule{
				{Kind: rc.KindVersion, Name: kitPackage, Version: kitRefused, Effect: rc.Block},
			}}
			h := formattest.NewHost(New(), o)
			rq, err := h.NewRequest(t.Context(), http.MethodGet, path, nil)
			if err != nil {
				t.Fatal(err)
			}
			body, err := served(h)(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			ix, err := repodata.ReadShardIndex(t.Context(), body, shardLimits())
			if err != nil {
				t.Fatal(err)
			}
			cold := formattest.NewHost(New(), o)
			rq.Host = cold
			remote.read = func() error { *reads++; return nil }
			return func(ctx context.Context) ([]byte, error) {
				shard, ok, err := New().filteredShard(ctx, rq, condaPath{subdir: noarch, kind: kindShard, hash: ix.Shards[kitPackage]}, formats.Delivery(rq))
				if err == nil && !ok {
					t.Error("the rules filter no shard")
				}
				return shard, err
			}
		}},
		{"a remote's index for a caller who reads a part", writes, func(t *testing.T, _ *int) road {
			who := formattest.Reader{}
			h, _ := viewHost(t, false, heldIndexBytes, &who)
			if _, err := served(h)(t.Context()); err != nil {
				t.Fatal(err)
			}
			who = formattest.Reader{Reads: only(kitPackage), Set: "kit"}
			return served(h)
		}},
		{"a local index", writes, func(t *testing.T, _ *int) road {
			h := formattest.NewHost(New(), hostOptions())
			if err := uploaded(condatest.Spec{Name: "acme-a", Version: "1.0", Build: "py_0", Noarch: "python"})(h); err != nil {
				t.Fatal(err)
			}
			twinOf(h).dated()
			return served(h)
		}},
		{"a virtual's index for a caller who reads a part", writes, func(t *testing.T, _ *int) road {
			x := newViewFixture(t, heldIndexBytes)
			x.tw.dated()
			x.get(FileShardIndex, "", http.StatusOK) // the choice is kept
			x.caller = viewCaller{remote: among("acme-other"), set: "other"}
			return func(ctx context.Context) ([]byte, error) {
				w, err := x.sendIn(ctx, http.MethodGet, "", path, "")
				if err != nil {
					return nil, err
				}
				return w.Body.Bytes(), nil
			}
		}},
		{"a member's index under rules in a virtual's build", writes, func(t *testing.T, reads *int) road {
			fx := newBuildFixture(t, nil, nil)
			st := &openedStore{twin: fx.t}
			fx.t.docs = nil
			fx.t.storeDocument(20, path, kitChannel(kitKept).Docs[path])
			r := fx.src.repos[30]
			var err error
			if r.Members[0].Rules, err = rules.Compile(rc.AllExceptBlocked, 1, blocked, nil, rules.Canon{}); err != nil {
				t.Fatal(err)
			}
			return func(ctx context.Context) ([]byte, error) {
				defer func() { *reads = st.opened }()
				return nil, RunIndex(ctx, st, fx.src, 30, []string{noarch}, true, time.Minute)
			}
		}},
		{"a fetched index before it is stored", classicChargeStep, func(_ *testing.T, reads *int) road {
			doc := kitChannel(kitKept).Docs[path]
			return func(ctx context.Context) ([]byte, error) {
				body := readerAt(func(p []byte, off int64) (int, error) { *reads++; return bytes.NewReader(doc).ReadAt(p, off) })
				_, err := remoteAdapter{}.PrepareFill(ctx, formats.RemoteContext{}, formats.Path{Path: path}, "", body, int64(len(doc)))
				return nil, err
			}
		}},
		{"the catalogue's search", classicChargeStep, func(t *testing.T, _ *int) road {
			u, _, err := formattest.CatalogueUpstream(formattest.CatalogueCase{Base: kitUpstream, Documents: kitChannel(kitKept).Docs})
			if err != nil {
				t.Fatal(err)
			}
			return func(ctx context.Context) ([]byte, error) {
				names, err := catalogueNames(ctx, u)
				return []byte(strings.Join(names, " ")), err
			}
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			var reads int
			want, err := c.road(t, &reads)(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			var room formattest.JobLedger
			got, err := c.road(t, &reads)(room.In(t.Context()))
			if err != nil || !bytes.Equal(got, want) || room.Most < c.most || room.Held != 0 {
				t.Errorf("%v, %d bytes of %d, at most %d charged of at least %d, %d not given back", err, len(got), len(want), room.Most, c.most, room.Held)
			}
			full := c.road(t, &reads)
			reads = 0
			ledger := formattest.WorkLedger{Refuse: true}
			_, err = full(ledger.In(t.Context()))
			if e, ok := errs.As(err); !ok || e.Code != errs.CodeServerBusy || reads != 0 || ledger.Held != 0 {
				t.Errorf("without room: %v after %d reads of the stored bytes, %d held", err, reads, ledger.Held)
			}
		})
	}
}

// TestR_CONDA_010_AFilteredShardIndexHoldsTheLargerOfItsSteps: an index read and written again charges, while it is written, its names
// and the writing, and no more what it took to read it. Unit tier, an index of 2,000 names, milliseconds.
func TestR_CONDA_010_AFilteredShardIndexHoldsTheLargerOfItsSteps(t *testing.T) {
	ix := repodata.ShardIndex{Info: repodata.IndexInfo{Subdir: noarch}, Shards: map[string][32]byte{}}
	for i := range 2_000 {
		ix.Shards[fmt.Sprintf("%0200d", i)] = [32]byte{byte(i), byte(i >> 8)}
	}
	doc, err := repodata.WriteShardIndex(ix)
	if err != nil {
		t.Fatal(err)
	}
	var room formattest.JobLedger
	ctx := room.In(t.Context())
	work := workmem.NewMeter(ctx, 1)
	if _, err := filterIndex(ctx, work, doc, func(string) bool { return true }); err != nil {
		t.Fatal(err)
	}
	n := ix.PlainBytes()
	if want := shardNames(ix.Shards) + 2*n + repodata.CompressorBytes(n); room.Most != want || room.Held != want {
		t.Errorf("at most %d charged, %d at the end, want %d", room.Most, room.Held, want)
	}
	if work.Release(); room.Held != 0 {
		t.Errorf("%d not given back", room.Held)
	}
}

// readerAt is a function as an [io.ReaderAt].
type readerAt func(p []byte, off int64) (int, error)

func (r readerAt) ReadAt(p []byte, off int64) (int, error) { return r(p, off) }
