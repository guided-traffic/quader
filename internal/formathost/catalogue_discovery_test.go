package formathost

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"slices"
	"sync"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/composer"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/proxy"
)

// registerComposer registers the format, whose capabilities name its discovery document.
var registerComposer = sync.OnceFunc(func() { formats.Register(composer.New()) })

// resolvingEngine is a folderEngine that resolves the discovery document of a format before another document, as the engine does, and
// answers a conditional read of a document it still has with 304 (conditional names their paths).
type resolvingEngine struct {
	folderEngine
	conditional []string
}

func (e *resolvingEngine) Peruse(ctx context.Context, rq proxy.Request, g proxy.Get, resolve proxy.DocumentResolver) (*proxy.GetResult, error) {
	if path, variant, ok := rq.Adapter.DiscoveryDocument(); ok && (path != rq.Path || variant != rq.Variant) {
		doc, found, err := resolve(ctx, path, variant)
		if err != nil {
			return nil, err
		}
		if !found {
			return nil, errors.New("no discovery document")
		}
		if rq.Adapter, err = rq.Adapter.Discover(ctx, doc); err != nil {
			return nil, err
		}
	}
	e.requested = append(e.requested, rq.Path)
	body, ok := e.has[rq.Path]
	tag := `"` + body + `"`
	switch {
	case !ok:
		return &proxy.GetResult{Status: http.StatusNotFound, Header: http.Header{}}, nil
	case g.IfNoneMatch == tag:
		e.conditional = append(e.conditional, rq.Path)
		return &proxy.GetResult{Status: http.StatusNotModified, Header: http.Header{}}, nil
	}
	return &proxy.GetResult{Status: http.StatusOK, Header: http.Header{"Etag": {tag}}, Body: []byte(body)}, nil
}

// mapKeeper keeps each form until past says that its period is over.
type mapKeeper struct {
	forms map[string]any
	tags  map[string]discover.Validators
	past  bool
}

func (k *mapKeeper) Keep(ctx context.Context, key string, read discover.KeepRead, parse discover.KeepParse) (any, bool, error) {
	v, held := k.forms[key]
	if held && !k.past {
		return v, true, nil
	}
	a, err := read(ctx, k.tags[key])
	if err != nil || !a.Found || a.Unchanged {
		return v, err == nil && a.Found, err
	}
	if v, _, err = parse(ctx, a.Doc); err != nil {
		return nil, false, err
	}
	k.forms[key], k.tags[key] = v, a.Validators
	return v, true, nil
}

func (*mapKeeper) Gather(ctx context.Context, _ string, step discover.GatherStep) (discover.Gathered, error) {
	return step(ctx, nil)
}

// TestR_CUR_008_ACatalogueReadResolvesTheDiscoveryDocumentFromTheKeeper: a catalogue read of a document of a remote that does not store its
// format's discovery document resolves it from the catalogue's keeper, in the form a format's own read keeps (discover.KeptBytes): two
// calls read it once; after the period an unchanged one costs a 304 and a changed one is seen; a stored copy is asked for nowhere, and a
// call the guard withholds has no kept form. Unit, documents under 100 bytes.
func TestR_CUR_008_ACatalogueReadResolvesTheDiscoveryDocumentFromTheKeeper(t *testing.T) {
	const root, moved = `{"metadata-url":"/p2/%package%.json"}`, `{"metadata-url":"/moved/%package%.json"}`
	docs := map[string]string{composer.UpstreamDiscoveryPath: root, "p2/kit/red.json": "{}", "p2/kit/blue.json": "{}"}
	registerComposer()
	eng := &resolvingEngine{folderEngine: folderEngine{has: maps.Clone(docs)}}
	_, m := remoteOver(t, composer.New(), `{"remote":{"url":"https://folders.example.org/","mode":"proxy"}}`, eng)
	keeper := &mapKeeper{forms: map[string]any{}, tags: map[string]discover.Validators{}}
	call := func(o CatalogueLend) discover.Upstream {
		t.Helper()
		u, err := m.CatalogueUpstream(t.Context(), 7, o)
		if err != nil {
			t.Fatal(err)
		}
		return u
	}
	read := func(o CatalogueLend, path string) []string {
		t.Helper()
		eng.requested, eng.conditional = nil, nil
		if _, found, err := call(o).Document(t.Context(), path, ""); err != nil || !found {
			t.Fatalf("%s: %t, %v", path, found, err)
		}
		return eng.requested
	}
	lend := CatalogueLend{Keep: keeper}
	first, second := read(lend, "p2/kit/red.json"), read(lend, "p2/kit/blue.json")
	if !slices.Equal(first, []string{composer.UpstreamDiscoveryPath, "p2/kit/red.json"}) || !slices.Equal(second, []string{"p2/kit/blue.json"}) {
		t.Errorf("two calls asked the upstream for %q and %q, want its packages.json once", first, second)
	}
	if b, found, err := discover.KeptBytes(t.Context(), call(lend), composer.UpstreamDiscoveryPath, "", nil); err != nil || !found || string(b) != root {
		t.Errorf("a format's own read of the kept document: %q, %t, %v", b, found, err)
	}

	keeper.past = true
	read(lend, "p2/kit/red.json")
	if !slices.Equal(eng.conditional, []string{composer.UpstreamDiscoveryPath}) {
		t.Errorf("after the period the upstream answered 304 to %q, want to packages.json", eng.conditional)
	}
	eng.has[composer.UpstreamDiscoveryPath] = moved
	read(lend, "p2/kit/red.json")
	if b, _, err := discover.KeptBytes(t.Context(), call(lend), composer.UpstreamDiscoveryPath, "", nil); err != nil || string(b) != moved {
		t.Errorf("after a change the kept document is %q, %v", b, err)
	}

	keeper.past = false
	if got := read(CatalogueLend{}, "p2/kit/red.json"); !slices.Equal(got, []string{composer.UpstreamDiscoveryPath, "p2/kit/red.json"}) {
		t.Errorf("a call without a keeper asked for %q, want packages.json read for it", got)
	}
	eng.stored = map[string]string{composer.UpstreamDiscoveryPath: root}
	if got := read(CatalogueLend{Keep: &mapKeeper{}}, "p2/kit/blue.json"); !slices.Equal(got, []string{"p2/kit/blue.json"}) {
		t.Errorf("a remote that stores packages.json asked for %q, want the document alone", got)
	}
}
