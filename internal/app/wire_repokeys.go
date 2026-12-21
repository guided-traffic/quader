package app

import (
	"context"
	"fmt"
	"sync"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/repokeys"
	"github.com/guided-traffic/quader/internal/repository"
)

// keyedPort is what the data port of a format that declares signing keys (formats.Descriptor.SigningKeys) implements: its part of a
// change of a repository's keys (repokeys.Format.Changed).
type keyedPort interface {
	KeysChanged(ctx context.Context, tx meta.Tx, repoID int64) error
}

// keyedCreatePort is the optional part: the format's own step after a new repository's first key (repokeys.Format.Created).
type keyedCreatePort interface {
	RepositoryCreated(ctx context.Context, tx meta.Tx, repoID int64, class string) error
}

// repoKeyHooks holds the formats whose creation hook is registered. The registry of hooks is process-wide and refuses a second
// registration, while a process may compose several replicas (the integration tests do): each format's hook is registered once and
// calls the custody composed last (repokeys.Last), which writes to the same database wherever the replicas share one.
var repoKeyHooks struct {
	mu   sync.Mutex
	done map[formats.ID]bool
}

// bindRepoKeys binds every format that declares signing keys to the custody (R-REPO-080): its kind and rotation, whether its remotes
// have keys (Q-HEX-4), its data port's hooks, and the creation hook that gives a new repository with keys its first key in the
// transaction that creates it. A declaring
// format whose port lacks KeysChanged stops the start-up. The restore composes the ports too, so the journal's replay finds the bindings.
func bindRepoKeys(ports map[formats.ID]any) error {
	for _, d := range formats.Descriptors() {
		sk := d.SigningKeys
		if sk == nil {
			continue
		}
		kind, ok := repokeys.KindOf(string(sk.Kind))
		if !ok {
			return fmt.Errorf("formats: %q declares the signing-key kind %q, which no custody kind implements", d.ID, sk.Kind)
		}
		port, ok := ports[d.ID].(keyedPort)
		if !ok {
			return fmt.Errorf("formats: %q declares signing keys, and its data port has no KeysChanged", d.ID)
		}
		f := repokeys.Format{Kind: kind, Rotation: repokeys.Rotation(sk.Rotation), Remotes: sk.Remotes, Changed: port.KeysChanged}
		if c, ok := ports[d.ID].(keyedCreatePort); ok {
			f.Created = c.RepositoryCreated
		}
		if err := repokeys.Bind(string(d.ID), f); err != nil {
			return err
		}
		registerRepoKeyHook(d.ID)
	}
	return nil
}

func registerRepoKeyHook(id formats.ID) {
	repoKeyHooks.mu.Lock()
	defer repoKeyHooks.mu.Unlock()
	if repoKeyHooks.done[id] {
		return
	}
	if repoKeyHooks.done == nil {
		repoKeyHooks.done = map[formats.ID]bool{}
	}
	repoKeyHooks.done[id] = true
	repository.RegisterCreateHook(string(id), func(ctx context.Context, tx meta.Tx, repo repository.CreatedRepo, class string) error {
		c := repokeys.Last()
		if c == nil {
			return fmt.Errorf("formats: the signing-key custody is not composed")
		}
		return c.OnCreated(ctx, tx, repo.ID, repo.Name.String(), class)
	})
}
