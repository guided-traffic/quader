package fixup

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

func init() {
	Register(Fixup{Name: "system-state", Order: OrderSystemState, Apply: rewriteSystemState})
}

// rewriteSystemState gives the restored installation a new Valkey keyspace and a new incarnation and records where it came
// from (R-BAK-022): entries of the old installation, including a shared Valkey's, are never read, and the target marker of
// the old lineage can be adopted by this one only through restored_from (R-BAK-002). installation_id stays. A platform restore
// (quader admin post-restore) comes from no backup: its restored_from names the incarnation the database had, without a backup ID
// (Q-ARCH-1543).
func rewriteSystemState(ctx context.Context, tx meta.Tx, env Env) error {
	qs, err := queries(tx)
	if err != nil {
		return err
	}
	set := func(key string, v any) error {
		b, err := json.Marshal(v)
		if err != nil {
			return err
		}
		return qs.RestoreSetSystemState(ctx, q.RestoreSetSystemStateParams{Key: key, Value: string(b)})
	}
	from := map[string]any{}
	if m := env.Manifest; m != nil {
		from["installationId"], from["incarnation"] = m.InstallationID, m.Incarnation
		from["backupId"], from["snapshotAt"] = string(m.BackupID), m.SnapshotAt.UTC().Format(time.RFC3339Nano)
	} else {
		for field, key := range map[string]string{"installationId": "installation_id", "incarnation": "incarnation"} {
			row, err := qs.GetSystemState(ctx, key)
			if err != nil {
				return fmt.Errorf("system_state %s: %w", key, err)
			}
			from[field] = row.Value
		}
		from["snapshotAt"] = env.RestoredTo.UTC().Format(time.RFC3339Nano)
	}
	if err := set("keyspace_id", env.NewKeyspaceID); err != nil {
		return err
	}
	if err := set("incarnation", env.NewIncarnation); err != nil {
		return err
	}
	return set("restored_from", from)
}
