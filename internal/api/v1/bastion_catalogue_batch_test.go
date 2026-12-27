package v1

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/cataloguebounds"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastionmain"
	"github.com/guided-traffic/quader/internal/bastionmain/catalogue"
	"github.com/guided-traffic/quader/internal/bastionmain/catalogue/cataloguetest"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/workmem"
)

// askedStore keeps what the routes ask of the store, and cuts a batch at cut bytes in place of the bound it was asked with.
type askedStore struct {
	*cataloguetest.Memory
	cut    int64
	bounds []int64
	asked  []string
}

func (s *askedStore) Documents(ctx context.Context, id string, paths []string) (map[string]catalogue.Stored, error) {
	s.asked = append(s.asked, paths...)
	return s.Memory.Documents(ctx, id, paths)
}

func (s *askedStore) Batch(ctx context.Context, id string, paths []string, maxBytes int64) ([]catalogue.Stored, error) {
	s.asked, s.bounds = append(s.asked, paths...), append(s.bounds, maxBytes)
	return s.Memory.Batch(ctx, id, paths, s.cut)
}

const batchReadme = "packages/a/versions/1/readme"

// newAskedStore is a store that holds packages/a, packages/b, packages/c and a README, ten compressed bytes each.
func newAskedStore(t *testing.T, cut int64) *askedStore {
	t.Helper()
	s := &askedStore{Memory: cataloguetest.New(), cut: cut}
	var put []catalogue.Doc
	for i, p := range []string{"packages/a", "packages/b", "packages/c", batchReadme} {
		put = append(put, catalogue.Doc{Path: p, SHA256: [32]byte{byte(i + 1)}, Size: 1, Gzip: make([]byte, 10)})
	}
	if err := errors.Join(s.Begin(t.Context(), partnersID, 100), s.Write(t.Context(), partnersID, "", put, nil, &catalogue.Unit{})); err != nil {
		t.Fatal(err)
	}
	return s
}

// frameNames reads the frames of a batch's answer: their paths, a missing one with a "-" before it.
func frameNames(t *testing.T, body io.Reader) []string {
	t.Helper()
	var names []string
	for r := bufio.NewReader(body); ; {
		f, _, err := iface.ReadCatalogueFrame(r, 1<<20)
		if errors.Is(err, io.EOF) {
			return names
		}
		if err != nil {
			t.Fatal(err)
		}
		if f.Missing {
			f.Path = "-" + f.Path
		}
		names = append(names, f.Path)
	}
}

// TestR_BAS_101_TheBatchReadsNoMoreThanItAnswers: the store is asked with the bound of one answer, and for no documentation path while
// docs is off; the frames keep the request's order, a path the catalogue does not hold is a missing frame, and the answer ends before
// the first path past the bound, so that a Bastion asks for it again.
func TestR_BAS_101_TheBatchReadsNoMoreThanItAnswers(t *testing.T) {
	const paths = `{"paths":["packages/b","packages/gone","` + batchReadme + `","packages/a","packages/none","packages/c","packages/last"]}`
	for _, c := range []struct {
		name          string
		docs          bool
		cut           int64
		asked, frames []string
	}{
		{
			"docs off, past the bound", false, 25,
			[]string{"packages/b", "packages/gone", "packages/a", "packages/none", "packages/c", "packages/last"},
			[]string{"packages/b", "-packages/gone", "-" + batchReadme, "packages/a", "-packages/none"},
		},
		{
			"docs on, past the bound", true, 25,
			[]string{"packages/b", "packages/gone", batchReadme, "packages/a", "packages/none", "packages/c", "packages/last"},
			[]string{"packages/b", "-packages/gone", batchReadme},
		},
		{
			"docs off, within the bound", false, 30,
			[]string{"packages/b", "packages/gone", "packages/a", "packages/none", "packages/c", "packages/last"},
			[]string{"packages/b", "-packages/gone", "-" + batchReadme, "packages/a", "-packages/none", "packages/c", "-packages/last"},
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			store := newAskedStore(t, c.cut)
			w := asBastion(catalogueSetupWith(t, iface.Switches{GUI: true, Docs: c.docs}, store), http.MethodPost, iface.PathCatalogueDocuments, paths)
			if w.Code != http.StatusOK {
				t.Fatalf("%d %s", w.Code, w.Body)
			}
			if !slices.Equal(store.bounds, []int64{cataloguebounds.BatchMaxBytes}) || !slices.Equal(store.asked, c.asked) {
				t.Errorf("the store was asked with the bounds %v for %v, want %d for %v", store.bounds, store.asked, cataloguebounds.BatchMaxBytes, c.asked)
			}
			if got := frameNames(t, w.Body); !slices.Equal(got, c.frames) {
				t.Errorf("the frames %v, want %v", got, c.frames)
			}
		})
	}
}

// Changes notes the limit as "limit <n>" beside the paths the other reads ask for.
func (s *askedStore) Changes(ctx context.Context, id string, after int64, limit int) (iface.CatalogueChanges, error) {
	s.asked = append(s.asked, "limit "+strconv.Itoa(limit))
	return s.Memory.Changes(ctx, id, after, limit)
}

// guardStub stands in for the request's ticket of the memory guard: it keeps the charges and their holders and refuses the one numbered
// refuse (from 1).
type guardStub struct {
	charged []int64
	holders []string
	refuse  int
	held    int64
}

