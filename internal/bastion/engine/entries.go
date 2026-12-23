package engine

import (
	"context"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/answers"
	"github.com/guided-traffic/quader/internal/bastion/cache"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastion/mainclient"
	"github.com/guided-traffic/quader/internal/hopmark"
)

// computeKey sets the cache key of the request (R-BAS-018): the path and query exactly as received, and the
// normalized values, as the main installation receives them, of the request headers its Vary named for that target.
func (e *engine) computeKey(q *rq) {
	q.baseKey = q.target
	q.cacheKey = e.keyFor(q.baseKey, q.sentHeader())
}

// sentHeader is what of the caller's header a forward carries (mainclient.ForwardedHeader). A key holds these values and not the
// caller's own: a header the forward leaves out had no part in the answer, so it must not choose who is served it.
func (q *rq) sentHeader() http.Header {
	if q.sent == nil {
		q.sent = mainclient.ForwardedHeader(q.r.Header, false)
	}
	return q.sent
}

// marked reports whether the request carries loop marks (R-REPO-025). The main installation answers its own mark with the class
// pass, and such an answer says nothing about what a caller without the mark receives.
func (q *rq) marked() bool { return q.sentHeader().Get(hopmark.Header) != "" }

func (e *engine) keyFor(base string, h http.Header) string {
	names, ok := e.vary.get(base)
	if !ok || len(names) == 0 {
		return base
	}
	var b strings.Builder
	b.WriteString(base)
	for _, n := range names {
		b.WriteString("\x00")
		b.WriteString(strings.ToLower(n))
		b.WriteString("=")
		b.WriteString(normalizeValues(h.Values(n)))
	}
	return b.String()
}

// normalizeValues lower-cases a header's values and removes the white space around the list separators, so
// that two spellings of one value share an entry. The order of a list is kept: it carries preference.
func normalizeValues(vals []string) string {
	var parts []string
	for _, v := range vals {
		for _, p := range strings.Split(v, ",") {
			if p = strings.ToLower(strings.TrimSpace(p)); p != "" {
				parts = append(parts, strings.ReplaceAll(p, " ", ""))
			}
		}
	}
	return strings.Join(parts, ",")
}

// varyNames reads the Vary header of a response. keep is false when the response varies by something the
// Bastion cannot key on: Vary: *, a credential or a cookie.
func varyNames(h http.Header) (names []string, keep bool) {
	seen := map[string]bool{}
	for _, v := range h.Values("Vary") {
		for _, n := range strings.Split(v, ",") {
			n = http.CanonicalHeaderKey(strings.TrimSpace(n))
			switch n {
			case "":
				continue
			case "*", "Authorization", "Cookie", "X-Nuget-Apikey":
				return nil, false
			}
			if !seen[n] {
				seen[n] = true
				names = append(names, n)
			}
		}
	}
	slices.Sort(names)
	return names, true
}

// learnVary registers the Vary of a 200 for the request's target and sets the cache key the response is kept under. A response of
// every full reader states the target's names; a document filtered for its caller only adds to them, so one caller's answer never
// merges what another's told apart. A response that varies by what the Bastion cannot key on teaches nothing and is not kept.
func (e *engine) learnVary(q *rq, class iface.Class, h http.Header) {
	names, keep := varyNames(h)
	if !keep {
		return
	}
	if class != iface.ClassPrivate {
		e.vary.put(q.baseKey, names, 0)
	} else if len(names) > 0 {
		known, _ := e.vary.get(q.baseKey)
		names = slices.Concat(names, known)
		slices.Sort(names)
		e.vary.put(q.baseKey, slices.Compact(names), 0)
	}
	q.cacheKey = e.keyFor(q.baseKey, q.sentHeader())
}

// loadEntry finds the entry of a cache key through the cache (R-BAS-031, R-BAS-032): the signature is verified
// there, an entry that fails it or whose bytes are gone is deleted and counted there, and every other failure
// of the backend is counted there and is a miss here (R-BAS-030).
func (e *engine) loadEntry(ctx context.Context, key string) (cache.Entry, bool) {
	ent, _, err := e.d.Cache.LookupEntry(ctx, key)
	return ent, err == nil
}

