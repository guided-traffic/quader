package conda

import (
	"context"
	"encoding/hex"
	"io"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conda/condapkg"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/repository"
)

// The gate of a remote whose upstream has no shard index, over a fake upstream that counts how often its classic index is opened. The
// documents are a few hundred bytes.

// classicHost is a host whose remote holds the classic index doc of noarch and nothing else.
type classicHost struct {
	formats.Host
	*formattest.MemRemote
	readings formattest.Readings
	opened   atomic.Int32
}

func newClassicHost(doc string) *classicHost {
	return &classicHost{MemRemote: &formattest.MemRemote{Docs: map[string][]byte{noarch + "/" + FileRepodata: []byte(doc)}, NegativeMisses: true}}
}

func (h *classicHost) Remote() formats.RemoteFetcher  { return h }
func (h *classicHost) Readings() formats.ReadingCache { return &h.readings }

func (h *classicHost) Metadata(ctx context.Context, rq *formats.Request, p formats.Path, accept string) (*formats.RemoteDocument, error) {
	doc, err := h.MemRemote.Metadata(ctx, rq, p, accept)
	if err != nil || doc.Open == nil {
		return doc, err
	}
	open := doc.Open
	doc.Open = func(ctx context.Context) (io.ReadCloser, error) {
		h.opened.Add(1)
		return open(ctx)
	}
	return doc, nil
}

// gate asks the gate of f for a file of noarch: the sha256 it announces in hex, "" for none, and the size it hands to the fetch.
func (h *classicHost) gate(ctx context.Context, f *Format, file string) (sum string, size int64, err error) {
	rq := &formats.Request{Host: h, Repo: &repository.Repository{ID: "7"}}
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

// TestR_CONDA_014_AnIndexPastOneReadingIsKeptInParts: an index that lists more files than one reading holds is read once for each part of
// it a file is asked of, the first request learning that it is too large (Q-CONDA-28100); a part that is too large itself is read again for
// every file, and a listed file is found either way.
func TestR_CONDA_014_AnIndexPastOneReadingIsKeptInParts(t *testing.T) {
	const a, b = "a-1-0.conda", "b-1-0.conda"
	partOfFile := func(file string) int { return partOf(fileHash(condapkg.Conda, file)) }
	if partOfFile(a) == partOfFile(b) {
		t.Fatal("the two files fall to one part")
	}
	besideA := func(name string) string { // another file of the part of a
		for i := 0; ; i++ {
			if file := name + "-" + strconv.Itoa(i) + "-0.conda"; partOfFile(file) == partOfFile(a) {
				return file
			}
		}
	}
	listed, unlisted := besideA("c"), besideA("x")
	for _, c := range []struct {
		name   string
		files  []string
		opened []int32 // after asking for a, a, b, b and a file no record names, of the part of a
	}{
		{"every part holds", []string{a, b}, []int32{2, 2, 3, 3, 3}},
		{"the part of a does not", []string{a, b, listed}, []int32{3, 4, 5, 5, 6}},
	} {
		f, h := New(), newClassicHost(classicOf(c.files...))
		f.maxListed = 1
		for i, file := range []string{a, a, b, b, unlisted} {
			want := sumOf(file)
			if file == unlisted {
				want = ""
			}
			if sum, _, err := h.gate(t.Context(), f, file); err != nil || sum != want || h.opened.Load() != c.opened[i] {
				t.Errorf("%s, request %d, %s: %q, %v, opened %d times, want %d", c.name, i+1, file, sum, err, h.opened.Load(), c.opened[i])
			}
		}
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
	if n, _ := h.readings.Held(readingClassicFiles); n != 0 || h.opened.Load() != 1 {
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
// record, and a document whose fault stands past a record still answers for it and for no other file.
func TestR_CONDA_014_AClassicIndexAnswersAsAScanOfIt(t *testing.T) {
	rec := func(file, sum string) string { return `"` + file + `":{"sha256":"` + sumOf(sum) + `"}` }
	doc := `{"packages":{` + rec("b-1-0.conda", "b") + `},"packages.conda":{` + rec("a-1-0.conda", "a") + `,` + rec("a-1-0.conda", "z") +
		`,"c-1-0.conda":{"x":tru},` + rec("d-1-0.conda", "d") + `}}`
	for _, max := range []int{10, 1} { // read whole, and in parts
		f, h := New(), newClassicHost(doc)
		f.maxListed = max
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
