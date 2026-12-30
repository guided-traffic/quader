package formats_test

import (
	"context"
	"slices"
	"strconv"
	"testing"
	"testing/synctest"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/formattest/testformat"
)

// TestR_ARCH_008_RefusedFormsNoteWhatAnotherFormProves: a refused form is absent and noted while the caller's proof holds, and is asked
// for again when it does not; a form the upstream answers again is no longer noted; the cache view reads past a note; the notes stay
// within their bound and
// end with the period. Unit tier, no upstream, milliseconds of a clock of the test's own.
func TestR_ARCH_008_RefusedFormsNoteWhatAnotherFormProves(t *testing.T) {
	synctest.Test(t, refusedForms)
}

func refusedForms(t *testing.T) {
	refusal := errs.E(errs.UpstreamFailed, errs.CodeUpstreamAuthFailed, "refused", errs.WithCause(errs.ErrUpstreamForbidden))
	up := &formattest.MemRemote{Docs: map[string][]byte{"a": []byte("a"), "b": []byte("b")}, Refused: map[string]error{"a": refusal}, NegativeMisses: true}
	h := formattest.NewHost(testformat.New(), formattest.HostOptions{
		Class: formats.Remote, RemoteURL: "https://upstream.kit.test/", Remote: up, Data: &testformat.MemStore{},
		Document: map[string]any{"cache": map[string]any{"notFoundTtlSeconds": 60}},
	})
	rq, err := h.NewRequest(t.Context(), "GET", "a", nil)
	if err != nil {
		t.Fatal(err)
	}
	var r formats.RefusedForms
	proof := func(ok bool, err error) func(context.Context) (bool, error) {
		return func(context.Context) (bool, error) { return ok, err }
	}
	asked := func() int { return len(up.Asked()) }
	step := func(name string, ok bool, absent, noted bool, requests int) {
		t.Helper()
		before := asked()
		doc, err := r.Document(t.Context(), rq, "a", proof(ok, nil))
		if absent && (err != nil || !doc.Status.Negative) || !absent && !errs.IsUpstreamForbidden(err) {
			t.Errorf("%s: %+v, %v", name, doc, err)
		}
		if r.Refused(rq, "a") != noted || asked()-before != requests {
			t.Errorf("%s: noted %t after %d requests, want %t after %d", name, !noted, asked()-before, noted, requests)
		}
	}
	step("without proof", false, false, false, 1)
	step("with proof", true, true, true, 1)
	step("noted", true, true, true, 0)
	step("noted, the proof gone", false, false, true, 1)
	view := *rq
	view.CacheView = true
	if r.Refused(&view, "a") {
		t.Error("the cache view reads a note")
	}
	// Only an answer of the upstream ends the note: not a cache view's, a failure or a stale copy served for one.
	down := errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "down")
	if _, err := r.Document(t.Context(), rq, "a", proof(false, down)); errs.IsUpstreamForbidden(err) || err == nil {
		t.Errorf("a proof that fails otherwise: %v, want its error", err)
	}
	for name, c := range map[string]struct {
		rq      *formats.Request
		refused map[string]error
		stale   map[string]bool
	}{
		"a cache view":            {rq: &view},
		"a failure":               {rq: rq, refused: map[string]error{"a": down}},
		"a stale copy, unrenewed": {rq: rq, stale: map[string]bool{"a": true}},
	} {
		up.Refused, up.Stale = c.refused, c.stale
		if _, err := r.Document(t.Context(), c.rq, "a", proof(false, nil)); errs.IsUpstreamForbidden(err) || !r.Refused(rq, "a") {
			t.Errorf("%s: %v, noted %t, want the note kept", name, err, r.Refused(rq, "a"))
		}
		r.Document(t.Context(), rq, "a", proof(true, nil)) //nolint:errcheck // notes it again where it was dropped
	}
	up.Refused, up.Stale = map[string]error{"a": refusal}, nil

	time.Sleep(59 * time.Second)
	step("within the period", true, true, true, 0)
	time.Sleep(time.Second)
	step("after the period", true, true, true, 1)

	// The walk takes the noted form last, and only when no other is there.
	var seen []string
	visit := func(path string, d *formats.RemoteDocument, err error) (bool, error) {
		if err != nil {
			return false, err
		}
		b, err := d.Bytes(t.Context())
		if string(b) != path {
			t.Errorf("the walk calls the form %q %q", b, path)
		}
		seen = append(seen, path)
		return false, err
	}
	if _, err := r.EachFound(t.Context(), rq, []string{"a", "b"}, visit); err != nil || !slices.Equal(seen, []string{"b"}) {
		t.Errorf("the walk saw %v, %v; want b", seen, err)
	}
	delete(up.Docs, "b")
	if _, err := r.EachFound(t.Context(), rq, []string{"a", "b"}, visit); !errs.IsUpstreamForbidden(err) {
		t.Errorf("a walk that finds nothing: %v, want the refusal", err)
	}
	up.Refused, seen = nil, nil
	if _, err := r.EachFound(t.Context(), rq, []string{"a", "b"}, visit); err != nil || !slices.Equal(seen, []string{"a"}) || r.Refused(rq, "a") {
		t.Errorf("a form served again: saw %v, %v, noted %t", seen, err, r.Refused(rq, "a"))
	}

	up.Refused = map[string]error{}
	for i := range 5000 {
		up.Refused[strconv.Itoa(i)] = refusal
		if _, err := r.Document(t.Context(), rq, strconv.Itoa(i), proof(true, nil)); err != nil {
			t.Fatal(err)
		}
	}
	n := 0
	for i := range 5000 {
		if r.Refused(rq, strconv.Itoa(i)) {
			n++
		}
	}
	if n > 4096 || !r.Refused(rq, "4999") {
		t.Errorf("%d notes are kept, want at most 4096 and the newest among them", n)
	}
}
