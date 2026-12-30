// Package shared is the state the replicas of a Bastion may share when Valkey is configured and keep per
// replica when it is not (R-BAS-034, Q-BAS-11): the block list, the rate-limit and failed-authentication
// counters, the fetch locks, the sweep lease and the signed answer records. Its consumers (the guard, the
// engine, the cache sweeps) hold the interfaces below and never know which implementation runs; losing Valkey
// costs performance, never correctness (INV-3, R-BAS-034).
//
// [NewLocal] is the implementation without Valkey: it works per replica, with the rates and thresholds divided
// by the chart's replica count (bastion.replicas, Q-BAS-34), so the sum over replicas stays near the configured
// value. Work package 6 adds the Valkey implementation behind the same interfaces with the key families of
// R-BAS-034 (prefix quader-bastion:<valkey.key_prefix>:), degrading to a local one while Valkey is unavailable
// (quader_valkey_available 0, R-ARCH-031), and owns the tests of both.
//
// This package imports nothing of the main installation. The Valkey implementation may use the Valkey client
// of internal/cluster; that package is on the allow-list of the archtest rule for it (R-BAS-001, Q-BAS-51).
package shared

import (
	"context"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/iface"
)

// Rate is a token bucket: a sustained rate per second and a burst (R-BAS-035).
type Rate struct {
	PerSecond float64
	Burst     int
}

// Limiter holds the limiters of R-ARCH-034 under the names bastion.<name> (R-BAS-034): token buckets for the
// per-address request limits and sliding-window counters for the misses, the failed authentications and the
// refusals that lead to a block. The key is the client address (an IPv6 address counted as its /64, R-BAS-019).
type Limiter interface {
	// Allow takes one token of the bucket (name, key). It returns whether the request is admitted and, when
	// not, how long until a token is available. A refused request takes nothing (Q-BAS-127).
	Allow(ctx context.Context, name, key string, rate Rate) (ok bool, retryAfter time.Duration, err error)
	// Add counts one event in the sliding window of (name, key) and returns the number of events inside it,
	// this one included, in the units of the configured threshold: while the counters are per replica (no
	// Valkey, or Valkey unavailable) the replica's count is multiplied by [Limiter.Replicas], so a caller
	// compares the number with the configured value and the total over the replicas stays near it (Q-BAS-34).
	// The window is between one second and twelve hours; a shorter or longer one is held to that range
	// (the configuration refuses a longer one, Q-BAS-128).
	Add(ctx context.Context, name, key string, window time.Duration) (count int, err error)
	// AddIfWithin is Add for a limit: the event is counted only if the count, this event included, stays within
	// limit. A refused event takes nothing from the budget of the key, so a client slightly over its limit is
	// admitted up to the limit and not starved (Q-BAS-127). It returns whether the event was admitted and the
	// count with it, in the units of Add.
	AddIfWithin(ctx context.Context, name, key string, window time.Duration, limit int) (admitted bool, count int, err error)
	// Count returns the number of events inside the window without adding one, in the same units.
	Count(ctx context.Context, name, key string, window time.Duration) (count int, err error)
	// Replicas is bastion.replicas: the divisor the local forms apply (Q-BAS-34). The callers need not use
	// it; Allow, Add and Count have applied it.
	Replicas() int
}

// Block is an address on the block list.
type Block struct {
	Until time.Time
	// Level counts the blocks within 24 h, which doubles the duration up to the maximum (R-BAS-037).
	Level int
}

// BlockList is the list of blocked addresses (R-BAS-037). With Valkey a block holds on every replica at its
// next request.
type BlockList interface {
	// Blocked returns the block of an address, if it is blocked now.
	Blocked(ctx context.Context, addr string) (Block, bool, error)
	// Set blocks an address for the duration; level is the new level.
	// Nothing lifts a block before its end; what will has to take the address out of [Counts] in the same step.
	Set(ctx context.Context, addr string, d time.Duration, level int) error
	// Level returns the level of the address's most recent block within 24 h, 0 for none.
	Level(ctx context.Context, addr string) (int, error)
	// Size is the number of addresses blocked now (quader_bastion_blocked_addresses).
	Size(ctx context.Context) (int, error)
}

// Counts are the two figures of the shared state (R-BAS-037, Q-BAS-78250): the addresses under a block or a sign-in timeout, and the
// callers a budget refused within the last five minutes. They only count: no request is decided by them, and a note that fails
// changes nothing for a caller.
type Counts interface {
	// Blocked notes an address that a block among the counters holds until its end (the budget's). The blocks and timeouts of a
	// [BlockList] are noted by its Set, in the step that sets them.
	Blocked(ctx context.Context, addr string, until time.Time)
	// Limited notes a caller a budget refused now, by the hash of its subject, never by its name.
	Limited(ctx context.Context, subject string)
	// Now returns the last counts, read every five seconds; nil is not known: the state is not shared now, the last count failed, or
	// this replica holds a block it could not note.
	Now() (blocked, limited *int64)
	// Refresh reads both counts now, after it entered the blocks this replica could not note before; [Open] does so every five seconds.
	Refresh(ctx context.Context)
}

