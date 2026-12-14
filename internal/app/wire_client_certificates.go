package app

import (
	"context"

	"github.com/guided-traffic/quader/internal/clientcerts"
)

// AreaClientCertificates is the named client certificates (repositories-and-proxy.md R-REPO-034): the store the management API
// writes through and the replica's snapshot of the table, from which the TLS handshake of a remote repository takes the certificate
// it names. Every role builds it right after the outbound proxies, before any area builds an outbound client, and hands it to the
// outbound factory once it is loaded.
const AreaClientCertificates Area = "client_certificates"

// clientCertificatesArea is the result of the step.
type clientCertificatesArea struct {
	store *clientcerts.Store
	snap  *clientcerts.Snapshot
}

// wireClientCertificates builds the store over the main pool, loads the snapshot, which follows the change area client_certificates
// and exports the expiry gauge, and makes the outbound factory take the certificates from it.
func (a *App) wireClientCertificates(ctx context.Context, in infra) (clientCertificatesArea, error) {
	if err := requireInputs(AreaClientCertificates, given("database", in.db), given("outbound factory", in.out)); err != nil {
		return clientCertificatesArea{}, err
	}
	log := a.log.With("component", "client-certificates")
	store := clientcerts.New(clientcerts.Options{DB: in.db, Ring: in.ring, Changes: in.changes, Audit: in.rec})
	snap := clientcerts.NewSnapshot(clientcerts.SnapshotOptions{
		DB: in.db, Ring: in.ring, Caches: in.caches, Expiry: clientcerts.NewExpiryGauge(a.tele.metrics), Log: log,
	})
	if err := a.startComponent(ctx, snap); err != nil {
		return clientCertificatesArea{}, err
	}
	in.out.UseCertificates(snap)
	return clientCertificatesArea{store: store, snap: snap}, nil
}

// clientCertificatesStore is the store of the operations of the management API; nil on a role without the area answers them with 503.
func (a *App) clientCertificatesStore() *clientcerts.Store {
	return part[clientCertificatesArea](a.parts).store
}
