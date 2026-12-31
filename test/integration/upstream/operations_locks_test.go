//go:build integration

package upstream

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/wellknown"
	"github.com/guided-traffic/quader/test/integration/stack"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// operationsMeetTheMigrator is the operations' case of the order lock, read, decide (R-REPO-068, R-REPO-069, R-REPO-077): while a
// transaction of quader migrate is open on a registry, a single operation on it waits for the settings' lock and then decides by what
// that transaction stored. One that waits too long names the registry it waited for, also where it would have been refused.
func operationsMeetTheMigrator(t *testing.T, f *fixture) {
	r, migrator := f.cl.Replicas[0], f.migrator()
	during := func(key string, write func(ctx context.Context, tx meta.Tx) error, op func() stack.Response) stack.Response {
		t.Helper()
		return f.beside(key, func(ctx context.Context, tx meta.Tx, open func() error) error {
			if err := write(ctx, tx); err != nil {
				return err
			}
			return open()
		}, op)
	}

	on := during("gitlab", func(ctx context.Context, tx meta.Tx) error {
		st := migrator.UpstreamStore(tx)
		if err := st.Lock(ctx, []string{"gitlab"}); err != nil {
			return err
		}
		if err := st.Retire(ctx, "gitlab"); err != nil {
			return err
		}
		bounded := meta.WithStatementTimeout(ctx, 100*time.Millisecond)
		_, err := r.Repos.SetUpstreamState(bounded, repository.Caller{Actor: repository.CatalogActor()}, "gitlab", true)
		if e, ok := errs.As(err); !ok || e.Code != errs.CodeRepositoryBusy || !strings.HasPrefix(e.Detail, "The repository upstream/gitlab is being written to") {
			t.Errorf("a switch-on that waits too long: %v, want repository_busy naming upstream/gitlab", err)
		}
		return nil
	}, func() stack.Response {
		return f.do(f.admin, "PUT", items+"/gitlab/state", map[string]any{"state": "on"})
	})
	if on.Status != 409 || on.Code() != "upstream_retired" || f.config("gitlab", "{disabled}") != "true" {
		t.Errorf("a registry retired meanwhile is switched on: %d %q, disabled %s", on.Status, on.Code(), f.config("gitlab", "{disabled}"))
	}

	url := f.config("ghcr", "{remote,url}")
	moved := during("ghcr", func(ctx context.Context, tx meta.Tx) error {
		_, err := migrator.ApplyUpstreamAccounts(ctx, tx, repository.Caller{Actor: authz.ConfigurationActor()},
			repository.ConfiguredAccounts{"ghcr": {AuthMode: repository.AuthBasic, UsernameFile: "/u", PasswordFile: "/p"}})
		return err
	}, func() stack.Response {
		return f.do(f.admin, "PUT", items+"/ghcr/address", map[string]any{"url": "https://mirror.example.com/"}, "If-Match", "*")
	})
	if moved.Status != 409 || moved.Code() != "managed_by_config" || f.config("ghcr", "{remote,url}") != url {
		t.Errorf("a declared account gets another address: %d %q, %s", moved.Status, moved.Code(), f.config("ghcr", "{remote,url}"))
	}
}

// bulkOperationsChooseUnderTheLocks: while a bulk operation waits for the settings' lock of one registry, another one that it chose is
// switched on and made private, or is retired; the bulk operation then leaves that one as it is (R-REPO-068, R-REPO-073).
func bulkOperationsChooseUnderTheLocks(t *testing.T, f *fixture) {
	migrator, caller := f.migrator(), repository.Caller{Actor: repository.CatalogActor()}
	first, later := "debian", "ubuntu" // in the order the locks are taken
	if f.id(first) > f.id(later) {
		first, later = later, first
	}
	level := func(key string) string {
		return f.e.Text("SELECT visibility_artifacts || '/' || visibility_wiki FROM repositories WHERE id = $1", f.id(key))
	}
	changed := func(r stack.Response) map[string]bool {
		t.Helper()
		wantStatus(t, r, 200, "")
		keys := map[string]bool{}
		for _, it := range r.JSON(t)["items"].([]any) {
			keys[it.(map[string]any)["key"].(string)] = true
		}
		return keys
	}
	for _, key := range []string{first, later} {
		wantStatus(t, f.do(f.admin, "PUT", items+"/"+key+"/state", map[string]any{"state": "off"}), 200, "")
	}

	on := changed(f.beside(first, func(ctx context.Context, tx meta.Tx, open func() error) error {
		if err := migrator.UpstreamStore(tx).Lock(ctx, []string{first}); err != nil {
			return err
		}
		if err := open(); err != nil {
			return err
		}
		if _, err := migrator.SetUpstreamState(ctx, caller, later, true); err != nil {
			return err
		}
		_, err := migrator.SetUpstreamVisibility(ctx, caller, later, repository.LevelPrivate)
		return err
	}, func() stack.Response { return f.do(f.admin, "POST", items+"/switch-on-all", nil) }))
	if !on[first] || on[later] || level(later) != "private/private" {
		t.Errorf("Switch all on changed %v; %s, switched on and made private meanwhile, is %s", on, later, level(later))
	}

	wantStatus(t, f.do(f.admin, "PUT", items+"/"+later+"/visibility", map[string]any{"level": "private"}), 200, "")
	all := changed(f.beside(first, func(ctx context.Context, tx meta.Tx, open func() error) error {
		st := migrator.UpstreamStore(tx)
		if err := st.Lock(ctx, []string{first}); err != nil {
			return err
		}
		if err := open(); err != nil {
			return err
		}
		if err := st.Lock(ctx, []string{later}); err != nil {
			return err
		}
		return st.Retire(ctx, later)
	}, func() stack.Response {
		return f.do(f.admin, "POST", items+"/set-visibility", map[string]any{"level": "internal"})
	}))
	if all[later] || level(later) != "private/private" {
		t.Errorf("the level of all changed %v; %s, retired meanwhile, is %s", all, later, level(later))
	}
}

// migrator is a service on the first replica's database that can retire a registry, as quader migrate does.
func (f *fixture) migrator() *repository.Service {
	f.t.Helper()
	r := f.cl.Replicas[0]
	s, err := repository.NewService(repository.Options{
		Runner: r.DB, Catalog: catalog.Default(), Recorder: r.Audit, Notifier: r.Changes, Jobs: purges{},
	})
	if err != nil {
		f.t.Fatal(err)
	}
	return s
}

// beside runs work in a transaction and op while it is open: work's open returns once op waits for the settings' lock of upstream/<key>,
// which work holds by then. It returns what op answered.
func (f *fixture) beside(key string, work func(ctx context.Context, tx meta.Tx, open func() error) error, op func() stack.Response) (got stack.Response) {
	f.t.Helper()
	_, err := testenv.SaveDuring(f.t, testenv.SettingsSaves(f.e, wellknown.ProjectKey, key), func() { got = op() },
		func(open func() error) (struct{}, error) {
			return struct{}{}, f.cl.Replicas[0].DB.InTx(context.Background(), func(tx meta.Tx) error {
				return work(context.Background(), tx, open)
			})
		})
	if err != nil {
		f.t.Fatalf("%s: %v", key, err)
	}
	return got
}

// purges enqueues the purge of a retired registry, as quader migrate does.
type purges struct{}

func (purges) Enqueue(ctx context.Context, tx meta.Tx, e jobs.EnqueueSpec) (jobs.Result, error) {
	return jobs.EnqueueTx(ctx, tx, repository.UpstreamPurgeKind, e)
}
