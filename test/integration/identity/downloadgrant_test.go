//go:build integration

package identity

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth"
	"github.com/guided-traffic/quader/internal/auth/downloadgrant"
	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta/postgres"
)

const grantArchive = "/api/terraform/infra/tf-local/v1/modules/acme/network/aws/1.2.0/archive.tar.gz"

// TestR_EP_021_AGrantIsCheckedAgainstTheTokenTable is the grant against the real token table: the token it names is read by its ID
// (IdentityTokenSecretByID) and then decided as presented, a forged grant costs no statement, one minted with the installation's keys and
// not bound to the row's hash is refused, and a revocation ends the grant within the revocation bound (R-AUTH-023). The route's declaration stands in for the dispatcher's match.
func TestR_EP_021_AGrantIsCheckedAgainstTheTokenTable(t *testing.T) {
	e := newEnv(t)
	counter := &marked{}
	a := e.newReplica("a", replicaOpts{dbOpts: []postgres.Option{postgres.WithQueryTracer(counter)}})
	ring := keyRing(t, t.TempDir(), "k1", "k1")
	signer, err := downloadgrant.NewSigner(ring, 300*time.Second, nil)
	if err != nil {
		t.Fatal(err)
	}
	stage := auth.New(auth.Options{
		Tokens: a.tokens, Uses: a.tokens, Principals: a.principals, Grants: signer, Log: quiet,
		Limiter: auth.NewLocalLimiter(300, time.Minute, nil, nil), ClientAddr: func(*http.Request) netip.Addr { return netip.MustParseAddr("203.0.113.7") },
	})
	rules := registryRules
	rules.DownloadGrantRoute = func(r *http.Request) bool { return strings.HasPrefix(r.URL.Path, "/api/terraform/") }
	alice := a.user("alice")
	pat := a.pat(alice)
	grant := signer.Mint("quader.test", grantArchive, pat.Record.ID, token.Hash(pat.Secret), 0, pat.Record.ExpiresAt)
	get := func(ctx context.Context, query string) (auth.Result, error) {
		return stage.Authenticate(httptest.NewRequestWithContext(ctx, http.MethodGet, "https://quader.test"+grantArchive+"?"+query, nil), rules)
	}

	res, err := get(context.Background(), grant)
	if err != nil || res.Principal.ID != alice.ID || res.Credential.TokenID != pat.Record.ID || res.Credential.Method != auth.MethodGrant {
		t.Fatalf("the grant of alice's PAT: %+v %v", res, err)
	}
	ctx := context.WithValue(context.Background(), markKey{}, true)
	before := counter.n.Load()
	_, err = get(ctx, strings.Replace(grant, "qdr_tid="+pat.Record.ID, "qdr_tid=0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a20", 1))
	if ee, ok := errs.As(err); !ok || ee.Code != errs.CodeInvalidGrant {
		t.Fatalf("a forged grant: %v", err)
	}
	if n := counter.n.Load() - before; n != 0 {
		t.Fatalf("%d statements for a forged grant", n)
	}
	_, err = get(context.Background(), signer.Mint("quader.test", grantArchive, pat.Record.ID, [32]byte{}, 0, pat.Record.ExpiresAt))
	if ee, ok := errs.As(err); !ok || ee.Code != errs.CodeInvalidGrant {
		t.Fatalf("a grant minted with the key ring and without the token's stored hash: %v", err)
	}
	if _, err := a.tokens.Revoke(context.Background(), admin, pat.Record.ID, token.ReasonOwner); err != nil {
		t.Fatal(err)
	}
	took := waitFor(t, "the grant of the revoked PAT refused", revocationBound, func() bool {
		_, err := get(context.Background(), grant)
		ee, ok := errs.As(err)
		return ok && ee.Status() == 401 && ee.Code == errs.CodeInvalidGrant
	})
	t.Logf("the grant was refused %s after the revocation", took)
}
