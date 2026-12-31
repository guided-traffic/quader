package rubygems

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/formattest/crafted"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemtest"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemver"
	"github.com/guided-traffic/quader/internal/formats/rubygems/names"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// fillInfo reads doc as the fill of the kit gem's info file does.
func fillInfo(ctx context.Context, doc []byte) (formats.Prepared, error) {
	return remoteAdapter{f: New()}.PrepareFill(ctx, formats.RemoteContext{}, formats.Path{Path: names.InfoPath(kitGem)}, "",
		bytes.NewReader(doc), int64(len(doc)))
}

// wantLinesBound wants the 502 of a document that is no info file, marked as a refusal by Quader's own bound of limit lines.
func wantLinesBound(t *testing.T, what string, err error, limit int64) {
	t.Helper()
	e, ok := errs.As(err)
	b, over := errs.BoundOf(err)
	if !ok || e.Kind != errs.UpstreamFailed || e.Code != errs.CodeUpstreamError || !over || b.Key != errs.BoundUpstreamDocumentLines || b.Limit != limit {
		t.Errorf("%s: %v (bound %+v), want 502 upstream_error of the bound of %d lines", what, err, b, limit)
	}
}

// TestR_GEMS_015_AnInfoFileOfMillionsOfLinesIsRefusedBeforeItIsTakenApart: 1 MiB of empty lines, a million, is refused by their count: the
// fill allocates little more than the document. Unit, 1 MiB made in the test, a few milliseconds.
func TestR_GEMS_015_AnInfoFileOfMillionsOfLinesIsRefusedBeforeItIsTakenApart(t *testing.T) {
	doc := append([]byte("---\n"), bytes.Repeat([]byte("\n"), 1<<20)...)
	var err error
	used := crafted.Allocated(func() { _, err = fillInfo(context.Background(), doc) })
	wantLinesBound(t, "the fill", err, int64(maxInfoLines))
	if used > 2*uint64(len(doc)) {
		t.Errorf("allocated %d bytes to refuse %d", used, len(doc))
	}
}

// TestR_GEMS_015_AnInfoFileIsReadUpToItsBoundOfLines: with the bound at ten lines, a file of ten is read in its order by the fill, the
// served page and the .gem's gate, and one of eleven is 502 to each, with nothing the fill could store; a .gem whose stored file is past the
// bound is recorded without its line. Unit and in-memory host, files of about a kilobyte.
func TestR_GEMS_015_AnInfoFileIsReadUpToItsBoundOfLines(t *testing.T) {
	defer func(n int) { maxInfoLines = n }(maxInfoLines)
	maxInfoLines = 10
	ctx := context.Background()
	versions := strings.Split("9.0.0,1.0.0,8.0.0,2.0.0,7.0.0,3.0.0,6.0.0,4.0.0,5.0.0,"+kitKept, ",")
	ten, eleven := kitInfo(versions...), kitInfo(append(versions, "10.0.0")...)

	prep, err := fillInfo(ctx, ten)
	if err != nil {
		t.Fatal(err)
	}
	if got := prep.Data.(*infoFill).versions; strings.Join(got, ",") != strings.Join(versions, ",") {
		t.Errorf("the fill read %v, want %v", got, versions)
	}
	_, err = fillInfo(ctx, eleven)
	wantLinesBound(t, "the fill", err, 10)

	up := kitRemote(kitKept)
	h := remoteHost(up)
	gate := func() error {
		p := gemtest.Path(kitSpec(kitKept))
		rq, err := h.NewRequest(ctx, http.MethodGet, p, nil)
		if err != nil {
			t.Fatal(err)
		}
		_, err = h.Format().Remote().BeforeArtifact(ctx, h, rq, formats.Path{Path: p})
		return err
	}
	up.Docs[names.InfoPath(kitGem)] = ten
	if got := served(t, h, names.InfoPath(kitGem)); !bytes.Equal(got, ten) {
		t.Errorf("served\n%s\nwant\n%s", got, ten)
	}
	if err := gate(); err != nil {
		t.Errorf("the gate of a .gem: %v", err)
	}
	up.Docs[names.InfoPath(kitGem)] = eleven
	if r, err := send(h, http.MethodGet, names.InfoPath(kitGem), nil); err != nil || r.Code != http.StatusBadGateway {
		t.Errorf("a stored file past the bound: %v %v, want 502", r, err)
	}
	wantLinesBound(t, "the gate of a .gem", gate(), 10)

	h.FormatData(ID).(*twin).storeDocument(h.Ref().ID, names.InfoPath(kitGem), eleven)
	full := names.Full{Name: kitGem, Version: gemver.MustParse(kitKept), Platform: gemver.Ruby}
	if says := listedUpstream(ctx, formats.RemoteContext{Repo: h.Repo(), Data: h.FormatData(ID)}, full, make([]byte, 32)); says.Value != (listedGem{}) || says.Err != nil {
		t.Errorf("what the inspection reads of a file past the bound: %+v %v, want nothing", says.Value, says.Err)
	}
}

// TestR_GEMS_015_WhatIsKeptOfAnInfoFileIsChargedAndGivenBack: the fill, the served page and the catalogue charge the memory guard for the
// lines they keep and give it back, the fill all but what its commit keeps; a charge the guard refuses ends each with its 503. In-memory host, a file of 500 lines, 40 KB.
func TestR_GEMS_015_WhatIsKeptOfAnInfoFileIsChargedAndGivenBack(t *testing.T) {
	const lines = 500
	doc := []byte("---\n")
	for i := range lines {
		doc = append(doc, "1.0."+itoa(i)+" |checksum:"+strings.Repeat("ab", 32)+"\n"...)
	}
	up := kitRemote(kitKept)
	up.Docs[names.InfoPath(kitGem)] = doc
	h := remoteHost(up)
	cat, _, err := formattest.CatalogueUpstream(formattest.CatalogueCase{Base: kitUpstream, Documents: up.Docs})
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		perLine int64
		read    func(ctx context.Context) error
	}{
		"the fill": {fillVersionCost, func(ctx context.Context) error { _, err := fillInfo(ctx, doc); return err }},
		"the served page": {infoLineCost, func(ctx context.Context) error {
			rq, err := h.NewRequest(ctx, http.MethodGet, names.InfoPath(kitGem), nil)
			if err != nil {
				return err
			}
			return h.Format().(*Format).handleRemoteInfo(ctx, rq, httptest.NewRecorder())
		}},
		"the catalogue": {infoLineCost, func(ctx context.Context) error {
			_, err := remoteAdapter{f: New()}.Package(ctx, cat, kitGem, discover.VersionsRequest{Limit: 1})
			return err
		}},
	} {
		l := &formattest.WorkLedger{}
		if err := c.read(l.In(context.Background())); err != nil || l.Charged < lines*c.perLine || (l.Held > 0) != (name == "the fill") {
			t.Errorf("%s: %v, charged %d and still held %d, want at least %d, and something held by the fill alone, until its commit", name, err, l.Charged, l.Held, lines*c.perLine)
		}
		l = &formattest.WorkLedger{Refuse: true}
		if err := c.read(l.In(context.Background())); err == nil || !isBusy(err) {
			t.Errorf("%s without room: %v, want server_busy", name, err)
		}
	}
}

// isBusy reports the memory guard's refusal.
func isBusy(err error) bool {
	e, ok := errs.As(err)
	return ok && e.Kind == errs.Unavailable && e.Code == errs.CodeServerBusy
}
