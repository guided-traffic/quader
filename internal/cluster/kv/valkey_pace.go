package kv

import (
	"context"
	"crypto/sha1" //nolint:gosec // G505: SHA-1 names a script in the server's script cache (EVALSHA); it protects nothing
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"sync"
	"time"

	"github.com/valkey-io/valkey-go"
)

// The pace of an upstream host (repositories-and-proxy.md R-REPO-3270): the paced remote repositories of one upstream host start, together
// and on every replica, at most as many upstream requests in any 60 seconds as the value they carry. The state of a host is one number, the
// time its next evenly spaced turn is free, moved on by the interval at every turn taken. A third of the value may start ahead of it after a
// pause:
//
//	value 6: two at once, then one every 15 s
//	turns     ▮▮              ▮              ▮              ▮
//	seconds   0               15             30             45             60
//
// Valkey runs a take as one script, so two replicas never take the same turn. The clock is the replica's, as the limiters' is. Without Valkey
// each replica keeps the state in its memory and takes its part of the value ([Pace]).

const (
	// paceWindow is the time a pace's value counts for.
	paceWindow = time.Minute
	// MaxPaceWait bounds how far ahead a take reserves its turn: the largest proxy.queue_timeout_seconds.
	MaxPaceWait = 10 * time.Minute
	// maxPaceTTL is the longest expiry of a host's state: the longest reservation, the turns ahead of it and the interval after it. A clock
	// that ran ahead on one replica holds a host back no longer.
	maxPaceTTL = MaxPaceWait + 3*paceWindow
	// paceHostsSwept is the number of hosts in the memory of a replica from which a take drops those whose turns are long free.
	paceHostsSwept = 256
)

// paceScript takes a turn (the arithmetic of [paceTake]).
//
// KEYS: the host's state. ARGV, all in microseconds: now in Unix time, the interval of the value, how far ahead of the free turn the take may
// start, the longest wait. Reply: {taken 1 or 0, the wait}. A take that would wait longer changes nothing.
const paceScript = `local now = tonumber(ARGV[1])
local interval = tonumber(ARGV[2])
local free = tonumber(redis.call('GET', KEYS[1]) or '0') or 0
local wait = math.max(0, free - tonumber(ARGV[3]) - now)
if wait > tonumber(ARGV[4]) then return {0, wait} end
free = math.max(free, now) + interval
redis.call('SET', KEYS[1], string.format('%.0f', free), 'PX', string.format('%.0f', math.ceil((free - now) / 1000) + 60000))
return {1, wait}
`

// paceScriptSHA names the script in the server's script cache.
var paceScriptSHA = func() string {
	sum := sha1.Sum([]byte(paceScript)) //nolint:gosec // G401: the script cache's name, see the import
	return hex.EncodeToString(sum[:])
}()

// PaceAsk is one upstream request that asks for its turn.
type PaceAsk struct {
	// Host is the upstream's host and port; the paced remotes that name the same one share its turns.
	Host string
	// PerMinute is the value of the remote that asks, at least 1.
	PerMinute int
	// Now is the replica's clock.
	Now time.Time
	// MaxWait is the longest the request waits for its turn, at most [MaxPaceWait]; 0 takes a turn that is free now or none.
	MaxWait time.Duration
	// Spare asks for a turn only while one more would be free at once after it: a background request, which never takes a client's.
	Spare bool
}

// PaceTurn is the answer to a [PaceAsk]: taken, to start after Wait, or not taken, when the turn is free only after Wait.
type PaceTurn struct {
	Taken bool
	Wait  time.Duration
}

// paceBucket is a value as the state's arithmetic uses it, in microseconds: interval lies between two evenly spaced turns, ahead is how far
// before the free turn a request may start.
type paceBucket struct{ interval, ahead int64 }

// bucketOf splits a value of n: a third of it, rounded up, may start at once after a pause, and the others are spread over the minute, so
// that no 60 seconds hold more than n. For a background request the turns ahead are one fewer, so a client's stays free; a value whose turns
// come one by one (1 to 3) gives it one that stood free for a whole interval, since no client asked for it then.
func bucketOf(n int, spare bool) paceBucket {
	n = max(1, n)
	atOnce := (n + 2) / 3
	spread := int64(max(1, n-atOnce))
	interval := (paceWindow.Microseconds() + spread - 1) / spread
	if spare {
		atOnce--
	}
	return paceBucket{interval: interval, ahead: int64(atOnce-1) * interval}
}

