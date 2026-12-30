package formathost

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest/testformat"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

const (
	ofFile     = "left-pad/-/left-pad-1.0.0.tgz"
	ofSibling  = "left-pad/-/left-pad-1.1.0.tgz"
	ofDocument = "left-pad"
)

// TestR_ARCH_008_AStateHandsOutTheContentThatWasAskedFor: a request on a reading route that is no Download is handed content after an
// allowed read of the file or of another file of its package, on the repository that holds it or on the one the client addressed; after
// a read of a document, of another repository or of nothing it is an internal error. A Download, a write, a route that declares that it
// reads content as a document, a document's own path and a context of no request are not held (Q-ARCH-149870). Unit, microseconds, no data.
func TestR_ARCH_008_AStateHandsOutTheContentThatWasAskedFor(t *testing.T) {
	declared := formats.ContentAsDocument{What: "the file as a document", Decided: "R-ARCH-008"}
	member, virt, other := qr("member"), qr("virtual"), qr("other")
	type ask struct {
		repo qname.Repo
		path string
	}
	for _, c := range []struct {
		name     string
		kind     formats.RouteKind
		declared formats.ContentAsDocument
		asked    []ask
		path     string
		handed   bool
	}{
		{"nothing asked", formats.Metadata, formats.ContentAsDocument{}, nil, ofFile, false},
		{"the document asked", formats.Metadata, formats.ContentAsDocument{}, []ask{{member, ofDocument}}, ofFile, false},
		{"another repository's file asked", formats.Metadata, formats.ContentAsDocument{}, []ask{{other, ofFile}}, ofFile, false},
		{"another package's file asked", formats.Volatile, formats.ContentAsDocument{}, []ask{{member, "other/-/other-1.0.0.tgz"}}, ofFile, false},
		{"the member's file asked", formats.Metadata, formats.ContentAsDocument{}, []ask{{member, ofFile}}, ofFile, true},
		{"the addressed repository's file asked", formats.Computed, formats.ContentAsDocument{}, []ask{{virt, ofDocument}, {virt, ofFile}}, ofFile, true},
		{"another file of the package asked", formats.Volatile, formats.ContentAsDocument{}, []ask{{member, ofSibling}}, ofFile, true},
		{"a document handed out", formats.Metadata, formats.ContentAsDocument{}, nil, ofDocument, true},
		{"a declaring route", formats.Metadata, declared, nil, ofFile, true},
		{"a download", formats.Download, formats.ContentAsDocument{}, nil, ofFile, true},
		{"an upload", formats.Upload, formats.ContentAsDocument{}, nil, ofFile, true},
	} {
		h := newTestHost(t, &fakeDecider{})
		h.o.Formats = func(string) (formats.Format, bool) { return testformat.New(), true }
		rq := testRequest(c.kind)
		rq.Repo = &repository.Repository{ID: "4", Name: virt, Class: repository.Virtual, Format: "probe"}
		rq.Route.ContentAsDocument = c.declared
		h.Begin(rq)
		for _, a := range c.asked {
			mrq := *rq
			mrq.Repo = &repository.Repository{ID: "5", Name: a.repo, Class: repository.Local, Format: "probe"}
			tgt := formats.Target{Path: a.path, Package: h.classifier("probe")(formats.Path{Path: a.path}).Package, Actions: []formats.Action{formats.ActionRead}}
			if err := h.Authorize(rq.Context(), &mrq, tgt); err != nil {
				t.Fatal(err)
			}
		}
		err := stateOf(rq).handsOut(member, c.path, h.classifier("probe"))
		if (err == nil) != c.handed || err != nil && errs.KindOf(err) != errs.Internal {
			t.Errorf("%s: %v, want it handed out %v", c.name, err, c.handed)
		}
	}
	if err := stateIn(context.Background()).handsOut(member, ofFile, testformat.New().Classify); err != nil {
		t.Errorf("a context of no request: %v", err)
	}
}

