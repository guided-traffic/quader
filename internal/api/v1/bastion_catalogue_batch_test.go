package v1

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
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

// guardStub stands in for the request's ticket of the memory guard: it keeps the charges and refuses the one numbered refuse (from 1).
type guardStub struct {
	charged []int64
	refuse  int
	held    int64
}

func (g *guardStub) ChargeWork(_ context.Context, n int64) (func(), error) {
	g.charged = append(g.charged, n)
	if len(g.charged) == g.refuse {
		return nil, errs.E(errs.Unavailable, errs.CodeServerBusy, "The replica is at the limit of what its memory holds; retry.", errs.WithRetryAfter(time.Second))
	}
	g.held += n
	return func() { g.held -= n }, nil
}

// TestR_BAS_101_AReadOfDocumentsIsChargedBeforeItReads: a batch charges its body by the declared length, by the bound where none is
// declared, and then the documents, as the single read does; a refused charge answers 503 server_busy with Retry-After and nothing
// behind it is read; every charge is given back.
func TestR_BAS_101_AReadOfDocumentsIsChargedBeforeItReads(t *testing.T) {
	const batch = `{"paths":["packages/a"]}`
	body := int64(batchBodyCost * len(batch))
	for _, c := range []struct {
		name            string
		single, chunked bool
		refuse          int
		charged         []int64
		status          int
		bodyRead, asked bool
	}{
		{"a batch", false, false, 0, []int64{body, 16 << 20}, 200, true, true},
		{"a batch of no declared length", false, true, 0, []int64{batchBodyCost * batchBodyMax, 16 << 20}, 200, true, true},
		{"the body refused", false, false, 1, []int64{body}, 503, false, false},
		{"the documents refused", false, false, 2, []int64{body, 16 << 20}, 503, true, false},
		{"a single read", true, false, 0, []int64{16 << 20}, 200, false, true},
		{"a single read refused", true, false, 1, []int64{16 << 20}, 503, false, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			store, guard, in := newAskedStore(t, 100), &guardStub{refuse: c.refuse}, strings.NewReader(batch)
			r := httptest.NewRequest(http.MethodPost, iface.PathCatalogueDocuments, in)
			r.Header.Set("Content-Type", "application/json")
			if c.single {
				r = httptest.NewRequest(http.MethodGet, iface.PathCatalogueDocument+"?path=packages/a", nil)
			}
			if c.chunked {
				r.ContentLength = -1
			}
			w := httptest.NewRecorder()
			catalogueSetupWith(t, iface.Switches{GUI: true}, store).handler.ServeHTTP(w, r.WithContext(workmem.With(
				bastionmain.WithRecognition(r.Context(), bastionmain.Recognition{
					Bastion: "partners", BastionID: partnersID, TokenID: bastionTokenID, Route: true, Interface: iface.InterfaceVersion,
				}), guard)))
			if w.Code != c.status || !slices.Equal(guard.charged, c.charged) || guard.held != 0 {
				t.Errorf("%d %s: charged %v, want %v; %d bytes still held", w.Code, w.Body, guard.charged, c.charged, guard.held)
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
