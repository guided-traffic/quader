package cvd

import "context"

// ReadContext is the context of a read of the members under b.
func ReadContext(ctx context.Context, b Bounds) (context.Context, context.CancelFunc) {
	return b.context(ctx)
}
