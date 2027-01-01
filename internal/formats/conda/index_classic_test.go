package conda

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conda/condatest"
	"github.com/guided-traffic/quader/internal/formats/conda/rows"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/workmem"
)

// fiveHost is a Host whose repository holds five packages of linux-64, read by a caller who reads all of it, or acme-a and acme-b.
func fiveHost(t *testing.T, scoped bool) (*Format, *formattest.Host, *twin) {
	t.Helper()
	f, o, seeded := New(), hostOptions(), false
	if scoped {
		o.Allow = func(g formats.Target) error {
			if !seeded || g.Package == "acme-a" || g.Package == "acme-b" {
				return nil
			}
			return errs.E(errs.Forbidden, errs.CodeForbidden, "no read")
		}
	}
	h := formattest.NewHost(f, o)
	for _, n := range []string{"acme-a", "acme-b", "acme-c", "acme-d", "acme-e"} {
		if err := uploaded(condatest.Spec{Name: n, Version: "1.0", Build: "h0_0", Subdir: "linux-64"})(h); err != nil {
			t.Fatal(err)
		}
	}
	seeded = true
	return f, h, twinOf(h)
}

func plainOf(t *testing.T, p string, body []byte) []byte {
	t.Helper()
	r, _, err := classicReader(t.Context(), io.NopCloser(bytes.NewReader(body)), p != FileRepodata)
	if err != nil {
		t.Fatal(err)
	}
	out, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// TestR_CONDA_010_AClassicIndexPastTheHeldBound: an index past what a request holds is the index a request holds whole, `.json` and
// `.zst`. A caller who reads the whole repository keeps the ETag, and so the 304; a caller whose read depends on the package gets none;
// neither answer has a length. A HEAD there has neither length nor body. A subdir without a record stays 404. Unit tier, the twin, five
// packages of under a kilobyte, milliseconds.
func TestR_CONDA_010_AClassicIndexPastTheHeldBound(t *testing.T) {
	for _, scoped := range []bool{false, true} {
		for _, name := range []string{FileRepodata, FileRepodataZst} {
			t.Run(fmt.Sprintf("%s scoped %v", name, scoped), func(t *testing.T) {
				f, h, _ := fiveHost(t, scoped)
				p := "linux-64/" + name
				whole, err := get(h, p)
				must(t, whole, err, http.StatusOK)
				if n := whole.Header().Get("Content-Length"); n != strconv.Itoa(whole.Body.Len()) || whole.Header().Get("ETag") == "" {
					t.Fatalf("the index held whole: length %q, ETag %q", n, whole.Header().Get("ETag"))
				}
				h.ForgetRenditions()
				f.bounds.HeldIndex = 100
				got, err := get(h, p)
				must(t, got, err, http.StatusOK)
				if !bytes.Equal(plainOf(t, name, got.Body.Bytes()), plainOf(t, name, whole.Body.Bytes())) {
					t.Errorf("sent as it is written:\n%s\nheld whole:\n%s", got.Body, whole.Body)
				}
				wantTag := whole.Header().Get("ETag")
				if scoped {
					wantTag = ""
				}
				if got.Header().Get("ETag") != wantTag || got.Header().Get("Content-Length") != "" || got.Header().Get("Content-Type") != whole.Header().Get("Content-Type") {
					t.Errorf("the headers past the bound: %v", got.Header())
				}
				head, err := h.Serve(context.Background(), http.MethodHead, p, nil, false)
				must(t, head, err, http.StatusOK)
				if head.Header().Get("ETag") != wantTag || head.Header().Get("Content-Length") != "" || head.Body.Len() != 0 {
					t.Errorf("HEAD past the bound: %v, %d bytes", head.Header(), head.Body.Len())
				}
				again, err := get(h, p, func(r *http.Request) { r.Header.Set("If-None-Match", whole.Header().Get("ETag")) })
				want := http.StatusNotModified
				if scoped {
					want = http.StatusOK
				}
				must(t, again, err, want)
				none, err := get(h, "linux-aarch64/"+name)
				must(t, none, err, http.StatusNotFound)
			})
		}
	}
}

// TestR_CONDA_010_TheRenditionOfALargeIndex: the `.zst` of an index past what a request holds is kept as a rendition while its own bytes
// are within it, so the next request reads no row; an index a commit moved while it was read is sent and not kept, and its validator is
// none a later request finds current. Unit tier, the twin, five packages of under a kilobyte, milliseconds.
func TestR_CONDA_010_TheRenditionOfALargeIndex(t *testing.T) {
	f, h, tw := fiveHost(t, false)
	p := "linux-64/" + FileRepodataZst
	small, err := get(h, p)
	must(t, small, err, http.StatusOK)
	h.ForgetRenditions()
	f.bounds.HeldIndex = small.Body.Len() + 64 // above the compressed index, below the plain one
	if n := len(plainOf(t, FileRepodataZst, small.Body.Bytes())); n <= f.bounds.HeldIndex {
		t.Fatalf("the plain index has %d bytes, no more than %d", n, f.bounds.HeldIndex)
	}
	pages := 0
	tw.beforePage = func() { pages++ }
	first, err := get(h, p)
	must(t, first, err, http.StatusOK)
	read := pages
	second, err := get(h, p)
	must(t, second, err, http.StatusOK)
	if read == 0 || pages != read || first.Header().Get("Content-Length") == "" || !bytes.Equal(first.Body.Bytes(), second.Body.Bytes()) {
		t.Errorf("the second request read %d pages after the first's %d, the first's headers %v", pages-read, read, first.Header())
	}

	f.bounds.HeldIndex = heldIndexBytes
	h.ForgetRenditions()
	pages = 0
	tw.beforePage = func() {
		if pages++; pages == 2 {
			r := tw.revs[1]
			tw.revs[1] = rows.Revision{Revision: r.Revision + 1, ChangedAt: r.ChangedAt}
		}
	}
	if len(tw.revs) != 1 || tw.revs[1].Revision == 0 {
		t.Fatalf("the repository's revision is not kept under 1: %v", tw.revs)
	}
	moved, err := get(h, p)
	must(t, moved, err, http.StatusOK)
	read = pages
	again, err := get(h, p, func(r *http.Request) { r.Header.Set("If-None-Match", moved.Header().Get("ETag")) })
	must(t, again, err, http.StatusOK)
	if pages == read {
		t.Error("an index of two revisions was kept as a rendition")
	}
}

// wideStore lists files tiny records of one package, made as they are asked for, and samples what is reachable eight times while they are
// read.
type wideStore struct {
	Store
	files     int
	reachable []uint64
}

func (s *wideStore) ClassicPage(_ context.Context, _ int64, subdir string, conda bool, after string) (rows.ClassicPage, error) {
	from := 0
	if after != "" {
		if _, err := fmt.Sscanf(after, "acme-1-%d.conda", &from); err != nil {
			return rows.ClassicPage{}, err
		}
		from++
	}
	if !conda || from == s.files {
		return rows.ClassicPage{}, nil
	}
	if from%(s.files/8) == 0 {
		runtime.GC()
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		s.reachable = append(s.reachable, m.HeapAlloc)
	}
	out := rows.ClassicPage{More: true}
	sums := `","build_number":0,"depends":[],"md5":"` + strings.Repeat("0", 32) + `","name":"acme","sha256":"` + strings.Repeat("0", 64) + `","size":1,"subdir":"` + subdir + `","version":"1"}`
	for i := from; i < min(from+100, s.files); i++ {
		b := fmt.Sprintf("%06d", i)
		out.Records = append(out.Records, rows.Classic{
			Name: "acme", File: "acme-1-" + b + ".conda", JSON: []byte(`{"build":"` + b + sums),
		})
	}
	return out, nil
}

// discard is an answer nobody keeps; it counts the bytes.
type discard struct {
	h http.Header
	n int
}

func (d *discard) Header() http.Header { return d.h }
func (d *discard) WriteHeader(int)     {}
func (d *discard) Write(p []byte) (int, error) {
	d.n += len(p)
	return len(p), nil
}

// TestR_CONDA_010_WhatARenderHoldsDoesNotGrow: what the classic index of a local repository holds while it is written, and what a
// virtual repository's merge holds of a local member, does not grow with the number of files: from a quarter to the end of 4,000 records,
// 980 KB of index, less than 256 KB more are reachable. The first quarter is left out: the compressor takes its window there. Unit tier,
// records made as they are read, under 1 s.
func TestR_CONDA_010_WhatARenderHoldsDoesNotGrow(t *testing.T) {
	const files, bound = 4_000, 256 << 10
	host, _ := newHost(t)
	answer := func(st Store, w http.ResponseWriter, kind pathKind, limit int) error {
		x := &indexAnswer{
			rq: &formats.Request{Request: &http.Request{Method: http.MethodGet, Header: http.Header{}}, Host: host}, w: w, st: st, all: true,
			cp: condaPath{subdir: "linux-64", kind: kind},
		}
		return x.classic(context.Background(), limit)
	}
	for name, run := range map[string]func(Store, *discard) error{
		"the json": func(st Store, w *discard) error { return answer(st, w, kindRepodata, 64<<10) },
		"the zst":  func(st Store, w *discard) error { return answer(st, w, kindRepodataZst, 2<<10) },
		"a merge": func(st Store, w *discard) error {
			v := &vview{subdir: "linux-64", ms: []*vmember{{pm: formats.PlannedMember{Tier: formats.TierLocal}}}}
			v.c = &vchoice{picks: map[string]vpick{"acme": {member: 0, inSub: true}}}
			members, err := v.mergeMembers(st, vreads{}, nil)
			if err != nil {
				return err
			}
			_, err = writeMerged(context.Background(), w, "linux-64", members, false)
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			st, w := &wideStore{files: files}, &discard{h: http.Header{}}
			if err := run(st, w); err != nil {
				t.Fatal(err)
			}
			if name != "the zst" && w.n < 90*files {
				t.Fatalf("the index has %d bytes", w.n)
			}
			if len(st.reachable) != 8 {
				t.Fatalf("%d samples, want 8", len(st.reachable))
			}
			if first, most := st.reachable[2], slices.Max(st.reachable[2:]); most-first > bound {
				t.Errorf("%d more bytes were reachable while the records were written, want fewer than %d", most-first, bound)
			}
		})
	}
}

