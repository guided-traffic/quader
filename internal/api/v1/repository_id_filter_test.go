package v1

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/malware"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/signatures"
)

// filterRepos answers ByName with one repository or one error.
type filterRepos struct {
	repository.Reader
	repo repository.Repository
	err  error
}

func (f filterRepos) ByName(context.Context, qname.Repo) (repository.Repository, error) {
	return f.repo, f.err
}

func TestR_AUTHZ_016_TheRepositoryIDFilterOfAList(t *testing.T) {
	failure := errors.New("the snapshot could not be read")
	missing := errs.E(errs.NotFound, errs.CodeRepositoryNotFound, "no such repository")
	for name, c := range map[string]struct {
		repos  repository.Reader
		filter string
		id     int64
		// refused is the kind of the error, nil for none.
		refused *errs.Kind
	}{
		"no filter":                 {repos: filterRepos{err: failure}},
		"a repository gives its ID": {repos: filterRepos{repo: repository.Repository{ID: "42"}}, filter: "web/npm-local", id: 42},
		"a name no repository has matches nothing": {repos: filterRepos{err: missing}, filter: "web/none", id: -1},
		"a text that is no name is refused":        {repos: filterRepos{}, filter: "npm-local", refused: new(errs.Invalid)},
		"a failure of the reader passes on":        {repos: filterRepos{err: failure}, filter: "web/npm-local", refused: new(errs.Internal)},
		"an ID that is no number is not no filter": {repos: filterRepos{repo: repository.Repository{ID: "x"}}, filter: "web/npm-local", refused: new(errs.Internal)},
		"no snapshot": {filter: "web/npm-local", refused: new(errs.Unavailable)},
	} {
		t.Run(name, func(t *testing.T) {
			id, err := repositoryIDFilter(context.Background(), c.repos, c.filter)
			switch {
			case c.refused == nil && (err != nil || id != c.id):
				t.Fatalf("%d, %v, want %d", id, err, c.id)
			case c.refused != nil && (err == nil || errs.KindOf(err) != *c.refused):
				t.Fatalf("%d, %v, want an error of kind %v", id, err, *c.refused)
			}
		})
	}
}

// listedStore holds one find, one refused download and one release in upstream/npmjs, and none elsewhere; its lists narrow as the
// statements do: repository 0 is no filter, every other value is one, also an ID no repository has.
type listedStore struct {
	malware.Store
	asked []int64
}

// listedGate is listedStore's gate store.
type listedGate struct {
	SignatureGateStore
	listedStore *listedStore
}

func listedHere(ids []int64, id int64) bool {
	return slices.Contains(ids, 2) && (id == 0 || id == 2)
}

func (l *listedStore) Holders(context.Context, []malware.State) ([]malware.Holder, error) {
	return []malware.Holder{{RepoID: 1, ProjectKey: "web", RepoKey: "npm-local"}, {RepoID: 2, ProjectKey: "upstream", RepoKey: "npmjs"}}, nil
}

func (l *listedStore) Finds(_ context.Context, q malware.FindsQuery) ([]malware.Find, error) {
	l.asked = append(l.asked, q.RepoID)
	if !listedHere(q.Scope.IDs, q.RepoID) {
		return nil, nil
	}
	return []malware.Find{{Digest: blob.Digest{1}, Verdict: malware.Verdict{State: malware.StateInfected}, FoundAt: sigT0()}}, nil
}

func (l *listedStore) Items(context.Context, []blob.Digest, malware.RepoScope, malware.ItemFilter, int) (map[blob.Digest][]malware.Item, error) {
	return map[blob.Digest][]malware.Item{{1}: {{RepoID: 2, ProjectKey: "upstream", RepoKey: "npmjs", Format: "npm", Path: "ui/-/ui-1.0.0.tgz", Meets: true}}}, nil
}

func (l listedGate) holders() []signatures.Holder {
	return []signatures.Holder{{RepoID: 1, ProjectKey: "web", RepoKey: "npm-local"}, {RepoID: 2, ProjectKey: "upstream", RepoKey: "npmjs"}}
}

func (l listedGate) RefusalHolders(context.Context) ([]signatures.Holder, error) {
	return l.holders(), nil
}

func (l listedGate) Refusals(_ context.Context, q signatures.RefusalsQuery) ([]signatures.Refusal, error) {
	l.listedStore.asked = append(l.listedStore.asked, q.RepoID)
	if !listedHere(q.RepoIDs, q.RepoID) {
		return nil, nil
	}
	return []signatures.Refusal{{Holder: signatures.Holder{RepoID: 2, ProjectKey: "upstream", RepoKey: "npmjs", Format: "npm", Path: "ui/-/ui-1.0.0.tgz"}, Reason: "missing"}}, nil
}

func (l listedGate) ReleaseHolders(context.Context) ([]signatures.Holder, error) {
	return l.holders(), nil
}

