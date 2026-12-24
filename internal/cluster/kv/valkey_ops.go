package kv

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/valkey-io/valkey-go"
)

// The methods below are the commands quader needs and no others (R-ARCH-031's
// list). Every call carries valkey.command_timeout, passes the circuit breaker,
// and returns [ErrUnavailable] without network I/O while Valkey cannot be used.
// There is no way to write a key without an expiry: a [Key] carries its own.
//
// They are unexported (Q-ARCH-16): what Valkey holds is never served and never
// a positive authorization decision, and the way to keep it so is that no
// package outside internal/cluster can read or write a Valkey key at all. Other
// packages get typed mechanisms (signals, change messages, rate-limit counters,
// flight locks and negative entries) whose code lives here. The integration tests reach
// the raw commands through valkey_integration.go, which only the integration
// build tag compiles.

// exec runs fn against the current client under the breaker and the command timeout; see [execValue].
func (v *Valkey) exec(ctx context.Context, command string, fn func(ctx context.Context, c valkey.Client) error) error {
	_, err := execValue(ctx, v, command, func(ctx context.Context, c valkey.Client) (struct{}, error) {
		return struct{}{}, fn(ctx, c)
	})
	return err
}

// execValue runs fn against the current client under the breaker and the command timeout and returns what fn returned. The call
// ends at valkey.command_timeout whatever the client library does (R-HA-057): fn runs in a goroutine of its own, and at the
// deadline the call returns the context's error while the library finishes the command on its own. valkey-go can hold a command
// past the context it was given: a command whose connection another caller's timeout closed is sent again on a new connection,
// and a command that needs a connection waits for the connection attempt another caller started, which ends at that caller's
// deadline, not at this one's (Q-HA-569). fn's results reach the caller only through its return values, so a command the call
// gave up writes nothing the caller reads.
func execValue[T any](ctx context.Context, v *Valkey, command string, fn func(ctx context.Context, c valkey.Client) (T, error)) (T, error) {
	var zero T
	c := v.current()
	if c == nil || v.isUnsupported() {
		return zero, ErrUnavailable
	}
	if !v.br.allow() {
		return zero, ErrUnavailable
	}
	callCtx, cancel := context.WithTimeout(ctx, v.cfg.CommandTimeout)
	defer cancel()
	start := time.Now()
	val, err := bounded(callCtx, func(ctx context.Context) (T, error) { return fn(ctx, c) })
	v.m.duration.WithLabelValues(command).Observe(time.Since(start).Seconds())

	kind := classify(err)
	if kind != kindNone && kind != kindCanceled {
		v.m.errors.WithLabelValues(string(kind)).Inc()
	}
	v.br.done(breakerOutcome(kind))
	switch kind {
	case kindNone:
		v.clearProbeFailure()
	case KindReadonly:
		v.leaveDemoted(c) // a single-address client looks for the primary again (valkey_endpoint.go)
	}
	if err != nil {
		return zero, err
	}
	return val, nil
}

// bounded runs fn in a goroutine of its own and returns its result, or the context's error once ctx is done. A result that is
// there when ctx ends is returned, so a command that ended at its deadline keeps its answer. The goroutine ends when fn returns.
func bounded[T any](ctx context.Context, fn func(ctx context.Context) (T, error)) (T, error) {
	type result struct {
		val T
		err error
	}
	done := make(chan result, 1) // the goroutine never waits for a caller that left
	go func() {
		val, err := fn(ctx)
		done <- result{val, err}
	}()
	select {
	case r := <-done:
		return r.val, r.err
	case <-ctx.Done():
		select {
		case r := <-done:
			return r.val, r.err
		default:
			var zero T
			return zero, ctx.Err()
		}
	}
}

func (v *Valkey) clearProbeFailure() {
	v.mu.RLock()
	failed := v.probeFailed != ""
	v.mu.RUnlock()
	if !failed {
		return
	}
	v.mu.Lock()
	v.probeFailed = ""
	v.mu.Unlock()
	v.reevaluate()
}

