package kv

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/valkey-io/valkey-go"
)

// The counts of a Bastion's shared state (R-BAS-037, Q-BAS-78250): two sorted sets, the addresses under a block or a sign-in timeout by
// the end of it, and the callers a budget refused by the time of the last refusal. They only count: no request is decided by them.
// Whoever adds a way to lift a block removes its entry in the same transaction (ZREM), or the count stays high until the block would
// have ended.

// CountSet names one of the two sets.
type CountSet string

// The sets.
const (
	// CountBlocked holds the blocked addresses; a member's score is the end of its block in Unix milliseconds.
	CountBlocked CountSet = "blocked"
	// CountLimited holds the hashes of the refused callers; a member's score is the time of the refusal in Unix milliseconds.
	CountLimited CountSet = "limited"
)

// LimitedWindow is how long a refused caller counts as limited.
const LimitedWindow = 5 * time.Minute

// ErrCountRefused is returned when the server answered and refused a command of a count: the Valkey user may not use it, or the key
// holds something else. It says nothing about the availability of Valkey, so it does not count for the circuit breaker.
var ErrCountRefused = errors.New("valkey refuses the commands of a count")

func (s *BastionStore) countKey(set CountSet) (Key, error) {
	switch set {
	case CountBlocked:
		return s.v.formKeyTTL(countFamily, countFamily.maxTTL, string(set))
	case CountLimited:
		return s.v.formKeyTTL(countFamily, LimitedWindow, string(set))
	}
	return Key{}, fmt.Errorf("cluster: unknown count %q", set)
}

// entry are the commands that add a member to a set, or move its score up, never down, and renew the set's expiry.
func (k Key) entry(c valkey.Client, member string, at time.Time) []valkey.Completed {
	return []valkey.Completed{
		c.B().Arbitrary("ZADD").Keys(k.name).Args("GT", scoreOf(at), member).Build(),
		c.B().Expire().Key(k.name).Seconds(ceilSeconds(k.ttl)).Build(),
	}
}

// transact sends the commands build returns as one MULTI/EXEC and returns the last reply as a number, 0 where that is none. A reply
// of the server that refuses a command is [ErrCountRefused].
func (s *BastionStore) transact(ctx context.Context, build func(c valkey.Client) []valkey.Completed) (int64, error) {
	type reply struct {
		n       int64
		refused error
	}
	// The server's refusal of a command is a value, so that the circuit breaker takes the call for what it is, an answer; every other
	// failure stays the call's error.
	refused := func(err error) (reply, error) {
		if e, ok := valkey.IsValkeyErr(err); ok && (strings.HasPrefix(e.Error(), "NOPERM") || classify(err) == KindOther) {
			return reply{refused: err}, nil
		}
		return reply{}, err
	}
	r, err := execValue(ctx, s.v, "multi", func(ctx context.Context, c valkey.Client) (reply, error) {
		cmds := append(valkey.Commands{c.B().Multi().Build()}, build(c)...)
		res := c.DoMulti(ctx, append(cmds, c.B().Exec().Build())...)
		for _, r := range res[:len(res)-1] {
			if err := r.Error(); err != nil {
				return refused(err)
			}
		}
		out, err := res[len(res)-1].ToArray()
		if err != nil {
			return refused(err)
		}
		for _, m := range out {
			if err := m.Error(); err != nil && !valkey.IsValkeyNil(err) {
				return refused(err)
			}
		}
		if len(out) == 0 {
			return reply{}, errors.New("EXEC returned no reply")
		}
		n, _ := out[len(out)-1].AsInt64()
		return reply{n: n}, nil
	})
	if err == nil && r.refused != nil {
		return 0, fmt.Errorf("%w: %w", ErrCountRefused, r.refused)
	}
	return r.n, s.fail(ctx, err)
}

// MarkCounted is [BastionStore.Mark] that enters the address into the set of the blocked ones in the same transaction, until its end:
// an address blocked for two reasons counts once, until the later end. With [ErrCountRefused] nothing was stored; the caller then
// marks without the entry.
func (s *BastionStore) MarkCounted(ctx context.Context, kind MarkKind, addr, value string, ttl time.Duration, until time.Time) error {
	if s.v == nil {
		return errNoBastionClient
	}
	if ttl <= 0 {
		return errors.New("cluster: a mark needs a positive expiry")
	}
	if err := checkSize(value); err != nil {
		return err
	}
	k, err := s.markKey(kind, ttl, addr)
	if err != nil {
		return err
	}
	set, err := s.countKey(CountBlocked)
	if err != nil {
		return err
	}
	_, err = s.transact(ctx, func(c valkey.Client) []valkey.Completed {
		return append([]valkey.Completed{c.B().Set().Key(k.name).Value(value).Px(k.ttl).Build()}, set.entry(c, addr, until)...)
	})
	return err
}

// CountAdd enters a member into a set with its time.
func (s *BastionStore) CountAdd(ctx context.Context, set CountSet, member string, at time.Time) error {
	if s.v == nil {
		return errNoBastionClient
	}
	k, err := s.countKey(set)
	if err != nil {
		return err
	}
	_, err = s.transact(ctx, func(c valkey.Client) []valkey.Completed { return k.entry(c, member, at) })
	return err
}

// Count drops the members whose time is not after since and returns how many are left. The ZADD changes nothing, because its member
// is in no set: it makes the count fail where the user may count and not enter, which would otherwise read as a low number.
func (s *BastionStore) Count(ctx context.Context, set CountSet, since time.Time) (int64, error) {
	if s.v == nil {
		return 0, errNoBastionClient
	}
	k, err := s.countKey(set)
	if err != nil {
		return 0, err
	}
	return s.transact(ctx, func(c valkey.Client) []valkey.Completed {
		return []valkey.Completed{
			c.B().Arbitrary("ZADD").Keys(k.name).Args("XX", "0", "-").Build(),
			c.B().Arbitrary("ZREMRANGEBYSCORE").Keys(k.name).Args("-inf", scoreOf(since)).Build(),
			c.B().Arbitrary("ZCARD").Keys(k.name).Build(),
		}
	})
}
