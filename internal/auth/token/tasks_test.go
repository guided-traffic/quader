package token

import (
	"context"
	"errors"
	"slices"
	"testing"
)

// TestR_AUTH_043_TheEndedTechnicalTokensGoInBatches: the cleanup takes the technical tokens without a secret batch by batch until one
// is not full. Rows it locked and kept do not make it run on, and an error or the end of its context stops it.
func TestR_AUTH_043_TheEndedTechnicalTokensGoInBatches(t *testing.T) {
	type batch struct {
		locked  int
		deleted int64
	}
	failed := errors.New("failed")
	for _, tc := range []struct {
		name    string
		batches []batch
		runs    int
		err     error
	}{
		{name: "none", batches: []batch{{0, 0}}, runs: 1},
		{name: "two full batches and the rest", batches: []batch{{3, 3}, {3, 3}, {1, 1}}, runs: 3},
		{name: "a kept one in a full batch", batches: []batch{{3, 2}, {1, 1}}, runs: 2},
		{name: "a full batch that all stay", batches: []batch{{3, 0}, {3, 0}}, runs: 1},
		{name: "an error", batches: []batch{{3, 3}}, runs: 2, err: failed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			runs, left := 0, slices.Clone(tc.batches)
			err := inBatches(context.Background(), 3, func() (int, int64, error) {
				runs++
				if len(left) == 0 {
					return 0, 0, failed
				}
				b := left[0]
				left = left[1:]
				return b.locked, b.deleted, nil
			})
			if !errors.Is(err, tc.err) || runs != tc.runs {
				t.Errorf("%d runs, %v; want %d, %v", runs, err, tc.runs, tc.err)
			}
		})
	}
	ctx, cancel := context.WithCancel(context.Background())
	runs := 0
	err := inBatches(ctx, 3, func() (int, int64, error) {
		runs++
		cancel()
		return 3, 3, nil
	})
	if !errors.Is(err, context.Canceled) || runs != 1 {
		t.Errorf("after the end of the context: %d runs, %v", runs, err)
	}
}
