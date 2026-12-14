package bad

import (
	"context"
	pp "runtime/pprof"
)

func label(ctx context.Context, repo string) {
	pp.Do(ctx, pp.Labels("repository", repo), func(context.Context) {})
	pp.SetGoroutineLabels(pp.WithLabels(ctx, pp.Labels("user", repo)))
}
