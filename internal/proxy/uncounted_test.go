package proxy

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/items"
)

// downItems is an item store whose object store is unavailable: every commit fails as blob.storeUnavailable fails it.
type downItems struct{ *spoolingItems }

func (downItems) Commit(context.Context, items.CommitSpec) (items.CommitResult, error) {
	return items.CommitResult{}, errs.E(errs.Unavailable, errs.CodeObjectStoreUnavail, "the object store is unavailable; retry")
}

// lateDownItems hands a commit to its store, which takes none, once begun reports true.
type lateDownItems struct {
	ItemStore
	t     *testing.T
	begun func() bool
}

func (l lateDownItems) Commit(ctx context.Context, spec items.CommitSpec) (items.CommitResult, error) {
	waitFor(l.t, l.begun)
	return l.ItemStore.Commit(ctx, spec)
}

// TestR_BAS_059_AnArtifactTheEngineDoesNotStoreIsToldUncountedBeforeItsStatusLine: the engine tells the host (Request.Uncounted) before
// the status line of an answer whose body it does not store, so a Bastion's marking does not say counted (Q-BAS-576): a pass-through
// (R-REPO-044), streamed or spooled, and a held fill whose commit the object store refused, which the leader's client then gets whole
// from the spool. A stored miss is not told. A streamed miss whose commit fails is not told either: its status line left before the
// commit (Q-BAS-578). The engine of the large-file tests, bodies of 80 KiB and 5 bytes; about 0.1 s.
func TestR_BAS_059_AnArtifactTheEngineDoesNotStoreIsToldUncountedBeforeItsStatusLine(t *testing.T) {
	const size = 80 << 10
	w := newLargeWorld(t, func(rw http.ResponseWriter, r *http.Request) {
		b := bodyOf(size)
		if strings.HasPrefix(r.URL.Path, "/tiny") {
			b = []byte("bytes")
		}
		rw.Header().Set("Content-Length", strconv.Itoa(len(b)))
		_, _ = rw.Write(b)
	})
	stores := w.e.o.Items
	for _, c := range []struct {
		name    string
		path    string
		pass    bool
		refused error
		told    bool
		want    int
	}{
		{"a pass-through past the withheld tail", "pkg/a.tgz", true, nil, true, size},
		{"a pass-through within the withheld tail", "tiny/b.txt", true, nil, true, 5},
		{"a stored miss", "pkg/c.tgz", false, nil, false, size},
		{"a held fill an unavailable object store did not take", "tiny/d.txt", false, storeErrors()["unavailable"], true, 5},
		{"a streamed miss the object store refused after its status line", "pkg/e.tgz", false, storeErrors()["unavailable"], false, size},
		{"a held fill a full object store refused", "tiny/f.txt", false, storeErrors()["full"], true, 5},
	} {
		t.Run("R-BAS-059 "+c.name, func(t *testing.T) {
			w.rem.Settings.Cache.StoreArtifacts = !c.pass
			w.e.o.Items = stores
			cw := &clientWriter{header: http.Header{}}
			if c.refused != nil {
				w.e.o.Items = lateDownItems{refusingItems{w.items, c.refused}, t, func() bool { n, _ := cw.got(); return c.told || n > 0 }}
			}
			rq := w.artifact(c.path)
			rq.Remote = w.rem
			rq.Arriving = arrivingAnswer(httptest.NewRequest(http.MethodGet, "/"+c.path, nil))
			told, before := false, false
			rq.Uncounted = func(context.Context) {
				told, before = true, cw.header.Get("Cache-Status") == ""
			}
			st := &reqState{role: roleLeader, get: true, reader: cw}
			st.stream = newStream(cw, w.e.now)
			if c.pass {
				_, _ = w.e.passArtifact(context.Background(), rq, st)
			} else {
				_, _ = w.e.collapse(context.Background(), rq, st)
			}
			st.stream.detach()
			if told != c.told || (told && !before) {
				t.Fatalf("told %v (before the status line %v), want %v", told, before, c.told)
			}
			if n, _ := cw.got(); n != c.want {
				t.Fatalf("the client got %d bytes, want %d", n, c.want)
			}
		})
	}
}
