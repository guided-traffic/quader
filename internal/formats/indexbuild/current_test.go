package indexbuild

import (
	"context"
	"errors"
	"slices"
	"testing"
)

// catchUps records its calls in steps and answers them with errs in turn.
type catchUps struct {
	steps []string
	errs  []error
}

func (c *catchUps) CatchUp(context.Context) error {
	c.steps = append(c.steps, "catch up")
	if len(c.errs) == 0 {
		return nil
	}
	err := c.errs[0]
	c.errs = c.errs[1:]
	return err
}

// TestR_REPO_081_ABuildReadsItsRepositoryBetweenTwoCatchUps: the replica is caught up before the read and after it; a catch-up that fails
// ends the run, before the read or after it, and a read that fails or finds nothing to build is the last step. Unit tier, no data,
// microseconds.
func TestR_REPO_081_ABuildReadsItsRepositoryBetweenTwoCatchUps(t *testing.T) {
	failed := errors.New("failed")
	for name, tc := range map[string]struct {
		catchUps []error
		build    bool
		read     error
		want     error
		steps    []string
	}{
		"something to build":                {build: true, steps: []string{"catch up", "read", "catch up"}},
		"nothing to build":                  {steps: []string{"catch up", "read"}},
		"the read fails":                    {build: true, read: failed, want: failed, steps: []string{"catch up", "read"}},
		"the first catch-up fails":          {catchUps: []error{failed}, build: true, want: failed, steps: []string{"catch up"}},
		"the catch-up after the read fails": {catchUps: []error{nil, failed}, build: true, want: failed, steps: []string{"catch up", "read", "catch up"}},
	} {
		c := &catchUps{errs: tc.catchUps}
		err := ReadCurrent(t.Context(), c, func(context.Context) (bool, error) {
			c.steps = append(c.steps, "read")
			return tc.build, tc.read
		})
		if !errors.Is(err, tc.want) || !slices.Equal(c.steps, tc.steps) {
			t.Errorf("%s: %q and %v, want %q and %v", name, c.steps, err, tc.steps, tc.want)
		}
	}
}