// FlightLock collapses concurrent fetches of one cache key across replicas (R-BAS-025, the FlightLock of
// R-ARCH-033 over the hex SHA-256 of the cache key, 30 s, extended by the holder). A lost lock or an
// unavailable Valkey only makes a replica fetch itself.
type FlightLock interface {
	// TryAcquire takes the lock; held is false when another holder has it. When Valkey cannot be asked, held is
	// true and err names why: the caller fetches itself, as the lock is an optimization (R-BAS-034).
	TryAcquire(ctx context.Context, keyHash string) (held bool, release func(), err error)
}

// SweepLease picks the one replica that sweeps a bucket (R-BAS-031, twice the sweep interval). Without Valkey,
// and while it is unavailable, every replica holds the lease and sweeps at a randomized interval, which is safe
// because a sweep only deletes.
type SweepLease interface {
	TryAcquire(ctx context.Context, ttl time.Duration) (held bool, release func(), err error)
}

// AnswerKind keys the families of signed answer records (R-BAS-034): ans:<kind>:<sha256 of the key>.
type AnswerKind string

// The kinds of stored answers.
const (
	AnswerCredential AnswerKind = "credential"
	AnswerShape      AnswerKind = "shape"
	AnswerURL        AnswerKind = "url"
	// AnswerPackage is a credential's shape on one package of a repository (R-BAS-084): ans:v1:package:<sha256 of the key>.
	AnswerPackage  AnswerKind = "package"
	AnswerNegative AnswerKind = "negative"
)

// AnswerStore keeps answer records (R-BAS-020, R-BAS-024, R-BAS-032): with Valkey, shared by the replicas;
// without, the replica's memory. The records are opaque to the caller. The Valkey form signs a record with
// cache.Signer under its kind and key on Put and verifies it on Get: a record that fails is not returned, is
// deleted and is counted (bad_signature), so a caller never sees what Valkey returned beyond a valid
// signature. The caller still judges the content (answers.State) whatever the store returns. A record signed
// is larger than the record by 65 bytes; one that does not fit the 1 KiB of R-ARCH-030 is refused by Put.
type AnswerStore interface {
	Get(ctx context.Context, kind AnswerKind, keyHash string) (record []byte, ok bool, err error)
	Put(ctx context.Context, kind AnswerKind, keyHash string, record []byte, ttl time.Duration) error
	// Swap is Put that returns the record it replaced, in one step: of concurrent swaps of one key by any replicas one finds none.
	// A replaced record that fails its signature is none, and is counted.
	Swap(ctx context.Context, kind AnswerKind, keyHash string, record []byte, ttl time.Duration) (old []byte, ok bool, err error)
	Delete(ctx context.Context, kind AnswerKind, keyHash string) error
}

// State bundles the shared state the Bastion's packages use.
type State struct {
	Limiter Limiter
	Blocks  BlockList
	// Timeouts is the list of the failed-authentication timeouts (R-BAS-036): the same mechanism as the block
	// list, a family of its own; the level is not used.
	Timeouts BlockList
	Flights  FlightLock
	Sweep    SweepLease
	// Catalogue is the lease of the one replica that syncs the public catalogue into a shared bucket (R-BAS-109); without Valkey every
	// replica holds it.
	Catalogue SweepLease
	Answers   AnswerStore
	// Bytes are the byte counters of the throughput (R-BAS-097).
	Bytes Bytes
	// Budget are the counters of the budgets of the Bastion's place (R-BAS-096): a subject's bytes per hour and day, its paced
	// bytes per slice, its transfers in progress and its block. They have the form of [Bytes] in a family of their own, whose
	// counters live up to two days.
	Budget Bytes
	// Counts are what the replicas that share the state hold together (R-BAS-037); nil without Valkey, where a replica's own figures
	// are the figures.
	Counts Counts
	// Shared reports whether the state is shared across replicas (Valkey configured and available).
	Shared func() bool

	// sharing says why the state is or is not shared (Sharing); nil derives it from Shared.
	sharing func() Sharing
}

// Sharing says how a replica counts its limits (R-BAS-136): the word of quader_bastion_shared_state and of the status's
// sharedState (R-BAS-137).
type Sharing = iface.Sharing

// The words of Sharing.
const (
	SharingShared      = iface.SharingShared
	SharingPerReplica  = iface.SharingPerReplica
	SharingUnavailable = iface.SharingUnavailable
	SharingRefused     = iface.SharingRefused
)

// Sharing returns how the replica counts its limits now.
func (s *State) Sharing() Sharing {
	switch {
	case s == nil:
		return SharingPerReplica
	case s.sharing != nil:
		return s.sharing()
	case s.Shared != nil && s.Shared():
		return SharingShared
	}
	return SharingPerReplica
}

// NewLocal returns the state without Valkey, for a Bastion of the given replica count (bastion.replicas).
// The clock is injectable for tests; nil means time.Now.
func NewLocal(replicas int, now func() time.Time) *State {
	if replicas < 1 {
		replicas = 1
	}
	if now == nil {
		now = time.Now
	}
	l := newLocal(replicas, now)
	return &State{
		Limiter: l, Blocks: newMemBlocks(now), Timeouts: newMemBlocks(now), Flights: newLocalFlights(),
		Sweep: localSweep{}, Catalogue: localSweep{}, Answers: newMemAnswers(now), Bytes: newLocalBytes(replicas, now), Budget: newLocalBytes(replicas, now), Shared: func() bool { return false },
	}
}