func (l listedGate) ReleasePage(_ context.Context, q signatures.ReleasesQuery) ([]signatures.ListedRelease, error) {
	l.listedStore.asked = append(l.listedStore.asked, q.RepoID)
	if !listedHere(q.RepoIDs, q.RepoID) {
		return nil, nil
	}
	return []signatures.ListedRelease{{Holder: signatures.Holder{RepoID: 2, ProjectKey: "upstream", RepoKey: "npmjs", Format: "npm"}}}, nil
}

func (l listedGate) ReleaseItems(context.Context, []int64, [][32]byte) (map[int64]map[[32]byte][]string, error) {
	return nil, nil
}

// TestR_AUTHZ_016_AListsRepositoryFilterTellsNoHiddenRepository: a caller who reads web/npm-local alone asks each list for
// upstream/npmjs, which exists and holds an entry of every list, and for a name no repository has: the two answers are equal in status
// and body, and both ran the list's statement. A text that is no name stays refused.
func TestR_AUTHZ_016_AListsRepositoryFilterTellsNoHiddenRepository(t *testing.T) {
	env := newSigEnv(t)
	st := newFakeSigStore()
	st.fHolders = listedGate{}.holders()
	st.findings = []signatures.Finding{{
		SignatureID: 10, Kind: "invalid", Scheme: "openpgp", Role: "publisher", FoundAt: sigT0(),
		Holders: []signatures.Holder{{RepoID: 2, ProjectKey: "upstream", RepoKey: "npmjs", Format: "npm", Path: "ui/-/ui-1.0.0.tgz"}},
	}}
	l := &listedStore{}
	dec := sigDecider{shapes: map[qname.Repo]authz.ReadShape{{Project: "web", Key: "npm-local"}: authz.ReadAll}}
	s := env.setup(t, st, sigCallers()["member"], func(o *Options) {
		o.Signatures.Decider, o.Signatures.GateStore = dec, listedGate{listedStore: l}
		o.Malware = MalwareServices{Store: l, Decider: dec, Repos: sigRepos()}
	})
	for _, list := range []string{"/api/v1/malware/finds", "/api/v1/signatures/findings", "/api/v1/signatures/refusals", "/api/v1/signatures/releases"} {
		t.Run(list, func(t *testing.T) {
			l.asked, st.findingsQuery = nil, nil
			hidden, missing := s.get(list+"?repository=upstream/npmjs"), s.get(list+"?repository=web/none")
			if hidden.Code != http.StatusOK || missing.Code != hidden.Code || missing.Body.String() != hidden.Body.String() {
				t.Fatalf("a hidden repository answers %d %s, a missing one %d %s", hidden.Code, hidden.Body, missing.Code, missing.Body)
			}
			var page struct {
				Items      []any   `json:"items"`
				NextCursor *string `json:"nextCursor"`
			}
			sigBody(t, missing, &page)
			if len(page.Items) != 0 || page.NextCursor != nil {
				t.Fatalf("not the empty page: %s", missing.Body)
			}
			asked := l.asked
			for _, q := range st.findingsQuery {
				asked = append(asked, q.RepoID)
			}
			if !slices.Equal(asked, []int64{2, -1}) {
				t.Fatalf("the statements asked for the repositories %v, want 2 and -1", asked)
			}
			problem(t, s.get(list+"?repository=npm-local"), http.StatusUnprocessableEntity, errs.CodeValidation)
		})
	}
}

// TestR_SIG_038_ARepositoryFilterIsMetByAFileTheCallerSees: a signature whose files lie in two repositories is listed for the one whose
// file the caller reads and not for the one whose file it does not. Unit, no data.
func TestR_SIG_038_ARepositoryFilterIsMetByAFileTheCallerSees(t *testing.T) {
	const seen, unseen = "pub/a.tgz", "closed/a.tgz"
	st, repos := newFakeSigStore(), sigRepos()
	both := []signatures.Holder{examinedHolder(examinedRemote, unseen, "", ""), examinedHolder(examinedLocal, seen, "", "")}
	st.fHolders = both
	st.findings = []signatures.Finding{{SignatureID: 1, Kind: "invalid", Scheme: "openpgp", Role: "publisher", FoundAt: sigT0(), Holders: both}}
	dec := sigDecider{
		shapes:  map[qname.Repo]authz.ReadShape{{Project: "web", Key: "npm-local"}: authz.ReadAll, {Project: "upstream", Key: "npmjs"}: authz.ReadRows},
		allowed: map[string]bool{seen: true},
	}
	s := newSigEnv(t).setup(t, st, sigCallers()["member"], func(o *Options) { o.Signatures.Decider, o.Signatures.Repos = dec, repos })
	for query, want := range map[string]int{"": 1, "?repository=web/npm-local": 1, "?repository=upstream/npmjs": 0} {
		var page struct{ Items []map[string]any }
		w := s.get("/api/v1/signatures/findings" + query)
		if sigBody(t, w, &page); w.Code != http.StatusOK || len(page.Items) != want {
			t.Errorf("%q: %d with %d entries, want %d: %s", query, w.Code, len(page.Items), want, w.Body)
		}
	}
}
