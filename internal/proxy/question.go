package proxy

import (
	"context"
	"net/http"
	"sync"
	"sync/atomic"
	"time"
)

// A question is a HEAD: a client's for a file the remote does not hold ([Engine.head], R-REPO-025), and that of a name ([RedirectNamer]).
// An upstream that takes none answers it with 405 or 501, and the question is then a GET whose body is not read (formats/generic.md
// R-GENERIC-021, Q-GENERIC-41830, repositories-and-proxy.md Q-REPO-233810):
//
//	HEAD x ──405, 501──▶ GET x ──2xx, 3xx──▶ its head answers the question; the body is closed unread
//	                       │                  the replica starts with the GET until the metadata period ends
//	                       └──any other──▶ the question's answer, as every status
//
// The refused HEAD says nothing of the file and nothing of the upstream's health: it counts toward no circuit and is no failed download.
// Each of the two requests is an exchange of the fetch: the egress rules, the credential, the pace and the caller's budget are those of
// every request. The question of a name follows redirects within the upstream's origin alone; the redirect of its GET that leaves the
// origin is then followed once with a HEAD, without a credential, as after a HEAD (Q-GENERIC-51, [fetcher.pastOrigin]).

// noHeadKey is an upstream of a repository: a change of the repository's URL is another upstream.
type noHeadKey struct {
	repo     int64
	upstream string
}

// noHeads is what a replica remembers of the upstreams that take no HEAD: until when each is asked with a GET at once.
type noHeads struct {
	mu    sync.Mutex
	until map[noHeadKey]time.Time
}

// maxNoHeads bounds the upstreams a replica remembers; above it the ended periods go, and with none ended all of them.
const maxNoHeads = 4096

func (n *noHeads) known(k noHeadKey, now time.Time) bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	return now.Before(n.until[k])
}

func (n *noHeads) learn(k noHeadKey, now time.Time, period time.Duration) {
	if period <= 0 {
		return
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if len(n.until) >= maxNoHeads {
		for k, t := range n.until {
			if !now.Before(t) {
				delete(n.until, k)
			}
		}
	}
	if n.until == nil || len(n.until) >= maxNoHeads {
		n.until = map[noHeadKey]time.Time{}
	}
	n.until[k] = now.Add(period)
}

// ask sends the fetch's request, and a HEAD as the picture above says.
func (f *fetcher) ask(ctx context.Context, req *http.Request) (*http.Response, context.CancelFunc, *atomic.Bool, error) {
	if req.Method != http.MethodHead {
		return f.send(ctx, req)
	}
	rem := f.rq.Remote
	k := noHeadKey{repo: rem.id, upstream: f.cl.Origin().String()}
	known := f.e.noHeads.known(k, f.e.now())
	if !known {
		resp, cancel, idle, err := f.send(ctx, req)
		if err != nil || (resp.StatusCode != http.StatusMethodNotAllowed && resp.StatusCode != http.StatusNotImplemented) {
			return resp, cancel, idle, err
		}
		_ = resp.Body.Close()
		cancel()
	}
	get := req.Clone(ctx)
	get.Method = http.MethodGet
	resp, cancel, idle, err := f.send(ctx, get)
	if err != nil {
		return resp, cancel, idle, err
	}
	_ = resp.Body.Close()
	resp.Body = http.NoBody
	if resp.Request != nil {
		// The adapter reads the answer as the HEAD's: its chain of redirects and its head.
		resp.Request = resp.Request.WithContext(resp.Request.Context())
		resp.Request.Method = http.MethodHead
	}
	if !known && resp.StatusCode >= 200 && resp.StatusCode < 400 {
		f.e.noHeads.learn(k, f.e.now(), time.Duration(rem.Settings.Cache.MetadataTTLSeconds)*time.Second)
	}
	return resp, cancel, idle, nil
}