// paceTake is the step of a take: free is the host's state (0 for none), next the state after it.
func paceTake(free, now, maxWait int64, b paceBucket) (taken bool, wait, next int64) {
	wait = max(0, free-b.ahead-now)
	if wait > maxWait {
		return false, wait, free
	}
	return true, wait, max(free, now) + b.interval
}

// Pace hands out the turns of the upstream hosts.
type Pace struct {
	v        *Valkey
	replicas func() int

	mu   sync.Mutex
	free map[string]int64 // host -> the time its next evenly spaced turn is free, in Unix microseconds
}

// NewPace creates the turns' keeper over Valkey. Without one (v is nil or cannot be used) the replica keeps the turns in its memory, at the
// value divided by replicas, the live replicas that fill client misses, and at least one a minute; replicas nil is 1.
func NewPace(v *Valkey, replicas func() int) *Pace {
	if replicas == nil {
		replicas = func() int { return 1 }
	}
	return &Pace{v: v, replicas: replicas, free: map[string]int64{}}
}

// Take asks for a turn. The error is the caller's context alone: a Valkey that cannot be used is the replica's own state.
func (p *Pace) Take(ctx context.Context, a PaceAsk) (PaceTurn, error) {
	a.MaxWait = min(max(a.MaxWait, 0), MaxPaceWait)
	if p.v != nil {
		t, err := p.shared(ctx, a)
		if err == nil {
			return t, nil
		}
		if cerr := callerEnded(ctx); cerr != nil {
			return PaceTurn{}, cerr
		}
		p.v.CountDegraded(MechanismUpstreamPace)
	}
	return p.own(a), nil
}

// own is the take in the replica's memory.
func (p *Pace) own(a PaceAsk) PaceTurn {
	n := max(1, a.PerMinute/max(1, p.replicas()))
	now := a.Now.UnixMicro()
	p.mu.Lock()
	defer p.mu.Unlock()
	taken, wait, next := paceTake(p.free[a.Host], now, a.MaxWait.Microseconds(), bucketOf(n, a.Spare))
	if taken {
		if len(p.free) >= paceHostsSwept {
			for h, free := range p.free {
				if free+paceWindow.Microseconds() < now {
					delete(p.free, h)
				}
			}
		}
		p.free[a.Host] = next
	}
	return PaceTurn{Taken: taken, Wait: time.Duration(wait) * time.Microsecond}
}

// shared is the take in Valkey. A server that does not hold the script (NOSCRIPT) did nothing, and is sent its body, which loads it.
func (p *Pace) shared(ctx context.Context, a PaceAsk) (PaceTurn, error) {
	sum := sha256.Sum256([]byte(a.Host))
	k, err := p.v.formKey(paceFamily, hex.EncodeToString(sum[:]))
	if err != nil {
		return PaceTurn{}, err
	}
	b := bucketOf(a.PerMinute, a.Spare)
	args := []string{
		strconv.FormatInt(a.Now.UnixMicro(), 10), strconv.FormatInt(b.interval, 10), strconv.FormatInt(b.ahead, 10),
		strconv.FormatInt(a.MaxWait.Microseconds(), 10),
	}
	r, err := execValue(ctx, p.v, "evalsha", func(ctx context.Context, c valkey.Client) (paceReply, error) {
		return readTurn(c.Do(ctx, c.B().Evalsha().Sha1(paceScriptSHA).Numkeys(1).Key(k.name).Arg(args...).Build()))
	})
	if err == nil && r.noScript {
		r, err = execValue(ctx, p.v, "eval", func(ctx context.Context, c valkey.Client) (paceReply, error) {
			return readTurn(c.Do(ctx, c.B().Eval().Script(paceScript).Numkeys(1).Key(k.name).Arg(args...).Build()))
		})
	}
	return r.PaceTurn, err
}

// paceReply is a reply of the server: a turn, or that it does not hold the script, which is no failure of the server.
type paceReply struct {
	PaceTurn
	noScript bool
}

// readTurn reads the script's reply.
func readTurn(res valkey.ValkeyResult) (paceReply, error) {
	if ve, ok := valkey.IsValkeyErr(res.Error()); ok && ve.IsNoScript() {
		return paceReply{noScript: true}, nil
	}
	arr, err := res.ToArray()
	if err != nil {
		return paceReply{}, err
	}
	if len(arr) != 2 {
		return paceReply{}, fmt.Errorf("the pace returned %d values", len(arr))
	}
	taken, err := arr[0].AsInt64()
	wait, werr := arr[1].AsInt64()
	return paceReply{PaceTurn: PaceTurn{Taken: taken == 1, Wait: time.Duration(wait) * time.Microsecond}}, errors.Join(err, werr)
}
