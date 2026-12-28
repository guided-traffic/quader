package sysstate

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/errs"
)

// TestR_REPO_11280_TheFormOfTheContactAddress: one plain address is taken, everything that could change the header it goes into, or
// names more than an address, is refused at its pointer before anything is read or written. Unit tier, no data.
func TestR_REPO_11280_TheFormOfTheContactAddress(t *testing.T) {
	long := strings.Repeat("d", 60) + "."
	atMost := "ops@" + strings.Repeat(long, 4) + "example" // 4 + 244 + 7 bytes
	for _, good := range []string{
		"ops@example.com", "registry-contact+packagist@eu.example.com", "first.last@example.co.uk", "o'neil@example.com", "a@b.c",
		strings.Repeat("l", 64) + "@example.com", atMost[1:],
	} {
		if !ValidContactAddress(good) {
			t.Errorf("%q is refused", good)
		}
	}
	for name, bad := range map[string]string{
		"no address": "ops", "a display name": "Ops <ops@example.com>", "a quoted local part": `"ops"@example.com`,
		"a space": "a b@example.com", "a closing parenthesis": "ops@example.com)", "an opening one": "o(ps@example.com", "a comment": "ops(x)@example.com",
		"a backslash": `o\ps@example.com`, "a line break": "ops@example.com\r\nX-Other: 1", "a line feed inside": "o\nps@example.com",
		"NUL": "ops\x00@example.com", "a domain of one label": "ops@localhost", "an address literal": "ops@[192.0.2.1]",
		"two addresses": "a@example.com,b@example.com", "two signs": "a@b@example.com", "no local part": "@example.com", "no domain": "ops@",
		"a dot at an edge": ".ops@example.com", "two dots": "o..ps@example.com", "a domain that ends in a dot": "ops@example.com.",
		"a label that starts with a hyphen": "ops@-example.com", "letters beyond ASCII": "öps@example.com", "a domain beyond ASCII": "ops@exämple.com",
		"a long local part": strings.Repeat("l", 65) + "@example.com", "255 bytes": atMost, "the URI form": "mailto:ops@example.com",
	} {
		_, err := (&Store{}).SetUpstreamContact(t.Context(), Caller{}, bad)
		if e, ok := errs.As(err); !ok || e.Code != errs.CodeValidation || len(e.Fields) != 1 || e.Fields[0].Pointer != "/address" {
			t.Errorf("%s (%q): %v", name, bad, err)
		}
	}
}

// fakeContact is a StateReader whose contact address the test sets; every read is told on reads.
type fakeContact struct {
	mu      sync.Mutex
	address string
	err     error
	reads   chan struct{}
}

func (f *fakeContact) set(address string, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.address, f.err = address, err
}

func (f *fakeContact) Read(context.Context) (State, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	defer func() { f.reads <- struct{}{} }()
	return State{UpstreamContact: f.address}, f.err
}

// TestR_REPO_11280_AReplicaFollowsTheContactAddress: none before the first read that succeeds, the stored one at start and on the poll's
// note, and the last one known while a read fails. Unit tier, milliseconds, no data.
func TestR_REPO_11280_AReplicaFollowsTheContactAddress(t *testing.T) {
	reg, err := cache.NewRegistry(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	st := &fakeContact{err: errors.New("the database is away"), reads: make(chan struct{}, 16)}
	f := NewUpstreamContactFollower(UpstreamContactFollowerOptions{Store: st, Caches: reg})
	if err := f.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Stop(context.Background()) }()
	<-st.reads
	if a := f.Address(); a != "" {
		t.Errorf("before the first read: %q", a)
	}
	note := func(address string, err error, want string) {
		t.Helper()
		st.set(address, err)
		payload, _ := json.Marshal(map[string]string{"kind": ChangeKind})
		reg.ApplyChange(cluster.AreaCache, ChangeVersion, payload)
		select {
		case <-st.reads:
		case <-time.After(5 * time.Second):
			t.Fatal("the follower did not read the address on the note")
		}
		for end := time.Now().Add(5 * time.Second); f.Address() != want; time.Sleep(time.Millisecond) {
			if time.Now().After(end) {
				t.Fatalf("in force %q, want %q", f.Address(), want)
			}
		}
	}
	note("ops@example.com", nil, "ops@example.com")
	st.set("", errors.New("the database is away"))
	f.Load(t.Context())
	<-st.reads
	if a := f.Address(); a != "ops@example.com" {
		t.Errorf("a failed read put %q in force", a)
	}
	note("", nil, "")
}
