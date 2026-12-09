package cluster

import (
	"context"

	"github.com/guided-traffic/quader/internal/cluster/kv"
)

// Bus is what the change log and the signals need of Valkey: the Pub/Sub of
// their two channel families and its availability. Each method names its
// family, and the channel is formed inside internal/cluster/kv, so no
// implementation of Bus reaches a key or another channel (Q-ARCH-16,
// R-ARCH-030). *kv.Valkey implements it; tests use a fake. A nil Bus means
// "never available", which is what a replica without Valkey sees.
type Bus interface {
	// Available reports whether calls reach Valkey right now.
	Available() bool
	// PublishChange publishes a change message (R-ARCH-018).
	PublishChange(ctx context.Context, msg string) error
	// SubscribeChanges registers h for the change messages.
	SubscribeChanges(ctx context.Context, h kv.Handler) (cancel func(), err error)
	// PublishSignal publishes a signal of area (R-ARCH-018).
	PublishSignal(ctx context.Context, area, msg string) error
	// SubscribeSignals registers h for the signals of area.
	SubscribeSignals(ctx context.Context, area string, h kv.Handler) (cancel func(), err error)
	// OnSubscribed registers fn to run each time the Pub/Sub connection has
	// subscribed every wanted channel; reconnect is false the first time.
	OnSubscribed(fn func(reconnect bool))
	// CountDegraded records that a mechanism ran its fallback.
	CountDegraded(mechanism string)
}

var _ Bus = (*kv.Valkey)(nil)
