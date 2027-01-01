package conda

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conda/condapkg"
	"github.com/guided-traffic/quader/internal/formats/conda/repodata"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
	"github.com/guided-traffic/quader/internal/workmem"
)

// sourceRemote is the kit's upstream whose stored documents a test takes away, and whose reads it watches.
type sourceRemote struct {
	*formattest.MemRemote
	gone atomic.Bool
	read func() error
	// fetched is when the documents were fetched; the zero time says nothing.
	fetched time.Time
}

func (r *sourceRemote) Metadata(ctx context.Context, rq *formats.Request, p formats.Path, variant string) (*formats.RemoteDocument, error) {
	d, err := r.MemRemote.Metadata(ctx, rq, p, variant)
	if err != nil {
		return nil, err
	}
	reads := func() error {
		if r.gone.Load() {
			return errors.New("the stored document was opened")
		}
		if r.read != nil {
			return r.read()
		}
		return nil
	}
	out, open, whole := *d, d.Open, d.Bytes
	out.FetchedAt = r.fetched
	out.Open = func(ctx context.Context) (io.ReadCloser, error) {
		if err := reads(); err != nil {
			return nil, err
		}
		return open(ctx)
	}
	out.Bytes = func(ctx context.Context) ([]byte, error) {
		if err := reads(); err != nil {
			return nil, err
		}
		return whole(ctx)
	}
	return &out, nil
}

// viewHost is a remote over the kit's channel, with a rule that touches none of its names when ruled, for the caller who holds at the
// request; held is the bound of a held index.
func viewHost(t *testing.T, ruled bool, held int, who *formattest.Reader) (*formattest.Host, *sourceRemote) {
	t.Helper()
	f := New()
	f.bounds.HeldIndex = held
	return viewHostOver(t, f, ruled, who)
}

func viewHostOver(t *testing.T, f *Format, ruled bool, who *formattest.Reader) (*formattest.Host, *sourceRemote) {
	t.Helper()
	remote := &sourceRemote{MemRemote: kitRemote(kitKept)}
	o := hostOptions()
	o.Class, o.RemoteURL, o.Remote = formats.Remote, kitUpstream, remote
	o.Reader = func() formattest.Reader { return *who }
	if ruled {
		o.Delivery = &formattest.DeliveryRules{Mode: rc.AllExceptBlocked, Rules: []rules.Rule{{Kind: rc.KindPackage, Name: "acme-blocked", Effect: rc.Block}}}
	}
	h := formattest.NewHost(f, o)
	if ruled {
		tw := twinOf(h)
		for p, b := range remote.Docs {
			tw.storeDocument(h.Ref().ID, p, b)
		}
		tw.buildsFor(h)
	}
	return h, remote
}

// listed are the names an index of noarch lists.
func listed(t *testing.T, name string, body []byte) []string {
	t.Helper()
	names := map[string]bool{}
	if name == FileShardIndex {
		ix, err := repodata.ReadShardIndex(t.Context(), body, shardLimits())
		if err != nil {
			t.Fatal(err)
		}
		return slices.Sorted(maps.Keys(ix.Shards))
	}
	var doc struct {
		Conda map[string]json.RawMessage `json:"packages.conda"`
		TarBz map[string]json.RawMessage `json:"packages"`
	}
	if err := json.Unmarshal(plainOf(t, name, body), &doc); err != nil {
		t.Fatal(err)
	}
	for _, sec := range []map[string]json.RawMessage{doc.Conda, doc.TarBz} {
		for file := range sec {
			fn, err := condapkg.ParseFileName(file)
			if err != nil {
				t.Fatal(err)
			}
			names[fn.Name] = true
		}
	}
	return slices.Sorted(maps.Keys(names))
}

func revalidate(etag string) func(*http.Request) {
	return func(r *http.Request) { r.Header.Set("If-None-Match", etag) }
}

func only(name string) func(string) bool { return func(n string) bool { return n == name } }

var indexNames = []string{FileShardIndex, FileRepodata, FileRepodataZst}

