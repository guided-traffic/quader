package proxy

import (
	"context"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
)

func TestR_REPO_040_ARepositorysShareIsCappedAtAQuarterOfTheReplicasLimit(t *testing.T) {
	t.Run("the share is ceil(budget / n), at most max(1, limit / 4)", func(t *testing.T) {
		for _, tc := range []struct{ limit, n, budget, want int }{
			{256, 1, 64, 64},   // the defaults: the cap is today's default share
			{256, 1, 4096, 64}, // the largest budget a repository accepts
			{256, 1, 65, 64},
			{256, 2, 4096, 64},
			{256, 2, 100, 50}, // below the cap the budget's share stands
			{256, 1, 1, 1},
			{10, 1, 8, 2},
			{3, 1, 8, 1}, // a replica below 4 slots still gives every repository one
			{1, 1, 1, 1},
		} {
			s := newSlots(tc.limit, func() int { return tc.n })
			if got := s.repoLimit(tc.budget); got != tc.want {
				t.Errorf("limit %d, n %d, budget %d: share %d, want %d", tc.limit, tc.n, tc.budget, got, tc.want)
			}
		}
	})
	t.Run("one repository with the largest budget leaves three quarters of the replica to the others", func(t *testing.T) {
		ctx := context.Background()
		s := newSlots(8, nil)
		var holds []*slotHold
		for range 2 {
			h, _, err := s.acquire(ctx, 1, 4096, time.Second)
			if err != nil {
				t.Fatal(err)
			}
			holds = append(holds, h)
		}
		_, _, err := s.acquire(ctx, 1, 4096, 50*time.Millisecond)
		if ee, ok := errs.As(err); !ok || ee.Code != errs.CodeFetchQueueTimeout {
			t.Fatalf("a third fetch of the repository: %v, want %s at the cap of 8 / 4", err, errs.CodeFetchQueueTimeout)
		}
		for repo := int64(2); repo <= 7; repo++ {
			h, wait, err := s.acquire(ctx, repo, 64, time.Second)
			if err != nil || wait > 50*time.Millisecond {
				t.Fatalf("repository %d waited %v: %v", repo, wait, err)
			}
			holds = append(holds, h)
		}
		if got := s.held(); got != 8 {
			t.Fatalf("held = %d, want the replica's 8", got)
		}
		for _, h := range holds {
			h.release()
		}
		emptySlots(t, s)
	})
}