// saveEntry writes the signed entry of a cache key; the cache counts a failure. An entry kept under a key that carries
// the values of the Vary headers is also written under its base, the key without them (rq.baseKey): the names of a
// target's Vary are learned per replica, and a replica that has not learned them yet finds the names in the entry at the
// base (see learnVaryFromCache) and then the entry under the full key, so a document one replica kept is a hit on every
// replica that shares the backend (R-BAS-023, R-BAS-049).
//
// The base is the caller's to give and never read off the key: the target of a grant's read or of a xorb's source holds a mark of
// its own after a NUL, and its bytes must not land at the plain path, which a client can name.
func (e *engine) saveEntry(ctx context.Context, base, key string, ent cache.Entry) error {
	err := e.d.Cache.StoreEntry(ctx, key, ent)
	if key != base && err == nil {
		_ = e.d.Cache.StoreEntry(ctx, base, ent)
	}
	return err
}

// learnVaryFromCache teaches this replica the Vary names of the request's target from the entry at the plain key, which
// a replica that kept the response wrote (saveEntry), and recomputes the cache key. It does nothing for a target whose
// names are known.
func (e *engine) learnVaryFromCache(ctx context.Context, q *rq) {
	if _, known := e.vary.get(q.baseKey); known {
		return
	}
	ent, ok := e.loadEntry(ctx, q.baseKey)
	if !ok {
		return
	}
	names, keep := varyNames(ent.Header)
	if !keep {
		return
	}
	e.vary.put(q.baseKey, names, 0)
	e.computeKey(q)
}

// dropEntry removes an entry; the bytes stay for the sweep, other entries may point at them.
func (e *engine) dropEntry(ctx context.Context, key string) {
	_ = e.d.Cache.DeleteEntry(ctx, key)
}

// fresh reports whether an entry may be served without a request (R-BAS-022, R-BAS-023): the revalidation
// period has not passed and no feed entry that names the entry's repository (or every permission answer) was
// received after validatedAt - 15 s.
func (e *engine) fresh(ent cache.Entry) bool {
	after := e.cfg.Cache.ArtifactRevalidateAfter
	if ent.Kind == cache.EntryDocument {
		after = e.cfg.Cache.MetadataRevalidateAfter
	}
	return e.freshFor(ent.ValidatedAt, ent.Repository, after)
}

// freshFor reports whether what was validated at validatedAt for a repository may be served without a request: the period has
// not passed and no feed entry that names the repository (or every permission answer) was received after validatedAt - 15 s. It
// judges a cache entry and the anonymous caller's copy of a document alike (R-BAS-023, R-BAS-094).
func (e *engine) freshFor(validatedAt time.Time, repo string, period time.Duration) bool {
	st := answers.State{
		Now: e.now(), Period: period, Log: e.d.Link.Feed(),
		// The history rule belongs to answers; an entry is judged by the period and the feed entries only.
		HistoryStart: validatedAt.Add(-answers.SkewMargin - time.Second),
	}
	return st.Usable(answers.Answer{Kind: answers.URL, ObtainedAt: validatedAt, Repository: repo})
}

// withdrawn reports whether a content entry of the feed names the entry's repository and was received after
// validatedAt - 15 s: the main installation changed what the repository holds after the entry was validated. It
// holds whether or not the main installation is reachable (R-BAS-022, R-BAS-027).
func (e *engine) withdrawn(ent cache.Entry) bool {
	return e.d.Link.Feed().ContentSince(ent.Repository, ent.ValidatedAt.Add(-answers.SkewMargin))
}

// entrySource is the source of a cache entry's bytes: the cache's verified read, which withholds the last
// 64 KiB until the SHA-256 and the length equal the entry's and, on a mismatch, deletes the object and the
// entry and fails the read with cache.ErrCorrupt (R-BAS-032).
func (e *engine) entrySource(ctx context.Context, key string, ent cache.Entry) *source {
	return &source{
		size: ent.Size, header: ent.Header, etag: entryETag(ent), lastModified: ent.Header.Get("Last-Modified"),
		open: func(c context.Context) (io.ReadCloser, error) {
			rc, err := e.d.Cache.Open(c, key, ent)
			if err != nil {
				return nil, err
			}
			e.d.Cache.Touch(ctx, ent)
			return rc, nil
		},
	}
}

// entryETag is the validator of an entry: the stored ETag, or for an artifact the content address.
func entryETag(ent cache.Entry) string {
	if v := ent.Header.Get("Etag"); v != "" {
		return v
	}
	return `"` + ent.SHA256 + `"`
}