// TestR_CONDA_015_AFilteredIndexIsKeptPerReadSet: a caller whose read depends on the name gets a remote's indexes with a validator, and
// a second caller of the same read set gets the same bytes and a 304 without the stored index being opened; a caller of another read set
// gets its own names under another validator, and one who reads everything gets every name. A caller without a read set gets its names and
// leaves nothing for another. With and without delivery rules. Unit tier, the kit's upstream of two packages, milliseconds.
func TestR_CONDA_015_AFilteredIndexIsKeptPerReadSet(t *testing.T) {
	for _, ruled := range []bool{false, true} {
		for _, name := range indexNames {
			t.Run(map[bool]string{false: "stored ", true: "under rules "}[ruled]+name, func(t *testing.T) {
				who := formattest.Reader{Reads: only(kitPackage), Set: "kit"}
				h, remote := viewHost(t, ruled, heldIndexBytes, &who)
				p := noarch + "/" + name
				ask := func(want int, opts ...func(*http.Request)) *formattest.Response {
					t.Helper()
					r, err := get(h, p, opts...)
					return must(t, r, err, want)
				}
				lists := func(r *formattest.Response, want ...string) {
					t.Helper()
					if got := listed(t, name, r.Body.Bytes()); !slices.Equal(got, want) {
						t.Errorf("the index lists %v, want %v", got, want)
					}
				}
				alone := who
				alone.Set = ""
				who = alone
				first := ask(http.StatusOK)
				lists(first, kitPackage)
				if name != FileShardIndex && first.Header().Get("ETag") != "" {
					t.Error("an index made for one caller has a validator")
				}

				who.Set = "kit"
				first = ask(http.StatusOK)
				lists(first, kitPackage)
				etag := first.Header().Get("ETag")
				if etag == "" || first.Header().Get("Content-Length") == "" {
					t.Fatalf("no validator or no length: %v", first.Header())
				}
				remote.gone.Store(true)
				blobs := twinOf(h).blobs
				twinOf(h).blobs = nil
				if again := ask(http.StatusOK); !bytes.Equal(again.Body.Bytes(), first.Body.Bytes()) || again.Header().Get("ETag") != etag {
					t.Error("the second caller of the read set got another index")
				}
				if r := ask(http.StatusNotModified, revalidate(etag)); r.Header().Get("ETag") != etag || r.Body.Len() != 0 {
					t.Errorf("the 304: %v", r.Header())
				}
				h.ForgetRenditions()
				ask(http.StatusNotModified, revalidate(etag)) // the key alone answers it
				remote.gone.Store(false)
				twinOf(h).blobs = blobs

				who = formattest.Reader{Reads: only("acme-other"), Set: "other"}
				other := ask(http.StatusOK, revalidate(etag))
				lists(other, "acme-other")
				if other.Header().Get("ETag") == etag {
					t.Error("two read sets have one validator")
				}
				who = formattest.Reader{}
				whole := ask(http.StatusOK, revalidate(etag))
				lists(whole, kitPackage, "acme-other")
				who = alone
				lists(ask(http.StatusOK, revalidate(etag)), kitPackage)
			})
		}
	}
}

// TestR_CONDA_015_CallersOfOneReadSetShareARender: a request of a rendering in flight waits for it, and the stored index is read for one.
func TestR_CONDA_015_CallersOfOneReadSetShareARender(t *testing.T) {
	for _, name := range indexNames {
		t.Run(name, func(t *testing.T) {
			started, waiting := make(chan struct{}), make(chan struct{})
			var once sync.Once
			who := formattest.Reader{Set: "kit", Reads: func(n string) bool {
				once.Do(func() { close(started); <-waiting }) // the first render is held where it filters
				return n == kitPackage
			}}
			h, remote := viewHost(t, false, heldIndexBytes, &who)
			var reads atomic.Int64
			remote.read = func() error { reads.Add(1); return nil }
			type answer struct {
				r   *formattest.Response
				err error
			}
			answers := make(chan answer, 2)
			ask := func() { r, err := get(h, noarch+"/"+name); answers <- answer{r, err} }
			go ask()
			<-started
			go ask()
			for end := time.Now().Add(10 * time.Second); h.RenderWaiters() == 0; time.Sleep(time.Millisecond) {
				if time.Now().After(end) {
					t.Error("the second request did not wait for the render in flight")
					break
				}
			}
			close(waiting)
			a, b := <-answers, <-answers
			if !bytes.Equal(must(t, a.r, a.err, http.StatusOK).Body.Bytes(), must(t, b.r, b.err, http.StatusOK).Body.Bytes()) {
				t.Error("two callers of one render got two indexes")
			}
			both := reads.Load()
			h.ForgetRenditions()
			r, err := get(h, noarch+"/"+name)
			must(t, r, err, http.StatusOK)
			if want := reads.Load() - both; both != want { // what one caller reads
				t.Errorf("two callers read the stored index %d times, want %d", both, want)
			}
		})
	}
}

// TestR_CONDA_015_AFilteredIndexTakesAPlace: a remote's stored index and its build, filtered for a caller with a read set, are rendered in
// one of the replica's places (Q-CONDA-78090), and for one without, whose index is sent while it is written, in none. Unit tier, the kit's
// upstream of two packages, milliseconds.
func TestR_CONDA_015_AFilteredIndexTakesAPlace(t *testing.T) {
	for _, ruled := range []bool{false, true} {
		for set, want := range map[string]int{"kit": 1, "": 0} {
			f, most := New(), 0
			who := formattest.Reader{Set: set, Reads: func(n string) bool {
				most = max(most, len(f.merges))
				return n == kitPackage
			}}
			h, _ := viewHostOver(t, f, ruled, &who)
			r, err := get(h, noarch+"/"+FileRepodata)
			if got := listed(t, FileRepodata, must(t, r, err, http.StatusOK).Body.Bytes()); !slices.Equal(got, []string{kitPackage}) {
				t.Errorf("the index lists %v", got)
			}
			if most != want || len(f.merges) != 0 {
				t.Errorf("under rules %v, read set %q: %d places taken, want %d, and %d after it", ruled, set, most, want, len(f.merges))
			}
		}
	}
}

