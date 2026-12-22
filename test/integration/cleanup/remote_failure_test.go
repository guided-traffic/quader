//go:build integration

package cleanup

import (
	"context"
	"crypto/md5"  //nolint:gosec // the blob row's md5 column
	"crypto/sha1" //nolint:gosec // the blob row's sha1 column
	"crypto/sha256"
	"crypto/sha512"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/remotecache"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// refusingRemover removes every file but one, whose removal fails as a fault in a format's hook does.
type refusingRemover struct {
	remotecache.Remover
	path string
}

func (r refusingRemover) RemoveIn(ctx context.Context, tx meta.Tx, spec items.RemoveSpec) error {
	if slices.Contains(spec.Paths, r.path) {
		return errors.New("the format's rows are broken")
	}
	return r.Remover.RemoveIn(ctx, tx, spec)
}

// TestR_STOR_045_AFileThatCannotBeRemovedKeepsNoOtherInTheCache: one cached file of a remote cannot be removed. The task
// remote-cache-cleanup removes the unused files of its batch and of the batches after it, and the remote's unused documents; its run
// fails and names the file.
func TestR_STOR_045_AFileThatCannotBeRemovedKeepsNoOtherInTheCache(t *testing.T) {
	e := newEnv(t)
	loaded, err := config.Load(config.Options{Environ: e.st.Environ(), Command: config.CommandAdmin})
	if err != nil {
		t.Fatal(err)
	}
	db, err := postgres.Open(t.Context(), loaded.Config.Database, "cleanup", meta.RoleWeb, testenv.Quiet())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	body := []byte("x")
	s1, s2, s5, s512 := sha1.Sum(body), sha256.Sum256(body), md5.Sum(body), sha512.Sum512(body) //nolint:gosec // blob columns
	e.st.Exec(`INSERT INTO blobs (sha256, sha1, md5, sha512, size) VALUES ($1, $2, $3, $4, 1)`, s2[:], s1[:], s5[:], s512[:])
	e.st.Exec(`INSERT INTO items (repo_id, path, parent_path, kind, blob_sha256, size, created_at)
		SELECT id, 'f' || n, '', 'file', $1, 1, now() - interval '72 hours' FROM repositories, generate_series(1, 5) n WHERE key = 'npm-up'`, s2[:])
	e.st.Exec(`INSERT INTO remote_cache_entries (repo_id, path, variant, kind, blob_sha256, upstream_url, fetched_at, validated_at,
			expires_at, last_used_at)
		SELECT id, 'unused', '', 'metadata', $1, 'https://registry.npmjs.org/unused', now() - interval '80 hours', now() - interval '80 hours',
			now(), now() - interval '72 hours' FROM repositories WHERE key = 'npm-up'`, s2[:])

	c, err := remotecache.New(remotecache.Options{
		DB: db, Repos: e.r.App.Repositories(), Batch: 2, Documents: e.r.App.DocumentRows,
		Items: func() remotecache.Remover { return refusingRemover{Remover: e.r.App.Items(), path: "f2"} },
	})
	if err != nil {
		t.Fatal(err)
	}
	res, err := c.Clean(t.Context(), remotecache.Checkpoint{}, func(remotecache.Checkpoint) error { return nil })
	if err == nil || !strings.Contains(err.Error(), "f2: ") || res.Removed != 4 || res.Entries != 1 {
		t.Errorf("%+v, %v; want four files and the document removed and the fifth file named", res, err)
	}
	if n := e.st.Number(`SELECT count(*) FROM items i JOIN repositories r ON r.id = i.repo_id WHERE r.key = 'npm-up' AND i.kind = 'file'`); n != 1 {
		t.Errorf("%d files left, want the one that cannot be removed", n)
	}
}