// fullGuard refuses the first charge past n bytes.
type fullGuard struct{ n, charged int64 }

func (g *fullGuard) ChargeWork(_ context.Context, n int64) (func(), error) {
	if g.charged+n > g.n {
		return nil, errs.E(errs.Unavailable, errs.CodeUnavailable, "full")
	}
	g.charged += n
	return func() { g.charged -= n }, nil
}

// TestR_CONDA_010_WhatARequestHoldsIsCharged: what is held of an index is charged to the replica's memory guard before it is held, and
// given back when it is sent on or the answer ends; a guard without room refuses before the status line. Unit tier, microseconds.
func TestR_CONDA_010_WhatARequestHoldsIsCharged(t *testing.T) {
	g := &fullGuard{n: classicChargeStep}
	var out bytes.Buffer
	h := newHeld(workmem.With(context.Background(), g), 8, func() (io.Writer, error) { return &out, nil })
	for _, p := range []string{"1234", "5678"} {
		if _, err := io.WriteString(h, p); err != nil {
			t.Fatal(err)
		}
	}
	if g.charged != classicChargeStep || h.passed() || cap(h.buf) != 8 || out.Len() != 0 {
		t.Fatalf("held to the bound: %d charged, room for %d, %d sent", g.charged, cap(h.buf), out.Len())
	}
	if _, err := io.WriteString(h, "9"); err != nil || g.charged != 0 || out.String() != "123456789" || h.buf != nil {
		t.Fatalf("past it: %v, %d charged, sent %q", err, g.charged, out.String())
	}
	h = newHeld(workmem.With(context.Background(), &fullGuard{}), 8, nil)
	if _, err := io.WriteString(h, "1"); errs.KindOf(err) != errs.Unavailable {
		t.Fatalf("a full guard: %v", err)
	}
}
