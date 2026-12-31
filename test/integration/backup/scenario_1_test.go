//go:build integration

package backup

import (
	"context"
	"fmt"
	"math/rand/v2"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/backup"
	"github.com/guided-traffic/quader/internal/backup/create"
)

// TestR_BAK_029_ConsistencyUnderLoad is scenario 1 of R-BAK-029 without a cluster: a loop publishes files, deletes some, trashes
// some, empties the trash and runs garbage collection with grace_period 0s, while `create` runs. The backup is restored into a
// fresh database and bucket. Every file item of the restored database, trashed or not, then has an object whose SHA-256 is its
// digest, and `verify --deep` exits 0. The cluster drill runs the same scenario with npm and NuGet packages
// (test/e2e/backup_drill_test.go).
func TestR_BAK_029_ConsistencyUnderLoad(t *testing.T) {
	in := newInstall(t)
	realCanary(t, in)
	ctx := context.Background()
	in.uploadAll(300, func(i int) (string, string) {
		return fmt.Sprintf("seed/%03d.bin", i), fmt.Sprintf("seed content %d", i)
	})

	r := in.newRig(t)
	r.cfg.Copy.Concurrency = 1 // a copy that takes a while: the loop runs beside it too
	var (
		wg          sync.WaitGroup
		stop        = make(chan struct{})
		published   int
		deleted     int
		trashed     int
		collections int
		failure     error
		mu          sync.Mutex
	)
	fail := func(err error) {
		mu.Lock()
		if failure == nil {
			failure = err
		}
		mu.Unlock()
	}
	rng := rand.New(rand.NewPCG(7, 11))
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; ; i++ {
			select {
			case <-stop:
				return
			default:
			}
			path := fmt.Sprintf("live/%05d.bin", i)
			if _, err := in.upload(ctx, in.repo, path, []byte(fmt.Sprintf("loop content %d %d", i, rng.IntN(1<<30)))); err != nil {
				fail(fmt.Errorf("publish %s: %w", path, err))
				return
			}
			mu.Lock()
			published++
			mu.Unlock()
			switch i % 3 {
			case 0:
				if _, err := in.admin.Exec(ctx, `DELETE FROM quader.items WHERE id = (SELECT id FROM quader.items WHERE trashed_at IS NULL ORDER BY random() LIMIT 1)`); err != nil {
					fail(err)
					return
				}
				deleted++
			case 1:
				if _, err := in.admin.Exec(ctx, `UPDATE quader.items SET trashed_at = now() WHERE id = (SELECT id FROM quader.items WHERE trashed_at IS NULL ORDER BY random() LIMIT 1)`); err != nil {
					fail(err)
					return
				}
				trashed++
			}
			if i%15 == 14 {
				if _, err := in.admin.Exec(ctx, `DELETE FROM quader.items WHERE trashed_at IS NOT NULL AND random() < 0.5`); err != nil {
					fail(err)
					return
				}
			}
			if i%4 == 3 {
				if _, err := in.collect(ctx); err != nil {
					fail(fmt.Errorf("collect: %w", err))
					return
				}
				mu.Lock()
				collections++
				mu.Unlock()
			}
			time.Sleep(15 * time.Millisecond)
		}
	}()

	// more waits until the loop has published eight more files and collected twice more, or has failed.
	more := func(ctx context.Context) error {
		counts := func() (int, int, error) { mu.Lock(); defer mu.Unlock(); return published, collections, failure }
		p, c, _ := counts()
		for {
			np, nc, err := counts()
			if err != nil || np >= p+8 && nc >= c+2 {
				return err
			}
			select {
			case <-ctx.Done():
				return fmt.Errorf("the load made %d publishes and %d collections: %w", np-p, nc-c, ctx.Err())
			case <-time.After(10 * time.Millisecond):
			}
		}
	}
	// The run is held once its hold is pinned, before it ends its copy, until the load has run beside it.
	r.mutate = func(d *create.Deps) {
		d.Fault = func(ctx context.Context, point string) error {
			if point != create.PointHoldPinned {
				return nil
			}
			ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
			defer cancel()
			return more(ctx)
		}
	}
	before, cancel := context.WithTimeout(ctx, 2*time.Minute)
	err := more(before) // the loop runs before the backup starts
	cancel()
	var res *backup.Result
	if err == nil {
		res, err = in.run(ctx, r, backup.CreateOptions{NoPrune: true})
	}
	close(stop)
	wg.Wait()
	if failure != nil {
		t.Fatal(failure)
	}
	if err != nil {
		t.Fatalf("create under load: %v", err)
	}
	t.Logf("loop: %d published, %d deleted, %d trashed, %d collections; backup %s copied %d blobs", published, deleted, trashed, collections, res.BackupID, res.BlobsCopied)

	src := in.sourceOf(t, r, res.BackupID)
	dst := src.destination()
	if _, err := dst.restore(backup.RestoreOptions{SkipRevocationJournal: true}); err != nil {
		t.Fatalf("restore: %v", err)
	}
	n := downloadsMatch(t, dst)
	if n == 0 {
		t.Fatal("the restored database has no file item")
	}
	t.Logf("%d distinct blobs of the restored items match their digests", n)
	if code := deepVerify(t, r); code != 0 {
		t.Fatalf("verify --deep exits %d, want 0", code)
	}
}

// uploadAll uploads n files into the install's repository, the path and content of the i-th from file, eight at a time: an upload
// is a write to the store and a commit, about 60 ms of waiting, and 300 of them one after the other took 19 of the 46 s of
// TestR_BAK_029_ConsistencyUnderLoad on a workstation (2026-12-12). The first error fails the test once all have ended.
func (in *install) uploadAll(n int, file func(i int) (path, content string)) {
	in.t.Helper()
	var (
		wg    sync.WaitGroup
		mu    sync.Mutex
		first error
		slots = make(chan struct{}, 8)
	)
	for i := range n {
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			path, content := file(i)
			if _, err := in.upload(context.Background(), in.repo, path, []byte(content)); err != nil {
				mu.Lock()
				if first == nil {
					first = fmt.Errorf("upload %s: %w", path, err)
				}
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	if first != nil {
		in.t.Fatal(first)
	}
}
