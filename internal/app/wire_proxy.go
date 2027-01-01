package app

import (
	"context"

	v1 "github.com/guided-traffic/quader/internal/api/v1"
	"github.com/guided-traffic/quader/internal/proxy/upstream"
	"github.com/guided-traffic/quader/internal/remotecache"
	"github.com/guided-traffic/quader/internal/repository"
	sigstore "github.com/guided-traffic/quader/internal/signatures/store"
)

// AreaProxy is the upstream clients of the remote repositories.
const AreaProxy Area = "proxy"

// proxyArea holds the upstream clients of the remote repositories (milestone M2):
// one client per remote, built from its settings and the secrets stored with it, and the background check of the credentials
// that are read from files (R-REPO-033, Q-REPO-497).
type proxyArea struct {
	clients *upstream.Clients
	check   *upstream.SecretCheck
}

// wireProxy builds the upstream clients and binds the remote settings of the
// repository service: it seals the inline secrets of a remote section, probes the
// upstream for the upstream-test operations (R-REPO-024, R-REPO-033) and records
// the scope-all invalidation of R-REPO-011 in the transaction of an update that
// changed what the cached answers are evidence of (the invalidation area). The
// engine that uses the clients is wired by its own area. Every role starts the background check of the credentials read from
// files: the replica that answers a repository's read shows its own state, and readiness never depends on it. Every role exports when
// the upstream keys of the remotes end (Q-DEB-76180).
func (a *App) wireProxy(ctx context.Context, in infra, repo repositoryArea, inv invalidationArea) (proxyArea, error) {
	if err := requireInputs(AreaProxy, given("repository service", repo.service), given("repository snapshot", repo.snapshot),
		given("invalidation service", inv.svc), given("upstream contact", in.contact)); err != nil {
		return proxyArea{}, err
	}
	clients, err := upstream.New(upstream.Options{
		Factory: in.out, Store: repository.NewSecretStore(in.db), Ring: in.ring, Caches: in.caches,
		Proxy: a.cfg.Proxy, Offline: a.globalOffline(in), Contact: in.contact.Address, SecretsDir: a.cfg.ConfigAsCode.SecretsDir, SafetyTTL: a.cfg.Cache.SnapshotSafetyTTL,
		Accounts: configuredAccounts(a.cfg),
		// A declared account's rotation in the audit trail (R-REPO-077, Q-REPO-495).
		Credentials: repository.NewCredentialLedger(in.db, in.ring, in.rec, a.log.With("component", "proxy")),
		Log:         a.log.With("component", "proxy"),
	})
	if err != nil {
		return proxyArea{}, err
	}
	sigs := sigstore.New(a.signaturePorts().storeOptions(in.db))
	repo.service.Bind(repository.RemoteDeps{
		Ring: in.ring, Prober: clients,
		OnUpstreamChanged:      upstreamChanged(inv.svc, func() (remotecache.Documents, error) { return a.DocumentRows(), nil }),
		OnUpstreamKeysChanged:  upstreamKeysChanged(sigs),
		OnUpstreamMembersAdded: upstreamMembersAdded(sigs),
	})
	check := clients.SecretCheck(upstream.SecretCheckOptions{Repos: repo.snapshot, Metrics: a.tele.metrics.Registry(), Replica: a.id.Instance})
	a.tele.metrics.Repos().OnForget(check.Forget)
	if err := a.startComponent(ctx, check); err != nil {
		return proxyArea{}, err
	}
	expiry := upstream.NewKeyExpiry(repo.snapshot, a.tele.metrics.Registry(), a.log.With("component", "proxy"))
	a.tele.metrics.Repos().OnForget(expiry.Forget)
	if err := a.startComponent(ctx, expiry); err != nil {
		return proxyArea{}, err
	}
	return proxyArea{clients: clients, check: check}, nil
}

// credentialChecks is the background check of the credentials read from files as the repository read takes it, nil without one (a
// nil *upstream.SecretCheck in the interface would not be nil).
func (a *App) credentialChecks() v1.CredentialChecks {
	c := part[proxyArea](a.parts).check
	if c == nil {
		return nil
	}
	return c
}
