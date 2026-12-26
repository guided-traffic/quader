//go:build integration

package postgres

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/packages/reread"
)

// rereadJobs takes the jobs a pass queues.
type rereadJobs struct{ items []int64 }

func (j *rereadJobs) Enqueue(_ context.Context, _ meta.Tx, e jobs.EnqueueSpec) (jobs.Result, error) {
	j.items = append(j.items, e.Args.(reread.Args).Item)
	return jobs.Result{Created: true}, nil
}

// TestR_STOR_019_TheMarkedFilesThatAreDue: a pass walks the marked files of a format's remotes by item id, one per batch, and takes those
// without a stamp, with an older release's and with other limits'; one this reader or a newer release stamped, one in the trash can, one
// of a local repository and one without a mark are left. A refusal stamps the file while it holds the bytes that were read, keeps or
// changes the code, and the next pass queues nothing. Nine rows of ten bytes on a clone, no replica, about a second.
func TestR_STOR_019_TheMarkedFilesThatAreDue(t *testing.T) {
	st := getStack(t)
	cfg, _, admin := migrated(t, st)
	ctx := ctxT(t, 30*time.Second)
	db, err := postgres.Open(ctx, cfg, "it-reread", meta.RoleWorker, quiet)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	f := newM2Fixture(t, admin)
	remote, local, other := f.repo("gems-a", "rubygems", "remote"), f.repo("gems-b", "rubygems", "local"), f.repo("pub-a", "pub", "remote")
	reader := reread.NewReader("v0.412.0", 10)
	mark, stamp := reread.Keys("gem.")
	prop := func(id int64, key, value string) {
		mustExec(t, admin, "INSERT INTO quader.item_properties (item_id, key, value) VALUES ($1, $2, $3)", id, key, value)
	}
	marked := func(repo int64, path, by string) int64 {
		id := f.item(repo, path, f.blob())
		prop(id, mark, "rubygems_invalid_gem")
		if by != "" {
			prop(id, stamp, by)
		}
		return id
	}
	due := []int64{
		marked(remote, "gems/a-1.gem", ""),
		marked(remote, "gems/b-1.gem", reread.NewReader("v0.411.0", 10).Stamp()),
		marked(remote, "gems/c-1.gem", reread.NewReader("v0.412.0", 9).Stamp()),
	}
	marked(remote, "gems/d-1.gem", reader.Stamp())
	marked(remote, "gems/e-1.gem", reread.NewReader("v0.413.0", 9).Stamp())
	mustExec(t, admin, "UPDATE quader.items SET trashed_at = now() WHERE id = $1", marked(remote, "gems/f-1.gem", ""))
	marked(local, "gems/g-1.gem", "")
	marked(other, "packages/h.tar.gz", "")
	f.item(remote, "gems/i-1.gem", f.blob())

	pass := func() []int64 {
		t.Helper()
		q := &rereadJobs{}
		p := reread.Port{DB: db, Jobs: q, Format: "rubygems", Prefix: "gem.", Reader: reader}
		left, err := p.HasUndescribed(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for after, done := int64(0), false; !done; {
			var n int
			if after, n, done, err = p.QueueUndescribed(ctx, after, 1, 0); err != nil || n > 1 {
				t.Fatalf("a batch of one queued %d, %v", n, err)
			}
		}
		if left != (len(q.items) > 0) {
			t.Errorf("a file is due: %t, and the pass queued %v", left, q.items)
		}
		return q.items
	}
	if got := pass(); !slices.Equal(got, due) {
		t.Fatalf("the pass queued %v, want %v", got, due)
	}

	files := reread.Files{DB: db}
	refuse := func(id int64, code string, change func(*reread.File)) {
		t.Helper()
		file, ok, err := files.File(ctx, id)
		if err != nil || !ok || file.Format != "rubygems" || file.RepoID != remote || file.Size != 10 || file.Lost {
			t.Fatalf("the file %d: %+v %t %v", id, file, ok, err)
		}
		if change != nil {
			change(&file)
		}
		if err := files.Refused(ctx, file, "gem.", code, reader); err != nil {
			t.Fatal(err)
		}
	}
	refuse(due[0], "", nil)
	refuse(due[1], "too_large", nil)
	refuse(due[2], "", func(x *reread.File) { x.SHA256 = make([]byte, 32) })
	if got := pass(); !slices.Equal(got, due[2:]) {
		t.Errorf("after two refusals and one of other bytes the pass queued %v, want %v", got, due[2:])
	}
	refuse(due[2], "", nil)
	if got := pass(); len(got) != 0 {
		t.Errorf("once every file is stamped the pass queued %v", got)
	}
	for i, want := range []string{"rubygems_invalid_gem", "too_large", "rubygems_invalid_gem"} {
		code, err := files.Property(ctx, nil, due[i], mark)
		if by, berr := files.Property(ctx, nil, due[i], stamp); err != nil || berr != nil || code != want || by != reader.Stamp() {
			t.Errorf("file %d: the mark %q (%v) and the stamp %q (%v), want %q and %q", i, code, err, by, berr, want, reader.Stamp())
		}
	}
}
