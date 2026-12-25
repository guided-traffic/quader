package proxy

import (
	"strconv"
	"strings"
	"time"
)

// CacheStatus is what the engine reports of how a response came about, rendered as
// the Cache-Status header of RFC 9211 with the cache name `quader` (R-REPO-047).
type CacheStatus struct {
	// Hit: served from the cache without asking, or after a failed ask.
	Hit bool
	// Stale: served beyond its period.
	Stale bool
	// Stored: this response's fetch stored an entry.
	Stored bool
	// Negative: answered 404 from a negative entry.
	Negative bool
	// Collapsed: the response came from another request's fetch, on this replica or
	// another.
	Collapsed bool
	// Forwarded is "uri-miss" for a request the cache could not answer and "stale"
	// for one it answered stale and revalidated; "" when nothing was forwarded.
	Forwarded string
	// FwdStatus is the upstream status of a forwarded request, 0 when there was no
	// response.
	FwdStatus int
	// TTL is the remaining freshness of a fresh hit; a negative value says the item has
	// none (an artifact never expires) and leaves the parameter out.
	TTL time.Duration
	// Detail is "served-stale", "negative", "stale-budget", "stale-pace", "upstream-gone", "shared", "refused", or "".
	Detail string
}

// The detail values.
const (
	detailServedStale = "served-stale"
	detailNegative    = "negative"
	// detailStaleBudget is an expired document served because the caller's upstream budget is used up (R-LIM-022).
	detailStaleBudget = "stale-budget"
	// detailStalePace is an expired document served because the remote's pace had no turn for its refresh (R-REPO-3270).
	detailStalePace = "stale-pace"
	// detailUpstreamGone is a stored document served because the upstream deleted it: the cache keeps what it holds (R-REPO-029,
	// Q-REPO-494).
	detailUpstreamGone = "upstream-gone"
	// detailShared is an artifact stored by linking content the cache held under another path of the repository, without asking
	// the upstream (Q-OCI-280).
	detailShared = "shared"
	// detailRefused is the refusal of what the upstream sent, which this replica remembers (Q-REPO-744).
	detailRefused = "refused"
)

// Header renders the status:
//
//	quader; hit; ttl=300
//	quader; fwd=uri-miss; fwd-status=200; stored
//	quader; fwd=stale; fwd-status=304
//	quader; fwd=stale; fwd-status=503; detail=served-stale
//	quader; hit; detail=negative
//	quader; hit; detail=refused
//	quader; hit; detail=stale-pace
//	quader; hit; detail=upstream-gone
//	quader; fwd=stale; fwd-status=404; detail=upstream-gone
//	quader; hit; ttl=300; collapsed
//	quader; hit; stored; detail=shared
func (c CacheStatus) Header() string {
	var b strings.Builder
	b.WriteString("quader")
	if c.Hit {
		b.WriteString("; hit")
		if c.Detail == "" && !c.Stale && c.TTL >= 0 {
			b.WriteString("; ttl=")
			b.WriteString(strconv.FormatInt(max(0, int64(c.TTL/time.Second)), 10))
		}
	}
	if c.Forwarded != "" {
		b.WriteString("; fwd=")
		b.WriteString(c.Forwarded)
		if c.FwdStatus > 0 {
			b.WriteString("; fwd-status=")
			b.WriteString(strconv.Itoa(c.FwdStatus))
		}
	}
	if c.Stored {
		b.WriteString("; stored")
	}
	if c.Detail != "" {
		b.WriteString("; detail=")
		b.WriteString(c.Detail)
	}
	if c.Collapsed {
		b.WriteString("; collapsed")
	}
	return b.String()
}

// hitStatus is a fresh hit.
func hitStatus(ttl time.Duration) CacheStatus { return CacheStatus{Hit: true, TTL: max(ttl, 0)} }

// servedStale is a stored entry served without asking the upstream (offline, circuit
// open, no right to fill): a hit that says it is stale.
func servedStale() CacheStatus {
	return CacheStatus{Hit: true, Stale: true, Detail: detailServedStale}
}

// servedGone is a stored document the upstream deleted, served without asking it again while its negative entry stands.
func servedGone() CacheStatus {
	return CacheStatus{Hit: true, Stale: true, Detail: detailUpstreamGone}
}

// goneAfterAsking is a stored document served because the upstream answered 404 or 410 for it just now.
func goneAfterAsking(status int) CacheStatus {
	return CacheStatus{Stale: true, Forwarded: "stale", FwdStatus: status, Detail: detailUpstreamGone}
}

// staleAfterFailure is a stored entry served because the refresh failed or ran past
// the refresh timeout; status is the upstream's, 0 when it gave none.
func staleAfterFailure(status int) CacheStatus {
	return CacheStatus{Stale: true, Forwarded: "stale", FwdStatus: status, Detail: detailServedStale}
}
