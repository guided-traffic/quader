package app

import (
	"context"
	"sync"

	"github.com/guided-traffic/quader/internal/auth"
	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/filelinks"
)

// The links to one stored file (storage.md R-STOR-112, R-STOR-113): the service lives in the identity area, because the authentication
// stage resolves a link from the path of its route; the management API creates, lists, shows and revokes them (R-API-088), /files/
// counts their downloads, and the item store revokes a removed file's links in the removing transaction (internal/items).

// newFileLinks builds the links' service on the database, the audit recorder, the key ring that seals their secrets (R-ARCH-021) and the
// tokens' marker of recently validated credentials (R-AUTH-038).
// A replica without a ring (an area built alone in a test) resolves links and creates none.
func newFileLinks(in infra, recent token.RecentTokens) *filelinks.Service {
	o := filelinks.Options{Store: filelinks.NewPG(in.db, in.rec), Recent: recent}
	if in.ring != nil {
		o.Ring = in.ring
	}
	return filelinks.New(o)
}

// linkResolver is the links' service as the authentication stage asks it (auth.LinkResolver).
type linkResolver struct{ links *filelinks.Service }

// ResolveLink implements auth.LinkResolver.
func (l linkResolver) ResolveLink(ctx context.Context, hash [32]byte, req token.Request) (auth.Link, error) {
	f, err := l.links.ResolveLink(ctx, hash, req)
	if err != nil {
		return auth.Link{}, err
	}
	return auth.Link{ID: f.ID, Hint: f.Hint, Repo: f.Repo, ItemID: f.ItemID, Path: f.Path, CreatedBy: f.CreatedBy}, nil
}

// linkUsesComponent owns the flush loop of the links' download counts (R-STOR-113), as lastUsedComponent owns the tokens' last uses:
// the loop lives until Stop, and Flush writes what is left after the last request (R-ARCH-024 step 6).
type linkUsesComponent struct {
	links *filelinks.Service

	mu     sync.Mutex
	cancel context.CancelFunc
	done   chan struct{}
}

var (
	_ Component = (*linkUsesComponent)(nil)
	_ Flusher   = (*linkUsesComponent)(nil)
)

func (c *linkUsesComponent) Name() string { return "file-link-uses" }

func (c *linkUsesComponent) Start(context.Context) error {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	c.mu.Lock()
	c.cancel, c.done = cancel, done
	c.mu.Unlock()
	go func() {
		defer close(done)
		c.links.RunUses(ctx)
	}()
	return nil
}

func (c *linkUsesComponent) Stop(ctx context.Context) error {
	c.mu.Lock()
	cancel, done := c.cancel, c.done
	c.mu.Unlock()
	if cancel == nil {
		return nil
	}
	cancel()
	select {
	case <-done:
	case <-ctx.Done():
		return ctx.Err()
	}
	return nil
}

// Flush ends the loop and writes what is left.
func (c *linkUsesComponent) Flush(ctx context.Context) error {
	if err := c.Stop(ctx); err != nil {
		return err
	}
	return c.links.FlushUses(ctx)
}

// Sync is Flush for a running replica (App.Flush).
func (c *linkUsesComponent) Sync(ctx context.Context) error { return c.links.FlushUses(ctx) }
