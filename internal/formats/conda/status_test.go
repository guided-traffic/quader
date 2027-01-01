package conda

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conda/condapkg"
	"github.com/guided-traffic/quader/internal/formats/conda/repodata"
	"github.com/guided-traffic/quader/internal/formats/conda/rows"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/workmem"
)

// statuses is an answer that remembers each status line it was given.
type statuses struct {
	*httptest.ResponseRecorder
	sent []int
}

func (s *statuses) WriteHeader(code int) {
	s.sent = append(s.sent, code)
	s.ResponseRecorder.WriteHeader(code)
}

// opens is the source of a member: a document, or the error its open or its read ends with.
func opens(doc string, failed error) func(context.Context) (io.ReadCloser, error) {
	return func(context.Context) (io.ReadCloser, error) {
		if doc == "" {
			return nil, failed
		}
		if failed == nil {
			return io.NopCloser(strings.NewReader(doc)), nil
		}
		return io.NopCloser(io.MultiReader(strings.NewReader(doc), iotest.ErrReader(failed))), nil
	}
}

// TestR_CONDA_015_AFilteredIndexSendsItsStatusWithItsFirstByte: where a source of a filtered index does not open, or breaks off before it
// gave a record the caller reads, the answer is that error, without a status line or a header of an index before it; an index that is
// written has its status once, in front of its bytes. GET and HEAD, both forms, one member and two (R-CONDA-015, R-CONDA-018).
// Milliseconds, documents of about 100 bytes.
func TestR_CONDA_015_AFilteredIndexSendsItsStatusWithItsFirstByte(t *testing.T) {
	lost := errs.E(errs.Unavailable, errs.CodeObjectStoreUnavail, "not read")
	whole, head := classicOf("acme-a-1-0.conda"), `{"info":{"subdir":"noarch"},`
	none := func(condapkg.FileName) bool { return false }
	for what, c := range map[string]struct {
		members []repodata.Member
		broken  bool // the GET fails
		closed  bool // the HEAD fails too
	}{
		"the only source does not open":            {[]repodata.Member{{Open: opens("", lost)}}, true, true},
		"the first of two does not open":           {[]repodata.Member{{Open: opens("", lost)}, {Open: opens(whole, nil)}}, true, true},
		"the second does not open":                 {[]repodata.Member{{Open: opens(whole, nil), Keep: none}, {Open: opens("", lost)}}, true, false},
		"a read that breaks before its records":    {[]repodata.Member{{Open: opens(head, lost)}}, true, false},
		"two sources, one without a kept record":   {[]repodata.Member{{Open: opens(whole, nil), Keep: none}, {Open: opens(whole, nil)}}, false, false},
		"a source without a record a caller reads": {[]repodata.Member{{Open: opens(whole, nil), Keep: none}}, false, false},
	} {
		for _, zst := range []bool{false, true} {
			for _, method := range []string{http.MethodGet, http.MethodHead} {
				x := filteredIndex{subdir: noarch, members: c.members, zst: zst}
				w := &statuses{ResponseRecorder: httptest.NewRecorder()}
				err := x.stream(t.Context(), method, w, `"etag"`)
				fails := c.broken
				if method == http.MethodHead {
					fails = c.closed
				}
				if fails {
					if !errors.Is(err, lost) || len(w.sent) != 0 || w.Body.Len() != 0 || len(w.Header()) != 0 {
						t.Errorf("%s, %s, .zst %v: %v after the status %v, %d bytes and the headers %v; want the source's error alone",
							what, method, zst, err, w.sent, w.Body.Len(), w.Header())
					}
					continue
				}
				if err != nil || !slices.Equal(w.sent, []int{http.StatusOK}) || w.Header().Get("ETag") != `"etag"` || w.Header().Get("Content-Type") != classicMedia(zst) {
					t.Errorf("%s, %s, .zst %v: %v, the status %v, the headers %v; want one 200 with its validator", what, method, zst, err, w.sent, w.Header())
				}
				if (w.Body.Len() == 0) != (method == http.MethodHead) {
					t.Errorf("%s, %s, .zst %v: a body of %d bytes", what, method, zst, w.Body.Len())
				}
			}
		}
	}
}