// firstRefused is the kit's upstream whose first fetch of a file waits for release and is refused, as a fetch its caller may not make.
type firstRefused struct {
	*formattest.MemRemote
	fetches          atomic.Int64
	started, release chan struct{}
}

func (r *firstRefused) FetchOwn(ctx context.Context, rq *formats.Request, p formats.Path, want formats.Digests, keep int64) ([]byte, error) {
	if r.fetches.Add(1) > 1 {
		return r.MemRemote.FetchOwn(ctx, rq, p, want, keep)
	}
	close(r.started)
	<-r.release
	return nil, errs.E(errs.Forbidden, errs.CodePopulateNotPermitted, "not this caller")
}

// TestR_CONDA_015_AFetchIsItsCallersOwn: two callers of one read set ask a shard index whose rendering needs a shard the remote has not
// stored; the refusal of the first one's fetch is the first one's answer, and the second one, who may fetch, gets its index. Unit tier,
// the kit's upstream of two packages, milliseconds.
func TestR_CONDA_015_AFetchIsItsCallersOwn(t *testing.T) {
	remote := &firstRefused{MemRemote: kitRemote(kitKept), started: make(chan struct{}), release: make(chan struct{})}
	o := hostOptions()
	o.Class, o.RemoteURL, o.Remote = formats.Remote, kitUpstream, remote
	o.Reader = func() formattest.Reader { return formattest.Reader{Reads: only(kitPackage), Set: "kit"} }
	o.Delivery = &formattest.DeliveryRules{Mode: rc.AllExceptBlocked, Rules: []rules.Rule{
		{Kind: rc.KindVersion, Name: kitPackage, Version: kitRefused, Effect: rc.Block},
	}}
	h := formattest.NewHost(New(), o)
	type answer struct {
		r   *formattest.Response
		err error
	}
	ask := func() chan answer {
		out := make(chan answer, 1)
		go func() { r, err := get(h, noarch+"/"+FileShardIndex); out <- answer{r, err} }()
		return out
	}
	first := ask()
	<-remote.started
	second := ask()
	for end := time.Now().Add(10 * time.Second); remote.fetches.Load() < 2 && h.RenderWaiters() == 0; time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Error("the second request neither fetched nor waited")
			break
		}
	}
	close(remote.release)
	a, b := <-first, <-second
	must(t, a.r, a.err, http.StatusForbidden)
	if got := listed(t, FileShardIndex, must(t, b.r, b.err, http.StatusOK).Body.Bytes()); !slices.Equal(got, []string{kitPackage}) {
		t.Errorf("the second caller's index lists %v", got)
	}
}

// TestR_CONDA_015_AReadOfTheStoredIndexIsItsCallersOwn: two callers of one read set ask a classic index, and the first one's render cannot
// read its stored bytes. An error that is that request's own answers the first alone, and the second, who can read them, gets its index
// from its own render; any other error answers both, from one render. Unit tier, the kit's upstream of two packages, milliseconds.
func TestR_CONDA_015_AReadOfTheStoredIndexIsItsCallersOwn(t *testing.T) {
	lost := errs.E(errs.Unavailable, errs.CodeContentUnavailable, "not read")
	for _, name := range indexNames[1:] {
		for _, c := range []struct {
			what   string
			err    error
			second int
		}{
			{"the request's own error", errs.Own(lost), http.StatusOK},
			{"an error of anyone's read", lost, http.StatusServiceUnavailable},
		} {
			t.Run(name+" "+c.what, func(t *testing.T) {
				who := formattest.Reader{Reads: only(kitPackage), Set: "kit"}
				h, remote := viewHost(t, false, heldIndexBytes, &who)
				var reads atomic.Int64
				started, release := make(chan struct{}), make(chan struct{})
				remote.read = func() error {
					if reads.Add(1) != 1 {
						return nil
					}
					close(started)
					<-release
					return c.err
				}
				type answer struct {
					r   *formattest.Response
					err error
				}
				ask := func() chan answer {
					out := make(chan answer, 1)
					go func() { r, err := get(h, noarch+"/"+name); out <- answer{r, err} }()
					return out
				}
				first := ask()
				<-started
				second := ask()
				for end := time.Now().Add(10 * time.Second); h.RenderWaiters() == 0; time.Sleep(time.Millisecond) {
					if time.Now().After(end) {
						t.Error("the second request did not wait for the render in flight")
						break
					}
				}
				close(release)
				a, b := <-first, <-second
				must(t, a.r, a.err, http.StatusServiceUnavailable)
				got := must(t, b.r, b.err, c.second)
				if c.second != http.StatusOK {
					if n := reads.Load(); n != 1 {
						t.Errorf("the stored index was read %d times, want once for both", n)
					}
					return
				}
				if got := listed(t, name, got.Body.Bytes()); !slices.Equal(got, []string{kitPackage}) {
					t.Errorf("the second caller's index lists %v", got)
				}
			})
		}
	}
}

