package kv

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/valkey-io/valkey-go"
)

// The counters of what the main installation's replicas see a Bastion take (bastion.md R-BAS-9350, rules over_limits and
// over_throughput), added up over the replicas in windows of time. A key is bsign:v1:<measure>:<registration>:<index>, the index counting
// windows from the Unix epoch, so the replicas name the same window without asking each other. The commands are the limiters' and the
// throughput's: INCRBY and EXPIRE in MULTI/EXEC.

// MaxWindowTTL bounds a counter's life: two of the longest windows, an hour each.
const MaxWindowTTL = 2 * time.Hour

// WindowAdd is an addition to the counter of one window.
type WindowAdd struct {
	// Measure names what is counted and ID whose it is, the principal ID of a registration.
	Measure, ID string
	// Index counts windows of the length Window from the Unix epoch.
	Index  int64
	Window time.Duration
	N      int64
}

// WindowStore adds up, over the replicas, what each of them counted in a window.
type WindowStore struct{ v *Valkey }

// NewWindowStore returns the store over the main installation's Valkey. With a nil client every call returns [ErrUnavailable].
func NewWindowStore(v *Valkey) *WindowStore { return &WindowStore{v: v} }

// AddWindows makes the additions in one round trip and returns each counter after its own, in the order of adds. A counter lives two
// windows, at most [MaxWindowTTL]. After an error an addition may have arrived or not, so the caller never makes it again.
func (s *WindowStore) AddWindows(ctx context.Context, adds []WindowAdd) ([]int64, error) {
	if s == nil || s.v == nil {
		return nil, ErrUnavailable
	}
	if len(adds) == 0 {
		return nil, nil
	}
	keys := make([]Key, len(adds))
	for i, a := range adds {
		if a.Window <= 0 || a.Index < 0 || a.N <= 0 {
			return nil, errors.New("cluster: an addition needs a window, an index and a positive number")
		}
		k, err := s.v.formKeyTTL(windowFamily, min(2*a.Window, MaxWindowTTL), a.Measure, a.ID, strconv.FormatInt(a.Index, 10))
		if err != nil {
			return nil, s.fail(ctx, err)
		}
		keys[i] = k
	}
	out, err := execValue(ctx, s.v, "incrby", func(ctx context.Context, c valkey.Client) ([]int64, error) {
		cmds := make(valkey.Commands, 0, 2*len(adds)+2)
		cmds = append(cmds, c.B().Multi().Build())
		for i, a := range adds {
			cmds = append(cmds, c.B().Incrby().Key(keys[i].name).Increment(a.N).Build(),
				c.B().Expire().Key(keys[i].name).Seconds(ceilSeconds(keys[i].ttl)).Nx().Build())
		}
		res := c.DoMulti(ctx, append(cmds, c.B().Exec().Build())...)
		for _, r := range res[:len(res)-1] {
			if err := r.Error(); err != nil {
				return nil, err
			}
		}
		replies, err := res[len(res)-1].ToArray()
		if err != nil {
			return nil, err
		}
		if len(replies) != 2*len(adds) {
			return nil, fmt.Errorf("EXEC returned %d replies, want %d", len(replies), 2*len(adds))
		}
		sums := make([]int64, len(adds))
		for i := range sums {
			if sums[i], err = replies[2*i].AsInt64(); err != nil {
				return nil, err
			}
		}
		return sums, nil
	})
	if err != nil {
		return nil, s.fail(ctx, err)
	}
	return out, nil
}

func (s *WindowStore) fail(ctx context.Context, err error) error {
	if cerr := callerEnded(ctx); cerr != nil {
		return cerr
	}
	s.v.CountDegraded(MechanismBastionSigns)
	return err
}
