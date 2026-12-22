package app

import (
	"context"
	"fmt"
	"sync"

	debdata "github.com/guided-traffic/quader/internal/formatdata/deb"
	ollamadata "github.com/guided-traffic/quader/internal/formatdata/ollama"
	rpmdata "github.com/guided-traffic/quader/internal/formatdata/rpm"
	terraformdata "github.com/guided-traffic/quader/internal/formatdata/terraform"
	"github.com/guided-traffic/quader/internal/formats"
	debformat "github.com/guided-traffic/quader/internal/formats/deb"
	ollamaformat "github.com/guided-traffic/quader/internal/formats/ollama"
	rpmformat "github.com/guided-traffic/quader/internal/formats/rpm"
	terraformformat "github.com/guided-traffic/quader/internal/formats/terraform"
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

// bindProcessHooks makes the process's hooks follow the data ports and the custody of a replica or a restore: the creation hooks of the
// formats with signing keys, Terraform's and Ollama's, Debian's hooks of removed keys and changed claims, and RPM's of a change of the
// folder depth. A composition of ports for one task of its own (migrationDocuments) does not call it, so it never takes them over.
func bindProcessHooks(ports map[formats.ID]any, custody *repokeys.Custody) error {
	deb, okDeb := ports[debformat.ID].(*debdata.Store)
	tf, okTF := ports[terraformformat.ID].(*terraformdata.Store)
	oll, okOll := ports[ollamaformat.ID].(*ollamadata.Store)
	rpm, okRPM := ports[rpmformat.ID].(*rpmdata.Store)
	if !okDeb || !okTF || !okOll || !okRPM {
		return fmt.Errorf("formats: the hooks need the data ports of deb, terraform, ollama and rpm")
	}
	bindDebHooks(deb)
	bindTerraformCreateHook(tf)
	bindOllamaCreateHook(oll)
	rpmHook.store.Store(rpm)
	bindRPMClaimsHook()
	return bindRepoKeys(ports, custody)
}

// bindRepoKeys binds every format that declares signing keys to the custody (R-REPO-080): its kind and rotation, whether its remotes
// have keys (Q-HEX-4), its data port's hooks, and the creation hook that gives a new repository with keys its first key in the
// transaction that creates it, which then follows custody (repokeys.Follow). A declaring
// format whose port lacks KeysChanged stops the start-up. The restore composes the ports too, so the journal's replay finds the bindings.
func bindRepoKeys(ports map[formats.ID]any, custody *repokeys.Custody) error {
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
	repokeys.Follow(custody)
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
