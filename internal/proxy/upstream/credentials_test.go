package upstream

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/repository"
)

// sink is a CredentialSink that keeps what it was handed.
type sink struct {
	mu   sync.Mutex
	seen []string // "<repo id> <file> <secret name> <value>"
}

func (s *sink) Seen(f repository.AccountFile, v observability.Secret) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seen = append(s.seen, f.Repository.Name.String()+" "+f.File+" "+f.SecretName+" "+v.Reveal())
}

func (s *sink) take() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.seen
	s.seen = nil
	return out
}

// TestR_REPO_077_EveryReadOfADeclaredAccountsFileReachesTheLedger: the build of a declared account's client hands the value of each file
// to the audit trail's ledger, and so does every re-read after the refresh interval, a rotated value included; a read that fails hands
// nothing, and a stored account of another repository never reaches it. That a value reaches the trail once is the ledger's (the
// integration area upstream). Unit tier, a fake clock, a stub upstream on loopback, bytes of data.
func TestR_REPO_077_EveryReadOfADeclaredAccountsFileReachesTheLedger(t *testing.T) {
	srv, _ := stubRegistry(t)
	dir := t.TempDir()
	write := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var clock atomic.Int64
	clock.Store(time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC).UnixNano())
	f := newFixture(t, fixtureOpts{
		servers: []*httptest.Server{srv}, now: func() time.Time { return time.Unix(0, clock.Load()) },
		accounts: repository.ConfiguredAccounts{"docker-hub": {
			AuthMode: repository.AuthBasic, UsernameFile: filepath.Join(dir, "username"), PasswordFile: filepath.Join(dir, "password"),
			SecretName: "quader-upstream-docker-hub",
		}},
	})
	got := &sink{}
	f.clients.o.Credentials = got
	s := settings(srv.URL+"/", repository.AuthNone)
	write("username", "dummy-user-28\n")
	write("password", "dummy-token-28a\n")

	cl, err := f.clients.For(t.Context(), upstreamRepo(41, "docker-hub", 1), s)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"upstream/docker-hub username quader-upstream-docker-hub dummy-user-28",
		"upstream/docker-hub password quader-upstream-docker-hub dummy-token-28a",
	}
	if g := got.take(); !slices.Equal(g, want) {
		t.Fatalf("the build handed %q, want %q", g, want)
	}

	mustGet(t, cl, srv.URL+"/-/ping")
	if g := got.take(); len(g) != 0 {
		t.Fatalf("a use before the refresh interval read again: %q", g)
	}

	write("password", "dummy-token-28b\n")
	clock.Add(int64(RefreshInterval + time.Second))
	mustGet(t, cl, srv.URL+"/-/ping")
	want = []string{
		"upstream/docker-hub username quader-upstream-docker-hub dummy-user-28",
		"upstream/docker-hub password quader-upstream-docker-hub dummy-token-28b",
	}
	if g := got.take(); !slices.Equal(g, want) {
		t.Fatalf("the re-read handed %q, want %q", g, want)
	}

	write("password", "")
	clock.Add(int64(RefreshInterval + time.Second))
	_ = cl.cred.check("upstream/docker-hub")
	for _, g := range got.take() {
		if g != "upstream/docker-hub username quader-upstream-docker-hub dummy-user-28" {
			t.Fatalf("a failed read handed %q", g)
		}
	}

	other, err := f.clients.For(t.Context(), repo(42, "docker-hub", 1), s)
	if err != nil || other == nil {
		t.Fatal(err)
	}
	if g := got.take(); len(g) != 0 {
		t.Fatalf("a repository of another project handed %q", g)
	}
}
