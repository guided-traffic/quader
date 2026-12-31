//go:build integration

package packages

import (
	"bytes"
	"context"
	"testing"

	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/packages"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_RPM_016_AVersionStaysWhileALiveFileIsLinkedToIt: of a version's three files the lead is removed: the version stays and the first
// of the others by path leads it, with its content where the writer keeps documents; a file in the trash can holds no version, and a
// version without a live file, or none at all, is not kept. In process, without a replica: one version, three file rows, a few bytes;
// about 0.05 s beside the stack.
func TestR_RPM_016_AVersionStaysWhileALiveFileIsLinkedToIt(t *testing.T) {
	st, ctx := testenv.NewStack(t, testenv.StackOptions{Name: "keepversion"}), context.Background()
	st.Repository("rpm-local", "local", "rpm", `{}`)
	repo := st.Number(`SELECT id FROM repositories WHERE key = 'rpm-local'`)
	item := func(path string, content byte) int64 {
		st.Exec(`INSERT INTO blobs (sha256, sha1, md5, sha512, size) VALUES ($1, $2, $3, $4, 1)`,
			bytes.Repeat([]byte{content}, 32), make([]byte, 20), make([]byte, 16), make([]byte, 64))
		return st.Number(`INSERT INTO items (repo_id, path, parent_path, kind, blob_sha256, size) VALUES ($1, $3, '', 'file', $2, 1) RETURNING id`,
			repo, bytes.Repeat([]byte{content}, 32), path)
	}
	db, err := postgres.Open(ctx, st.DatabaseConfig(), "keepversion", meta.RoleWeb, testenv.Quiet())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	write := func(do func(w *packages.Writer) error) {
		t.Helper()
		if err := db.InTx(ctx, func(tx meta.Tx) error {
			w, err := packages.NewWriter(tx, "rpm.", packages.WithDocuments())
			if err != nil {
				return err
			}
			return do(w)
		}); err != nil {
			t.Fatal(err)
		}
	}
	lead, last, first := item("b.rpm", 1), item("c.rpm", 2), item("a.rpm", 3)
	var version int64
	write(func(w *packages.Writer) error {
		pkg, _, err := w.EnsureLocked(ctx, repo, "a", "a")
		if err != nil {
			return err
		}
		if version, err = w.InsertVersion(ctx, pkg, packages.NewVersion{Version: "1", LeadItem: lead, SortKey: []byte("1")}); err != nil {
			return err
		}
		if err := w.LinkItem(ctx, last, version, false); err != nil {
			return err
		}
		return w.LinkItem(ctx, first, version, false)
	})
	kept := func(when string, id int64, want bool, wantLead int64) {
		t.Helper()
		write(func(w *packages.Writer) error {
			got, err := w.KeepVersion(ctx, id)
			if err == nil && got != want {
				t.Errorf("%s: kept %t, want %t", when, got, want)
			}
			return err
		})
		if got := st.Number(`SELECT COALESCE((SELECT v.lead_item_id FROM package_versions v JOIN items i ON i.id = v.lead_item_id
			AND i.blob_sha256 = v.document_sha256 WHERE v.id = $1), 0)`, id); got != wantLead {
			t.Errorf("%s: led by item %d with its content, want %d", when, got, wantLead)
		}
	}

	st.Exec(`DELETE FROM items WHERE id = $1`, last)
	kept("without a file beside the lead", version, true, lead)
	st.Exec(`INSERT INTO items (repo_id, path, parent_path, kind, blob_sha256, size, version_id) SELECT repo_id, 'c.rpm', '', 'file', blob_sha256, 1, version_id
		FROM items WHERE id = $1`, first)
	st.Exec(`DELETE FROM items WHERE id = $1`, lead)
	kept("without the lead", version, true, first)
	st.Exec(`DELETE FROM items WHERE version_id = $1 AND path = 'c.rpm'`, version)
	st.Exec(`UPDATE items SET trashed_at = now() WHERE id = $1`, first)
	kept("with a file in the trash can alone", version, false, first)
	st.Exec(`DELETE FROM items WHERE id = $1`, first)
	kept("without a file", version, false, 0)
	kept("a version that is gone", version+1, false, 0)
}
