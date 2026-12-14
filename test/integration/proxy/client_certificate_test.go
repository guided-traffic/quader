//go:build integration

package proxy

import (
	"context"
	"crypto/tls"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/clientcerts"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/outbound"
	"github.com/guided-traffic/quader/internal/proxy/proxytest"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_REPO_034_ARemotePresentsItsClientCertificateAndSendsItsHeaders: an upstream that requires a client certificate of its CA
// answers the remote that names the stored certificate, which the replica's snapshot gives the handshake, and records the remote's
// custom header; a remote without the certificate is refused in the handshake (upstream_tls_failed); the certificate a remote names
// is not deleted (409 certificate_in_use). Integration tier, the area's stack, one in-process TLS upstream; about 3 s, nearly all of it the replica's start, bytes of data.
func TestR_REPO_034_ARemotePresentsItsClientCertificateAndSendsItsHeaders(t *testing.T) {
	e := newEnv(t)
	pool, bundle := testenv.ClientPKI(t, "quader-it-client")
	up := proxytest.NewUpstreamTLS(t, func(c *tls.Config) {
		c.ClientAuth, c.ClientCAs = tls.RequireAndVerifyClientCert, pool
	})
	e.ups = append(e.ups, up)
	up.Set("/pkg/a", proxytest.Route{Type: "application/json", Body: []byte("{}")})
	up.Set("/pkg/b", proxytest.Route{Type: "application/json", Body: []byte("{}")})
	ring := newBearer(t).ring
	var store *clientcerts.Store
	var snap *clientcerts.Snapshot
	r := e.newReplica("a", replicaOpts{outbound: func(r *replica, f *outbound.Factory) {
		store = clientcerts.New(clientcerts.Options{DB: r.db, Ring: ring, Changes: r.changes})
		snap = clientcerts.NewSnapshot(clientcerts.SnapshotOptions{DB: r.db, Ring: ring, Caches: r.caches, Log: quiet})
		if err := snap.Start(context.Background()); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = snap.Stop(context.Background()) })
		f.UseCertificates(snap)
	}})
	ctx := context.Background()
	admin := audit.Actor{Kind: "user", Name: "admin"}
	err := r.db.InTx(ctx, func(tx meta.Tx) error {
		_, err := store.CreateTx(ctx, tx, admin, clientcerts.Input{Name: "partner", PEM: observability.Secret(bundle)})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if _, _, err := snap.Certificate("partner"); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the snapshot did not follow the change area")
		}
	}

	mtls := e.remote("mtls", up, func(s *repository.RemoteSettings) {
		name := "partner"
		s.ClientCertificate = &name
		s.Headers = []repository.Header{{Name: "X-Tenant", Value: "team-a"}}
	})
	plain := e.remote("no-certificate", up)

	t.Run("R-REPO-034 R-REPO-036 the remote presents its certificate and sends its header", func(t *testing.T) {
		if s := r.metadata(mtls, "pkg/a"); s.status != 200 {
			t.Fatalf("%d %s", s.status, s.body)
		}
		seen := up.Seen()
		last := seen[len(seen)-1]
		if last.ClientCertificate != "CN=quader-it-client" || last.Header.Get("X-Tenant") != "team-a" {
			t.Fatalf("the upstream saw the certificate %q and X-Tenant %q", last.ClientCertificate, last.Header.Get("X-Tenant"))
		}
	})
	t.Run("R-REPO-034 a remote without the certificate is refused in the handshake", func(t *testing.T) {
		before := len(up.Seen())
		s := r.metadata(plain, "pkg/b")
		if s.status == 200 || !strings.Contains(string(s.body), errs.CodeUpstreamTLSFailed) || len(up.Seen()) != before {
			t.Fatalf("%d %s", s.status, s.body)
		}
	})
	t.Run("R-REPO-034 the certificate a remote names is not deleted", func(t *testing.T) {
		err := store.Delete(ctx, admin, "partner")
		var pe *errs.Error
		if !errors.As(err, &pe) || pe.Code != errs.CodeCertificateInUse {
			t.Fatalf("got %v", err)
		}
		list, err := store.List(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if len(list) != 1 || !slices.Equal(list[0].Repositories, []string{"it/mtls"}) || list[0].Subject != "CN=quader-it-client" {
			t.Fatalf("list %+v", list)
		}
	})
}
