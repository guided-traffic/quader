package cargo

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cargo/cargotest"
	"github.com/guided-traffic/quader/internal/formats/cargo/names"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/formattest/crafted"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// fillIndex reads doc as the fill of the kit crate's index file does.
func fillIndex(ctx context.Context, doc []byte) (formats.Prepared, error) {
	return remoteAdapter{}.PrepareFill(ctx, formats.RemoteContext{}, formats.Path{Path: names.IndexPath(kitCrate)}, "", bytes.NewReader(doc), int64(len(doc)))
}

// wantLinesBound wants the 502 of a document that is no index file, marked as a refusal by Quader's own bound of limit lines.
func wantLinesBound(t *testing.T, what string, err error, limit int64) {
	t.Helper()
	e, ok := errs.As(err)
	b, over := errs.BoundOf(err)
	if !ok || e.Kind != errs.UpstreamFailed || e.Code != errs.CodeUpstreamError || !over || b.Key != errs.BoundUpstreamDocumentLines || b.Limit != limit {
		t.Errorf("%s: %v (bound %+v), want 502 upstream_error of the bound of %d lines", what, err, b, limit)
	}
}

// TestR_CARGO_016_AnIndexFileOfMillionsOfLinesIsRefusedBeforeItIsTakenApart: one line of the crate and 1 MiB of empty ones, a million, are
// refused by their count: the fill allocates little more than the document. Unit, 1 MiB made in the test, a few milliseconds.
func TestR_CARGO_016_AnIndexFileOfMillionsOfLinesIsRefusedBeforeItIsTakenApart(t *testing.T) {
	doc := append(cargotest.Line(kitCrate, kitKept, kitCrateFile(kitKept), false), bytes.Repeat([]byte("\n"), 1<<20)...)
	var err error
	used := crafted.Allocated(func() { _, err = fillIndex(context.Background(), doc) })
	wantLinesBound(t, "the fill", err, int64(maxIndexLines))
	if used > 2*uint64(len(doc)) {
		t.Errorf("allocated %d bytes to refuse %d", used, len(doc))
	}
}

// TestR_CARGO_016_AnIndexFileIsReadUpToItsBoundOfLines: with the bound at ten lines, a file of ten, one of them unreadable, is read in its
// order by the fill, the served file and the .crate's gate, and one of eleven is 502 to each, with nothing the fill could store. Unit and
// in-memory host, files of about two kilobytes.
func TestR_CARGO_016_AnIndexFileIsReadUpToItsBoundOfLines(t *testing.T) {
	defer func(n int) { maxIndexLines = n }(maxIndexLines)
	maxIndexLines = 10
	ctx := context.Background()
	versions := strings.Split("9.0.0,1.0.0,8.0.0,2.0.0,7.0.0,3.0.0,6.0.0,4.0.0,"+kitKept, ",")
	var good []byte
	for _, v := range versions {
		good = append(good, cargotest.Line(kitCrate, v, kitCrateFile(v), false)...)
	}
	ten := append([]byte("<html>\n"), good...)
	eleven := append(bytes.Clone(ten), cargotest.Line(kitCrate, "10.0.0", kitCrateFile("10.0.0"), false)...)

	prep, err := fillIndex(ctx, ten)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, l := range prep.Data.(indexFill).lines {
		got = append(got, l.vers)
	}
	if strings.Join(got, ",") != strings.Join(versions, ",") {
		t.Errorf("the fill read %v, want %v", got, versions)
	}
	_, err = fillIndex(ctx, eleven)
	wantLinesBound(t, "the fill", err, 10)

	up := kitRemote(kitKept)
	h := remoteHost(up)
	gate := func() error {
		p := names.CratePath(kitCrate, kitKept)
		rq, err := h.NewRequest(ctx, http.MethodGet, p, nil)
		if err != nil {
			t.Fatal(err)
		}
		_, err = h.Format().Remote().BeforeArtifact(ctx, h, rq, formats.Path{Path: p})
		return err
	}
	serve := func() *formattest.Response {
		r, err := h.Serve(ctx, http.MethodGet, names.IndexPath(kitCrate), nil, false)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	up.Docs[names.IndexPath(kitCrate)] = ten
	if r := serve(); r.Code != http.StatusOK || !bytes.Equal(r.Body.Bytes(), good) {
		t.Errorf("served %d\n%s\nwant\n%s", r.Code, r.Body, good)
	}
	if err := gate(); err != nil {
		t.Errorf("the gate of a .crate: %v", err)
	}
	up.Docs[names.IndexPath(kitCrate)] = eleven
	if r := serve(); r.Code != http.StatusBadGateway {
		t.Errorf("a stored file past the bound: %d, want 502", r.Code)
	}
	wantLinesBound(t, "the gate of a .crate", gate(), 10)
}

// TestR_CARGO_016_WhatIsKeptOfAnIndexFileIsChargedAndGivenBack: the fill, the served file, the catalogue and the merge of a virtual
// repository charge the memory guard for the lines they keep and give it back, the fill all but what its commit keeps; a charge the guard refuses ends each with its 503,
// the merge too, which leaves no member out for it. In-memory host, a file of 500 lines, 90 KB.
func TestR_CARGO_016_WhatIsKeptOfAnIndexFileIsChargedAndGivenBack(t *testing.T) {
	const lines = 500
	var doc []byte
	for i := range lines {
		doc = append(doc, cargotest.Line(kitCrate, "1.0."+strconv.Itoa(i), nil, false)...)
	}
	path := names.IndexPath(kitCrate)
	up := kitRemote(kitKept)
	up.Docs[path] = doc
	h := remoteHost(up)
	cat, _, err := formattest.CatalogueUpstream(formattest.CatalogueCase{Base: kitUpstream, Documents: up.Docs})
	if err != nil {
		t.Fatal(err)
	}
	request := func(ctx context.Context) *formats.Request {
		rq, err := h.NewRequest(ctx, http.MethodGet, path, nil)
		if err != nil {
			t.Fatal(err)
		}
		return rq
	}
	for name, read := range map[string]func(ctx context.Context) error{
		"the fill": func(ctx context.Context) error { _, err := fillIndex(ctx, doc); return err },
		"the served file": func(ctx context.Context) error {
			return h.Format().(*Format).handleRemoteIndex(ctx, request(ctx), httptest.NewRecorder())
		},
		"the catalogue": func(ctx context.Context) error {
			_, err := remoteAdapter{}.Package(ctx, cat, kitCrate, discover.VersionsRequest{Limit: 1})
			return err
		},
		"the merge": func(ctx context.Context) error {
			_, err := New().Virtual().Merge(ctx, request(ctx), formats.Path{Path: path},
				[]formats.MemberDocument{{Member: vRemote, Tier: formats.TierRemote, Doc: doc}})
			return err
		},
	} {
		l := &formattest.WorkLedger{}
		if err := read(l.In(context.Background())); err != nil || l.Charged < lines*indexLineCost || (l.Held > 0) != (name == "the fill") {
			t.Errorf("%s: %v, charged %d and still held %d, want at least %d, and something held by the fill alone, until its commit", name, err, l.Charged, l.Held, lines*indexLineCost)
		}
		l = &formattest.WorkLedger{Refuse: true}
		if e, ok := errs.As(read(l.In(context.Background()))); !ok || e.Kind != errs.Unavailable || e.Code != errs.CodeServerBusy {
			t.Errorf("%s without room: %v, want server_busy", name, e)
		}
	}
}
