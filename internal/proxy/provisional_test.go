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

// provisionalMiss is an evaluation that finds no block in a miss and says whether the stored file may change that, or, with assumed, one
// that finds a block on the version the file's name says.
type provisionalMiss struct{ provisional, assumed bool }

func (provisionalMiss) OnVersionCommitted(context.Context, meta.Tx, vuln.CommittedVersion) error {
	return nil
}

func (provisionalMiss) VersionsRemoving(context.Context, meta.Tx, []int64) (func(context.Context) error, error) {
	return nil, nil
}

func (m provisionalMiss) EvaluateMiss(context.Context, vuln.Miss) (vuln.Block, error) {
	if m.assumed {
		return vuln.Block{Reason: vuln.BlockTriage, AdvisoryID: "RLSA-2026:1234", Enforced: true, Assumed: true}, nil
	}
	return vuln.Block{Provisional: m.provisional}, nil
}

// undocumented is sharingAdapter's format without a document per package.
type undocumented struct{ sharingAdapter }

func (undocumented) PackageDocumentPath(string) (string, bool) { return "", false }

// scannedFormat is a catalog of one format whose versions are scanned.
func scannedFormat() *catalog.Registry {
	cat := catalog.NewRegistry()
	cat.Register(catalog.Entry{Facts: catalog.Facts{
		ID: "npm", Classes: []catalog.Class{catalog.Remote}, Layout: "plain", ProtocolBasePath: "/api/npm/{project}/{key}/", PatternSubject: catalog.SubjectPath,
	}, Ecosystem: "npm"})
	return cat
}

type noStates struct{}

func (noStates) State(string) advisory.DataState { return advisory.DataState{} }

// storingItems answers a lookup with the item the last commit wrote; with down its object store takes nothing.
type storingItems struct {
	*spoolingItems
	down   bool
	stored atomic.Pointer[items.Item]
}

func (s *storingItems) Commit(ctx context.Context, spec items.CommitSpec) (items.CommitResult, error) {
	if s.down {
		return items.CommitResult{}, errs.E(errs.Unavailable, errs.CodeObjectStoreUnavail, "The object store does not answer.")
	}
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
	cat := scannedFormat()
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
			w.e.o.Enforce = enforce.New(enforce.Options{Enabled: true, States: noStates{}, Evaluator: provisionalMiss{provisional: c.provisional}})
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
			if c.held {
				w.items.onCommit = func(items.CommitSpec) { before = rec.Body.Len() }
			}
			r := httptest.NewRequest(http.MethodGet, "/x", nil)
			rq.Arriving = arrivingAnswer(r)
			err = w.e.Artifact(t.Context(), rq, rec, r)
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

// TestR_VULN_015_ABlockOnTheFileNamesVersionWaitsForTheStoredFile: a block on the version the file's name says holds the fetch and leaves
// the answer to the serve point, which knows the stored version; where the body is not stored, because the remote passes it through or the
// object store takes nothing, the block refuses, and a passed-through one costs no request. Bodies of 80 KiB; about 0.1 s.
func TestR_VULN_015_ABlockOnTheFileNamesVersionWaitsForTheStoredFile(t *testing.T) {
	const size = 80 << 10
	cat := scannedFormat()
	for _, c := range []struct {
		name          string
		through, down bool
		fetches       int64
		refused       bool
	}{
		{"stored", false, false, 1, false},
		{"passed through", true, false, 0, true},
		{"the object store is down", false, true, 1, true},
	} {
		t.Run("R-VULN-015 "+c.name, func(t *testing.T) {
			var fetches atomic.Int64
			w := newLargeWorld(t, func(rw http.ResponseWriter, _ *http.Request) {
				fetches.Add(1)
				rw.Header().Set("Content-Length", strconv.Itoa(size))
				_, _ = rw.Write(bodyOf(size))
			})
			w.e.o.Items = &storingItems{spoolingItems: w.items, down: c.down}
			w.e.o.Enforce = enforce.New(enforce.Options{Enabled: true, States: noStates{}, Evaluator: provisionalMiss{assumed: true}})
			w.rem.Settings.Cache.StoreArtifacts = !c.through
			repo, err := repository.Build(w.rem.id, 1, w.rem.Repo.Name, repository.Remote, "npm", []byte(`{}`), cat)
			if err != nil {
				t.Fatal(err)
			}
			w.rem.Repo = repo
			rec := httptest.NewRecorder()
			served := false
			rq := w.artifact("pkg/a.tgz")
			rq.Adapter, rq.Package, rq.Version = undocumented{}, "pkg", "1.0.0"
			rq.Serve = func(context.Context, http.ResponseWriter, items.Item) error {
				served = true
				return nil
			}
			err = w.e.Artifact(t.Context(), rq, rec, httptest.NewRequest(http.MethodGet, "/x", nil))
			e, _ := errs.As(err)
			if refused := e != nil && e.Code == errs.CodeVulnerabilityBlocked; refused != c.refused || served == c.refused || rec.Body.Len() != 0 || fetches.Load() != c.fetches {
				t.Fatalf("%v, served from the store %v, %d bytes of the fetch, %d fetches; want refused %v and %d fetches",
					err, served, rec.Body.Len(), fetches.Load(), c.refused, c.fetches)
			}
		})
	}
}
