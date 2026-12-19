package huggingface

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestR_HF_010_A404IsNamedByItsRoute: a 404 that names no code is RepoNotFound on every route that names a model or a dataset and
// EntryNotFound on every other, read from the route the dispatcher matched; matched again from the path of each route's examples, as a
// refusal before a handler is, it names the same code, and a path no route takes is EntryNotFound. Unit tier, milliseconds; the routes'
// examples, no bytes.
func TestR_HF_010_A404IsNamedByItsRoute(t *testing.T) {
	f := Format{}
	routes := f.Routes()
	for i := range routes {
		rt := &routes[i]
		for _, ex := range rt.Examples {
			matched, params, err := f.Match(rt.Method, ex)
			if err != nil || matched.Name != rt.Name {
				t.Errorf("%s %s: matched %v, %v", rt.Method, ex, matched, err)
				continue
			}
			want := codeEntryNotFound
			if params.Get(paramModel) != "" {
				want = codeRepoNotFound
			}
			if got := routeNotFoundCode(rt); got != want {
				t.Errorf("%s %s: the route %s names %s, the path %s", rt.Method, ex, rt.Name, got, want)
			}
			r := httptest.NewRequestWithContext(t.Context(), rt.Method, "/api/huggingface/p/models/"+ex, http.NoBody)
			if got := notFoundCode(f, r); got != want {
				t.Errorf("%s %s matched again: %s, want %s", rt.Method, ex, got, want)
			}
		}
	}
	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/huggingface/p/models/no/such/route/here", http.NoBody)
	if got := notFoundCode(f, r); got != codeEntryNotFound {
		t.Errorf("a path no route takes: %s", got)
	}
}
