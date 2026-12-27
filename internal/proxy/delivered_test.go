package proxy

import (
	"context"
	"crypto/sha256"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/items"
)

// TestR_OPS_015_EveryBodyARemoteGivesItsClientWholeIsADownload: the engine hands every body the leader's own client received whole from
// the transfer to Request.Streamed, the host's download of the audit trail (Q-REPO-331, Q-REPO-605). A stored miss names its item; a
// body not stored (a pass-through, streamed or spooled, a held fill or a streamed miss whose commit the object store refused) names the
// repository, the path, the size and the SHA-256, no item and nothing to count. A body the gate of an unstored body refuses is no
// download, and the attempt's record names why its answer was cut ([AttemptLog.Cut]), which http.ErrAbortHandler does not. The engine of
// the large-file tests, bodies of 80 KiB and 5 bytes; about 0.1 s.
func TestR_OPS_015_EveryBodyARemoteGivesItsClientWholeIsADownload(t *testing.T) {
	const size = 80 << 10
	big, tiny := bodyOf(size), []byte("bytes")
	w := newLargeWorld(t, func(rw http.ResponseWriter, r *http.Request) {
		b := big
		if strings.HasPrefix(r.URL.Path, "/tiny") {
			b = tiny
		}
		rw.Header().Set("Content-Length", strconv.Itoa(len(b)))
		_, _ = rw.Write(b)
	})
	stores := w.e.o.Items
	refuse := func(context.Context, [32]byte) error {
		return errs.E(errs.Forbidden, errs.CodeForbidden, "The gate refuses the body.")
	}
	for _, c := range []struct {
		name       string
		path       string
		pass, down bool
		gate       func(context.Context, [32]byte) error
		body       []byte // nil: no download
		stored     bool
	}{
		{"a pass-through past the withheld tail", "pkg/a.tgz", true, false, nil, big, false},
		{"a pass-through within the withheld tail", "tiny/b.txt", true, false, nil, tiny, false},
		{"a stored miss", "pkg/c.tgz", false, false, nil, big, true},
		{"a held fill the object store refused", "tiny/d.txt", false, true, nil, tiny, false},
		{"a streamed miss the object store refused after its status line", "pkg/e.tgz", false, true, nil, big, false},
		{"a pass-through the gate of an unstored body refused", "pkg/f.tgz", true, false, refuse, nil, false},
	} {
		t.Run("R-OPS-015 "+c.name, func(t *testing.T) {
			w.rem.Settings.Cache.StoreArtifacts = !c.pass
			w.e.o.Items = stores
			if c.down {
				w.e.o.Items = downItems{w.items}
			}
			rq := w.artifact(c.path)
			rq.Remote, rq.BodyGate = w.rem, c.gate
			rq.Serve = func(context.Context, http.ResponseWriter, items.Item) error { return nil }
			var got []Delivered
			ctx := WithAttemptLog(context.Background())
			rq.Streamed = func(_ context.Context, d Delivered) { got = append(got, d) }
			r := httptest.NewRequest(http.MethodGet, "/"+c.path, nil)
			rq.Arriving = arrivingAnswer(r)
			func() {
				defer func() { _ = recover() }() // a refused body that streamed is cut with http.ErrAbortHandler
				_ = w.e.fetchArtifact(ctx, rq, &clientWriter{header: http.Header{}}, r, c.pass)
			}()
			cut := AttemptLogOf(ctx).Cut()
			if c.body == nil {
				if len(got) != 0 {
					t.Fatalf("a refused body is a download: %+v", got)
				}
				if errs.KindOf(cut) != errs.Forbidden {
					t.Fatalf("the cut answer's reason is %v, want the gate's refusal", cut)
				}
				return
			}
			if cut != nil {
				t.Fatalf("a whole body was cut by %v", cut)
			}
			if len(got) != 1 {
				t.Fatalf("Streamed ran %d times, want once", len(got))
			}
			d := got[0]
			if d.Stored != c.stored || d.Item.Path != c.path || d.Item.Size != int64(len(c.body)) || d.Item.Digest != sha256.Sum256(c.body) {
				t.Fatalf("delivered %+v, want stored %v, %s, %d bytes and their SHA-256", d, c.stored, c.path, len(c.body))
			}
			if !c.stored && (d.Item.ID != 0 || d.Item.RepoID != 7 || d.Item.Repository != w.rem.Repo.Name) {
				t.Fatalf("an unstored body names item %d of repository %d %s, want no item of repository 7 %s",
					d.Item.ID, d.Item.RepoID, d.Item.Repository, w.rem.Repo.Name)
			}
		})
	}
}
