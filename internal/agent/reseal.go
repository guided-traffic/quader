package agent

import (
	"context"

	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/secrets"
)

// ResealResult counts what a run of [Reseal] walked: the key resealed under the active key, already under it, or not opened with this
// replica's ring and left as it is.
type ResealResult struct{ Resealed, Current, Failed int64 }

// Reseal seals the endpoint's key of agent_settings.api_key under the active key of the ring (R-ARCH-021 rotation step 3), in one
// transaction that locks the row. No key, or a reference, is nothing to walk.
func Reseal(ctx context.Context, run meta.Runner, ring *secrets.KeyRing) (ResealResult, error) {
	var res ResealResult
	err := run.InTx(ctx, func(tx meta.Tx) error {
		res = ResealResult{}
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		sealed, err := qs.AgentSettingsSealed(ctx)
		if err != nil || sealed == "" {
			return err
		}
		next, changed, err := ring.Reseal(KeyColumn, secrets.Row(keyRow), sealed)
		switch {
		case err != nil:
			res.Failed++
		case !changed:
			res.Current++
		default:
			res.Resealed++
			return qs.AgentSettingsUpdateSealed(ctx, next)
		}
		return nil
	})
	return res, err
}
