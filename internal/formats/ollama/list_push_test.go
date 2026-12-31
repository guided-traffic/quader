package ollama

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/workmem"
)

// What the push of a model list costs: it follows the models the list names, not how often it names them.

// countingHost is the kit's host that counts the reads of each path.
type countingHost struct {
	formats.Host
	opens map[string]int
}

func (h countingHost) Items() formats.ItemStore { return countingItems{h.Host.Items(), h.opens} }

type countingItems struct {
	formats.ItemStore
	opens map[string]int
}

func (s countingItems) Open(ctx context.Context, it formats.Item) (io.ReadCloser, error) {
	s.opens[it.Ref.Path]++
	return s.ItemStore.Open(ctx, it)
}

// listTarget sends a push through a virtual repository to the local repository it/target.
type listTarget struct{ proceedResolver }

func (listTarget) DeployTarget(context.Context, *formats.Request) (*repository.Repository, error) {
	// The kit's host holds the one repository of ID 1.
	return &repository.Repository{ID: "1", Name: qname.Repo{Project: "it", Key: "target"}, Class: repository.Local, Format: string(ID)}, nil
}

// charger stands in for the request's ticket of the memory guard: what is held now, the most at once, and every charge.
type charger struct {
	asked      []int64
	held, most int64
	refuse     bool
}

func (c *charger) ChargeWork(_ context.Context, n int64) (func(), error) {
	c.asked = append(c.asked, n)
	if c.refuse {
		return nil, errs.E(errs.Unavailable, errs.CodeServerBusy, "The replica is at the limit of what its memory holds; retry.")
	}
	c.held += n
	c.most = max(c.most, c.held)
	return func() { c.held -= n }, nil
}

// TestR_OLL_009_AListReadsAndRecordsEachModelItNamesOnce: a list that names one model in 1,000 entries reads that model once, asks for each
// of its files once and writes its row once, pushed to a local repository and through a virtual one; the list is stored byte for byte with
// all its entries. Hundredths of a second; a model of three blobs of bytes, a list of 170 KB.
func TestR_OLL_009_AListReadsAndRecordsEachModelItNamesOnce(t *testing.T) {
	const name, entries = "team/llama", 1000
	cfg, layers := model("child")
	child := manifestOf(cfg, layers)
	list := listOf(slices.Repeat([][]byte{child}, entries)...)
	for _, class := range []formats.Class{formats.Local, formats.Virtual} {
		t.Run(string(class), func(t *testing.T) {
			o := hostOptions()
			o.Class = class
			if class == formats.Virtual {
				o.Resolver = listTarget{}
			}
			h := formattest.NewHost(New(), o)
			tw := bind(h)
			putBlobs(h, name, cfg, layers[0], layers[1], blob{data: child})
			rq, err := h.NewRequest(t.Context(), http.MethodPut, "v2/"+name+"/manifests/latest", bytes.NewReader(list))
			if err != nil {
				t.Fatal(err)
			}
			rq.Header.Set("Content-Type", TypeList)
			rq.ContentLength = int64(len(list))
			counted := countingHost{h, map[string]int{}}
			rq.Host = counted
			if r := h.ServeRequest(rq, false); r.Code != http.StatusCreated {
				t.Fatalf("the push: %d %s %v", r.Code, r.Body, h.Violations())
			}
			if n := counted.opens[BlobPath(name, digest(child))]; n != 1 {
				t.Errorf("the child was read %d times, want once", n)
			}
			if n := tw.puts[digest(child)]; n != 1 {
				t.Errorf("the child's row was written %d times, want once", n)
			}
			// The child, its config and its two layers.
			if tw.mostAsked != 4 {
				t.Errorf("a check asked for %d files, want 4", tw.mostAsked)
			}
			if got := h.LiveItems(name + "/_manifests/")[ManifestPath(name, digest(list))]; got != mustDigest(t, digest(list)) {
				t.Errorf("the list is stored as %x, not as it was sent", got)
			}
			if refs, _ := tw.References(t.Context(), nil, 0, name, mustDigest(t, digest(list))); len(refs) != 1 {
				t.Errorf("the list has %d references, want the one child", len(refs))
			}
		})
	}
}