// refusing is a ticket of the memory guard with no room for the charges refuse names.
type refusing struct{ refuse func(n int64) bool }

func (r refusing) ChargeWork(_ context.Context, n int64) (func(), error) {
	if r.refuse(n) {
		return nil, errors.New("no room")
	}
	return func() {}, nil
}

// TestR_CONDA_015_AFilteredIndexThatIsNotHeldIsStreamed: a classic rendering past the bound of a held index, or one the memory guard has
// no room to hold, is sent while it is written, without a length, with the validator and the bytes a held one of the key has; it leaves a
// mark, by which the next request of the key holds nothing. Unit tier, an index of under a kilobyte, milliseconds.
func TestR_CONDA_015_AFilteredIndexThatIsNotHeldIsStreamed(t *testing.T) {
	for _, name := range indexNames[1:] {
		t.Run(name, func(t *testing.T) {
			who := formattest.Reader{Reads: only(kitPackage), Set: "kit"}
			p := noarch + "/" + name
			h, _ := viewHost(t, false, heldIndexBytes, &who)
			r, err := get(h, p)
			held := must(t, r, err, http.StatusOK)
			for _, c := range []struct {
				why    string
				bound  int
				refuse func(int64) bool
			}{
				{"past the bound", 100, func(int64) bool { return false }},
				{"no room for the hold", heldIndexBytes, func(n int64) bool { return n == classicChargeStep }},
			} {
				t.Run(c.why, func(t *testing.T) {
					h, remote := viewHost(t, false, c.bound, &who)
					var reads atomic.Int64
					remote.read = func() error { reads.Add(1); return nil }
					ask := func(refuse func(int64) bool) *formattest.Response {
						t.Helper()
						r, err := h.Serve(workmem.With(t.Context(), refusing{refuse}), http.MethodGet, p, nil, false)
						return must(t, r, err, http.StatusOK)
					}
					first := ask(c.refuse)
					tried := reads.Swap(0)
					second := ask(func(n int64) bool { return n == classicChargeStep || c.refuse(n) })
					for _, r := range []*formattest.Response{first, second} {
						if !bytes.Equal(r.Body.Bytes(), held.Body.Bytes()) || r.Header().Get("ETag") != held.Header().Get("ETag") {
							t.Error("the streamed index is not the held one")
						}
						if r.Header().Get("Content-Length") != "" {
							t.Error("a streamed index has a length")
						}
					}
					if streamed := reads.Load(); streamed >= tried {
						t.Errorf("the marked key read its source %d times, the first request %d times", streamed, tried)
					}
					r, err := get(h, p, revalidate(held.Header().Get("ETag")))
					must(t, r, err, http.StatusNotModified)
				})
			}
			head, err := h.Serve(t.Context(), http.MethodHead, p, nil, false)
			if must(t, head, err, http.StatusOK).Header().Get("Content-Length") != held.Header().Get("Content-Length") {
				t.Errorf("a HEAD of a kept index: %v", head.Header())
			}
		})
	}
}

// TestR_CONDA_015_AShardIsDecidedAsTheIndexListsIt: the shard of a name the caller's index lists is served, that of one it leaves out is
// 404 as a hash no index names.
func TestR_CONDA_015_AShardIsDecidedAsTheIndexListsIt(t *testing.T) {
	who := formattest.Reader{Reads: only(kitPackage), Set: "kit"}
	h, _ := viewHost(t, false, heldIndexBytes, &who)
	r, err := get(h, noarch+"/"+FileShardIndex)
	mine, rerr := repodata.ReadShardIndex(t.Context(), must(t, r, err, http.StatusOK).Body.Bytes(), shardLimits())
	if rerr != nil || len(mine.Shards) != 1 {
		t.Fatalf("%v, %v", mine.Shards, rerr)
	}
	for p := range kitChannel(kitKept).Shards {
		if !strings.HasPrefix(p, noarch+"/") {
			continue
		}
		cp, _ := parsePath(p)
		want := http.StatusNotFound
		if cp.hash == mine.Shards[kitPackage] {
			want = http.StatusOK
		}
		r, err := get(h, p)
		must(t, r, err, want)
	}
}
