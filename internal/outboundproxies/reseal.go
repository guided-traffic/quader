package outboundproxies

import (
	"context"

	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/secrets"
)

// ResealResult counts the sealed passwords a run of [Reseal] walked: opened and sealed under the active key, already under it, or not
// opened with this replica's ring and left as they are.
type ResealResult struct{ Resealed, Current, Failed int64 }

// Reseal seals every password of outbound_proxies.password under the active key of the ring (R-ARCH-021 rotation step 3): the walk of
// the task secrets-reencrypt over the column, in batches of one transaction each that lock their rows, so a concurrent write waits.
// A resealed value opens to the same password, so the replicas' snapshots need no reload.
func Reseal(ctx context.Context, run meta.Runner, ring *secrets.KeyRing, batch int) (ResealResult, error) {
	if batch <= 0 {
		batch = 200
	}
	var res ResealResult
	after := ""
	for {
		var n int
		cursor, step := after, ResealResult{}
		err := run.InTx(ctx, func(tx meta.Tx) error {
			cursor, step = after, ResealResult{}
			qs, err := queries(tx)
			if err != nil {
				return err
			}
			list, err := qs.OutboundProxySealedAfter(ctx, q.OutboundProxySealedAfterParams{AfterName: after, Batch: int64(batch)})
			if err != nil {
				return err
			}
			n = len(list)
			for _, r := range list {
				cursor = r.Name
				sealed, changed, err := ring.Reseal(PasswordColumn, secrets.Row(r.Name), r.Password)
				switch {
				case err != nil:
					step.Failed++
				case !changed:
					step.Current++
				default:
					if err := qs.OutboundProxyUpdateSealed(ctx, q.OutboundProxyUpdateSealedParams{Name: r.Name, Sealed: sealed}); err != nil {
						return err
					}
					step.Resealed++
				}
			}
			return nil
		})
		if err != nil {
			return res, err
		}
		after = cursor
		res.Resealed += step.Resealed
		res.Current += step.Current
		res.Failed += step.Failed
		if n < batch {
			return res, nil
		}
	}
}
