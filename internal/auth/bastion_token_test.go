package auth

import (
	"context"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// countingDB is a database that records every read and transaction: the proof that a request was refused
// before the token table was asked.
type countingDB struct{ reads, txs atomic.Int64 }

func (d *countingDB) InTx(context.Context, func(meta.Tx) error) error {
	d.txs.Add(1)
	return errs.E(errs.Unavailable, errs.CodeDatabaseUnavailable, "the database is not available")
}

func (d *countingDB) Read(context.Context, func(q.DBTX) error) error {
	d.reads.Add(1)
	return errs.E(errs.Unavailable, errs.CodeDatabaseUnavailable, "the database is not available")
}

// TestR_BAS_005_ABastionTokenIsNoCredentialOnAnyOtherRoute: $BST as Authorization: Bearer, as the Basic password
// and as X-NuGet-ApiKey, on the npm route, the raw file route and the management API, answers 401 invalid_token
// from the real token service, and the token table is not read for it.
func TestR_BAS_005_ABastionTokenIsNoCredentialOnAnyOtherRoute(t *testing.T) {
	bst := newToken(t, token.TypeBST)
	reg, err := cache.NewRegistry(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	db := &countingDB{}
	svc := token.NewService(token.ServiceOptions{DB: db, Cache: reg, Gate: principal.Gate{Bound: time.Second}, Tokens: config.AuthTokens{CacheTTL: time.Minute}})
	s := New(Options{Tokens: svc, Uses: svc, Principals: fakeStore{}, BasicEnabled: true, APIKeyHeader: true, ClientAddr: clientAddr("203.0.113.9")})

	rules := defaultRules()
	rules.APIKeyRoute = func(*http.Request) bool { return true } // the key is read on every route of this test
	routes := []struct{ method, path string }{
		{http.MethodGet, "/api/npm/npm-all/lodash"},
		{http.MethodGet, "/files/npm-local/x"},
		{http.MethodGet, "/api/v1/repositories"},
	}
	forms := []struct {
		name string
		hdr  [2]string
	}{
		{"Authorization: Bearer", [2]string{"Authorization", "Bearer " + bst}},
		{"the Basic password", [2]string{"Authorization", basic("partners", bst)}},
		{"X-NuGet-ApiKey", [2]string{HeaderAPIKey, bst}},
	}
	for _, rt := range routes {
		for _, f := range forms {
			t.Run(f.name+" on "+rt.path, func(t *testing.T) {
				_, err := s.Authenticate(req(rt.method, rt.path, f.hdr[0], f.hdr[1]), rules)
				wantErr(t, err, http.StatusUnauthorized, errs.CodeInvalidToken)
			})
		}
	}
	if db.reads.Load() != 0 || db.txs.Load() != 0 {
		t.Fatalf("the token table was asked for a Bastion token: %d reads, %d transactions", db.reads.Load(), db.txs.Load())
	}
}

// TestR_BAS_9350_AStageReportsABastionToken: a well-formed Bastion token is reported once in every form a credential is presented in, on an
// endpoint that names other types too, and answered as any unknown token; a token of another type and a malformed one are not reported.
func TestR_BAS_9350_AStageReportsABastionToken(t *testing.T) {
	bst, pat := newToken(t, token.TypeBST), newToken(t, token.TypePAT)
	var got []string
	s := newStage(&fakeTokens{}, Options{APIKeyHeader: true, BastionToken: func(_ *http.Request, raw string) { got = append(got, raw) }})
	rules := defaultRules()
	rules.APIKeyRoute = func(*http.Request) bool { return true }
	answer := func(name, header, value string) string {
		t.Helper()
		_, err := s.Authenticate(req(http.MethodGet, "/api/npm/web/npm-all/lodash", header, value), rules)
		return name + ": " + wantErr(t, err, http.StatusUnauthorized, errs.CodeInvalidToken).Error()
	}
	for _, f := range []struct{ header, bst, pat string }{
		{"Authorization", "Bearer " + bst, "Bearer " + pat}, {"Authorization", basic("x", bst), basic("x", pat)}, {HeaderAPIKey, bst, pat},
	} {
		got = nil
		if a, b := answer(f.header, f.header, f.bst), answer(f.header, f.header, f.pat); a != b {
			t.Errorf("a Bastion token is answered %q, an unknown one %q", a, b)
		}
		answer(f.header, f.header, f.bst[:len(f.bst)-1])
		if len(got) != 1 || got[0] != bst {
			t.Errorf("%s: %d tokens reported, want the Bastion's once", f.header, len(got))
		}
	}
}