// TestR_OLL_009_APushChargesWhatItReadsToTheMemoryGuard: the parse of the manifest and of each child is charged by its values before it
// starts and given back when it ends; twice the bytes of the children, and what their files and rows hold, stay charged until the request
// ends, a child named twice once; and a refused charge answers 503 and stores nothing. Milliseconds; two models of three blobs of bytes.
func TestR_OLL_009_APushChargesWhatItReadsToTheMemoryGuard(t *testing.T) {
	const name = "team/llama"
	fx := newFixture(t)
	cfgA, layersA := model("a")
	cfgB, layersB := model("b")
	a, b := manifestOf(cfgA, layersA), manifestOf(cfgB, layersB)
	putBlobs(fx.h, name, cfgA, layersA[0], layersA[1], blob{data: a}, cfgB, layersB[0], layersB[1], blob{data: b})
	list := listOf(a, b, a)
	push := func(c *charger) *formattest.Response {
		t.Helper()
		r, err := fx.h.Serve(workmem.With(t.Context(), c), http.MethodPut, "v2/"+name+"/manifests/latest", bytes.NewReader(list), false, func(r *http.Request) {
			r.Header.Set("Content-Type", TypeList)
			r.ContentLength = int64(len(list))
		})
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	if r := push(&charger{refuse: true}); r.Code != http.StatusServiceUnavailable || !strings.Contains(r.Body.String(), codeUnavailable) || len(fx.h.LiveItems(name+"/_tags/")) != 0 {
		t.Fatalf("a refused charge: %d %s, tags %v", r.Code, r.Body, fx.h.LiveItems(name+"/_tags/"))
	}
	c := &charger{}
	if r := push(c); r.Code != http.StatusCreated {
		t.Fatalf("the push: %d %s", r.Code, r.Body)
	}
	la, lb := int64(len(a)), int64(len(b))
	cost, file := workmem.JSONCost, int64(refBytes+rowBytes)
	if want := []int64{cost(list), 2 * file, 2 * la, cost(a), 3 * file, 2 * lb, cost(b), 3 * file}; !slices.Equal(c.asked, want) {
		t.Errorf("charged %v, want %v", c.asked, want)
	}
	if c.held != 0 || c.most < 2*la+2*lb+cost(b) {
		t.Errorf("%d bytes held after the request, at most %d during it; want none after, and the children held beside the parse", c.held, c.most)
	}
}

// TestR_OLL_004_TheParseOfAManifestIsChargedByItsValues: a member the reader ignores costs what its values do; a manifest a remote fetched
// and a stored one a screen reads are charged and given back, and a replica without room is told from a manifest the reader does not take.
// Unit, milliseconds; 80 KB of zeros.
func TestR_OLL_004_TheParseOfAManifestIsChargedByItsValues(t *testing.T) {
	const zeros = 40_000
	body := bytes.Replace(manifestOf(model("a")), []byte("{"), []byte(`{"unknown":[`+strings.Repeat("0,", zeros-1)+`0],`), 1)
	for what, read := range map[string]func(ctx context.Context) error{
		"a push": func(ctx context.Context) error { _, err := parseCharged(ctx, body, TypeModel); return err },
		"a fetch": func(ctx context.Context) error {
			_, err := (remoteAdapter{}).PrepareFill(ctx, formats.RemoteContext{}, formats.Path{Path: TagPath("team/m", "1")}, TypeModel, bytes.NewReader(body), int64(len(body)))
			return err
		},
		"a screen": func(ctx context.Context) error {
			m, err := parseStored(ctx, body)
			if err == nil && m == nil {
				return errors.New("no manifest")
			}
			return err
		},
	} {
		c := &charger{}
		if err := read(workmem.With(t.Context(), c)); err != nil || len(c.asked) != 1 || c.asked[0] < 300*zeros || c.held != 0 {
			t.Errorf("%s: charged %v, %d held, %v; want at least %d and none held", what, c.asked, c.held, err, 300*zeros)
		}
		if err := read(workmem.With(t.Context(), &charger{refuse: true})); !untrusted.NoRoom(err) {
			t.Errorf("%s without room: %v, want the guard's refusal", what, err)
		}
	}
}

// TestR_OLL_004_TheSizesOfAModelNeverWrap: the sum of the sizes a manifest declares stops at the largest number, in the row a fill records
// and in the size a lookup adds up over a list's children, which counts a child named twice once. Microseconds; no byte of a layer.
func TestR_OLL_004_TheSizesOfAModelNeverWrap(t *testing.T) {
	doc := func(seed string) []byte {
		return []byte(fmt.Sprintf(`{"schemaVersion":2,"config":{"mediaType":"a/b","digest":%q,"size":1},"layers":[{"mediaType":"a/b","digest":%q,"size":%d},{"mediaType":"a/b","digest":%q,"size":%d}]}`,
			digest([]byte(seed)), digest([]byte(seed+"1")), int64(1)<<62, digest([]byte(seed+"2")), int64(1)<<62))
	}
	m := mustParse(t, doc("a"), TypeModel)
	if got := manifestInput(1, "team/m", m).ContentSize; got != math.MaxInt64 {
		t.Errorf("the row records %d bytes, want %d", got, int64(math.MaxInt64))
	}
	l := newTagLookup(nil, "team/m")
	l.learn(m)
	l.learn(mustParse(t, doc("b"), TypeModel))
	small := mustParse(t, manifestOf(model("small")), TypeModel)
	l.learn(small)
	if sum, _ := l.list(mustParse(t, listOf(doc("a"), doc("b")), TypeList).Children); sum != math.MaxInt64 {
		t.Errorf("a list of two such models has %d bytes, want %d", sum, int64(math.MaxInt64))
	}
	twice := listOf(manifestOf(model("small")), manifestOf(model("small")))
	if sum, builds := l.list(mustParse(t, twice, TypeList).Children); sum != small.ContentSize() || len(builds) != 2 {
		t.Errorf("a list that names a model twice has %d bytes in %d builds, want the model's %d once, in 2", sum, len(builds), small.ContentSize())
	}
}

// TestR_OLL_009_WhatAListNamesTogetherIsBounded: the configs and layers of a list's models and the length of their manifests are bounded
// over all of them, a file two models share counted for each, as each writes its row; at the bound the list is read, one past it is refused with the bound's
// key, and every charge is given back. A blob two models name with different sizes refuses the list. Microseconds, with lowered bounds.
func TestR_OLL_009_WhatAListNamesTogetherIsBounded(t *testing.T) {
	const name = "team/llama"
	cfgA, layersA := model("a")
	cfgB, layersB := model("b")
	a, b := manifestOf(cfgA, layersA), manifestOf(cfgB, append(layersB, layersA[0])) // seven rows of six files
	shared := `"digest":"` + layersA[0].digest() + `","size":`
	lying := []byte(strings.Replace(string(b), shared, shared+"1", 1))
	stored := map[string][]byte{BlobPath(name, digest(a)): a, BlobPath(name, digest(b)): b, BlobPath(name, digest(lying)): lying}
	same := make([][]byte, 4) // four models of the same three files
	for i := range same {
		same[i] = bytes.Replace(a, []byte("{"), fmt.Appendf(nil, `{"n":%d,`, i), 1)
		stored[BlobPath(name, digest(same[i]))] = same[i]
	}
	read := func(_ context.Context, path string) ([]byte, bool, error) { d, ok := stored[path]; return d, ok, nil }
	both, three := int64(len(a)+len(b)), int64(3*len(same[0]))
	for _, c := range []struct {
		what    string
		list    []byte
		bounds  listBounds
		code    string
		bound   errs.Bound
		further string
		held    int64 // until the release, where the list is read
	}{
		{"at both bounds", listOf(a, b, a), listBounds{7, both}, "", errs.Bound{}, "", 2*both + (2+6)*refBytes + (2+7)*rowBytes},
		{"three models that share their files", listOf(same[:3]...), listBounds{10, 1 << 20}, "", errs.Bound{}, "", 2*three + (3+3)*refBytes + (3+9)*rowBytes},
		{"a fourth", listOf(same...), listBounds{10, 1 << 20}, errs.CodeOllamaManifestInvalid, errs.Bound{Key: errs.BoundModelLayers, Limit: 10, Value: 12}, "The models of the list name more than 10 configs and layers together.", 0},
		{"a file past the bound", listOf(a, b), listBounds{6, both}, errs.CodeOllamaManifestInvalid, errs.Bound{Key: errs.BoundModelLayers, Limit: 6, Value: 7}, "more than 6", 0},
		{"a byte past the bound", listOf(a, b), listBounds{7, both - 1}, errs.CodeOllamaSizeInvalid, errs.Bound{Key: errs.BoundModelManifestBytes, Limit: both - 1, Value: both}, "together", 0},
		{"one blob with two sizes", listOf(a, lying), pushBounds, errs.CodeOllamaManifestInvalid, errs.Bound{}, "two sizes", 0},
		{"a child that is not stored", listOf(a, []byte("none")), pushBounds, errs.CodeOllamaManifestBlobUnknown, errs.Bound{}, digest([]byte("none")), 0},
	} {
		ch := &charger{}
		got, err := readContents(workmem.With(t.Context(), ch), name, mustParse(t, c.list, TypeList), c.bounds, read)
		if c.code == "" {
			if err != nil {
				t.Fatalf("%s: %v", c.what, err)
			}
			if ch.held != c.held {
				t.Errorf("%s: %d bytes held for %d models and %d files, want %d until the release", c.what, ch.held, len(got.children), len(got.refs), c.held)
			}
			got.release()
		} else {
			e, ok := errs.As(err)
			if !ok || e.Code != c.code || !strings.Contains(e.Detail, c.further) {
				t.Errorf("%s: %v, want %s saying %q", c.what, err, c.code, c.further)
			}
			if bd, _ := errs.BoundOf(err); bd != c.bound {
				t.Errorf("%s: the refusal carries the bound %+v, want %+v", c.what, bd, c.bound)
			}
		}
		if ch.held != 0 {
			t.Errorf("%s: %d bytes stay charged", c.what, ch.held)
		}
	}
}

// TestR_OLL_009_WhatCanBePushedCanBeCopied: a list of as many models as the reader takes is within the bound of a copy, which counts the list
// too. Hundredths of a second; a list of 4,095 entries, 700 KB, and its one row in memory.
func TestR_OLL_009_WhatCanBePushedCanBeCopied(t *testing.T) {
	const name = "team/llama"
	models := make([][]byte, maxListModels)
	for i := range models {
		models[i] = fmt.Append(nil, i)
	}
	fx := newFixture(t)
	body := listOf(models...)
	list := mustParse(t, body, TypeList)
	fx.h.PutItem(TagPath(name, "latest"), TypeList, body)
	if err := fx.twin.PutManifest(t.Context(), nil, manifestInput(1, name, list)); err != nil {
		t.Fatal(err)
	}
	items, err := fx.closureOf(fx.h.Ref(), name, "latest", name, "copy")
	if err != nil || len(items) != 1+maxClosureManifests {
		t.Fatalf("the copy of the largest list: %d files, %v; want the tag, the list and each model", len(items), err)
	}
}
