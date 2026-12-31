//go:build integration

package cleanup

import (
	"context"
	"crypto/md5"  //nolint:gosec // the blob row's md5 column
	"crypto/sha1" //nolint:gosec // the blob row's sha1 column
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/remotecache"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_REPO_046_TheCacheCleanupRemovesTheDocumentsNoClientUsed: the task remote-cache-cleanup removes a metadata entry of a remote with a
// 48-hour period whose recorded use is older than the period and the lag of the record (Q-REPO-600); an entry used an hour ago, one
// within the lag, one at a path an examination row names, one whose document is the image scanning's database in use and every entry of
// a remote without a period stay. Integration, about 1 s, six documents of a few bytes written into the database.
func TestR_REPO_046_TheCacheCleanupRemovesTheDocumentsNoClientUsed(t *testing.T) {
	e := newEnv(t)
	loaded, err := config.Load(config.Options{Environ: e.st.Environ(), Command: config.CommandAdmin})
	if err != nil {
		t.Fatal(err)
	}
	db, err := postgres.Open(context.Background(), loaded.Config.Database, "cleanup", meta.RoleWeb, testenv.Quiet())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)

	entry := func(repo, path, unused string) []byte {
		body := []byte(`{"name":"` + path + `"}`)
		s1, s2, s5, s512 := sha1.Sum(body), sha256.Sum256(body), md5.Sum(body), sha512.Sum512(body) //nolint:gosec // blob columns
		e.st.Exec(`INSERT INTO blobs (sha256, sha1, md5, sha512, size) VALUES ($1, $2, $3, $4, $5)`, s2[:], s1[:], s5[:], s512[:], len(body))
		e.st.Exec(`INSERT INTO remote_cache_entries (repo_id, path, variant, kind, blob_sha256, upstream_url, fetched_at, validated_at,
				expires_at, last_used_at)
			SELECT id, $2, '', 'metadata', $3, 'https://registry.npmjs.org/' || $2, now() - interval '80 hours', now() - interval '80 hours',
				now() + interval '1 hour', now() - $4::interval
			  FROM repositories WHERE key = $1`, repo, path, s2[:], unused)
		return s2[:]
	}
	entry("npm-up", "used", "1 hour")
	entry("npm-up", "unused", "72 hours")
	entry("npm-up", "lagging", "48 hours 30 minutes")
	entry("npm-up", "examined", "72 hours")
	e.st.Exec(`INSERT INTO remote_examinations (repo_id, name, version, files) SELECT id, 'examined', '1.0.0', $1 FROM repositories
		WHERE key = 'npm-up'`, []string{"examined"})
	inUse := entry("npm-up", "database", "72 hours")
	e.st.Exec(`INSERT INTO vuln_source_state (source, ecosystem, state, etag, archive_sha256) VALUES ('trivy', 'OCI', 'complete', $1, $2)
		ON CONFLICT DO NOTHING`, "sha256:"+hex.EncodeToString(inUse), inUse)
	entry("npm-keep", "kept", "72 hours")

	c, err := remotecache.New(remotecache.Options{
		DB: db, Repos: e.r.App.Repositories(), Items: func() remotecache.Remover { return e.r.App.Items() },
		Documents: e.r.App.DocumentRows,
	})
	if err != nil {
		t.Fatal(err)
	}
	res, err := c.Clean(context.Background(), remotecache.Checkpoint{}, func(remotecache.Checkpoint) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	if res.Entries != 1 || res.Removed != 0 || res.Repositories != 1 {
		t.Fatalf("%+v: want one entry removed in the one remote with a period", res)
	}
	var left []string
	e.st.Query(`SELECT r.key || '/' || c.path FROM remote_cache_entries c JOIN repositories r ON r.id = c.repo_id ORDER BY 1`,
		func(rows pgx.Rows) error {
			var p string
			if err := rows.Scan(&p); err != nil {
				return err
			}
			left = append(left, p)
			return nil
		})
	want := []string{"npm-keep/kept", "npm-up/database", "npm-up/examined", "npm-up/lagging", "npm-up/used"}
	if !slices.Equal(left, want) {
		t.Fatalf("the entries left: %v, want %v", left, want)
	}
	t.Run("R-STOR-045 a changed period holds for the next batch", func(t *testing.T) {
		e := e.at(t)
		aChangedPeriodHoldsForTheNextBatch(t, e, db)
	})
	t.Run("a repository marked for deletion has no retention", func(t *testing.T) {
		e := e.at(t)
		aRepositoryThatGoesHasNoRetention(t, e, db)
	})
}
