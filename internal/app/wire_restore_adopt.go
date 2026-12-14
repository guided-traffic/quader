package app

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/guided-traffic/quader/internal/backup/restore"
	"github.com/guided-traffic/quader/internal/blob"
	storagekeys "github.com/guided-traffic/quader/internal/blob/keys"
	"github.com/guided-traffic/quader/internal/blob/s3"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/outbound"
	"github.com/guided-traffic/quader/internal/secrets"
)

// RestoreAdopt builds the adoption walk of a restore onto existing blob stores (backup-and-restore.md R-BAK-025): the orphan sweep of
// storage.md R-STOR-026 over every configured connection, on the restore's session, with the deletion pause forced on, so that it
// records the objects of live blobs as copies (present and not verified; corrupt with a queued repair for another size), counts what
// the restored database does not reference, and deletes and aborts nothing. Each connection is reached with its runtime credential;
// an encrypted one reads the storage keys of the restored database with the key ring (R-STOR-087).
func RestoreAdopt(cfg *config.Config, ring *secrets.KeyRing, log *slog.Logger) func(context.Context, restore.AdoptEnv) (restore.AdoptReport, error) {
	return func(ctx context.Context, e restore.AdoptEnv) (restore.AdoptReport, error) {
		resolved, err := config.ResolveConnections(cfg.Storage.Connections, nil)
		if err != nil {
			return restore.AdoptReport{}, err
		}
		out := outbound.New(cfg.Proxy.Outbound)
		if err := out.Err(); err != nil {
			return restore.AdoptReport{}, fmt.Errorf("outbound configuration: %w", err)
		}
		var holder *storagekeys.Holder
		defer func() {
			if holder != nil {
				holder.Close()
			}
		}()
		list := make([]*blob.Connection, 0, len(resolved))
		for i, el := range resolved {
			client, err := s3.NewFromFactory(ctx, config.ClientConfig(i, el, cfg.Storage.ObjectStore), out)
			if err != nil {
				return restore.AdoptReport{}, err
			}
			conn := blob.NewConnection(el, client)
			if el.Encrypted {
				if holder == nil {
					if holder, err = storagekeys.New(storagekeys.Options{DB: e.DB, Ring: ring, Log: log}); err != nil {
						return restore.AdoptReport{}, err
					}
				}
				if err := holder.Load(ctx, el.ID); err != nil {
					return restore.AdoptReport{}, fmt.Errorf("the storage keys of connection %s: %w", el.ID, err)
				}
				conn.UseKeys(holder)
			}
			list = append(list, conn)
		}
		conns, err := blob.NewConnections(list...)
		if err != nil {
			return restore.AdoptReport{}, err
		}
		c := blob.NewCollector(cfg.Storage, conns, e.DB, blob.WithCollectorLogger(log.With("component", "restore-adopt")), blob.WithInstallation(e.Installation), blob.WithIncarnation(e.Incarnation))
		// deletions stay paused until an administrator resumes them after the restore (R-BAK-025): the walk never deletes
		c.Paused = func(context.Context) (bool, error) { return true, nil }
		res, err := c.Sweep(ctx, blob.SweepOptions{Observe: e.Observe})
		return restore.AdoptReport{Connections: res.Connections, Skipped: res.Skipped}, err
	}
}