// TestR_CONDA_013_AStoredIndexThatIsNotReadIsNotTheUpstreams: every reader of a stored classic index returns the store's error as it is,
// where the store breaks off after the first record, and the end of the request as it is; an index conda does not read, and a .zst that is
// none, is the upstream's 502 (R-CONDA-013). Milliseconds, documents of about 200 bytes.
func TestR_CONDA_013_AStoredIndexThatIsNotReadIsNotTheUpstreams(t *testing.T) {
	const first, last = "acme-a-1-0.conda", "acme-z-1-0.conda"
	whole := classicOf(first, last)
	cut := strings.Index(whole, `"`+last+`"`)
	packed := func(s string) string {
		b, err := repodata.Compress([]byte(s))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	lost := errors.New("the store broke off")
	ended, end := context.WithCancel(t.Context())
	end()

	type input struct {
		ctx      context.Context
		doc      string
		failed   error
		zst      bool
		want     error // as it is; nil for the upstream's 502
		behindIt bool  // only a reader that reads past the info meets it
	}
	inputs := map[string]input{
		"the store breaks off":            {t.Context(), whole[:cut], lost, false, lost, true},
		"the store breaks off a .zst":     {t.Context(), packed(whole)[:len(packed(whole))-6], lost, true, lost, false},
		"the request ended":               {ended, whole, nil, false, context.Canceled, false},
		"an index conda does not read":    {t.Context(), `{"info":[],"packages":[]}`, nil, false, nil, false},
		"a .zst that is none":             {t.Context(), "no index, and no Zstandard stream either", nil, true, nil, false},
		"a .zst that ends before its end": {t.Context(), packed(whole)[:len(packed(whole))-6], nil, true, nil, false},
		"a record that ends the document": {t.Context(), whole[:cut], nil, false, nil, true},
	}
	file, err := condapkg.ParseFileName(last)
	if err != nil {
		t.Fatal(err)
	}
	for what, in := range inputs {
		doc := &formats.RemoteDocument{Digest: [32]byte{1}, Open: opens(in.doc, in.failed)}
		form := FileRepodata
		if in.zst {
			form = FileRepodataZst
		}
		readers := map[string]func() error{
			"the names of a choice": func() error {
				return classicNames(in.ctx, vheld{how: heldClassic, classic: doc, zst: in.zst}, noarch, nil, func(string) error { return nil })
			},
			"the record of a file": func() error {
				_, err := scanClassic(in.ctx, doc, in.zst, file)
				return err
			},
			"the shadowing check's name": func() error {
				body, _ := doc.Open(in.ctx)
				_, err := scanNames(in.ctx, failingStore{twin: newTwin(), body: body}, rows.StoredDocument{Path: noarch + "/" + form}, "acme-z")
				return err
			},
			"the files of an index": func() error {
				rc, err := openDoc(in.ctx, doc, in.zst)
				if err != nil {
					return err
				}
				defer rc.Close()
				work := workmem.NewMeter(in.ctx, classicChargeStep)
				defer work.Release()
				l, err := readListed(untrusted.WithContext(in.ctx, rc), wholeIndex, 10, work)
				if err != nil {
					return err
				}
				_, err = l.record(file)
				return err
			},
			"a filtered index": func() error {
				return filteredDoc(doc, in.zst, condaPath{subdir: noarch, kind: kindRepodata}, nil).write(in.ctx, io.Discard)
			},
		}
		if !in.behindIt {
			readers["the channels it names"] = func() error {
				_, err := New().relationsOf(in.ctx, doc, in.zst)
				return err
			}
		}
		for who, read := range readers {
			err := read()
			if in.want != nil {
				if e, isOf := errs.As(err); !errors.Is(err, in.want) || isOf && e.Kind == errs.UpstreamFailed {
					t.Errorf("%s, %s: %v; want the error as it is", what, who, err)
				}
				continue
			}
			if e, isOf := errs.As(err); !isOf || e.Kind != errs.UpstreamFailed || e.Code != errs.CodeUpstreamError {
				t.Errorf("%s, %s: %v; want the upstream's 502", what, who, err)
			}
		}
	}
}
