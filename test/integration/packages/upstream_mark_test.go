//go:build integration

package packages

import (
	"bytes"
	"context"
	"maps"
	"testing"

	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/packages"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_REPO_048_TheMarkOfAnUpstreamsVersion: the writer of a copy that brings an upstream's version marks its row, one that brings
// another version does not; a file linked by a writer that publishes nothing (a signature, a generated file) leaves the mark, and one
// linked by a writer that publishes in the package ends it. In process, without a replica: two versions, two file rows, a few bytes;
// about 0.05 s beside the stack.
func TestR_REPO_048_TheMarkOfAnUpstreamsVersion(t *testing.T) {
	st, ctx := testenv.NewStack(t, testenv.StackOptions{Name: "upstreammark"}), context.Background()
	st.Repository("npm-local", "local", "npm", `{}`)
	repo := st.Number(`SELECT id FROM repositories WHERE key = 'npm-local'`)
	st.Exec(`INSERT INTO blobs (sha256, sha1, md5, sha512, size) VALUES ($1, $2, $3, $4, 1)`,
		bytes.Repeat([]byte{1}, 32), make([]byte, 20), make([]byte, 16), make([]byte, 64))
	item := func(path string) int64 {
		return st.Number(`INSERT INTO items (repo_id, path, parent_path, kind, blob_sha256, size) VALUES ($1, $3, '', 'file', $2, 1) RETURNING id`,
			repo, bytes.Repeat([]byte{1}, 32), path)
	}
	db, err := postgres.Open(ctx, st.DatabaseConfig(), "upstreammark", meta.RoleWeb, testenv.Quiet())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	write := func(do func(w *packages.Writer) error, o ...packages.Option) {
		t.Helper()
		if err := db.InTx(ctx, func(tx meta.Tx) error {
			w, err := packages.NewWriter(tx, "npm.", o...)
			if err != nil {
				return err
			}
			return do(w)
		}); err != nil {
			t.Fatal(err)
		}
	}
	insert := func(version string) func(w *packages.Writer) error {
		return func(w *packages.Writer) error {
			pkg, _, err := w.EnsureLocked(ctx, repo, "a", "a")
			if err == nil {
				_, err = w.InsertVersion(ctx, pkg, packages.NewVersion{Version: version, LeadItem: item(version), SortKey: []byte(version)})
			}
			return err
		}
	}
	store, err := packages.NewStore(db)
	if err != nil {
		t.Fatal(err)
	}
	marked := func(when string, want map[string]bool) {
		t.Helper()
		read := func(vs []packages.Version) map[string]bool {
			got := map[string]bool{}
			for _, v := range vs {
				got[v.Version] = v.Upstream
			}
			return got
		}
		vs, _, err := store.Versions(ctx, repo, "a")
		if got := read(vs); err != nil || !maps.Equal(got, want) {
			t.Errorf("%s, outside a write: %v %v, want %v", when, got, err, want)
		}
		write(func(w *packages.Writer) error {
			vs, err := w.Held(ctx, repo, "a")
			if got := read(vs); !maps.Equal(got, want) {
				t.Errorf("%s, in a write: %v, want %v", when, got, want)
			}
			return err
		})
	}
	link := func(path string, publishes bool) {
		t.Helper()
		id, file := st.Number(`SELECT id FROM package_versions WHERE version = '1'`), item(path)
		write(func(w *packages.Writer) error {
			if publishes {
				w.Publishes("a")
			}
			return w.LinkItem(ctx, file, id, false)
		})
	}

	write(insert("1"), packages.Copying(true))
	write(insert("2"), packages.Copying(false))
	marked("after the copies", map[string]bool{"1": true, "2": false})
	link("1.sig", false)
	marked("after a signature", map[string]bool{"1": true, "2": false})
	link("1.more", true)
	marked("after a published file", map[string]bool{"1": false, "2": false})
}
