package filelinks

import (
	"context"

	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/secrets"
)

// ResealResult counts the sealed links a run of [Reseal] walked: opened and sealed under the active key, already under it, or not
// opened with this replica's ring and left as they are.
type ResealResult struct{ Resealed, Current, Failed int64 }

// Reseal seals every live link's copy in file_link.sealed_secret under the active key of the ring (R-ARCH-021 rotation step 3): the
// walk of the task secrets-reencrypt over the column, in batches of one transaction each that lock their rows, so a concurrent revoke
// waits. The lookup of a link reads its hash and never the seal, so a link works throughout.
func Reseal(ctx context.Context, run meta.Runner, ring *secrets.KeyRing, batch int) (ResealResult, error) {
	if batch <= 0 {
		batch = 200
	}
	var res ResealResult
	after := "00000000-0000-0000-0000-000000000000"
	for {
		var n int
		cursor, step := after, ResealResult{}
		err := run.InTx(ctx, func(tx meta.Tx) error {
			cursor, step = after, ResealResult{}
			ptx, ok := postgres.Unwrap(tx)
			if !ok {
				return errForeignTx
			}
			qs := q.New(ptx)
			list, err := qs.FileLinksSealedAfter(ctx, q.FileLinksSealedAfterParams{After: after, Batch: int32(batch)}) //nolint:gosec // a batch size
			if err != nil {
				return err
			}
			n = len(list)
			for _, r := range list {
				cursor = r.ID
				sealed, changed, err := ring.Reseal(sealedColumn, secrets.Row(r.ID), r.SealedSecret)
				switch {
				case err != nil:
					step.Failed++
				case !changed:
					step.Current++
				default:
					if err := qs.FileLinkUpdateSealed(ctx, q.FileLinkUpdateSealedParams{ID: r.ID, Sealed: sealed}); err != nil {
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
