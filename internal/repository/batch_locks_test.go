package repository

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// passStore is a project as the lock pass reads it; it writes down each lock in the order it is asked for.
type passStore struct {
	repos    map[string]q.RepositoryLockKeysRow
	listedBy map[string][]int64 // the virtual repositories that list a key
	adds     map[string][]int64 // the members the patch of a key adds
	over     map[int64][]int64  // the virtual repositories above an id
	missing  bool               // the project does not exist
	replaced bool               // a repository is another one once its row is locked
	log      []string
}

func (p *passStore) identity(_ context.Context, key string) ([]q.RepositoryLockKeysRow, error) {
	if r, ok := p.repos[key]; ok {
		return []q.RepositoryLockKeysRow{r}, nil
	}
	return nil, nil
}

func (p *passStore) listing(_ context.Context, key string) ([]int64, error) {
	return p.listedBy[key], nil
}

func (p *passStore) added(_ context.Context, key string, _ Patcher) ([]int64, error) {
	p.log = append(p.log, "read "+key)
	return p.adds[key], nil
}

func (p *passStore) above(_ context.Context, ids []int64) (out []int64, _ error) {
	for _, id := range ids {
		out = append(out, p.over[id]...)
	}
	return out, nil
}

func (p *passStore) lockMembership(context.Context) error {
	p.log = append(p.log, "membership")
	return nil
}

func (p *passStore) lockRepositories(_ context.Context, ids []int64) error {
	p.log = append(p.log, fmt.Sprint("repositories ", ids))
	return nil
}

func (p *passStore) lockProject(context.Context) (bool, error) {
	p.log = append(p.log, "project")
	return !p.missing, nil
}

func (p *passStore) lockRows(_ context.Context, keys []string) ([]int64, error) {
	var ids []int64
	for _, k := range keys {
		ids = append(ids, p.repos[k].ID)
	}
	if p.replaced {
		ids[0] += 100
	}
	ids = ascending(ids)
	p.log = append(p.log, fmt.Sprint("settings and rows ", ids))
	return ids, nil
}

