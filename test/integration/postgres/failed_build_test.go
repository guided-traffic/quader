//go:build integration

package postgres

import (
	"context"
	"errors"
	"testing"
	"time"

	apkdata "github.com/guided-traffic/quader/internal/formatdata/apk"
	debdata "github.com/guided-traffic/quader/internal/formatdata/deb"
	"github.com/guided-traffic/quader/internal/formatdata/indexjob"
	"github.com/guided-traffic/quader/internal/formatdata/indexjob/indexjobtest"
	rpmdata "github.com/guided-traffic/quader/internal/formatdata/rpm"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/repokeys"
)

// noKeys is a custody that answers a build's question for the keys with none, or with err, once meanwhile, when set, has run.
type noKeys struct {
	err       error
	meanwhile func()
}

func (*noKeys) PublicBlock(context.Context, int64) ([]byte, [32]byte, error) {
	return nil, [32]byte{}, nil
}

func (*noKeys) List(context.Context, int64) (repokeys.Listing, error) { return repokeys.Listing{}, nil }

func (k *noKeys) Signers(context.Context, int64) ([]repokeys.SigningKey, error) {
	if k.meanwhile != nil {
		k.meanwhile()
	}
	return nil, k.err
}

// debRepo names the Debian repository a build is for.
type debRepo struct{}

func (debRepo) IndexRepo(_ context.Context, id int64) (debdata.IndexRepo, bool, error) {
	return debdata.IndexRepo{Ref: items.RepoRef{ID: id, Class: "local", Format: "deb"}, Project: "it", Key: "deb"}, true, nil
}

// TestR_REPO_081_AFailedFullBuildSaysSo: a full build that fails is the state of a unit without changes too, for every format that builds
// signed indexes: failed with the reason, whether the repository has no key or its keys do not read, while the unit's generation stays. A
// newer build that published meanwhile keeps its state. One unit per format on a clone, a few statements each.
func TestR_REPO_081_AFailedFullBuildSaysSo(t *testing.T) {
	st := getStack(t)
	cfg, _, admin := migrated(t, st)
	db, err := postgres.Open(ctxT(t, 30*time.Second), cfg, "it-failed-build", meta.RoleWeb, quiet)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	f := newM2Fixture(t, admin)
	broken := errors.New("a key that does not read")
	for _, format := range []struct {
		id, table, unit, name string
		build                 func(repo int64, keys *noKeys) error
	}{
		{"deb", "deb_suites", "suite", "stable", func(repo int64, keys *noKeys) error {
			s, err := debdata.New(debdata.Options{DB: db, Recorder: noEvents{}, Keys: keys})
			if err != nil {
				return err
			}
			x := &debdata.Indexer{Store: s, Repos: debRepo{}, Publisher: func() indexjob.Port { return indexjobtest.New(t) }}
			return x.Build(t.Context(), repo, indexjob.Args{Reindex: true})
		}},
		{"rpm", "rpm_roots", "root", "", func(repo int64, keys *noKeys) error {
			s, err := rpmdata.New(rpmdata.Options{DB: db, Keys: keys})
			if err != nil {
				return err
			}
			return (&rpmdata.Indexer{Store: s}).Build(t.Context(), repo, indexjob.Args{Reindex: true})
		}},
		{"apk", "apk_index_dirs", "dir", "v3.25/main/x86_64", func(repo int64, keys *noKeys) error {
			s, err := apkdata.New(apkdata.Options{DB: db, Keys: keys})
			if err != nil {
				return err
			}
			return (&apkdata.Indexer{Store: s}).Build(t.Context(), repo, indexjob.Args{Reindex: true})
		}},
	} {
		repo := f.repo(format.id, format.id, "local")
		mustExec(t, admin, `INSERT INTO quader.`+format.table+` (repo_id, `+format.unit+`) VALUES ($1, $2)`, repo, format.name)
		newer := func() {
			mustExec(t, admin, `UPDATE quader.`+format.table+` SET change_seq = 5, built_seq = 5, generation = 4 WHERE repo_id = $1`, repo)
		}
		for name, c := range map[string]struct {
			keys noKeys
			want string
		}{
			"without a key":                          {noKeys{}, "failed no_signing_key 3"},
			"whose keys do not read":                 {noKeys{err: broken}, "failed build_error 3"},
			"that a newer build published meanwhile": {noKeys{meanwhile: newer}, "current 4"},
		} {
			mustExec(t, admin, `UPDATE quader.`+format.table+` SET change_seq = 4, built_seq = 4, generation = 3, state = 'current', reason = NULL WHERE repo_id = $1`, repo)
			if err := format.build(repo, &c.keys); !errors.Is(err, c.keys.err) {
				t.Errorf("%s: the reindex of a unit %s says %v, want %v", format.id, name, err, c.keys.err)
			}
			if got := scalar[string](t, admin, `SELECT concat_ws(' ', state, reason, generation) FROM quader.`+format.table+` WHERE repo_id = $1`, repo); got != c.want {
				t.Errorf("%s: after the reindex of a unit %s its row says %q, want %q", format.id, name, got, c.want)
			}
		}
	}
}
