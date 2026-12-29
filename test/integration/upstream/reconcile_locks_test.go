//go:build integration

package upstream

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/wellknown"
)

// planUnderLocks is the operations' case of the reconcile's two plans (R-REPO-067, Q-REPO-93830): it plans again under the lock of the
// one row it writes, so it follows a save of the address that committed before the lock, and holds back every save after it. It runs over
// a replica's own service, which the operations' test has started, and a project that holds quay alone, so the plan has one row. The
// cases without a database are the unit tier's.
func planUnderLocks(t *testing.T, f *fixture) {
	quay, ok := wellknown.Lookup(wellknown.Declared(nil), "quay")
	if !ok {
		t.Fatal("the catalog declares no quay")
	}
	quay.URL = "https://quay.example.com/"
	r := f.cl.Replicas[0]
	st := &steppedStore{
		key: "quay",
		beforeLock: func() {
			wantStatus(t, f.do(f.admin, "PUT", items+"/quay/address", map[string]any{
				"url":     "https://mirror.example.com/",
				"account": map[string]any{"authMode": "basic", "username": "robot", "password": map[string]any{"value": "dummy-quay-7c"}},
			}, "If-Match", "*"), 200, "")
		},
		secondRead: func() {
			bounded := meta.WithStatementTimeout(context.Background(), 100*time.Millisecond)
			_, err := r.Repos.Patch(bounded, repository.Caller{Actor: repository.CatalogActor()}, qname.Repo{Project: wellknown.ProjectKey, Key: "quay"},
				repository.MatchAny(), func([]byte) ([]byte, error) { return nil, errors.New("the save reached the settings") })
			if e, ok := errs.As(err); !ok || e.Code != errs.CodeRepositoryBusy {
				t.Errorf("a save of quay while the reconcile decides about it: %v, want repository_busy", err)
			}
		},
	}
	var res wellknown.Result
	if err := r.DB.InTx(context.Background(), func(tx meta.Tx) error {
		var err error
		st.Store = r.Repos.UpstreamStore(tx)
		res, err = wellknown.Reconcile(context.Background(), st, []wellknown.Declaration{quay})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(st.locked, []string{"quay"}) || st.reads != 2 || len(res.Steps) != 0 || len(res.Deferred) != 0 {
		t.Errorf("locked %v, %d reads, result %+v, want quay, two and no step", st.locked, st.reads, res)
	}
	if url, auth := f.config("quay", "{remote,url}"), f.config("quay", "{remote,authMode}"); url != "https://mirror.example.com/" || auth != "basic" ||
		f.e.Number("SELECT count(*) FROM upstream_repository WHERE repository_id = $1 AND address_overridden AND account_removed_at IS NULL", f.id("quay")) != 1 ||
		f.e.Number("SELECT count(*) FROM repository_secrets WHERE repo_id = $1", f.id("quay")) != 1 {
		t.Fatalf("quay holds %s with the account %s, want the administrator's address, the mark and the account", url, auth)
	}
}

// steppedStore is the store of a reconcile that sees the repository key alone, with a step before its lock and one at its second read.
type steppedStore struct {
	wellknown.Store
	key                    string
	beforeLock, secondRead func()
	locked                 []string
	reads                  int
}

func (s *steppedStore) Stored(ctx context.Context) ([]wellknown.Stored, error) {
	if s.reads++; s.reads == 2 {
		s.secondRead()
	}
	all, err := s.Store.Stored(ctx)
	return slices.DeleteFunc(all, func(x wellknown.Stored) bool { return x.Key != s.key }), err
}

func (s *steppedStore) Lock(ctx context.Context, keys []string) error {
	s.beforeLock()
	s.locked = append(s.locked, keys...)
	return s.Store.Lock(ctx, keys)
}