func checkSize(values ...string) error {
	for _, s := range values {
		if len(s) > MaxValueSize {
			return fmt.Errorf("%w (%d bytes)", ErrValueTooLarge, len(s))
		}
	}
	return nil
}

func validKey(k Key) error {
	if k.name == "" || k.ttl <= 0 {
		return errors.New("cluster: invalid key: form keys with Valkey.formKey")
	}
	return nil
}

// ping checks that the primary answers.
func (v *Valkey) ping(ctx context.Context) error {
	return v.exec(ctx, "ping", func(ctx context.Context, c valkey.Client) error {
		return c.Do(ctx, c.B().Ping().Build()).Error()
	})
}

// get returns the value of k; found is false when the key does not exist.
func (v *Valkey) get(ctx context.Context, k Key) (value string, found bool, err error) {
	if err := validKey(k); err != nil {
		return "", false, err
	}
	r, err := execValue(ctx, v, "get", func(ctx context.Context, c valkey.Client) (getReply, error) {
		return readGet(c.Do(ctx, c.B().Get().Key(k.name).Build()))
	})
	return r.value, r.found, err
}

// getReply is the reply of GET and of SET with GET: a key's value, or that there is none.
type getReply struct {
	value string
	found bool
}

func readGet(res valkey.ValkeyResult) (getReply, error) {
	s, err := res.ToString()
	if valkey.IsValkeyNil(err) {
		return getReply{}, nil
	}
	if err != nil {
		return getReply{}, err
	}
	return getReply{value: s, found: true}, nil
}

// set writes value under k with k's expiry.
func (v *Valkey) set(ctx context.Context, k Key, value string) error {
	if err := validKey(k); err != nil {
		return err
	}
	if err := checkSize(value); err != nil {
		return err
	}
	return v.exec(ctx, "set", func(ctx context.Context, c valkey.Client) error {
		return c.Do(ctx, c.B().Set().Key(k.name).Value(value).Px(k.ttl).Build()).Error()
	})
}

// setGet is set that returns the value it replaced, in one step; found is false when the key did not exist.
func (v *Valkey) setGet(ctx context.Context, k Key, value string) (old string, found bool, err error) {
	if err := validKey(k); err != nil {
		return "", false, err
	}
	if err := checkSize(value); err != nil {
		return "", false, err
	}
	r, err := execValue(ctx, v, "set", func(ctx context.Context, c valkey.Client) (getReply, error) {
		return readGet(c.Do(ctx, c.B().Set().Key(k.name).Value(value).Get().Px(k.ttl).Build()))
	})
	return r.value, r.found, err
}

// setNX writes value under k with k's expiry only if the key does not exist; ok
// reports whether it wrote.
func (v *Valkey) setNX(ctx context.Context, k Key, value string) (ok bool, err error) {
	if err := validKey(k); err != nil {
		return false, err
	}
	if err := checkSize(value); err != nil {
		return false, err
	}
	return execValue(ctx, v, "set", func(ctx context.Context, c valkey.Client) (bool, error) {
		err := c.Do(ctx, c.B().Set().Key(k.name).Value(value).Nx().Px(k.ttl).Build()).Error()
		if valkey.IsValkeyNil(err) {
			return false, nil
		}
		return err == nil, err
	})
}

// takeLock is setNX for a lock or a lease whose taker may leave while the SET is on its way (a pre-empted or abandoned fetch, a
// shutdown): token is unique to this call. The SET runs to its answer whatever ctx does, bounded by valkey.command_timeout as every
// call: a SET the server applies after its caller left would leave a key that no holder extends or releases, and every other taker
// would wait for its expiry (repositories-and-proxy.md Q-REPO-618). A key taken for a caller that has left is deleted again before
// takeLock returns, and given says so; taken is then false and err the context's. A caller whose context had ended sends nothing.
func (v *Valkey) takeLock(ctx context.Context, k Key, token string) (taken, given bool, err error) {
	if err := callerEnded(ctx); err != nil {
		return false, false, err
	}
	ok, err := v.setNX(context.WithoutCancel(ctx), k, token)
	if err != nil {
		return false, false, err
	}
	left := callerEnded(ctx)
	if left == nil || !ok {
		return ok && left == nil, false, left
	}
	// The caller left while its key was being taken: give it back. A DELIFEQ that fails leaves the key until it expires, as a
	// SET given up on at command_timeout does.
	given, _ = v.delIfEq(context.WithoutCancel(ctx), k, token)
	return false, given, left
}

