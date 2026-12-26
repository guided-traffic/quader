package ansible

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/ansible/ansibletest"
	"github.com/guided-traffic/quader/internal/formats/ansible/rows"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
	"github.com/guided-traffic/quader/internal/repository"
)

// closedWiki is a Host whose caller may not read the wiki of one collection in one repository.
type closedWiki struct {
	formats.Host
	repo, coll string
}

func (h closedWiki) WikiReadable(_ context.Context, rq *formats.Request, t formats.Target) bool {
	return rq.Repo.Name.Key != h.repo || t.Package != h.coll
}

// TestR_ANS_063_DocsBlobTakesFragmentsOfWhatTheSameAddressServes: docs-blob/ through a virtual repository merges the fragment of a member
// an install of the fragment's collection takes, the member of the documentation first. A member a claim keeps the collection from, one
// whose wiki of it is closed to the caller, the virtual repository's own closed wiki, a member whose rules refuse the version, a withheld
// number and a version outside the declared range give none. Unit, documents of about 200 bytes, milliseconds.
func TestR_ANS_063_DocsBlobTakesFragmentsOfWhatTheSameAddressServes(t *testing.T) {
	const path = "v3/collections/acme/tools/versions/1.0.0/docs-blob/"
	first, second, up := local("a", 11, 0), local("b", 12, 1), remote("up", 21, 2)
	ctx := context.Background()
	hold := func(w *world, m testMember, ver string) {
		st := w.store.Store.(*ansibletest.Store)
		if err := st.PutCachedVersion(ctx, nil, rows.VersionRow{RepoID: m.id, Name: "acme.base", Version: ver}); err != nil {
			t.Fatal(err)
		}
		if err := st.PutArchiveTexts(ctx, nil, m.id, "acme.base", ver, rows.ArchiveTexts{Fragments: []rows.DocFragment{
			{Name: "conn", Attribute: "DOCUMENTATION", Doc: []byte(`{"options":[{"name":"of_` + m.key + `"}]}`)},
		}}); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		name string
		seed func(w *world)
		host func(h formats.Host) formats.Host
		want string // the option taken over, "" for none
	}{
		{name: "the member of the documentation goes first", seed: func(w *world) { hold(w, first, "1.0.0"); hold(w, second, "1.1.0") }, want: "of_a"},
		{name: "another member", seed: func(w *world) { hold(w, second, "1.1.0"); hold(w, up, "1.0.0") }, want: "of_b"},
		{name: "a remote member's cached archive", seed: func(w *world) { hold(w, up, "1.0.0") }, want: "of_up"},
		{name: "outside the range", seed: func(w *world) { hold(w, first, "2.0.0"); hold(w, second, "1.1.0") }, want: "of_b"},
		{name: "a claim", seed: func(w *world) { hold(w, second, "1.0.0"); w.res.kept = []string{"b acme.base"} }},
		{
			name: "a closed member", seed: func(w *world) { hold(w, second, "1.0.0"); hold(w, up, "1.0.0") }, want: "of_up",
			host: func(h formats.Host) formats.Host { return closedWiki{h, "b", "acme.base"} },
		},
		{
			name: "the virtual repository closed", seed: func(w *world) { hold(w, first, "1.0.0") },
			host: func(h formats.Host) formats.Host { return closedWiki{h, "virt", "acme.base"} },
		},
		{name: "a rule of the member", seed: func(w *world) {
			hold(w, up, "1.0.0")
			ruled, err := repository.WithRules(up.repo(), rc.OnlyAllowed, []rules.Rule{}, rules.Canon{})
			if err != nil {
				t.Fatal(err)
			}
			*w.h.Repo() = repository.Assemble(*w.h.Repo(), []repository.Repository{first.repo(), second.repo(), ruled}, nil, 60)
		}},
		{name: "a withheld number", seed: func(w *world) {
			hold(w, first, "1.0.0")
			st := w.store.Store.(*ansibletest.Store)
			if err := st.RemoveVersion(ctx, nil, first.id, "acme.base", "1.0.0", make([]byte, 32), true, rows.Audit{}); err != nil {
				t.Fatal(err)
			}
			hold(w, first, "1.0.0")
		}},
		{name: "nobody"},
	} {
		t.Run("R-ANS-063 "+tc.name, func(t *testing.T) {
			w := newWorld(t, first, second, up)
			st := &ansibletest.Store{}
			w.store.Store = st
			if err := st.PutVersion(ctx, nil, rows.VersionRow{
				RepoID: first.id, Name: "acme.tools", Version: "1.0.0", Dependencies: map[string]string{"acme.base": ">=1.0.0,<2.0.0"},
			}, rows.Audit{}, rows.PublishInfo{}); err != nil {
				t.Fatal(err)
			}
			if err := st.PutDocs(ctx, nil, first.id, "acme.tools", "1.0.0", rows.DocSet{Source: rows.DocSourceGenerated, Entries: []rows.DocEntry{{
				Type: "module", Name: "m", HasDocs: true, Doc: []byte(`{"doc":{"extends_documentation_fragment":["acme.base.conn"],"module":"m"}}`),
			}}}); err != nil {
				t.Fatal(err)
			}
			if tc.seed != nil {
				tc.seed(w)
			}
			rq, err := w.h.NewRequest(ctx, http.MethodGet, path, nil)
			if err != nil {
				t.Fatal(err)
			}
			if tc.host != nil {
				rq.Host = tc.host(rq.Host)
			}
			got := serveOn(t, w, rq)
			if got.err != nil {
				t.Fatal(got.err)
			}
			if tc.want == "" && (strings.Contains(got.body, "of_") || !strings.Contains(got.body, "acme.base.conn")) ||
				tc.want != "" && (!strings.Contains(got.body, tc.want) || strings.Contains(got.body, "acme.base.conn")) {
				t.Errorf("served %s, want %q", got.body, tc.want)
			}
		})
	}
}
