package repokeys

import (
	"context"
	"errors"
)

// gated is a [Kind] whose generation costs processor time worth a wait: the gate has one place for each key made at once in the process.
// A kind without it, whose key costs next to nothing, never stands behind another's. Every gated kind shares one gate (generateGate), so
// whoever creates repositories of several formats at once waits for one place and never holds one while it waits for another.
type gated interface{ gate() chan struct{} }

// heldPlace is the context key of the gate whose place the context's owner holds.
type heldPlace struct{}

// errNoPlace is the answer of a write that comes to a first key and reserved no place for it. It is a fault of the program: a road to a
// creation, or to the switching on of a preset, that does not pass [ReservePlace].
var errNoPlace = errors.New("repokeys: the write that makes the first key of a repository reserved no place for it")

// holdsPlace reports whether ctx carries a place of the gate.
func holdsPlace(ctx context.Context, places chan struct{}) bool {
	held, _ := ctx.Value(heldPlace{}).(chan struct{})
	return held == places
}

// ReservePlace waits for the place the first key of a new repository of the format and class is made in, and returns the context that
// carries it and what gives it back, which the caller runs once its transaction has ended, on every way out. It runs before the creating
// transaction opens, so who waits holds neither a connection nor a lock, and who holds locks waits for no place (Q-REPO-234540). One place
// serves every key a creation makes, one after the other: a context that carries one gets no second. A repository without keys, or whose
// kind has no gate, needs none and gets ctx back. A caller whose context ends meanwhile gets that context's cause and no place.
func ReservePlace(ctx context.Context, format, class string) (context.Context, func(), error) {
	f, ok := Declared(format)
	if !ok || !f.hasKeys(class) {
		return ctx, func() {}, nil
	}
	g, ok := f.Kind.(gated)
	if !ok {
		return ctx, func() {}, nil
	}
	places := g.gate()
	if holdsPlace(ctx, places) {
		return ctx, func() {}, nil
	}
	if err := takePlace(ctx, places); err != nil {
		return ctx, func() {}, err
	}
	return context.WithValue(ctx, heldPlace{}, places), func() { <-places }, nil
}

// takePlace waits for a place of the gate. It is asked after the wait whether the context has ended: a place that came free at that moment
// is given back unused.
func takePlace(ctx context.Context, places chan struct{}) error {
	select {
	case places <- struct{}{}:
		if ctx.Err() == nil {
			return nil
		}
		<-places
	case <-ctx.Done():
	}
	return context.Cause(ctx)
}
