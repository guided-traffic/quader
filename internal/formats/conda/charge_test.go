package conda

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conda/condapkg"
	"github.com/guided-traffic/quader/internal/formats/conda/condatest"
	"github.com/guided-traffic/quader/internal/formats/conda/repodata"
	"github.com/guided-traffic/quader/internal/formats/conda/rows"
	"github.com/guided-traffic/quader/internal/formats/formattest"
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
