package upstream

import (
	"context"
	"fmt"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/repository"
)

// joiningContext says that a call waits: a caller asks for the end of its context once it has found the build it waits for.
type joiningContext struct {
	context.Context
	once    sync.Once
	waiting chan struct{}
}

func (c *joiningContext) Done() <-chan struct{} {
	c.once.Do(func() { close(c.waiting) })
	return c.Context.Done()
}

// TestR_ARCH_028_APanicInABuildEndsItForEverybody: a panic while the client of a remote is built is the internal error of the caller that
// built it and of the one that waited for it, and nothing of it stays: the next call builds. Unit tier, a fake store, no request.
func TestR_ARCH_028_APanicInABuildEndsItForEverybody(t *testing.T) {
	srv, _ := stubRegistry(t)
	f := newFixture(t, fixtureOpts{servers: []*httptest.Server{srv}})
	r, s := repo(71, "built", 1), settings(srv.URL+"/", repository.AuthNone)
	building, release := make(chan struct{}), make(chan struct{})
	f.store.answered = func() {
		close(building)
		<-release
		panic("a fault of the build")
	}
	ask := func(ctx context.Context) <-chan error {
		out := make(chan error, 1)
		go func() {
			defer func() {
				if p := recover(); p != nil {
					out <- fmt.Errorf("the call panicked: %v", p)
				}
			}()
			_, err := f.clients.For(ctx, r, s)
			out <- err
		}()
		return out
	}
	ends := func(who string, c <-chan error) error {
		t.Helper()
		select {
		case err := <-c:
			return err
		case <-time.After(3 * time.Second):
			return fmt.Errorf("%s got no answer", who)
		}
	}
	first := ask(t.Context())
	<-building
	joining := &joiningContext{Context: t.Context(), waiting: make(chan struct{})}
	waiter := ask(joining)
	<-joining.waiting
	close(release)
	for who, c := range map[string]<-chan error{"the caller that built": first, "the caller that waited": waiter} {
		if e, ok := errs.As(ends(who, c)); !ok || e.Kind != errs.Internal || e.Code != errs.CodeInternal {
			t.Errorf("%s: %v, want the internal error", who, e)
		}
	}
	f.store.answered = nil
	if err := ends("the next caller", ask(t.Context())); err != nil {
		t.Errorf("the next call: %v, want a client", err)
	}
}
