package npm

import (
	"context"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/npm/rows"
)

// countingReader counts the reads of a request's body.
type countingReader struct {
	r     io.Reader
	reads int
}

func (c *countingReader) Read(p []byte) (int, error) {
	c.reads++
	return c.r.Read(p)
}

// TestR_NPM_017_AnUnpublishIsDecidedBeforeItsBodyIsRead: a caller without delete on the name gets 403, and a package that does not
// exist 404, while not one byte of the document is read. Unit, a body of a few bytes, milliseconds.
func TestR_NPM_017_AnUnpublishIsDecidedBeforeItsBodyIsRead(t *testing.T) {
	rf := newRepo(t, func(o *formattest.HostOptions) {
		o.Allow = func(tg formats.Target) error {
			if tg.Package == "guard" && slices.Contains(tg.Actions, formats.ActionDelete) {
				return errs.E(errs.Forbidden, errs.CodeForbidden, "the caller may not delete guard")
			}
			return nil
		}
	})
	rf.publish("guard", "1.0.0")
	for _, c := range []struct {
		name, path string
		status     int
	}{
		{"no delete on the name", "guard/-rev/" + rf.rev("guard"), http.StatusForbidden},
		{"no such package", "nope/-rev/1-abc", http.StatusNotFound},
	} {
		t.Run(c.name, func(t *testing.T) {
			body := &countingReader{r: strings.NewReader(`{"versions":{}}`)}
			rq, err := rf.h.NewRequest(context.Background(), http.MethodPut, c.path, body)
			if err != nil {
				t.Fatal(err)
			}
			if r := rf.h.ServeRequest(rq, false); r.Code != c.status || body.reads != 0 {
				t.Fatalf("%d with %d reads of the body, want %d with none: %s", r.Code, body.reads, c.status, r.Body)
			}
		})
	}
}

// TestR_NPM_017_AnUnpublishThatNamesAVersionTwiceIsRefused (Q-NPM-137): the document names each version it keeps once. Unit, a body of
// a few bytes, milliseconds.
func TestR_NPM_017_AnUnpublishThatNamesAVersionTwiceIsRefused(t *testing.T) {
	rf := newRepo(t)
	rf.publish("p", "1.0.0")
	rf.publish("p", "1.1.0")
	r := rf.do(http.MethodPut, "p/-rev/"+rf.rev("p"), `{"versions":{"1.0.0":{},"1.0.0":{}}}`)
	if r.Code != http.StatusBadRequest || errorBodyOf(t, r.ResponseRecorder).Code != errs.CodeNPMBadPublish {
		t.Errorf("%d %s", r.Code, r.Body)
	}
	if got := versionsOf(jsonOf(t, rf.get("p"))); len(got) != 2 {
		t.Errorf("after the refused request the package lists %v", got)
	}
}

// TestR_NPM_017_TheDocumentOfAnUnpublishIsReadWithinItsBounds (Q-NPM-139): the keys of versions are kept, each once and up to
// the bound; the other members are passed (untrusted.SkipValue, whose test holds that nothing of them is kept). Unit, a few hundred
// bytes, microseconds.
func TestR_NPM_017_TheDocumentOfAnUnpublishIsReadWithinItsBounds(t *testing.T) {
	const doc = `{"name":"p","versions":{"1.0.0":{"dist":{"x":[1,{}]}},"1.1.0":7},"time":{"1.0.0":"x"}}`
	keep, err := keptVersions(strings.NewReader(doc), 2)
	if got := slices.Sorted(maps.Keys(keep)); err != nil || !slices.Equal(got, []string{"1.0.0", "1.1.0"}) {
		t.Fatalf("at the bound: %v, %v", got, err)
	}
	for _, c := range []struct {
		name, doc string
		code      string
	}{
		{"a version above the bound, refused before its entry is read", `{"versions":{"1.0.0":{},"1.1.0":{},"1.2.0":broken`, errs.CodeNPMTooLarge},
		{"more bytes than a document may have", `{"readme":"` + strings.Repeat("x", 200) + `","versions":{}}`, errs.CodeNPMTooLarge},
		{"a version named twice", `{"versions":{"1.0.0":{},"1.0.0":{}}}`, errs.CodeNPMBadPublish},
		{"a version longer than any", `{"versions":{"1.0.0-` + strings.Repeat("a", 251) + `":{}}}`, errs.CodeNPMBadPublish},
		{"two versions members", `{"versions":{},"versions":{}}`, errs.CodeNPMBadPublish},
		{"no versions member", `{"name":"p"}`, errs.CodeNPMBadPublish},
		{"a list of versions", `{"versions":["1.0.0"]}`, errs.CodeNPMBadPublish},
		{"a document cut short", `{"versions":{"1.0.0":{}}`, errs.CodeNPMBadPublish},
	} {
		max := int64(len(c.doc))
		if strings.HasPrefix(c.name, "more bytes") {
			max = 100
		}
		_, err := keptVersions(http.MaxBytesReader(httptest.NewRecorder(), io.NopCloser(strings.NewReader(c.doc)), max), 2)
		if e, ok := errs.As(err); !ok || e.Code != c.code {
			t.Errorf("%s: %v, want %s", c.name, err, c.code)
		}
	}
}

// TestR_NPM_017_WhatADocumentLeavesOutIsRemoved: the live versions the document does not name, and the refusal of one it names that is
// not live. Unit, no store, microseconds.
func TestR_NPM_017_WhatADocumentLeavesOutIsRemoved(t *testing.T) {
	live := []rows.LiveVersion{{Version: "1.0.0"}, {Version: "1.1.0"}, {Version: "2.0.0"}}
	set := func(vs ...string) map[string]struct{} {
		out := map[string]struct{}{}
		for _, v := range vs {
			out[v] = struct{}{}
		}
		return out
	}
	for _, c := range []struct {
		keep    map[string]struct{}
		remove  []string
		unknown string
	}{
		{set("1.0.0", "1.1.0", "2.0.0"), nil, ""},
		{set("1.1.0"), []string{"1.0.0", "2.0.0"}, ""},
		{set(), []string{"1.0.0", "1.1.0", "2.0.0"}, ""},
		{set("1.0.0", "9.1.0", "9.0.0"), nil, "9.0.0"},
	} {
		got, err := absent(live, c.keep)
		if c.unknown == "" && (err != nil || !slices.Equal(got, c.remove)) {
			t.Errorf("keep %v: %v, %v, want %v", c.keep, got, err, c.remove)
		}
		if c.unknown != "" && (err == nil || !strings.Contains(err.Error(), c.unknown)) {
			t.Errorf("keep %v: %v, want the refusal of %s", c.keep, err, c.unknown)
		}
	}
}
