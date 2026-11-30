package catalogue

import (
	"context"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// TestR_CUR_008_TheSearchGuardKeepsABlockedTermFromTheUpstream: a search of the upstream catalogue whose text, or any word of it, the
// search guard keeps away (a blocking rule, an exclude pattern, onlyAllowed without an allow) is not sent: it answers an empty page with
// the note and the upstream receives nothing; a search the guard passes reaches the upstream once (R-CUR-002, R-CUR-008). A fake format
// and a fake upstream in process; milliseconds, no data.
func TestR_CUR_008_TheSearchGuardKeepsABlockedTermFromTheUpstream(t *testing.T) {
	ctx := context.Background()
	t0 := time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC)
	tgt := Target{RepoID: 7, Repo: "it/npm-remote", Format: "npm", Upstream: "https://registry.example/"}
	l := &fakeLender{}
	var asked []string
	e, err := New(Options{
		Catalogues: func(string) (discover.Catalogue, bool) { return &fakeCatalogue{}, true },
		Lender:     l, Settings: defaults, Now: func() time.Time { return t0 },
		Withheld: func(_ context.Context, repoID int64, term string) (bool, error) {
			asked = append(asked, term)
			return repoID == 7 && term == "@acme/secret", nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"@acme/secret", "lib @acme/secret"} {
		p, err := e.Search(ctx, tgt, discover.SearchQuery{Text: text})
		if err != nil || len(p.Hits) != 0 || p.Note != WithheldNote || !p.Done {
			t.Errorf("%q: %+v %v, want an empty page with the guard's note", text, p, err)
		}
	}
	if gets, _ := l.totals(); gets != 0 {
		t.Fatalf("a withheld search sent %d requests to the upstream", gets)
	}
	if p, err := e.Search(ctx, tgt, discover.SearchQuery{Text: "left pad"}); err != nil || len(p.Hits) != 1 {
		t.Fatalf("a search the guard passes: %+v %v", p, err)
	}
	if gets, _ := l.totals(); gets != 1 {
		t.Fatalf("a passed search sent %d requests, want 1", gets)
	}
	want := []string{"@acme/secret", "lib @acme/secret", "lib", "@acme/secret", "left pad", "left", "pad"}
	if len(asked) != len(want) {
		t.Fatalf("the guard was asked %q, want %q", asked, want)
	}
	for i := range want {
		if asked[i] != want[i] {
			t.Fatalf("the guard was asked %q, want %q", asked, want)
		}
	}
}
