package conda

import (
	"context"
	"encoding/hex"
	"errors"
	"io"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"unsafe"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/repository"
)

// The gate of a remote whose upstream has no shard index, over a fake upstream that counts how often its classic index is opened. The
// documents are a few hundred bytes.

// classicHost is a host whose remote holds the classic index doc of noarch and nothing else; before, where set, runs in every open.
type classicHost struct {
	formats.Host
	*formattest.MemRemote
	repo   string // its ID
	opened atomic.Int32
	before func(context.Context) error
}

func newClassicHost(doc string) *classicHost {
	return &classicHost{repo: "7", MemRemote: &formattest.MemRemote{Docs: map[string][]byte{noarch + "/" + FileRepodata: []byte(doc)}, NegativeMisses: true}}
}

func (h *classicHost) Remote() formats.RemoteFetcher { return h }

func (h *classicHost) Metadata(ctx context.Context, rq *formats.Request, p formats.Path, accept string) (*formats.RemoteDocument, error) {
	doc, err := h.MemRemote.Metadata(ctx, rq, p, accept)
	if err != nil || doc.Open == nil {
		return doc, err
	}
	open := doc.Open
	doc.Open = func(ctx context.Context) (io.ReadCloser, error) {
		h.opened.Add(1)
		if h.before != nil {
			if err := h.before(ctx); err != nil {
				return nil, err
			}
		}
		return open(ctx)
	}
	return doc, nil
}

// gate asks the gate of f for a file of noarch: the sha256 it announces in hex, "" for none, and the size it hands to the fetch.
func (h *classicHost) gate(ctx context.Context, f *Format, file string) (sum string, size int64, err error) {
	rq := &formats.Request{Host: h, Repo: &repository.Repository{ID: h.repo}}
	p := formats.Path{Path: noarch + "/" + file}
	d, err := f.Remote().BeforeArtifact(ctx, h, rq, p)
	if err != nil {
		return "", 0, err
	}
	fx, _ := f.pending.get(rq.Repo.ID, p.Path)
	return hex.EncodeToString(d.SHA256), fx.record.size, nil
}

// classicOf is a classic index of the .conda files given, each with the digest sumOf and the size 12.
func classicOf(files ...string) string {
	var recs []string
	for _, f := range files {
		recs = append(recs, `"`+f+`":{"sha256":"`+sumOf(f)+`","size":12}`)
	}
	return `{"info":{"subdir":"noarch"},"packages":{},"packages.conda":{` + strings.Join(recs, ",") + `}}`
}

// sumOf is a digest made of a name's first letter.
func sumOf(file string) string { return strings.Repeat(hex.EncodeToString([]byte(file[:1])), 32) }

// TestR_CONDA_014_AClassicIndexIsReadOnceForAllItsFiles: whatever files are asked for, listed or not, a stored classic index is opened
// once, and again when it changed.
func TestR_CONDA_014_AClassicIndexIsReadOnceForAllItsFiles(t *testing.T) {
	f, h := New(), newClassicHost(classicOf("a-1-0.conda", "b-1-0.conda"))
	for _, c := range []struct{ file, sum string }{
		{"x-1-0.conda", ""}, {"y-1-0.conda", ""}, {"b-1-0.conda", sumOf("b")}, {"a-1-0.conda", sumOf("a")}, {"a-1-0.tar.bz2", ""},
	} {
		sum, size, err := h.gate(t.Context(), f, c.file)
		if err != nil || sum != c.sum || (c.sum != "" && size != 12) {
			t.Errorf("%s: the digest %q and the size %d, %v; want %q", c.file, sum, size, err, c.sum)
		}
	}
	if n := h.opened.Load(); n != 1 {
		t.Errorf("five files opened the index %d times, want once", n)
	}
	h.Docs[noarch+"/"+FileRepodata] = []byte(classicOf("x-1-0.conda"))
	if sum, _, err := h.gate(t.Context(), f, "x-1-0.conda"); err != nil || sum != sumOf("x") || h.opened.Load() != 2 {
		t.Errorf("after a change: %q, %v, opened %d times; want the new record and one more read", sum, err, h.opened.Load())
	}
}

