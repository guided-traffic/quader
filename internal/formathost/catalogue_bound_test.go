package formathost

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/proxy"
)

// largeEngine is an upstream whose every answer is one byte larger than the bound it is read under, or than own where that is smaller.
type largeEngine struct {
	folderEngine
	own int64
}

func (e *largeEngine) refuse(limit int64) error {
	key := errs.BoundUpstreamDocumentBytes
	if e.own > 0 && e.own < limit {
		limit, key = e.own, errs.BoundRepositoryDocumentBytes
	}
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamItemTooLarge, "The engine's words.", errs.WithBound(key, limit, limit+1))
}

func (e *largeEngine) Get(_ context.Context, g proxy.Get) (*proxy.GetResult, error) {
	return nil, e.refuse(g.Max)
}

func (e *largeEngine) Peruse(_ context.Context, _ proxy.Request, g proxy.Get, _ proxy.DocumentResolver) (*proxy.GetResult, error) {
	return nil, e.refuse(g.Max)
}

// TestR_CUR_008_ACallNamesTheBoundThatWasCrossed: the catalogue names its setting, with the operator who raises it, where its own bound
// was in force; a smaller bound of the format or of the repository keeps the engine's words. Unit tier, no document is made.
func TestR_CUR_008_ACallNamesTheBoundThatWasCrossed(t *testing.T) {
	const max = 1000
	target := &url.URL{Scheme: "https", Host: "channel.example.org", Path: "/x"}
	for name, c := range map[string]struct {
		own, asked int64
		document   bool
		limit      int64
		setting    bool
	}{
		"a format without a bound":               {limit: max, setting: true},
		"a format's larger bound":                {asked: 5000, limit: max, setting: true},
		"a format's smaller bound":               {asked: 400, limit: 400},
		"the repository's smaller bound":         {own: 300, limit: 300},
		"an unstored document":                   {document: true, limit: max, setting: true},
		"an unstored document, the repository's": {document: true, own: 300, limit: 300},
	} {
		t.Run(name, func(t *testing.T) {
			x := folderTrees()["conda"]
			eng := &largeEngine{own: c.own}
			r := x.over(t, &eng.folderEngine, 60)
			r.m.e = eng
			u, err := r.m.CatalogueUpstream(t.Context(), 7, CatalogueLend{MaxBytes: max})
			if err != nil {
				t.Fatal(err)
			}
			if c.document {
				_, _, err = u.Document(t.Context(), x.paths("noarch")[2], "")
			} else {
				_, err = u.Get(t.Context(), target, "application/json", c.asked)
			}
			e, _ := errs.As(err)
			b, marked := errs.BoundOf(err)
			if e == nil || !marked || b.Limit != c.limit || e.Status() != http.StatusBadGateway {
				t.Fatalf("%v with the bound %+v, want 502 with the limit %d", err, b, c.limit)
			}
			named := e.Code == errs.CodeCatalogueAnswerTooLarge && strings.Contains(e.Detail, "proxy.catalogue.max_document_bytes (1000 bytes)")
			if named != c.setting || (b.Raised().Setting == "proxy.catalogue.max_document_bytes") != c.setting {
				t.Errorf("%s %q, raised by %+v: names the catalogue's setting %t, want %t", e.Code, e.Detail, b.Raised(), named, c.setting)
			}
			if !c.setting && e.Detail != "The engine's words." {
				t.Errorf("%q, want the engine's words", e.Detail)
			}
		})
	}
}
