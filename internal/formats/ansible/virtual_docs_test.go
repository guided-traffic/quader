package ansible

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/ansible/ansibletest"
	"github.com/guided-traffic/quader/internal/formats/ansible/rows"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
	"github.com/guided-traffic/quader/internal/repository"
)

// deniedWiki is a Host whose caller may not read the wiki of one member.
type deniedWiki struct {
	formats.Host
	member string
}

func (h deniedWiki) WikiReadable(_ context.Context, rq *formats.Request, _ formats.Target) bool {
	return rq.Repo.Name.Key != h.member
}

// TestR_ANS_041_TheDocumentationComesFromTheMemberTheVersionComesFrom: the walk of docs-blob/ through a virtual repository ends at the first
// member that holds the version. A member that holds it without documentation is not passed for a later member that holds other bytes under
// the number; a member that does not hold it, one whose wiki the caller may not read (R-ANS-037), a remote one whose rules refuse it and
// one that has nothing stored for a caller who may not fill it are passed. Unit tier, documents of about 100 bytes, milliseconds.
func TestR_ANS_041_TheDocumentationComesFromTheMemberTheVersionComesFrom(t *testing.T) {
	const name, ver, path = "acme.tools", "1.0.0", "v3/collections/acme/tools/versions/1.0.0/docs-blob/"
	docs, version := DocsDocumentPath("acme", "tools", ver), VersionDocumentPath("acme", "tools", ver)
	readme := func(text string) rows.DocSet {
		return rows.DocSet{Source: rows.DocSourceGenerated, Readme: &rows.DocFile{Name: "README.md", Format: rows.DocFormatMarkdown, Body: text}}
	}
	upstream := []byte(`{"docs_blob":{"collection_readme":{"name":"README.md","html":"of the remote"},"documentation_files":[],"contents":[]}}`)
	offline := func(m testMember) testMember { m.mayFill = false; return m }
	first, second, up, up2 := local("a", 11, 0), local("b", 12, 1), remote("up", 21, 2), remote("up2", 22, 3)
	hold := func(w *world, m testMember) {
		w.store.versions[m.id] = []rows.VersionRow{{RepoID: m.id, Name: name, Version: ver}}
	}
	document := func(w *world, m testMember, text string) {
		hold(w, m)
		if err := w.store.PutDocs(context.Background(), nil, m.id, name, ver, readme(text)); err != nil {
			w.t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		name    string
		members []testMember
		seed    func(w *world)
		denied  string // the member whose wiki the caller may not read
		want    string // the text served, "" for 404
		asked   []string
	}{
		{
			name: "R-ANS-041 a local member with the version and no documentation ends the walk", members: []testMember{first, second},
			seed: func(w *world) { hold(w, first); document(w, second, "of b") },
		},
		{
			name: "R-ANS-041 a local member without the version is passed", members: []testMember{first, second},
			seed: func(w *world) { document(w, second, "of b") }, want: "of b",
		},
		{
			name: "R-ANS-037 a member whose wiki is not readable is passed", members: []testMember{first, second}, denied: "a",
			seed: func(w *world) { document(w, first, "of a"); document(w, second, "of b") }, want: "of b",
		},
		{
			name: "R-ANS-041 a remote member with the version and no documentation ends the walk", members: []testMember{up, up2},
			seed: func(w *world) {
				w.rem.docs[rkey("up", version, documentVariant)] = []byte(`{}`)
				w.rem.docs[rkey("up2", docs, documentVariant)] = upstream
			},
			asked: []string{rkey("up", docs, documentVariant), rkey("up", version, documentVariant)},
		},
		{
			name: "R-ANS-041 a remote member without the version is passed", members: []testMember{up, up2},
			seed:  func(w *world) { w.rem.docs[rkey("up2", docs, documentVariant)] = upstream },
			want:  "of the remote",
			asked: []string{rkey("up", docs, documentVariant), rkey("up", version, documentVariant), rkey("up2", docs, documentVariant)},
		},
		{
			name: "R-ANS-041 the last member is not asked for the version", members: []testMember{up},
			seed: func(*world) {}, asked: []string{rkey("up", docs, documentVariant)},
		},
		{
			name: "R-ANS-041 a member the caller may not fill is asked for nothing it has not stored", members: []testMember{offline(up), up2},
			seed: func(w *world) { w.rem.docs[rkey("up2", docs, documentVariant)] = upstream }, want: "of the remote",
			asked: []string{rkey("up2", docs, documentVariant)},
		},
		{
			name: "R-ANS-041 a member the caller may not fill ends the walk with its stored version document", members: []testMember{offline(up), up2},
			seed: func(w *world) {
				w.rem.docs[rkey("up", version, documentVariant)] = []byte(`{}`)
				w.rem.docs[rkey("up2", docs, documentVariant)] = upstream
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld(t, tc.members...)
			w.store.Store = &ansibletest.Store{}
			tc.seed(w)
			rq, err := w.h.NewRequest(context.Background(), http.MethodGet, path, nil)
			if err != nil {
				t.Fatal(err)
			}
			rq.Host = deniedWiki{Host: rq.Host, member: tc.denied}
			got := serveOn(t, w, rq)
			if tc.want == "" && errs.KindOf(got.err) != errs.NotFound || tc.want != "" && (got.err != nil || !strings.Contains(got.body, tc.want)) {
				t.Errorf("served %q, %v; want %q", got.body, got.err, tc.want)
			}
			if !slices.Equal(w.rem.asks, tc.asked) {
				t.Errorf("the engine was asked for %v, want %v", w.rem.asks, tc.asked)
			}
		})
	}
	t.Run("R-ANS-041 a remote member whose rules refuse the version is passed", func(t *testing.T) {
		w := newWorld(t, up, up2)
		w.store.Store = &ansibletest.Store{}
		w.rem.docs[rkey("up", docs, documentVariant)] = []byte(strings.ReplaceAll(string(upstream), "the remote", "the refused"))
		w.rem.docs[rkey("up2", docs, documentVariant)] = upstream
		ruled, err := repository.WithRules(up.repo(), rc.OnlyAllowed, []rules.Rule{}, rules.Canon{})
		if err != nil {
			t.Fatal(err)
		}
		*w.h.Repo() = repository.Assemble(*w.h.Repo(), []repository.Repository{ruled, up2.repo()}, nil, 60)
		if r := w.get(path); !strings.Contains(r.Body.String(), "of the remote") {
			t.Errorf("served %s", r.Body)
		}
	})
}

type served struct {
	body string
	err  error
}

// serveOn runs the handler of the route on the request as it is, with the Host the test gave it.
func serveOn(t *testing.T, w *world, rq *formats.Request) served {
	t.Helper()
	rq.Params = formats.Params{paramNamespace: "acme", paramName: "tools", paramVersion: "1.0.0"}
	rec := httptest.NewRecorder()
	err := w.f.virtualDocs(context.Background(), rq, rec)
	return served{body: rec.Body.String(), err: err}
}
