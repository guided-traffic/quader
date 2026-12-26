package ansible

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/ansible/ansibletest"
	"github.com/guided-traffic/quader/internal/formats/ansible/rows"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// TestR_ANS_035_AReplicaBuildsAtMostItsSlotsOfDocumentationAtATime: the answers past the replica's slots wait for one and, when none frees
// within the wait, are answered 503 server_busy with Retry-After; a freed slot builds the next. Unit, milliseconds.
func TestR_ANS_035_AReplicaBuildsAtMostItsSlotsOfDocumentationAtATime(t *testing.T) {
	r := defaultReplica()
	var releases []func()
	for range docsSlots {
		release, err := r.docsSlot(t.Context(), time.Millisecond)
		if err != nil {
			t.Fatal(err)
		}
		releases = append(releases, release)
	}
	_, err := r.docsSlot(t.Context(), 10*time.Millisecond)
	if e, ok := errs.As(err); !ok || e.Code != errs.CodeServerBusy || e.Status() != http.StatusServiceUnavailable || e.RetryAfter <= 0 {
		t.Fatalf("the answer past the slots: %v", err)
	}
	releases[0]()
	release, err := r.docsSlot(t.Context(), 10*time.Millisecond)
	if err != nil {
		t.Fatalf("a freed slot: %v", err)
	}
	release()
}

// chargeWatch is a response writer that notes what is charged and which slots are taken when the answer is written.
type chargeWatch struct {
	*httptest.ResponseRecorder
	at func()
}

func (w chargeWatch) Write(b []byte) (int, error) { w.at(); return w.ResponseRecorder.Write(b) }

// TestR_ANS_035_ADocumentationAnswerIsChargedAndHoldsNoSlotWhileItIsWritten: the build is charged to the memory guard by the size of its
// source, the answer until it is written, and nothing stays charged; the slot is free again before the first byte goes out. A guard
// without room answers 503 before the source is read, and so does a request for a slot nobody frees; a revalidation takes neither. Unit,
// a document of 150 bytes, milliseconds.
func TestR_ANS_035_ADocumentationAnswerIsChargedAndHoldsNoSlotWhileItIsWritten(t *testing.T) {
	f := New()
	h := formattest.NewHost(f, formattest.HostOptions{Class: formats.Local, Data: &ansibletest.Store{}})
	rep := defaultReplica()
	f.replicas.Store(formats.Host(h), rep)
	set := rows.DocSet{Source: rows.DocSourceUpstream, Readme: &rows.DocFile{Name: "README.md", Format: rows.DocFormatHTML, Body: "<h1>tools</h1>"}}
	reads := 0
	src := func(tag string, size int64) docsSource {
		return docsSource{tag: tag, size: size, load: func(context.Context) (rows.DocSet, bool, error) { reads++; return set, true, nil }}
	}
	serve := func(ctx context.Context, w http.ResponseWriter, s docsSource, etag string) error {
		t.Helper()
		rq, err := h.NewRequest(ctx, http.MethodGet, "v3/collections/acme/tools/versions/1.0.0/docs-blob/", nil)
		if err != nil {
			t.Fatal(err)
		}
		if rq.Host != formats.Host(h) {
			t.Fatal("the request has another Host than the replica was bound for")
		}
		if etag != "" {
			rq.Header.Set("If-None-Match", etag)
		}
		return f.serveDocs(ctx, rq, w, "acme.tools", "1.0.0", s)
	}
	for _, s := range []docsSource{src(`W/"stored"`, 150), src("", 0)} {
		var l formattest.WorkLedger
		rec := chargeWatch{ResponseRecorder: httptest.NewRecorder()}
		written := 0
		rec.at = func() {
			written++
			if len(rep.docs) != 0 {
				t.Error("the answer is written with its slot taken")
			}
			if l.Held <= 0 || l.Held >= l.Charged {
				t.Errorf("while the answer is written %d of %d bytes are charged; want the answer's alone", l.Held, l.Charged)
			}
		}
		if err := serve(l.In(t.Context()), rec, s, ""); err != nil || rec.Code != http.StatusOK || written != 1 {
			t.Fatalf("status %d, %d writes, %v", rec.Code, written, err)
		}
		want := docsBuildFactor*max(s.size, int64(len(set.Readme.Body))) + int64(rec.Body.Len())
		if s.size > 0 && l.Charged != want || l.Charged < want || l.Held != 0 {
			t.Errorf("charged %d, held %d after the answer; want %d and 0", l.Charged, l.Held, want)
		}
	}

	reads = 0
	refuse := formattest.WorkLedger{Refuse: true}
	if err := serve(refuse.In(t.Context()), httptest.NewRecorder(), src(`W/"stored"`, 150), ""); errs.KindOf(err) != errs.Unavailable || reads != 0 {
		t.Errorf("a guard without room: %v after %d reads", err, reads)
	}
	for range docsSlots {
		rep.docs <- struct{}{}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := serve(ctx, httptest.NewRecorder(), src(`W/"stored"`, 150), ""); !errors.Is(err, context.Canceled) || reads != 0 {
		t.Errorf("without a free slot: %v after %d reads", err, reads)
	}
	rec := httptest.NewRecorder()
	if err := serve(refuse.In(t.Context()), rec, src(`W/"stored"`, 150), `W/"stored"`); err != nil || rec.Code != http.StatusNotModified || reads != 0 {
		t.Errorf("a revalidation: status %d, %v after %d reads", rec.Code, err, reads)
	}
}

// TestR_ANS_033_ARefusedCallerIsNoFailureOfTheUpstream: a request for docs-blob/ whose caller may not bring the document into the cache
// leaves the state the screens show; a failure of the upstream is recorded as unavailable. Unit, no data, milliseconds.
func TestR_ANS_033_ARefusedCallerIsNoFailureOfTheUpstream(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want string
	}{
		{errs.E(errs.Forbidden, errs.CodePopulateNotPermitted, "The caller may not fill."), rows.DocNone},
		{errs.E(errs.UpstreamFailed, errs.CodeUpstreamFailed, "The upstream failed."), rows.DocUnavailable},
	} {
		twin := &ansibletest.Store{}
		h := formattest.NewHost(New(), formattest.HostOptions{
			Class: formats.Remote, RemoteURL: "https://galaxy.example/api/", Data: twin,
			Remote: &fakeRemote{fail: map[string]error{rkey("main", DocsDocumentPath("acme", "tools", "1.0.0"), documentVariant): tc.err}}, RepoKey: "main",
		})
		r, err := h.Serve(t.Context(), http.MethodGet, "v3/collections/acme/tools/versions/1.0.0/docs-blob/", nil, false)
		if err != nil || r.Code < http.StatusBadRequest {
			t.Fatalf("answered %d, %v; want the refusal of %v", r.Code, err, tc.err)
		}
		if st, _ := twin.DocState(t.Context(), h.Ref().ID, "acme.tools", "1.0.0"); st.State != tc.want {
			t.Errorf("after %v the state is %q, want %q", tc.err, st.State, tc.want)
		}
	}
}
