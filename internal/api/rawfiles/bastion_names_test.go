package rawfiles

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/guided-traffic/quader/internal/api/bastionmark"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastionmain"
	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/files"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/qname"
)

// namesAsked records the names of repositories the marking counts.
type namesAsked []string

func (*namesAsked) BytesOf(bastionmain.Recognition) *atomic.Int64 { return nil }
func (*namesAsked) CredentialRefused(bastionmain.Recognition)     {}
func (n *namesAsked) NotDistributed(_ bastionmain.Recognition, name qname.Repo) {
	*n = append(*n, name.String())
}

// TestR_BAS_9350_ANameAskedBelowFilesCounts: a refused read below /files/ counts the name when the Bastion does not distribute the
// repository, whether that exists or not, for a caller without a credential as for a token. A missing file counts never, and neither does a
// refused read of a repository the Bastion distributes.
func TestR_BAS_9350_ANameAskedBelowFilesCounts(t *testing.T) {
	var sum blob.Digest
	sum[0] = 1
	file := items.Item{ID: 3, RepoID: 5, Repository: qr("generic-local"), Path: "a.bin", Kind: items.KindFile, Size: 3, Digest: sum, SHA512: make([]byte, 64)}
	for name, c := range map[string]struct {
		path        string
		outcome     authz.Outcome
		distributed bool
		empty       bool
		status      int
		want        []string
	}{
		"no such repository, anonymous":       {path: "/files/it/nope/a.bin", outcome: authz.DenyUnauthenticated, status: 401, want: []string{"it/nope"}},
		"no such repository, a token":         {path: "/files/it/nope/a.bin", outcome: authz.DenyHidden, status: 404, want: []string{"it/nope"}},
		"not distributed, anonymous":          {path: "/files/it/generic-local/a.bin", outcome: authz.DenyUnauthenticated, status: 401, want: []string{"it/generic-local"}},
		"distributed, anonymous without read": {path: "/files/it/generic-local/a.bin", outcome: authz.DenyUnauthenticated, distributed: true, status: 401},
		"distributed, no such file":           {path: "/files/it/generic-local/b.bin", distributed: true, empty: true, status: 404},
	} {
		t.Run(name, func(t *testing.T) {
			st := &store{file: file, body: []byte("abc")}
			if c.empty {
				st = &store{}
			}
			svc, err := files.New(files.Options{Items: st, Repos: repos{}})
			if err != nil {
				t.Fatal(err)
			}
			var counted namesAsked
			marker := bastionmark.New(bastionmark.Options{Watch: &counted, Distributes: func(string, qname.Repo) bool { return c.distributed }})
			req := httptest.NewRequest(http.MethodGet, c.path, nil)
			rec := bastionmain.Recognition{Bastion: "edge-1", Interface: iface.InterfaceVersion}
			w := httptest.NewRecorder()
			d := &refusingDecider{outcome: c.outcome, seq: &sequence{}}
			marker.Stage()(New(Options{Service: svc, Decider: d})).ServeHTTP(w, req.WithContext(bastionmain.WithRecognition(req.Context(), rec)))
			if w.Code != c.status || !slices.Equal(counted, c.want) {
				t.Fatalf("%d, counted %v, want %d and %v", w.Code, counted, c.status, c.want)
			}
		})
	}
}
