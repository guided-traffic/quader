package edge

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestR_LIM_007_ATransferIsAGetThatWritesABody: the check of the download limits before a download starts (Admit) is asked for a
// GET that writes a body, 200 and a 206 of a range, and never for a HEAD, a 304, a 412 or a range that cannot be satisfied, which
// are no transfer (usage-and-limits.md R-LIM-007). A refusal of Admit is returned before the status line, with nothing written and
// the object not opened. One item of 1,000 bytes in memory.
func TestR_LIM_007_ATransferIsAGetThatWritesABody(t *testing.T) {
	it, body := stored()
	run := func(method string, admit func() error, hdr ...string) (*httptest.ResponseRecorder, *opener, int, error) {
		o := &opener{body: body}
		asked := 0
		r := httptest.NewRequest(method, "/files/it/generic-local/tools/widget", nil)
		for i := 0; i+1 < len(hdr); i += 2 {
			r.Header.Set(hdr[i], hdr[i+1])
		}
		rec := httptest.NewRecorder()
		err := ServeItem(rec, r, it, o.open, ServeOptions{Admit: func() error {
			asked++
			if admit != nil {
				return admit()
			}
			return nil
		}})
		return rec, o, asked, err
	}
	for name, c := range map[string]struct {
		method string
		hdr    []string
		code   int
		asked  int
	}{
		"a GET of the whole file":         {http.MethodGet, nil, http.StatusOK, 1},
		"a GET of a range":                {http.MethodGet, []string{"Range", "bytes=0-99"}, http.StatusPartialContent, 1},
		"a HEAD":                          {http.MethodHead, nil, http.StatusOK, 0},
		"a conditional GET answered 304":  {http.MethodGet, []string{"If-None-Match", it.ETag()}, http.StatusNotModified, 0},
		"a GET whose precondition fails":  {http.MethodGet, []string{"If-Match", `"other"`}, http.StatusPreconditionFailed, 0},
		"a range that cannot be answered": {http.MethodGet, []string{"Range", "bytes=5000-6000"}, http.StatusRequestedRangeNotSatisfiable, 0},
	} {
		t.Run("R-LIM-007 "+name, func(t *testing.T) {
			rec, _, asked, err := run(c.method, nil, c.hdr...)
			if err != nil || rec.Code != c.code || asked != c.asked {
				t.Fatalf("%d, Admit asked %d times, %v; want %d and %d", rec.Code, asked, err, c.code, c.asked)
			}
		})
	}
	t.Run("R-LIM-007 a refused transfer writes nothing and opens nothing", func(t *testing.T) {
		refused := errors.New("refused")
		rec, o, asked, err := run(http.MethodGet, func() error { return refused })
		if !errors.Is(err, refused) || asked != 1 || o.calls != 0 || rec.Body.Len() != 0 || rec.Header().Get("Content-Length") != "" {
			t.Fatalf("%v, asked %d, opened %d, %d bytes, Content-Length %q", err, asked, o.calls, rec.Body.Len(), rec.Header().Get("Content-Length"))
		}
	})
}