// TestR_CONDA_014_AReplicaKeepsABoundedNumberOfClassicFiles: an index that lists more files than one may is read again for every file, and
// its listed file is still found; indexes that fit together are read once each however they are asked for, and one more drops the one used
// least recently.
func TestR_CONDA_014_AReplicaKeepsABoundedNumberOfClassicFiles(t *testing.T) {
	f := New()
	f.classics = newClassicFiles(2, 6)
	large := newClassicHost(classicOf("a-1-0.conda", "b-1-0.conda", "c-1-0.conda"))
	for i, want := range []int32{2, 3} { // the first request also learns that the index is too large
		if sum, _, err := large.gate(t.Context(), f, "c-1-0.conda"); err != nil || sum != sumOf("c") || large.opened.Load() != want {
			t.Errorf("request %d of three files with room for two: %q, %v, opened %d times, want %d", i+1, sum, err, large.opened.Load(), want)
		}
	}
	f.classics = newClassicFiles(2, 6) // an index weighs one more than its files
	var hosts []*classicHost
	for _, repo := range []string{"1", "2", "3"} {
		h := newClassicHost(classicOf("a-1-0.conda", "b-1-0.conda"))
		h.repo = repo
		hosts = append(hosts, h)
	}
	ask := func(h *classicHost, opened int32) {
		t.Helper()
		if sum, _, err := h.gate(t.Context(), f, "b-1-0.conda"); err != nil || sum != sumOf("b") || h.opened.Load() != opened {
			t.Errorf("repository %s: %q, %v, opened %d times, want %d", h.repo, sum, err, h.opened.Load(), opened)
		}
	}
	for range 3 {
		ask(hosts[0], 1)
		ask(hosts[1], 1)
	}
	ask(hosts[2], 1) // drops the first
	ask(hosts[1], 1)
	ask(hosts[0], 2)
}

// TestR_CONDA_014_TheBoundsHoldAnacondaMain: five subdirs of Anaconda's main, as they were on 2026-12-24, are each kept, and
// all of them at once, at 64 bytes a file.
func TestR_CONDA_014_TheBoundsHoldAnacondaMain(t *testing.T) {
	if n := unsafe.Sizeof(listedFile{}); n != 64 {
		t.Errorf("a file takes %d bytes, want 64", n)
	}
	total := 0
	for subdir, files := range map[string]int{"linux-64": 180_554, "win-64": 166_124, "linux-aarch64": 131_024, "osx-arm64": 121_266, "noarch": 12_220} {
		if files > maxClassicIndexFiles {
			t.Errorf("%s lists %d files, more than the %d of an index", subdir, files, maxClassicIndexFiles)
		}
		total += files + 1 // the weight of an index
	}
	if total > maxClassicFiles {
		t.Errorf("the five weigh %d, more than the %d of a replica", total, maxClassicFiles)
	}
}

// TestR_CONDA_014_TheReadOfAClassicIndexIsCharged: a read is charged to the replica's memory and gives it back; the guard's refusal is the
// answer, and nothing of the read is kept.
func TestR_CONDA_014_TheReadOfAClassicIndexIsCharged(t *testing.T) {
	f, h := New(), newClassicHost(classicOf("a-1-0.conda", "b-1-0.conda"))
	l := formattest.WorkLedger{Refuse: true}
	_, _, err := h.gate(l.In(t.Context()), f, "a-1-0.conda")
	if e, ok := errs.As(err); !ok || e.Kind != errs.Unavailable || e.Code != errs.CodeServerBusy {
		t.Errorf("a guard without room: %v, want its 503", err)
	}
	if n := len(f.classics.kept.entries); n != 0 || h.opened.Load() != 1 {
		t.Errorf("%d indexes kept of a refused read, opened %d times", n, h.opened.Load())
	}
	l.Refuse = false
	if sum, _, err := h.gate(l.In(t.Context()), f, "a-1-0.conda"); err != nil || sum != sumOf("a") || h.opened.Load() != 2 {
		t.Errorf("after the refusal: %q, %v, opened %d times, want a second read", sum, err, h.opened.Load())
	}
	if l.Charged < 2*64 || l.Held != 0 {
		t.Errorf("%d bytes charged and %d still held, want at least 128 and none", l.Charged, l.Held)
	}
}

