package v1

import (
	"context"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	_ "github.com/guided-traffic/quader/internal/formats/ansible" // registers the format whose version path the read plans
	"github.com/guided-traffic/quader/internal/formats/ansible/rows"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/virtual"
)

// TestR_ANS_036_AVirtualRepositorysDocumentationComesFromTheMembersItsRouteTakes: the documentation read through a virtual repository
// takes the members of the engine's plan for the version's archive, so a member a claim keeps away from the name is not read although it
// holds the version (R-ANS-036); without the engine on the replica the read is unavailable, never answered from every member. Unit,
// microseconds.
func TestR_ANS_036_AVirtualRepositorysDocumentationComesFromTheMembersItsRouteTakes(t *testing.T) {
	ansible := func(id string, key string, class repository.Class) repository.Repository {
		return repository.Repository{ID: id, Name: qname.Repo{Project: "it", Key: key}, Class: class, Format: "ansible", Lifecycle: repository.Active}
	}
	local, remote := ansible("1", "ans-local", repository.Local), ansible("2", "ans-remote", repository.Remote)
	all := repository.Assemble(ansible("3", "ans-all", repository.Virtual), []repository.Repository{remote, local}, nil, 0)
	ps := PackageServices{Reader: fakeReader{map[string]repository.Repository{"ans-local": local, "ans-remote": remote, "ans-all": all}}}
	held := map[qname.Repo]string{local.Name: "local", remote.Name: "remote", all.Name: "virtual"}
	acc, err := edge.Begin(context.Background(), ceilingOnly{}, authz.Subject{Kind: "user", ID: "u1"})
	if err != nil {
		t.Fatal(err)
	}
	ctx := edge.WithAccess(context.Background(), acc)
	repo := "it/ans-all"

	// The claim of the local member keeps the remote member away from acme.tools: the plan holds the local member alone.
	ex := &fakeExplainer{plan: &virtual.Plan{Admitted: true, Members: []virtual.Member{{Repo: local}}}}
	s := New(Options{Resolution: ex})
	got, err := s.docsCandidates(ctx, ps, held, &repo, "acme.tools", "1.0.0")
	if err != nil || len(got) != 1 || got[0].Name != local.Name {
		t.Fatalf("candidates %v, %v", got, err)
	}
	if ex.d.Path != "collections/acme/tools/collection.json" || ex.d.Package != "acme.tools" || ex.d.Version != "1.0.0" || ex.d.Kind != "artifact" || ex.repo.Name != all.Name {
		t.Errorf("planned %+v on %s", ex.d, ex.repo.Name)
	}

	// Without a claim the plan holds both, local before remote whatever the member order.
	ex.plan = nil
	got, err = s.docsCandidates(ctx, ps, held, &repo, "acme.tools", "1.0.0")
	if err != nil || len(got) != 2 || got[0].Name != local.Name || got[1].Name != remote.Name {
		t.Fatalf("candidates %v, %v", got, err)
	}

	// A plan the virtual repository's patterns refuse holds no member.
	ex.plan = &virtual.Plan{Admitted: false}
	if got, err := s.docsCandidates(ctx, ps, held, &repo, "acme.tools", "1.0.0"); err != nil || len(got) != 0 {
		t.Errorf("a refused plan: %v, %v", got, err)
	}

	if _, err := New(Options{}).docsCandidates(ctx, ps, held, &repo, "acme.tools", "1.0.0"); errs.KindOf(err) != errs.Unavailable {
		t.Errorf("without the engine: %v", err)
	}
}

// docStates is the data port of a test that reads states alone, by repository id.
type docStates struct {
	AnsibleStore
	states map[int64]string
}

func (s docStates) DocState(_ context.Context, repoID int64, _, _ string) (rows.DocState, error) {
	return rows.DocState{State: s.states[repoID]}, nil
}

// TestR_ANS_036_TheDocumentationOfANamedRepositoryIsItsFirstHoldersAlone: a read that names a repository answers the documentation of the
// first candidate whose wiki the caller may read, none included, never a later member's; a read that names none answers the first
// repository that has documentation; without a readable wiki it is 404. Unit, microseconds.
func TestR_ANS_036_TheDocumentationOfANamedRepositoryIsItsFirstHoldersAlone(t *testing.T) {
	repo := func(id string) repository.Repository {
		return repository.Repository{ID: id, Name: qname.Repo{Project: "it", Key: "r" + id}, Format: "ansible"}
	}
	cands := []repository.Repository{repo("1"), repo("2")}
	for _, tc := range []struct {
		name   string
		named  bool
		first  string // the state of the first candidate; the second has documentation
		denied string // the keys of the repositories whose wiki is not readable
		want   string // the key of the repository answered, "" for 404
		state  string
	}{
		{name: "named, the first has none", named: true, first: rows.DocNone, want: "r1", state: rows.DocNone},
		{name: "named, the first is unavailable", named: true, first: rows.DocUnavailable, want: "r1", state: rows.DocUnavailable},
		{name: "named, the first is not readable", named: true, first: rows.DocAvailable, denied: "r1", want: "r2", state: rows.DocAvailable},
		{name: "named, none is readable", named: true, first: rows.DocAvailable, denied: "r1 r2"},
		{name: "not named, the first has none", first: rows.DocNone, want: "r2", state: rows.DocAvailable},
		{name: "not named, the first is not readable", first: rows.DocAvailable, denied: "r1", want: "r2", state: rows.DocAvailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st := docStates{states: map[int64]string{1: tc.first, 2: rows.DocAvailable}}
			got, state, err := docsHolder(context.Background(), st, cands, tc.named, "acme.tools", "1.0.0",
				func(r repository.Repository) bool { return !strings.Contains(tc.denied, r.Name.Key) })
			if tc.want == "" {
				if errs.KindOf(err) != errs.NotFound {
					t.Fatalf("answered %s, %v; want 404", got.Name, err)
				}
				return
			}
			if err != nil || got.Name.Key != tc.want || state.State != tc.state {
				t.Errorf("answered %s with %q, %v; want %s with %q", got.Name.Key, state.State, err, tc.want, tc.state)
			}
		})
	}
}
