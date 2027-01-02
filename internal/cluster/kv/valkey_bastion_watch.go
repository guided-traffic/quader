package kv

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/valkey-io/valkey-go"
)

// The counters of what the main installation's replicas see a Bastion do (bastion.md R-BAS-9350, the rules that count in windows), added
// up over the replicas in windows of time. A key is bsign:v1:<measure>:<registration>:<index>, the index counting
// windows from the Unix epoch, so the replicas name the same window without asking each other. The commands are INCRBY, EXPIRE
// and GET in MULTI/EXEC.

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

// WindowRead names a window whose counter is read without an addition.
type WindowRead struct {
	Measure, ID string
	Index       int64
}

// WindowStore adds up, over the replicas, what each of them counted in a window.
type WindowStore struct{ v *Valkey }

// NewWindowStore returns the store over the main installation's Valkey. With a nil client every call returns [ErrUnavailable].
func NewWindowStore(v *Valkey) *WindowStore { return &WindowStore{v: v} }

// AddWindows makes the additions and then the reads in one round trip and returns each counter after its own addition and the counters
// read, 0 for one that is not there, in the order of adds and of reads. A counter lives two windows, at most [MaxWindowTTL]. After an error
// an addition may have arrived or not, so the caller never makes it again.
func (s *WindowStore) AddWindows(ctx context.Context, adds []WindowAdd, reads []WindowRead) (sums, values []int64, err error) {
	if s == nil || s.v == nil {
		return nil, nil, ErrUnavailable
	}
	if len(adds)+len(reads) == 0 {
		return nil, nil, nil
	}
	keys := make([]Key, len(adds))
	for i, a := range adds {
		if a.Window <= 0 || a.Index < 0 || a.N <= 0 {
			return nil, nil, errors.New("cluster: an addition needs a window, an index and a positive number")
		}
		k, err := s.v.formKeyTTL(windowFamily, min(2*a.Window, MaxWindowTTL), a.Measure, a.ID, strconv.FormatInt(a.Index, 10))
		if err != nil {
			return nil, nil, s.fail(ctx, err)
		}
		keys[i] = k
	}
	asked := make([]Key, len(reads))
	for i, r := range reads {
		if asked[i], err = s.v.formKeyTTL(windowFamily, MaxWindowTTL, r.Measure, r.ID, strconv.FormatInt(r.Index, 10)); err != nil {
			return nil, nil, s.fail(ctx, err)
		}
	}
	out, err := execValue(ctx, s.v, "incrby", func(ctx context.Context, c valkey.Client) ([]int64, error) {
		cmds := make(valkey.Commands, 0, 2*len(adds)+len(reads)+2)
		cmds = append(cmds, c.B().Multi().Build())
		for i, a := range adds {
			cmds = append(cmds, c.B().Incrby().Key(keys[i].name).Increment(a.N).Build(),
				c.B().Expire().Key(keys[i].name).Seconds(ceilSeconds(keys[i].ttl)).Nx().Build())
		}
		for _, k := range asked {
			cmds = append(cmds, c.B().Get().Key(k.name).Build())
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
		if want := 2*len(adds) + len(reads); len(replies) != want {
			return nil, fmt.Errorf("EXEC returned %d replies, want %d", len(replies), want)
		}
		got := make([]int64, len(adds)+len(reads))
		for i := range got {
			at := 2 * i
			if i >= len(adds) {
				at = len(adds) + i
			}
			if got[i], err = replies[at].AsInt64(); err != nil && !valkey.IsValkeyNil(err) {
				return nil, err
			}
		}
		return got, nil
	})
	if err != nil {
		return nil, nil, s.fail(ctx, err)
	}
	return out[:len(adds)], out[len(adds):], nil
}

func (s *WindowStore) fail(ctx context.Context, err error) error {
	if cerr := callerEnded(ctx); cerr != nil {
		return cerr
	}
	s.v.CountDegraded(MechanismBastionSigns)
	return err
}
