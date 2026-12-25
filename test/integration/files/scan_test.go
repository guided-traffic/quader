//go:build integration

package files

import (
	"context"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/filelinks"
	"github.com/guided-traffic/quader/internal/files"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// countingRunner counts the transactions and the reads outside one, one per query of a listing.
type countingRunner struct {
	items.Runner
	n atomic.Int64
}

func (c *countingRunner) InTx(ctx context.Context, fn func(tx meta.Tx) error) error {
	c.n.Add(1)
	return c.Runner.InTx(ctx, fn)
}

func (c *countingRunner) Read(ctx context.Context, fn func(q.DBTX) error) error {
	c.n.Add(1)
	return c.Runner.Read(ctx, fn)
}

// TestR_STOR_017_AListingOfAMostlyHiddenFolder lists a folder whose first
// 120,000 entries the caller may not read, one entry per page: a page costs a
// bounded number of queries, and the cursor of a page that ends at the scan
// limit does not name the hidden entry it ended on (R-STOR-017, R-AUTHZ-016).
// On the same replica: a file at a path of the bound is stored, listed, linked,
// trashed, restored, copied and deleted, one byte more is refused, the target
// of a copy or a move included (R-STOR-003, R-STOR-019), and a level is paged in
// the order of its names.
func TestR_STOR_017_AListingOfAMostlyHiddenFolder(t *testing.T) {
	e := newEnv(t)
	e.breakGlass()
	ring := linkRing(t)
	r := e.newReplica("a", replicaOpts{links: func(r *replica) *filelinks.Service {
		return filelinks.New(filelinks.Options{Store: filelinks.NewPG(r.db, r.rec), Ring: ring})
	}})
	r.createRepository("generic-wide", nil)
	r.createRepository("generic-long", nil)
	reader := e.user("reader")
	e.grant(r, "wide-pub", []string{"generic-wide"}, authz.PatternLists{Include: []string{"pub-*"}}, map[string][]string{"user:reader": {"read"}})
	e.user("keeper")
	e.grant(r, "long-keeper", []string{"generic-long"}, authz.PatternLists{}, map[string][]string{"user:keeper": {"read", "deploy", "delete"}})
	rid := e.number("SELECT id FROM repositories WHERE key = 'generic-wide'")
	e.exec(`INSERT INTO items (repo_id, path, parent_path, kind)
		SELECT $1, 'h-' || lpad(g::text, 6, '0'), '', 'folder' FROM generate_series(1, 120000) g`, rid)
	e.exec(`INSERT INTO items (repo_id, path, parent_path, kind) VALUES ($1, 'pub-1', '', 'folder'), ($1, 'pub-2', '', 'folder')`, rid)

	run := &countingRunner{Runner: r.db}
	svc, err := items.New(items.Options{Runner: run, Blobs: r.blobs, Recorder: audit.Nop{}, Log: quiet})
	if err != nil {
		t.Fatal(err)
	}
	svcFiles, err := files.New(files.Options{Items: svc, Repos: r.reader, Log: quiet})
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the grant taking effect", 10*time.Second, func() bool {
		return r.get("reader", "/files/it/generic-wide/pub-1/").status == 200 && r.get("keeper", "/files/it/generic-long/").status == 200
	})
	// The index of the request is taken once the grant is in effect.
	caller := r.caller(authz.Subject{Kind: principal.KindUser, ID: reader.ID, Name: reader.Name}, "generic-wide")

	t.Run("R-STOR-017 a page that skips 100,000 hidden entries costs a few dozen queries", func(t *testing.T) {
		run.n.Store(0)
		page, err := svcFiles.Children(context.Background(), caller, qr("generic-wide"), files.ChildrenQuery{Folders: true, Limit: 1})
		if err != nil {
			t.Fatal(err)
		}
		if n := run.n.Load(); n > 50 {
			t.Fatalf("one page took %d queries", n)
		}
		if len(page.Items) != 0 || page.Next == "" {
			t.Fatalf("%d items, next %q: the page ends at the scan limit with a cursor", len(page.Items), page.Next)
		}
		t.Run("R-AUTHZ-016 the cursor does not name the hidden entry it ended on", func(t *testing.T) {
			// The hidden entries are h-000001 to h-120000. The cursor's random token may
			// hold "h-" by chance, so the check looks for a hidden entry's whole name.
			if regexp.MustCompile(`h-[0-9]{6}`).MatchString(page.Next) {
				t.Fatalf("the cursor %q names a hidden entry", page.Next)
			}
		})
		next, err := svcFiles.Children(context.Background(), caller, qr("generic-wide"), files.ChildrenQuery{Folders: true, Limit: 1, After: page.Next})
		if err != nil {
			t.Fatal(err)
		}
		if len(next.Items) != 1 || next.Items[0].Path != "pub-1" || next.Next != "pub-1" {
			t.Fatalf("the traversal does not reach the visible entries: %+v next %q", next.Items, next.Next)
		}
	})
	t.Run("R-STOR-017 a cursor that is no path below the folder is an invalid cursor", func(t *testing.T) {
		for _, after := range []string{"pub-1", "h-000001x/a", "h-000001"} {
			_, err := svcFiles.Children(context.Background(), caller, qr("generic-wide"), files.ChildrenQuery{Path: "pub-2", Limit: 1, After: after})
			if e, ok := errs.As(err); !ok || e.Code != errs.CodeInvalidCursor {
				t.Errorf("%q: %v", after, err)
			}
		}
	})
	t.Run("R-STOR-003 R-GENERIC-002 a path of the bound is stored and served whatever it holds, one byte more is refused", func(t *testing.T) {
		e, r := e.at(t), r.at(t)
		stepsOfTheLongestPath(t, e, r, "keeper", "generic-long")
	})
	t.Run("R-STOR-017 the pages of a level are in the byte order of the names", func(t *testing.T) {
		r := r.at(t)
		pagesOfALevel(t, r, "keeper", "generic-long")
	})
	t.Run("R-AUTHZ-016 a position that names no item of the repository is an invalid cursor", func(t *testing.T) {
		e := e.at(t)
		other := e.number("SELECT max(id) + 1000 FROM items")
		_, err := svcFiles.Children(context.Background(), caller, qr("generic-wide"), files.ChildrenQuery{Folders: true, Limit: 1, After: "\x00" + strconv.FormatInt(other, 10)})
		if err == nil || !strings.Contains(err.Error(), "cursor") {
			t.Fatalf("%v", err)
		}
	})
}
