//go:build integration

package cleanup

import (
	"context"
	"crypto/md5"  //nolint:gosec // the blob row's md5 column
	"crypto/sha1" //nolint:gosec // the blob row's sha1 column
	"crypto/sha256"
	"crypto/sha512"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/remotecache"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_STOR_045_ARemovedDocumentTakesItsRows: the task remote-cache-cleanup removes the package documents of an npm remote no client
// used for its period and, in the same transaction, the records npm parsed from them (storage.md R-STOR-045, Q-STOR-787): a package
// whose tarball the remote does not hold loses its record and its versions' facts; one that holds a cached tarball keeps the facts of
// that version alone (Q-STOR-788); the records of a document used an hour ago stay. Integration, about 1 s, three documents of a few
// bytes and their rows written into the database.
func TestR_STOR_045_ARemovedDocumentTakesItsRows(t *testing.T) {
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

	// document stores the package document of name as npm's fill does (the variant full) with its record and the facts of its versions.
	document := func(name, unused string, versions ...string) {
		body := []byte(`{"name":"` + name + `"}`)
		s1, s2, s5, s512 := sha1.Sum(body), sha256.Sum256(body), md5.Sum(body), sha512.Sum512(body) //nolint:gosec // blob columns
		e.st.Exec(`INSERT INTO blobs (sha256, sha1, md5, sha512, size) VALUES ($1, $2, $3, $4, $5)`, s2[:], s1[:], s5[:], s512[:], len(body))
		e.st.Exec(`INSERT INTO remote_cache_entries (repo_id, path, variant, kind, blob_sha256, upstream_url, fetched_at, validated_at,
				expires_at, last_used_at)
			SELECT id, $1, 'full', 'metadata', $2, 'https://registry.npmjs.org/' || $1, now() - interval '80 hours',
				now() - interval '80 hours', now() + interval '1 hour', now() - $3::interval
			  FROM repositories WHERE key = 'npm-up'`, name, s2[:], unused)
		e.st.Exec(`INSERT INTO npm_remote_packages (repo_id, name, doc_sha256) SELECT id, $1, $2 FROM repositories WHERE key = 'npm-up'`,
			name, s2[:])
		e.st.Exec(`INSERT INTO npm_remote_versions (repo_id, name, version, integrity)
			SELECT r.id, $1, v, 'sha512-x' FROM repositories r, unnest($2::text[]) AS v WHERE r.key = 'npm-up'`, name, versions)
	}
	document("dropped", "72 hours", "1.0.0", "2.0.0")
	document("held", "72 hours", "1.0.0", "2.0.0")
	document("used", "1 hour", "1.0.0")
	// The remote cached the tarball of held@1.0.0: its package and version rows (R-API-081).
	e.st.Exec(`INSERT INTO packages (repo_id, name, display_name) SELECT id, 'held', 'held' FROM repositories WHERE key = 'npm-up'`)
	e.st.Exec(`INSERT INTO package_versions (package_id, version, display_version, sort_key, prerelease)
		SELECT p.id, '1.0.0', '1.0.0', '\x01'::bytea, false FROM packages p JOIN repositories r ON r.id = p.repo_id WHERE r.key = 'npm-up' AND p.name = 'held'`)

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
	if res.Entries != 2 {
		t.Fatalf("%+v: want the two unused documents removed", res)
	}
	list := func(query string) []string {
		var out []string
		e.st.Query(query, func(rows pgx.Rows) error {
			var s string
			if err := rows.Scan(&s); err != nil {
				return err
			}
			out = append(out, s)
			return nil
		})
		return out
	}
	if got, want := list(`SELECT p.name FROM npm_remote_packages p JOIN repositories r ON r.id = p.repo_id WHERE r.key = 'npm-up'
		ORDER BY 1`), []string{"held", "used"}; !slices.Equal(got, want) {
		t.Errorf("the package records left: %v, want %v", got, want)
	}
	if got, want := list(`SELECT v.name || '@' || v.version FROM npm_remote_versions v JOIN repositories r ON r.id = v.repo_id
		WHERE r.key = 'npm-up' ORDER BY 1`), []string{"held@1.0.0", "used@1.0.0"}; !slices.Equal(got, want) {
		t.Errorf("the version facts left: %v, want %v", got, want)
	}
}