// TestR_REPO_014_TheLockPassOfABatch: what a batch locks before its first entry and in which order, and that an entry is granted a lock of
// the pass and no other. No database, milliseconds.
func TestR_REPO_014_TheLockPassOfABatch(t *testing.T) {
	ctx := context.Background()
	project := func() *passStore {
		return &passStore{
			repos: map[string]q.RepositoryLockKeysRow{
				"member": {ID: 1, Class: "local", Format: "npm"}, "virtual": {ID: 2, Class: "virtual", Format: "npm"},
				"rpm": {ID: 3, Class: "local", Format: "rpm"}, "alone": {ID: 4, Class: "remote", Format: "npm"},
				"rpm-remote": {ID: 5, Class: "remote", Format: "rpm"},
			},
			listedBy: map[string][]int64{"member": {2}},
			adds:     map[string][]int64{"virtual": {8, 4}},
			over:     map[int64][]int64{2: {9, 7}},
		}
	}
	whole := func(class Class, format string) bool { return class == Local && format == "rpm" }
	update := func(keys ...string) (out []batchEntry) {
		for _, k := range keys {
			out = append(out, batchEntry{key: k, apply: func(cur []byte) ([]byte, error) { return cur, nil }})
		}
		return out
	}
	remove := func(keys ...string) (out []batchEntry) {
		for _, k := range keys {
			out = append(out, batchEntry{key: k})
		}
		return out
	}
	saved := []string{"membership", "read virtual", "repositories [2 4 7 8 9]", "project", "settings and rows [1 2]"}
	for _, tc := range []struct {
		name    string
		entries []batchEntry
		want    []string
	}{
		{"R-REPO-014 updates of a virtual repository and a member", update("virtual", "member"), saved},
		{"R-REPO-014 the same entries in the other order take the same locks", update("member", "virtual"), saved},
		{"R-REPO-014 updates without a virtual repository take neither its lock nor the repository locks", update("alone", "member"), []string{"project", "settings and rows [1 4]"}},
		{"R-REPO-014 the delete of a repository that a virtual one lists takes the locks of that one's save", remove("alone", "member"), []string{"membership", "repositories [2 7 9]", "project", "settings and rows [1 4]"}},
		{"R-REPO-014 the delete of a virtual repository reads no member", remove("virtual"), []string{"membership", "repositories [2 7 9]", "project", "settings and rows [2]"}},
		{"R-REPO-014 a key named twice is one lock", remove("alone", "alone"), []string{"project", "settings and rows [4]"}},
		{"R-REPO-014 the update of a local RPM repository takes its row in its turn", update("rpm", "alone"), []string{"project", "settings and rows [4]"}},
		{"R-REPO-014 a batch of such updates alone takes the project alone", update("rpm"), []string{"project"}},
		{"R-REPO-014 the delete of a local and the update of a remote RPM repository are in the pass", append(remove("rpm"), update("rpm-remote")...), []string{"project", "settings and rows [3 5]"}},
		{"R-REPO-014 a key without a repository is left out", update("gone", "alone"), []string{"project", "settings and rows [4]"}},
		{"R-REPO-014 a batch without a repository takes nothing", update("gone"), nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st := project()
			if _, err := lockBatch(ctx, st, tc.entries, whole); err != nil || !slices.Equal(st.log, tc.want) {
				t.Errorf("the pass takes %q (%v), want %q", st.log, err, tc.want)
			}
		})
	}

	concurrent := func(err error) bool {
		e, ok := errs.As(err)
		return ok && errors.Is(err, meta.ErrConcurrentChange) && e.Status() == 503 && e.Code == errs.CodeUnavailable && e.RetryAfter > 0
	}
	t.Run("R-REPO-014 an entry is granted what the pass took and runs the batch again for anything else", func(t *testing.T) {
		held, err := lockBatch(ctx, project(), update("virtual", "member"), whole)
		if err != nil {
			t.Fatal(err)
		}
		// No transaction: an entry that asked the database for a lock would fail in another way.
		if err := errors.Join(held.lockMembership(ctx, nil), held.lockRepositories(ctx, nil, []int64{9, 2}, ""), held.lockSettings(ctx, nil, 1, "")); err != nil {
			t.Errorf("a lock the pass took: %v", err)
		}
		none, err := lockBatch(ctx, project(), update("alone"), whole)
		if err != nil {
			t.Fatal(err)
		}
		for what, err := range map[string]error{
			"the lock of virtual membership": none.lockMembership(ctx, nil),
			"a repository lock":              held.lockRepositories(ctx, nil, []int64{2, 3}, ""),
			"the lock of the settings":       held.lockSettings(ctx, nil, 4, ""),
		} {
			if !concurrent(err) {
				t.Errorf("%s the pass did not take: %v", what, err)
			}
		}
	})
	t.Run("R-REPO-014 a repository created again before its row was locked runs the batch again", func(t *testing.T) {
		st := project()
		st.replaced = true
		if _, err := lockBatch(ctx, st, update("alone"), whole); !concurrent(err) {
			t.Errorf("the pass answered %v", err)
		}
	})
	t.Run("R-REPO-014 without the project nothing more is locked", func(t *testing.T) {
		st := project()
		st.missing = true
		if held, err := lockBatch(ctx, st, update("alone"), whole); err != nil || held.settings != nil || !slices.Equal(st.log, []string{"project"}) {
			t.Errorf("the pass takes %q (%v)", st.log, err)
		}
	})
	t.Run("R-REPO-014 an entry the request alone refuses is not in the pass", func(t *testing.T) {
		broken := errors.New("broken")
		got := refusedUpdates("it", []BatchUpdate{{Key: "a", Pre: MatchAny(), Err: broken}, {Key: "b", Pre: MatchAny()}, {Key: "b", Pre: MatchAny()}, {Key: "c"}})
		if !errors.Is(got[0], broken) || got[1] != nil || got[2] == nil || got[3] == nil {
			t.Errorf("refused: %v", got)
		}
	})
}
