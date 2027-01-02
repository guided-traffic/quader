package formathost

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest/testformat"
	"github.com/guided-traffic/quader/internal/proxy"
)

// documentEngine serves one document of two bytes and no cached artifact.
type documentEngine struct {
	fillingEngine
	doc proxy.Document
}

func (e *documentEngine) Metadata(context.Context, proxy.Request) (*proxy.Document, error) {
	d := e.doc
	d.Bytes = func(context.Context) ([]byte, error) { return []byte("{}"), nil }
	return &d, nil
}

// readingFormat is a format whose gate reads a document, unless blind, and then answers verdict, as a lookup in the document's rows does.
type readingFormat struct {
	formats.Format
	verdict error
	blind   bool
}

func (f readingFormat) Remote() formats.RemoteAdapter { return readingAdapter{f.Format.Remote(), f} }

type readingAdapter struct {
	formats.RemoteAdapter
	f readingFormat
}

func (a readingAdapter) BeforeArtifact(ctx context.Context, h formats.Host, rq *formats.Request, _ formats.Path) (formats.Digests, error) {
	if a.f.blind {
		return formats.Digests{}, a.f.verdict
	}
	doc, err := h.Remote().Metadata(ctx, rq, formats.Path{Path: "pkg"}, "")
	if err != nil {
		return formats.Digests{}, err
	}
	if doc.Status.Negative {
		return formats.Digests{}, errs.E(errs.NotFound, errs.CodeNotFound, "the upstream has none", errs.WithAbsent())
	}
	return formats.Digests{SHA256: make([]byte, 32)}, a.f.verdict
}

// TestR_REPO_025_AGatesNotFoundAfterAnUnstoredDocumentIsTheStoresAnswer: a gate that finds nothing in the rows of a document the object
// store did not take is answered with that document's refusal, on a download and where a virtual repository asks the gate alone. A stored
// document's 404 stays, as do the upstream's own 404, an offline remote's miss, a 404 given before a document is read, as for a repository
// that hides itself, and every refusal a row gives that was found: a rule, a block, a signature or a malware verdict. A gate that passes
// fetches. Unit, microseconds, a few bytes.
func TestR_REPO_025_AGatesNotFoundAfterAnUnstoredDocumentIsTheStoresAnswer(t *testing.T) {
	unstored := errs.E(errs.InsufficientStorage, errs.CodeQuotaExceeded, "not stored", errs.WithMemberFailure())
	missing := errs.E(errs.NotFound, errs.CodeNotFound, "no such version")
	stored, marked := proxy.Document{}, proxy.Document{NotStored: unstored}
	forbidden := func(code string) error { return errs.E(errs.Forbidden, code, "refused") }
	offline := errs.E(errs.NotFound, errs.CodeNotCachedOffline, "offline")
	for _, c := range []struct {
		name          string
		doc           proxy.Document
		blind         bool
		verdict, want error
	}{
		{"nothing found after an unstored document", marked, false, missing, unstored},
		{"nothing found after a stored document", stored, false, missing, missing},
		{"a gate that passes", marked, false, nil, nil},
		{"a 404 before a document is read", marked, true, missing, missing},
		{"an offline remote's miss", marked, false, offline, offline},
		{"a delivery rule", marked, false, forbidden(errs.CodeNotAllowedInRepository), nil},
		{"a block", marked, false, forbidden(errs.CodeVulnerabilityBlocked), nil},
		{"a signature verdict", marked, false, forbidden(errs.CodeSignatureNotVerified), nil},
		{"a malware verdict", marked, false, forbidden(errs.CodeMalwareFound), nil},
		{"the upstream's own 404", proxy.Document{Status: proxy.CacheStatus{Negative: true}}, false, missing, nil},
	} {
		repo := backgroundTestRepo(t, "16", "4")
		e := &documentEngine{fillingEngine: fillingEngine{body: "ten bytes!", status: http.StatusOK}, doc: c.doc}
		h := backgroundTestHost(t, e, byIDReader{repo: repo})
		h.o.Decider = &fakeDecider{}
		h.o.Formats = func(string) (formats.Format, bool) {
			return readingFormat{testformat.New(), c.verdict, c.blind}, true
		}
		rq := testRequest(formats.Download)
		rq.Repo = &repo
		h.Begin(rq)
		r, p, w := &remote{h: h, e: e}, formats.Path{Path: ofFile}, &ownBody{h: http.Header{}, keep: 100}
		served, asked := r.Artifact(rq.Context(), rq, p, formats.Digests{}, w), r.Gate(rq.Context(), rq, p)
		for what, err := range map[string]error{"the download": served, "the gate": asked} {
			switch {
			case c.doc.Status.Negative:
				if !errs.IsAbsent(err) {
					t.Errorf("%s, %s: %v, want the upstream's 404", c.name, what, err)
				}
			case c.want == nil && c.verdict != nil:
				if !errors.Is(err, c.verdict) {
					t.Errorf("%s, %s: %v, want the refusal that was found", c.name, what, err)
				}
			case !errors.Is(err, c.want):
				t.Errorf("%s, %s: %v, want %v", c.name, what, err, c.want)
			}
		}
		if fetched := string(w.body) == e.body; fetched != (c.verdict == nil) {
			t.Errorf("%s: fetched %v", c.name, fetched)
		}
	}
}