func (g *guardStub) ChargeWork(ctx context.Context, n int64) (func(), error) {
	return g.ChargeWorkFor(ctx, "", n)
}

func (g *guardStub) ChargeWorkFor(_ context.Context, holder string, n int64) (func(), error) {
	g.charged, g.holders = append(g.charged, n), append(g.holders, holder)
	if len(g.charged) == g.refuse {
		return nil, errs.E(errs.Unavailable, errs.CodeServerBusy, "The replica is at the limit of what its memory holds; retry.", errs.WithRetryAfter(time.Second))
	}
	g.held += n
	return sync.OnceFunc(func() { g.held -= n }), nil
}

// heldWriter notes the most the guard's charges hold while a byte of the answer is written: what a reader that takes its time keeps held.
type heldWriter struct {
	*httptest.ResponseRecorder
	guard  *guardStub
	atMost int64
}

func (w *heldWriter) Write(b []byte) (int, error) {
	w.atMost = max(w.atMost, w.guard.held)
	return w.ResponseRecorder.Write(b)
}

// TestR_BAS_101_ACatalogueReadIsChargedInItsRegistrationsName: the change list charges its page, a batch its body by the declared length, by
// the bound where none is declared, and then the documents, as the single read does, each in the name of the registration; a refused charge
// answers 503 server_busy with Retry-After and nothing behind it is read. While the answer is written, a batch holds of its body what the
// paths take and nothing of what decoding took; every charge is given back.
func TestR_BAS_101_ACatalogueReadIsChargedInItsRegistrationsName(t *testing.T) {
	const batch, documents = `{"paths":["packages/a"]}`, 16 << 20
	const body, bound = int64(len(batch)), int64(batchBodyMax)
	for _, c := range []struct {
		name            string
		get             string // the target of a GET; "" for the batch
		chunked         bool
		refuse          int
		charged         []int64
		writing         int64 // held while the answer is written
		status          int
		bodyRead, asked bool
	}{
		{"a batch", "", false, 0, []int64{body, 4 * body, documents}, body + documents, 200, true, true},
		{"a batch of no declared length", "", true, 0, []int64{bound, 4 * bound, documents}, bound + documents, 200, true, true},
		{"the paths refused", "", false, 1, []int64{body}, 0, 503, false, false},
		{"the decoding refused", "", false, 2, []int64{body, 4 * body}, 0, 503, false, false},
		{"the documents refused", "", false, 3, []int64{body, 4 * body, documents}, body, 503, true, false},
		{"a single read", iface.PathCatalogueDocument + "?path=packages/a", false, 0, []int64{documents}, documents, 200, false, true},
		{"a single read refused", iface.PathCatalogueDocument + "?path=packages/a", false, 1, []int64{documents}, 0, 503, false, false},
		{"the change list", iface.PathCatalogue + "?after=0&limit=3", false, 0, []int64{3 * changeCost}, 3 * changeCost, 200, false, true},
		{"the change list above its page", iface.PathCatalogue + "?after=0&limit=1000000", false, 0, []int64{cataloguebounds.ChangesPageMax * changeCost}, cataloguebounds.ChangesPageMax * changeCost, 200, false, true},
		{"the change list refused", iface.PathCatalogue + "?after=0", false, 1, []int64{cataloguebounds.ChangesPage * changeCost}, 0, 503, false, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			store, guard, in := newAskedStore(t, 100), &guardStub{refuse: c.refuse}, strings.NewReader(batch)
			r := httptest.NewRequest(http.MethodPost, iface.PathCatalogueDocuments, in)
			r.Header.Set("Content-Type", "application/json")
			if c.get != "" {
				r = httptest.NewRequest(http.MethodGet, c.get, nil)
			}
			if c.chunked {
				r.ContentLength = -1
			}
			w := &heldWriter{ResponseRecorder: httptest.NewRecorder(), guard: guard}
			catalogueSetupWith(t, iface.Switches{GUI: true}, store).handler.ServeHTTP(w, r.WithContext(workmem.With(
				bastionmain.WithRecognition(r.Context(), bastionmain.Recognition{
					Bastion: "partners", BastionID: partnersID, TokenID: bastionTokenID, Route: true, Interface: iface.InterfaceVersion,
				}), guard)))
			if w.Code != c.status || !slices.Equal(guard.charged, c.charged) || guard.held != 0 {
				t.Errorf("%d %s: charged %v, want %v; %d bytes still held", w.Code, w.Body, guard.charged, c.charged, guard.held)
			}
			if w.atMost != c.writing {
				t.Errorf("%d bytes held while the answer is written, want %d", w.atMost, c.writing)
			}
			for i, holder := range guard.holders {
				if holder != "bastion:"+partnersID {
					t.Errorf("charge %d is made in the name %q", i+1, holder)
				}
			}
			if c.status == http.StatusServiceUnavailable && (w.Header().Get("Retry-After") != "1" || !strings.Contains(w.Body.String(), errs.CodeServerBusy)) {
				t.Errorf("the refusal: %v %s", w.Header(), w.Body)
			}
			if read := in.Len() == 0; read != c.bodyRead || (len(store.asked) > 0) != c.asked {
				t.Errorf("the body read: %t, want %t; the store asked for %v", read, c.bodyRead, store.asked)
			}
		})
	}
}