// TestR_CONDA_014_AClassicIndexAnswersAsAScanOfIt: of two records of a file the first counts, one in the other type's section is not its
// record, and a document that is refused past a record still answers for it and for no other file.
func TestR_CONDA_014_AClassicIndexAnswersAsAScanOfIt(t *testing.T) {
	rec := func(file, sum string) string { return `"` + file + `":{"sha256":"` + sumOf(sum) + `"}` }
	doc := `{"packages":{` + rec("b-1-0.conda", "b") + `},"packages.conda":{` + rec("a-1-0.conda", "a") + `,` + rec("a-1-0.conda", "z") +
		`,"c-1-0.conda":[],` + rec("d-1-0.conda", "d") + `}}`
	for _, max := range []int{10, 1} { // kept, and scanned per request
		f, h := New(), newClassicHost(doc)
		f.classics = newClassicFiles(max, 10)
		if sum, size, err := h.gate(t.Context(), f, "a-1-0.conda"); err != nil || sum != sumOf("a") || size != -1 {
			t.Errorf("room for %d: the first record: %q, %d, %v", max, sum, size, err)
		}
		for _, file := range []string{"b-1-0.conda", "d-1-0.conda"} {
			_, _, err := h.gate(t.Context(), f, file)
			if e, ok := errs.As(err); !ok || e.Kind != errs.UpstreamFailed || !strings.Contains(e.Detail, `"c-1-0.conda"`) {
				t.Errorf("room for %d: %s behind a record that is refused: %v, want a 502 that names it", max, file, err)
			}
		}
	}
}

// TestR_CONDA_014_RequestsAtOnceReadAClassicIndexOnce: who asks while the index is read waits for that read; when the request that reads
// ends, one of the others reads and the rest wait for it.
func TestR_CONDA_014_RequestsAtOnceReadAClassicIndexOnce(t *testing.T) {
	for _, c := range []struct {
		name   string
		leaves bool
		opened int32
	}{{"the reader stays", false, 1}, {"the reader leaves", true, 2}} {
		t.Run(c.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				f, h := New(), newClassicHost(classicOf("a-1-0.conda"))
				release := make(chan struct{})
				h.before = func(ctx context.Context) error {
					select {
					case <-release:
						return nil
					case <-ctx.Done():
						return ctx.Err()
					}
				}
				first, leave := context.WithCancel(t.Context())
				defer leave()
				var wg sync.WaitGroup
				ask := func(ctx context.Context, want error) {
					wg.Go(func() {
						if sum, _, err := h.gate(ctx, f, "a-1-0.conda"); !errors.Is(err, want) || want == nil && sum != sumOf("a") {
							t.Errorf("%q, %v; want the record or %v", sum, err, want)
						}
					})
				}
				var gone error
				if c.leaves {
					gone = context.Canceled
				}
				ask(first, gone)
				synctest.Wait()
				for range 9 {
					ask(t.Context(), nil)
				}
				synctest.Wait()
				if c.leaves {
					leave()
					synctest.Wait()
				}
				close(release)
				wg.Wait()
				if n := h.opened.Load(); n != c.opened {
					t.Errorf("ten requests opened the index %d times, want %d", n, c.opened)
				}
			})
		})
	}
}
