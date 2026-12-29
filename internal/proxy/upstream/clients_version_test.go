package upstream

import (
	"encoding/json"
	"errors"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/outbound"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_REPO_033_AClientIsBuiltOnlyForTheStoredVersion: a build reads the repository's stored version with its secrets, whatever the
// remote needs, and is refused for a repository held in another version or not stored: 503 unavailable with Retry-After, neither kept
// nor remembered, so the call that finds the version stored builds at once, with the secrets of that read (Q-REPO-8400). Unit tier, a
// fake store, a stub upstream on loopback, bytes of data, milliseconds.
func TestR_REPO_033_AClientIsBuiltOnlyForTheStoredVersion(t *testing.T) {
	srv, got := stubRegistry(t)
	token := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(token, []byte("declared-value\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	f := newFixture(t, fixtureOpts{
		servers:  []*httptest.Server{srv},
		accounts: repository.ConfiguredAccounts{"declared": {AuthMode: repository.AuthBearer, PasswordFile: token}},
	})

	const held = 4
	remotes := []struct {
		name string
		repo repository.Repository
		s    repository.RemoteSettings
		auth string
	}{
		{"a remote with a stored credential", repo(61, "with-secret", held), settings(srv.URL+"/", repository.AuthBearer), "Bearer stored-value"},
		{"a remote without a secret", repo(62, "without-secret", held), settings(srv.URL+"/", repository.AuthNone), ""},
		{"a remote with a declared account", upstreamRepo(63, "declared", held), settings(srv.URL+"/", repository.AuthNone), "Bearer declared-value"},
	}
	f.seal(61, "stored-value")
	for i, r := range remotes {
		id := int64(61 + i)
		t.Run(r.name, func(t *testing.T) {
			for _, stored := range []struct {
				name    string
				version int64
			}{{"a later version is stored", held + 1}, {"an earlier version is stored", held - 1}, {"the repository is not stored", 0}} {
				f.store.at(id, stored.version)
				// The second call reads again: nothing was kept under the key, and the refusal is not remembered.
				for range 2 {
					before := f.store.n.Load()
					cl, err := f.clients.For(t.Context(), r.repo, r.s)
					e, ok := errs.As(err)
					if cl != nil || !ok || e.Code != errs.CodeUnavailable || e.Status() != 503 || e.RetryAfter <= 0 || !errors.Is(err, ErrVersionNotStored) {
						t.Fatalf("%s: client %v, err %v; want 503 unavailable with a Retry-After", stored.name, cl, err)
					}
					if !strings.Contains(e.Detail, r.repo.Name.String()) {
						t.Fatalf("%s: the sentence does not name the repository: %q", stored.name, e.Detail)
					}
					if n := f.store.n.Load() - before; n != 1 {
						t.Fatalf("%s: the stored version was read %d times, want 1", stored.name, n)
					}
				}
			}
			f.store.at(id, held)
			cl, err := f.clients.For(t.Context(), r.repo, r.s)
			if err != nil {
				t.Fatalf("the held version is stored, and the client was not built: %v", err)
			}
			mustGet(t, cl, srv.URL+"/-/ping")
			if a := got.last(t).auth; a != r.auth {
				t.Fatalf("the request carried %q, want %q", a, r.auth)
			}
		})
	}

	t.Run("the test of a saved remote says that the repository was changed", func(t *testing.T) {
		f.store.at(64, held+1)
		res := f.clients.TestSaved(t.Context(), repo(64, "tested", held), settings(srv.URL+"/", repository.AuthNone), "", nil)
		if st := wantFailure(t, res, outbound.StageAddress, outbound.ReasonRequestFailed); st.Detail != "the repository was changed while the test started; start it again" {
			t.Fatalf("the stage says %q", st.Detail)
		}
	})
}

// TestR_REPO_033_ABuildAChangeOvertookIsNotKept: a change of the repository that is applied while a client is built, and that evicts the
// version built, leaves nothing under it: the build is answered as one for a version that is not stored, and the next call reads the
// stored version again. The second application of the change that produced the version, and a change of another repository, leave the
// client kept (Q-NUGET-94, Q-REPO-8400). Unit tier, a fake store that applies the change once its answer is read, no request.
func TestR_REPO_033_ABuildAChangeOvertookIsNotKept(t *testing.T) {
	srv, _ := stubRegistry(t)
	f := newFixture(t, fixtureOpts{servers: []*httptest.Server{srv}})
	s := settings(srv.URL+"/", repository.AuthNone)
	const held = 4
	change := func(payload string) func() {
		return func() { f.caches.ApplyChange("repo_config", 1, json.RawMessage(payload)) }
	}
	for i, tc := range []struct {
		name  string
		apply func()
		kept  bool
	}{
		{"the next version of the repository", change(`{"id":"91","key":"built","op":"updated","version":5}`), false},
		{"the version that is built, applied a second time", change(`{"id":"92","key":"built","op":"updated","version":4}`), true},
		{"another repository", change(`{"id":"1","key":"other","op":"updated","version":9}`), true},
		{"the start of a deletion", change(`{"id":"94","key":"built","op":"deleting","version":5}`), false},
		{"a deletion", change(`{"id":"95","key":"built","op":"deleted"}`), false},
		{"a payload without a version", change(`{"id":"96","key":"built","op":"updated"}`), false},
		{"a payload that does not read", change(`not json`), false},
		{"a flush of the change area", func() { f.caches.FlushArea("repo_config", "change_log_gap") }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			id := int64(91 + i)
			r := repo(id, "built", held)
			f.store.at(id, held)
			f.store.answered = tc.apply
			cl, err := f.clients.For(t.Context(), r, s)
			f.store.answered = nil
			switch e, _ := errs.As(err); {
			case tc.kept && err != nil:
				t.Fatalf("the build was refused: %v", err)
			case !tc.kept && (cl != nil || !errors.Is(err, ErrVersionNotStored) || e == nil || e.Code != errs.CodeUnavailable || e.RetryAfter <= 0):
				t.Fatalf("client %v, err %v; want 503 unavailable with a Retry-After", cl, err)
			case !tc.kept && f.latestOf(id) != nil:
				t.Fatal("the client of the refused build is recorded as the repository's newest")
			}
			before, reads := f.store.n.Load(), int64(1)
			if tc.kept {
				reads = 0
			}
			again, err := f.clients.For(t.Context(), r, s)
			if err != nil || (tc.kept && again != cl) {
				t.Fatalf("the next call: client %v, err %v; the held version is stored and nothing is remembered", again, err)
			}
			if n := f.store.n.Load() - before; n != reads {
				t.Fatalf("the next call read the stored version %d times, want %d", n, reads)
			}
		})
	}
}
