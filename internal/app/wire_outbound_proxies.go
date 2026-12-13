package app

import (
	"context"

	"github.com/guided-traffic/quader/internal/outboundproxies"
)

// AreaOutboundProxies is the named outbound proxies (repositories-and-proxy.md R-REPO-037): the store the management API writes
// through and the replica's snapshot of the table, which the outbound factory asks per request. Every role builds it right after the
// infrastructure and the key ring, so every client of the factory, whatever area builds it later, picks its proxy from the snapshot; the composition
// root hands it to the factory once it is loaded, and a request before that takes proxy_from_environment's proxy alone.
const AreaOutboundProxies Area = "outbound_proxies"

// outboundProxiesArea is the result of the step.
type outboundProxiesArea struct {
	store *outboundproxies.Store
	snap  *outboundproxies.Snapshot
}

// wireOutboundProxies builds the store over the main pool, loads the snapshot, which follows the change area outbound_proxies, and
// makes the outbound factory pick its proxies from it.
func (a *App) wireOutboundProxies(ctx context.Context, in infra) (outboundProxiesArea, error) {
	if err := requireInputs(AreaOutboundProxies, given("database", in.db), given("outbound factory", in.out)); err != nil {
		return outboundProxiesArea{}, err
	}
	log := a.log.With("component", "outbound-proxies")
	store := outboundproxies.New(outboundproxies.Options{DB: in.db, Ring: in.ring, Changes: in.changes, Audit: in.rec, Log: log})
	snap := outboundproxies.NewSnapshot(outboundproxies.SnapshotOptions{
		DB: in.db, Ring: in.ring, SecretsDir: a.cfg.ConfigAsCode.SecretsDir, Caches: in.caches, Log: log,
	})
	if err := a.startComponent(ctx, snap); err != nil {
		return outboundProxiesArea{}, err
	}
	in.out.UseProxies(snap)
	return outboundProxiesArea{store: store, snap: snap}, nil
}

// outboundProxiesStore is the store of the operations of the management API; nil on a role without the area answers them with 503.
func (a *App) outboundProxiesStore() *outboundproxies.Store {
	return part[outboundProxiesArea](a.parts).store
}
