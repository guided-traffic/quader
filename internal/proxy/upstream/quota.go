package upstream

import (
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/mirror/quota"
)

// QuotaOf reads what an answer says is left of the upstream's rate limit (repositories-and-proxy.md R-REPO-054, Q-REPO-38640): the
// structured field RateLimit with the quotas of RateLimit-Policy, of several policies the one that asks for the most patience; else
// RateLimit-Remaining, else X-RateLimit-Remaining, each with its Limit and Reset. ok is false where the answer names no remaining count,
// and where what it names is no limit: a negative count, a limit of 0 or below. now is the clock a reset named as a time is read against.
func QuotaOf(h http.Header, now time.Time) (q quota.Quota, ok bool) {
	policies := limitPolicies(h.Get("RateLimit-Policy"))
	for _, p := range limitPolicies(h.Get("RateLimit")) {
		one := quota.Quota{Remaining: p.r, Reset: secondsOf(max(0, p.t))}
		limited := p.r >= 0
		for _, named := range policies {
			if named.q >= 0 && slices.Contains(named.names, p.names[0]) {
				one.Limit, one.Window, limited = named.q, secondsOf(max(0, named.w)), limited && named.q > 0
			}
		}
		if !limited {
			continue
		}
		if ok {
			one = q.Tighter(one)
		}
		q, ok = one, true
	}
	if ok {
		return q, true
	}
	for _, prefix := range []string{"RateLimit-", "X-RateLimit-"} {
		remaining, said := QuotaRemaining(h.Get(prefix + "Remaining"))
		if !said {
			continue
		}
		limit, limited := h.Get(prefix+"Limit"), false
		if q.Limit, limited = QuotaRemaining(limit); remaining < 0 || limited && q.Limit <= 0 {
			return quota.Quota{}, false
		}
		q.Remaining, q.Window = remaining, windowOf(limit)
		if q.Window == 0 {
			q.Window = windowOf(h.Get(prefix + "Remaining"))
		}
		if d, named := resetOf(h, now); named {
			q.Reset = d
		}
		return q, true
	}
	return quota.Quota{}, false
}

// windowOf is the parameter w of a count, the seconds of its window ("100;w=21600"), 0 for none.
func windowOf(v string) time.Duration {
	for _, p := range strings.Split(v, ";")[1:] {
		if k, val, _ := strings.Cut(p, "="); strings.TrimSpace(k) == "w" {
			val, _, _ = strings.Cut(val, ",") // of several policies in one header the first
			if n, err := strconv.ParseInt(strings.TrimSpace(val), 10, 64); err == nil && n > 0 {
				return secondsOf(n)
			}
		}
	}
	return 0
}

// limitPolicy is a member of the structured fields RateLimit and RateLimit-Policy of the IETF draft: a policy by its name, and by
// the bare strings behind it (huggingface.co names the bucket there: `"fixed window";"api";q=500;w=300`), with its remaining count r, its seconds to the renewal t, its limit q and its window w, each -1 where the member does not say.
type limitPolicy struct {
	names      []string
	r, t, q, w int64
}

// limitPolicies reads the policies of a structured field RateLimit or RateLimit-Policy; a parameter that is no non-negative integer
// counts as absent.
func limitPolicies(v string) []limitPolicy {
	var out []limitPolicy
	for _, member := range splitOutsideQuotes(v, ',') {
		parts := splitOutsideQuotes(member, ';') // the first part is the policy's name
		p := limitPolicy{names: []string{strings.TrimSpace(parts[0])}, r: -1, t: -1, q: -1, w: -1}
		for _, param := range parts[1:] {
			k, val, valued := strings.Cut(param, "=")
			if !valued {
				p.names = append(p.names, strings.TrimSpace(param))
				continue
			}
			n, err := strconv.ParseInt(strings.TrimSpace(val), 10, 64)
			if err != nil || n < 0 {
				continue
			}
			switch strings.TrimSpace(k) {
			case "r":
				p.r = n
			case "t":
				p.t = n
			case "q":
				p.q = n
			case "w":
				p.w = n
			}
		}
		out = append(out, p)
	}
	return out
}
