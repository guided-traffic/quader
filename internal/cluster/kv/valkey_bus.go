package kv

import "context"

// The channel families of R-ARCH-018: quader:<ks>:inv:v1 carries the change
// messages, quader:<ks>:sig:v1:<area> the signals. The change log and the
// signals of internal/cluster reach them only through the four methods below,
// which form the channel here and never hand one out (Q-ARCH-16).
var (
	changeChannels = registerChannelFamily("inv", 1)
	signalChannels = registerChannelFamily("sig", 1)
)

// PublishChange publishes a change message on the change channel
// (R-ARCH-018). Delivery is at most once (Q-ARCH-15).
func (v *Valkey) PublishChange(ctx context.Context, msg string) error {
	ch, err := v.channel(changeChannels)
	if err != nil {
		return err
	}
	return v.publish(ctx, ch, msg)
}

// SubscribeChanges registers h for the change channel and returns the
// function that removes it. It fails while the keyspace ID is unknown.
func (v *Valkey) SubscribeChanges(ctx context.Context, h Handler) (cancel func(), err error) {
	ch, err := v.channel(changeChannels)
	if err != nil {
		return nil, err
	}
	return v.subscribe(ctx, ch, h)
}

// PublishSignal publishes msg on the signal channel of area (R-ARCH-018). The
// area is an identifier, never a raw name (R-ARCH-030).
func (v *Valkey) PublishSignal(ctx context.Context, area, msg string) error {
	ch, err := v.channel(signalChannels, area)
	if err != nil {
		return err
	}
	return v.publish(ctx, ch, msg)
}

// SubscribeSignals registers h for the signal channel of area and returns the
// function that removes it.
func (v *Valkey) SubscribeSignals(ctx context.Context, area string, h Handler) (cancel func(), err error) {
	ch, err := v.channel(signalChannels, area)
	if err != nil {
		return nil, err
	}
	return v.subscribe(ctx, ch, h)
}
