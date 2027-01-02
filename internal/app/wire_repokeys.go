package app

import (
	"context"
	"fmt"
	"log/slog"
	"sync"

	"github.com/guided-traffic/quader/internal/audit"
	debdata "github.com/guided-traffic/quader/internal/formatdata/deb"
	ollamadata "github.com/guided-traffic/quader/internal/formatdata/ollama"
	rpmdata "github.com/guided-traffic/quader/internal/formatdata/rpm"
	rubygemsdata "github.com/guided-traffic/quader/internal/formatdata/rubygems"
	terraformdata "github.com/guided-traffic/quader/internal/formatdata/terraform"
	"github.com/guided-traffic/quader/internal/formats"
	debformat "github.com/guided-traffic/quader/internal/formats/deb"
	ollamaformat "github.com/guided-traffic/quader/internal/formats/ollama"
	rpmformat "github.com/guided-traffic/quader/internal/formats/rpm"
	rubygemsformat "github.com/guided-traffic/quader/internal/formats/rubygems"
	terraformformat "github.com/guided-traffic/quader/internal/formats/terraform"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/repokeys"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/wellknown"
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

// bindProcessHooks makes the process's hooks follow the data ports and the custody of a replica: the creation hooks of the formats with
// signing keys, Terraform's and Ollama's, Debian's hooks of removed keys and changed claims, RPM's of a change of the folder depth, and RubyGems'
// of a new repository and changed claims.
// A composition of ports for one task of its own (migrationDocuments, the restore's item store) does not call it, so it never takes them
// over; the commands of a restore bind what the journal's replay reaches with BindReplayHooks.
func bindProcessHooks(ports map[formats.ID]any, custody *repokeys.Custody) error {
	deb, okDeb := ports[debformat.ID].(*debdata.Store)
	tf, okTF := ports[terraformformat.ID].(*terraformdata.Store)
	oll, okOll := ports[ollamaformat.ID].(*ollamadata.Store)
	rpm, okRPM := ports[rpmformat.ID].(*rpmdata.Store)
	gems, okGems := ports[rubygemsformat.ID].(*rubygemsdata.Store)
	if !okDeb || !okTF || !okOll || !okRPM || !okGems {
		return fmt.Errorf("formats: the hooks need the data ports of deb, terraform, ollama, rpm and rubygems")
	}
	bindDebHooks(deb)
	bindTerraformCreateHook(tf)
	bindOllamaCreateHook(oll)
	rpmHook.store.Store(rpm)
	bindRPMClaimsHook()
	bindRubyGemsHooks(gems)
	return bindRepoKeys(ports, custody)
}

// BindReplayHooks makes the process's hooks that the journal's replay reaches follow data ports over db (Q-ARCH-1511): every format's
// binding of its signing keys, which the replay of a key's promotion or retirement reads (repokeys.Declared), and Debian's and Hex's hooks
// of removed upstream keys, which the replay of a narrowing runs. The replay creates no repository and signs nothing, so the custody, its
// key ring and the creation hooks stay unbound. It is for `quader backup restore` and `quader admin post-restore`, whose process runs
// no replica and ends with the session; a process that runs a replica keeps the replica's hooks, which the replay reaches as well.
// The ports' job queue writes declared kinds in the entry's transaction (jobs.DeclaredQueue, Q-ARCH-1512): the index build a key change
// or a removed upstream key queues waits for the first replica's worker.
func BindReplayHooks(db meta.Runner, rec audit.Recorder, log *slog.Logger) error {
	ports, _, err := formatPorts(db, rec, nil, jobs.DeclaredQueue{}, nil, formatConfigs{Actor: restoreActor}, signaturePorts{}, log, nil)
	if err != nil {
		return err
	}
	deb, ok := ports[debformat.ID].(*debdata.Store)
	if !ok {
		return fmt.Errorf("formats: the replay's hooks need the data port of deb")
	}
	bindDebHooks(deb)
	if err := bindHexReplayHook(ports, log); err != nil {
		return err
	}
	_, err = bindKeyFormats(ports)
	return err
}

// bindRepoKeys binds every format that declares signing keys to the custody (R-REPO-080): its declaration and hooks (bindKeyFormats),
// the creation hook that gives a new repository with keys its first key in the transaction that creates it, which then follows custody
// (repokeys.Follow), and the wait for the place that key is made in, before the transaction (repokeys.ReservePlace).
func bindRepoKeys(ports map[formats.ID]any, custody *repokeys.Custody) error {
	ids, err := bindKeyFormats(ports)
	if err != nil {
		return err
	}
	for _, id := range ids {
		registerRepoKeyHook(id)
	}
	repokeys.Follow(custody)
	return nil
}

// bindKeyFormats binds every format that declares signing keys (repokeys.Bind): its kind and rotation, whether its remotes have keys
// (Q-HEX-4), and its data port's hooks. A declaring format whose port lacks KeysChanged stops the start-up. It returns the formats
// bound.
func bindKeyFormats(ports map[formats.ID]any) ([]formats.ID, error) {
	var ids []formats.ID
	for _, d := range formats.Descriptors() {
		sk := d.SigningKeys
		if sk == nil {
			continue
		}
		kind, ok := repokeys.KindOf(string(sk.Kind))
		if !ok {
			return nil, fmt.Errorf("formats: %q declares the signing-key kind %q, which no custody kind implements", d.ID, sk.Kind)
		}
		port, ok := ports[d.ID].(keyedPort)
		if !ok {
			return nil, fmt.Errorf("formats: %q declares signing keys, and its data port has no KeysChanged", d.ID)
		}
		f := repokeys.Format{Kind: kind, Rotation: repokeys.Rotation(sk.Rotation), Remotes: sk.Remotes, Changed: port.KeysChanged}
		if c, ok := ports[d.ID].(keyedCreatePort); ok {
			f.Created = c.RepositoryCreated
		}
		if err := repokeys.Bind(string(d.ID), f); err != nil {
			return nil, err
		}
		ids = append(ids, d.ID)
	}
	return ids, nil
}

// presetKeyHook gives a repository of the project upstream its first key in the transaction that switches it on, when it has none
// (Q-REPO-249560): `quader migrate` creates the presets switched off, without the key ring. Every other repository has its key from the
// creation hook. It follows the custody composed last, as that hook does.
type presetKeyHook struct{}

var _ repository.Hooks = presetKeyHook{}

// OnUpdated implements [repository.Hooks].
func (presetKeyHook) OnUpdated(ctx context.Context, tx meta.Tx, _ repository.Caller, before, after repository.Repository) error {
	if !before.Disabled || after.Disabled || !wellknown.IsProject(after.Name.Project) {
		return nil
	}
	c := repokeys.Last()
	if c == nil {
		return fmt.Errorf("formats: the signing-key custody is not composed")
	}
	return c.OnSwitchedOn(ctx, tx, after.NumericID())
}

// OnDelete implements [repository.Hooks]: a repository's keys go with it by their foreign key.
func (presetKeyHook) OnDelete(context.Context, meta.Tx, repository.Caller, repository.Repository) error {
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
	repository.RegisterCreatePlace(string(id), func(ctx context.Context, class string) (context.Context, func(), error) {
		return repokeys.ReservePlace(ctx, string(id), class)
	})
}
