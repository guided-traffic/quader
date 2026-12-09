// Package cluster is quader's gateway to everything the replicas share. It and
// internal/meta/postgres are the two packages that talk to PostgreSQL; the
// Valkey client is its subpackage internal/cluster/kv, the only code that talks
// to Valkey (R-ARCH-002, R-ARCH-031).
//
// Here are the parts that need PostgreSQL: the change log and its messages
// (changelog*.go), the signals (signal_*.go), the leases and locks (lease_*.go,
// locks.go), the replica registry (replica_*.go, scanner_*.go) and the areas a
// change is announced for (areas.go). Their Pub/Sub fast path is
// a [Bus], which kv.Valkey implements; Valkey is never the only copy of
// anything (INV-3), so each part runs on PostgreSQL alone when Valkey is down.
package cluster