// TestR_ARCH_008_EveryDoorOfTheHostHoldsTheContentARouteDidNotAskFor: each service of the host that hands out what a path stores refuses
// a file to a Metadata route that asked for its package's document alone, before it reads a row or asks an engine: the host has neither
// here (Q-ARCH-149870). Unit, microseconds, no data.
func TestR_ARCH_008_EveryDoorOfTheHostHoldsTheContentARouteDidNotAskFor(t *testing.T) {
	h := newTestHost(t, &fakeDecider{})
	h.o.Formats = func(string) (formats.Format, bool) { return testformat.New(), true }
	rq := testRequest(formats.Metadata)
	if err := h.Authorize(rq.Context(), rq, formats.Target{Package: ofDocument, Path: ofDocument, Actions: []formats.Action{formats.ActionRead}}); err != nil {
		t.Fatal(err)
	}
	ctx, p := rq.Context(), formats.Path{Path: ofFile}
	row := items.Item{ID: 9, RepoID: 42, Path: ofFile, Kind: items.KindFile, Size: 7, ContentStatus: blob.StatusOK}
	it := formats.Item{Ref: formats.ItemRef{ID: 9, Repo: repoRef(*rq.Repo), Path: ofFile}, Size: 7, Handle: handle{it: row}}
	far := &remote{h: h}
	virt := &resolver{find: func(string) (formats.Format, bool) { return testformat.New(), true }}
	rec := httptest.NewRecorder()
	for door, open := range map[string]func() error{
		"Items.Serve":     func() error { return h.Items().Serve(ctx, rq, rec, it, formats.ServeStored) },
		"Items.Open":      func() error { _, err := h.Items().Open(ctx, it); return err },
		"Items.OpenRange": func() error { _, err := h.Items().OpenRange(ctx, it, 0, 7); return err },
		"Ingest.Stored":   func() error { _, err := h.Ingest().Stored(ctx, rq, it); return err },
		"Remote.Artifact": func() error { return far.Artifact(ctx, rq, p, formats.Digests{}, rec) },
		"Remote.Metadata": func() error { _, err := far.Metadata(ctx, rq, p, ""); return err },
		"Remote.MetadataSince": func() error {
			_, err := far.MetadataSince(ctx, rq, p, "", row.ModifiedAt)
			return err
		},
		"Remote.EnsureCurrent": func() error { _, _, err := far.EnsureCurrent(ctx, rq, p, ""); return err },
		"Remote.Query":         func() error { _, err := far.Query(ctx, rq, formats.Query{Path: p}); return err },
		"Resolver.Artifact":    func() error { return virt.Artifact(ctx, rq, p, formats.PathInfo{Kind: formats.Content}, rec) },
	} {
		if err := open(); errs.KindOf(err) != errs.Internal || !strings.Contains(err.Error(), "asked for no permission to read it") {
			t.Errorf("%s: %v, want the host's refusal, an internal error", door, err)
		}
	}
	if rec.Body.Len() != 0 {
		t.Errorf("%d bytes were served", rec.Body.Len())
	}
}

// TestR_AUTHZ_008_AFillOfAFileIsDecidedAsAnArtifact: the populate check of a path the format classifies as content is asked as an
// artifact on a route of every kind, one that declares that it reads content as a document included; a document's keeps the route's kind.
// Unit, microseconds, no data.
func TestR_AUTHZ_008_AFillOfAFileIsDecidedAsAnArtifact(t *testing.T) {
	f := testformat.New()
	for _, kind := range []formats.RouteKind{formats.Download, formats.Metadata, formats.Computed, formats.Volatile} {
		for _, declared := range []formats.ContentAsDocument{{}, {What: "the file as a document", Decided: "R-ARCH-008"}} {
			rq := testRequest(kind)
			rq.Route.ContentAsDocument = declared
			for path, want := range map[string]authz.RequestKind{ofFile: authz.KindArtifact, ofDocument: kind.RequestKind()} {
				p := formats.Path{Path: path}
				if got := populateCoordinate(rq, f.Classify(p), p).Kind; got != want {
					t.Errorf("%s route, declared %v: a fill of %s is asked as %s, want %s", kind, declared.Declared(), path, got, want)
				}
			}
		}
	}
}
