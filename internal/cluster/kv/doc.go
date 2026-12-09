// Package kv is quader's Valkey client, the only code that talks to Valkey (R-ARCH-002, R-ARCH-031). It is the
// half of internal/cluster that the Bastion shares with the main installation: it imports no PostgreSQL driver
// and no other part of quader's state.
//
// The client has Sentinel discovery, TLS and ACL, a registry of key and channel families in which every key has
// an expiry, a Pub/Sub fast path that follows the primary, a circuit breaker and a degraded mode. Valkey is
// never the only copy of anything (INV-3): a caller that gets [ErrUnavailable] runs its fallback and carries on.
// Every mechanism exports a typed API and never a key or a raw command (Q-ARCH-16); the change log and the
// signals of internal/cluster reach their two channel families through [Valkey.PublishChange],
// [Valkey.SubscribeChanges], [Valkey.PublishSignal] and [Valkey.SubscribeSignals].
//
// Files are prefixed valkey_ or limiter: valkey.go (client, lifecycle, status), valkey_ops.go (the commands
// quader needs), valkey_keys.go (the registry), valkey_pubsub.go, valkey_bus.go (the channels of the change log
// and the signals), valkey_sentinel.go (discovery probe and startup classification), valkey_answer.go (the first
// answer and the access check of the first connection), valkey_breaker.go, valkey_errors.go, valkey_tls.go,
// valkey_auth.go, valkey_metrics.go, valkey_version.go, one valkey_<mechanism>.go per mechanism, and
// limiter*.go (the request limiters).
package kv
