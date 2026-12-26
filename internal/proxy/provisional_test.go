package proxy

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync/atomic"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/vuln"
	"github.com/guided-traffic/quader/internal/vuln/advisory"
	"github.com/guided-traffic/quader/internal/vuln/enforce"
)

// provisionalMiss is an evaluation that finds no block in a miss and says whether the stored file may change that.
type provisionalMiss struct{ provisional bool }

func (provisionalMiss) OnVersionCommitted(context.Context, meta.Tx, vuln.CommittedVersion) error {
	return nil
}
func (provisionalMiss) OnVersionsRemoved(context.Context, meta.Tx, []int64) error { return nil }
func (m provisionalMiss) EvaluateMiss(context.Context, vuln.Miss) (vuln.Block, error) {
	return vuln.Block{Provisional: m.provisional}, nil
}

// undocumented is sharingAdapter's format without a document per package.
type undocumented struct{ sharingAdapter }

func (undocumented) PackageDocumentPath(string) (string, bool) { return "", false }

type noStates struct{}

func (noStates) State(string) advisory.DataState { return advisory.DataState{} }

// storingItems answers a lookup with the item the last commit wrote.
type storingItems struct {
	*spoolingItems
	stored atomic.Pointer[items.Item]
}

func (s *storingItems) Commit(ctx context.Context, spec items.CommitSpec) (items.CommitResult, error) {
	res, err := s.spoolingItems.Commit(ctx, spec)
	s.stored.Store(&res.Item)
	return res, err
}

func (s *storingItems) Live(context.Context, items.RepoRef, string) (items.Item, bool, error) {
	if it := s.stored.Load(); it != nil {
		return *it, true, nil
	}
	return items.Item{}, false, nil
}

// TestR_VULN_015_AProvisionalMissIsAnsweredFromTheStoredItem: the client whose miss has a provisional vulnerability verdict gets no byte of
// the body and is answered by the serve point, which here refuses; a miss with a settled verdict streams to it, and so does one a remote
// passes through, which stores nothing. The engine of the large-file tests; bodies of 80 KiB; about 0.1 s.
func TestR_VULN_015_AProvisionalMissIsAnsweredFromTheStoredItem(t *testing.T) {
	const size = 80 << 10
	cat := catalog.NewRegistry()
	cat.Register(catalog.Entry{Facts: catalog.Facts{
		ID: "npm", Classes: []catalog.Class{catalog.Remote}, Layout: "plain", ProtocolBasePath: "/api/npm/{project}/{key}/", PatternSubject: catalog.SubjectPath,
	}, Ecosystem: "npm"})
	refusal := errs.E(errs.Forbidden, errs.CodeVulnerabilityBlocked, "The stored version is blocked.")
	for _, c := range []struct {
		name                 string
		provisional, through bool
		held                 bool
	}{
		{"provisional", true, false, true},
		{"settled", false, false, false},
		{"provisional, passed through", true, true, false},
	} {
		t.Run("R-VULN-015 "+c.name, func(t *testing.T) {
			w := newLargeWorld(t, func(rw http.ResponseWriter, _ *http.Request) {
				rw.Header().Set("Content-Length", strconv.Itoa(size))
				_, _ = rw.Write(bodyOf(size))
			})
			store := &storingItems{spoolingItems: w.items}
			w.e.o.Items = store
			w.e.o.Enforce = enforce.New(enforce.Options{Enabled: true, States: noStates{}, Evaluator: provisionalMiss{c.provisional}})
			w.rem.Settings.Cache.StoreArtifacts = !c.through
			repo, err := repository.Build(w.rem.id, 1, w.rem.Repo.Name, repository.Remote, "npm", []byte(`{}`), cat)
			if err != nil {
				t.Fatal(err)
			}
			w.rem.Repo = repo
			rec := httptest.NewRecorder()
			before := -1
			rq := w.artifact("pkg/a.tgz")
			rq.Adapter, rq.Package, rq.Version = undocumented{}, "pkg", "1.0.0"
			rq.Serve = func(context.Context, http.ResponseWriter, items.Item) error { return refusal }
			w.items.onCommit = func(items.CommitSpec) { before = rec.Body.Len() }
			err = w.e.Artifact(t.Context(), rq, rec, httptest.NewRequest(http.MethodGet, "/x", nil))
			if c.held {
				if e, _ := errs.As(err); e != refusal || before != 0 || rec.Body.Len() != 0 {
					t.Fatalf("the serve point's answer %v, %d bytes at the commit and %d in all, want the refusal and none", err, before, rec.Body.Len())
				}
				return
			}
			if err != nil || !bytes.Equal(rec.Body.Bytes(), bodyOf(size)) || w.items.commits.Load() != map[bool]int64{true: 0, false: 1}[c.through] {
				t.Fatalf("%v, %d bytes and %d commits, want the body streamed", err, rec.Body.Len(), w.items.commits.Load())
			}
		})
	}
}
