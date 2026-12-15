package bastionmain

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The binding of a Bastion's host (R-BAS-057, Q-BAS-579): the handshake names the repository the default endpoint's host_roots bind
// the Bastion's host to, and host_roots are configuration, which a rollout changes without an act on the API. A replica that serves
// the interface compares the host_roots it starts with to the ones the database last recorded (system_state bound_hosts) and, when
// they differ, records them with endpoint.host_roots.changed in one transaction. The feed maps the event to a settings entry, so
// every Bastion asks for the handshake within one poll instead of keying the moved host's paths by the old repository until its
// handshake interval ends.

// BoundHostsOptions are what [RecordBoundHosts] needs.
type BoundHostsOptions struct {
	DB       meta.Runner
	Recorder audit.Recorder
	// Actor is the event's actor, the configuration's (system:configuration).
	Actor audit.Actor
	// Endpoint is the name of the default endpoint; Roots its host_roots, host to qualified repository name.
	Endpoint string
	Roots    map[string]string
}

// RecordBoundHosts records the default endpoint's host_roots when they differ from the ones the database holds, and reports whether
// they did. The row is locked for the comparison, so replicas that start together with the same new host_roots record one event.
func RecordBoundHosts(ctx context.Context, o BoundHostsOptions) (changed bool, err error) {
	after := o.Roots
	if after == nil {
		after = map[string]string{}
	}
	err = o.DB.InTx(ctx, func(tx meta.Tx) error {
		ptx, ok := postgres.Unwrap(tx)
		if !ok {
			return errNotPostgres
		}
		qs := q.New(ptx)
		if err := qs.BastionBoundHostsEnsure(ctx); err != nil {
			return err
		}
		raw, err := qs.BastionBoundHostsLock(ctx)
		if err != nil {
			return err
		}
		var before map[string]string
		if json.Unmarshal([]byte(raw), &before) != nil || before == nil {
			before = map[string]string{} // a value that does not read compares as no binding: recorded again, and the Bastions told
		}
		changed = !maps.Equal(before, after)
		if !changed {
			return nil
		}
		if err := qs.BastionBoundHostsSet(ctx, string(mustJSON(after))); err != nil {
			return err
		}
		return o.Recorder.RecordTx(ctx, tx, audit.Event{
			Type: audit.EventEndpointHostRootsChanged, Outcome: audit.Success, Actor: o.Actor,
			Details: mustJSON(map[string]any{"endpoint": o.Endpoint, "before": before, "after": after}),
		})
	})
	if err != nil {
		return false, fmt.Errorf("bastion: the bound hosts: %w", err)
	}
	return changed, nil
}
