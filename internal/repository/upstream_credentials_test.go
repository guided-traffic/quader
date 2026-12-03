package repository

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/qname"
)

// TestR_REPO_077_AReplicaRecordsAValueOfADeclaredAccountOnce: the ledger of a replica records a value it reads from a declared account's
// file once: an unchanged re-read starts no statement, a new value does, a record that failed is tried again at the next read, and reads
// of a value whose record is still running start no second one. That the record writes one event across replicas is the integration
// area upstream's. Unit tier, no database, bytes of data.
func TestR_REPO_077_AReplicaRecordsAValueOfADeclaredAccountOnce(t *testing.T) {
	l := NewCredentialLedger(nil, nil, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	var mu sync.Mutex
	var calls []string
	var fail, block atomic.Bool
	release := make(chan struct{})
	l.record = func(_ context.Context, f AccountFile, v observability.Secret) (bool, error) {
		if block.Load() {
			<-release
		}
		mu.Lock()
		defer mu.Unlock()
		calls = append(calls, f.File+"="+v.Reveal())
		if fail.Load() {
			return false, errors.New("the database does not answer")
		}
		return true, nil
	}
	taken := func() []string {
		l.Wait()
		mu.Lock()
		defer mu.Unlock()
		out := calls
		calls = nil
		return out
	}
	pw := AccountFile{RepoID: 7, Repository: Repository{ID: "7", Name: qname.Repo{Project: "upstream", Key: "docker-hub"}}, File: AccountFilePassword}
	user := pw
	user.File = AccountFileUsername

	l.Seen(pw, "token-a")
	l.Seen(user, "robot")
	if got := taken(); len(got) != 2 {
		t.Fatalf("the first reads recorded %q", got)
	}
	l.Seen(pw, "token-a")
	l.Seen(user, "robot")
	if got := taken(); len(got) != 0 {
		t.Fatalf("unchanged re-reads recorded %q", got)
	}
	l.Seen(pw, "token-b")
	if got := taken(); len(got) != 1 || got[0] != "password=token-b" {
		t.Fatalf("a new value recorded %q", got)
	}

	fail.Store(true)
	l.Seen(pw, "token-c")
	if got := taken(); len(got) != 1 {
		t.Fatalf("the failing record ran %d times", len(got))
	}
	fail.Store(false)
	l.Seen(pw, "token-c")
	if got := taken(); len(got) != 1 || got[0] != "password=token-c" {
		t.Fatalf("the read after a failed record recorded %q", got)
	}

	block.Store(true)
	l.Seen(pw, "token-d")
	l.Seen(pw, "token-d")
	l.Seen(pw, "token-e")
	close(release)
	if got := taken(); len(got) != 1 {
		t.Fatalf("reads while a record was in flight recorded %d times", len(got))
	}
}
