// Package workmem charges the memory a request's own work holds, a parse or a decode, to the replica's memory guard
// (architecture.md R-ARCH-005 step 4, Q-ARCH-1080). The guard's ticket of the request rides in its context; the formats and
// the avatar processor, which may not import the edge, charge it through this leaf. The standard library only.
package workmem

import "context"

// Charger is what charges a request's work memory: the request's ticket of the memory guard (httpserver.Ticket).
type Charger interface {
	// ChargeWork charges n bytes until release is called, waiting for room while the replica's memory is taken; it
	// returns the refusal of the request when no room comes in time, or the context's error.
	ChargeWork(ctx context.Context, n int64) (release func(), err error)
}

type key struct{}

// With returns ctx carrying c.
func With(ctx context.Context, c Charger) context.Context { return context.WithValue(ctx, key{}, c) }

// From returns the Charger of ctx, nil when it carries none.
func From(ctx context.Context) Charger {
	c, _ := ctx.Value(key{}).(Charger)
	return c
}

// Charge charges n bytes of work memory to the request of ctx (Charger.ChargeWork). Work outside a request, or on a
// replica without a guard, charges nothing.
func Charge(ctx context.Context, n int64) (release func(), err error) {
	if c := From(ctx); c != nil {
		return c.ChargeWork(ctx, n)
	}
	return func() {}, nil
}