// setIfEq replaces the value of k with value and renews k's expiry, only if the
// current value is old; ok reports whether it replaced. It is the extension of
// a lock held with value old.
func (v *Valkey) setIfEq(ctx context.Context, k Key, old, value string) (ok bool, err error) {
	if err := validKey(k); err != nil {
		return false, err
	}
	if err := checkSize(old, value); err != nil {
		return false, err
	}
	return execValue(ctx, v, "set", func(ctx context.Context, c valkey.Client) (bool, error) {
		err := c.Do(ctx, c.B().Set().Key(k.name).Value(value).Ifeq(old).Px(k.ttl).Build()).Error()
		if valkey.IsValkeyNil(err) {
			return false, nil
		}
		return err == nil, err
	})
}

// delIfEq deletes k only if its value is value; deleted reports whether it did.
// It is the release of a lock and the removal of a malformed value; the ACL
// user has no DEL (R-ARCH-031).
func (v *Valkey) delIfEq(ctx context.Context, k Key, value string) (deleted bool, err error) {
	if err := validKey(k); err != nil {
		return false, err
	}
	if err := checkSize(value); err != nil {
		return false, err
	}
	return execValue(ctx, v, "delifeq", func(ctx context.Context, c valkey.Client) (bool, error) {
		n, err := c.Do(ctx, c.B().Delifeq().Key(k.name).Value(value).Build()).AsInt64()
		if err != nil {
			return false, err
		}
		return n == 1, nil
	})
}

// incr increments the counter k and returns its new value. The first increment
// of a key sets k's expiry; later ones leave it, so a counter cannot be kept
// alive by traffic (the rule of R-ARCH-030 that Count of the rate-limit counters of
// R-ARCH-034 relies on; Take uses its own pipeline, valkey_ratelimit.go). INCR and EXPIRE run in one
// MULTI/EXEC.
func (v *Valkey) incr(ctx context.Context, k Key) (n int64, err error) {
	if err := validKey(k); err != nil {
		return 0, err
	}
	return execValue(ctx, v, "incr", func(ctx context.Context, c valkey.Client) (int64, error) {
		res := c.DoMulti(ctx,
			c.B().Multi().Build(),
			c.B().Incr().Key(k.name).Build(),
			c.B().Expire().Key(k.name).Seconds(ceilSeconds(k.ttl)).Nx().Build(),
			c.B().Exec().Build(),
		)
		for _, r := range res[:3] {
			if err := r.Error(); err != nil {
				return 0, err
			}
		}
		exec, err := res[3].ToArray()
		if err != nil {
			return 0, err
		}
		if len(exec) != 2 {
			return 0, fmt.Errorf("EXEC returned %d replies, want 2", len(exec))
		}
		return exec[0].AsInt64()
	})
}

func ceilSeconds(d time.Duration) int64 {
	return int64((d + time.Second - 1) / time.Second)
}

// publish sends msg on channel ch. Delivery is at most once: a subscriber that
// is not connected misses it, and correctness never depends on it (Q-ARCH-15).
func (v *Valkey) publish(ctx context.Context, ch Channel, msg string) error {
	if ch.name == "" {
		return errors.New("cluster: invalid channel: form channels with Valkey.channel")
	}
	if err := checkSize(msg); err != nil {
		return err
	}
	return v.exec(ctx, "publish", func(ctx context.Context, c valkey.Client) error {
		return c.Do(ctx, c.B().Publish().Channel(ch.name).Message(msg).Build()).Error()
	})
}
