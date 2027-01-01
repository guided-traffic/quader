package engine

import (
	"context"
	"encoding/json"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/answers"
	"github.com/guided-traffic/quader/internal/bastion/cache"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastion/metrics"
	"github.com/guided-traffic/quader/internal/bastion/shared"
)

// refusal is a response of the main installation that is kept and replayed: the stored refusal of a URL answer
// (R-BAS-020) or a negative entry (R-BAS-024). The headers are the filtered replay
// headers of the response, never a Quader-Bastion-* header.
type refusal struct {
	Status int         `json:"status"`
	Header http.Header `json:"header,omitempty"`
	Body   []byte      `json:"body,omitempty"`
}

// maxRefusalBody bounds the body of a refusal that is kept; a larger one is not kept and is passed through.
const maxRefusalBody = 64 << 10

// answerVal is an answer of the main installation: the part the validity rules read ([answers.Answer]) and the
// payload of its kind (R-BAS-020).
type answerVal struct {
	answers.Answer
	// Subject is the payload of a credential answer.
	Subject iface.Subject `json:"subject,omitempty"`
	// Read and Status are the payload of a shape answer; Status is set with the shape none. Read is also the payload of a
	// package answer, full or partial (R-BAS-084); the package itself is in the answer's key only, so a record of it stays
	// within the bound of a Valkey value whatever the name's length.
	Read   iface.Read `json:"read,omitempty"`
	Status int        `json:"status,omitempty"`
	// Allowed and Refusal are the payload of a URL answer: the main installation allowed the read, or this is
	// the refusal it gave.
	Allowed bool     `json:"allowed,omitempty"`
	Refusal *refusal `json:"refusal,omitempty"`
	// SHA256 is set for the URL answer of a document: the bytes a 304 confirmed as the caller's rendition. The main installation
	// said nothing about any other.
	SHA256 string `json:"sha256,omitempty"`
}

// allows reports whether a URL answer (nil for none) lets its caller read the bytes sha of the kind: an artifact's answer the
// artifact at the key, a document's the bytes it confirmed.
func (v *answerVal) allows(kind cache.EntryKind, sha string) bool {
	if v == nil || !v.Allowed {
		return false
	}
	if kind == cache.EntryArtifact {
		return v.SHA256 == "" || v.SHA256 == sha
	}
	return v.SHA256 != "" && v.SHA256 == sha
}

// refuses reports whether a URL answer (nil for none) is a refusal that answers the request: one the main installation gave for the
// request's repository (keptFor).
func (v *answerVal) refuses(q *rq) bool {
	return v != nil && v.Refusal != nil && keptFor(q, v.Repository)
}

// challenges reports whether a shape answer (nil for none) refuses its caller with the challenge.
func (v *answerVal) challenges() bool {
	return v != nil && v.Read == iface.ReadNone && v.Status == http.StatusUnauthorized
}

// answerStore keeps the answers: in the replica's memory, least recently used first (R-BAS-020), and with
// Valkey also as signed records in the shared answer store (R-BAS-034).
type answerStore struct {
	e      *engine
	mem    *lruCache[*answerVal]
	counts map[answers.Kind]*atomic.Int64
}

func newAnswerStore(e *engine) *answerStore {
	s := &answerStore{e: e, counts: map[answers.Kind]*atomic.Int64{
		answers.Credential: {}, answers.Shape: {}, answers.URL: {}, answers.Package: {},
	}}
	s.mem = newLRU(e.cfg.Answers.MaxEntries, keptBytes(e.cfg.Answers.MaxEntries), func(_ lruKey, v *answerVal) { s.count(v.Kind, -1) })
	return s
}

func (s *answerStore) count(k answers.Kind, d int64) {
	n := s.counts[k].Add(d)
	s.e.d.Metrics.Answers.WithLabelValues(string(k)).Set(float64(n))
}

func memKey(kind answers.Kind, key string) string { return string(kind) + "|" + key }

func sharedKind(k answers.Kind) shared.AnswerKind {
	switch k {
	case answers.Credential:
		return shared.AnswerCredential
	case answers.Shape:
		return shared.AnswerShape
	case answers.Package:
		return shared.AnswerPackage
	}
	return shared.AnswerURL
}

// hashKey names the shared record of a key: the hash this replica's memory holds of it.
func hashKey(s string) string { return keyOf(s).hex() }

// sharedEnabled reports whether answers go to the shared store: Valkey is configured and available. The
// store signs and verifies its records itself (R-BAS-032, R-BAS-034), so the engine never sees a record that
// failed its signature.
func (e *engine) sharedEnabled() bool {
	return e.d.Shared != nil && e.d.Shared.Answers != nil && e.d.Shared.Shared != nil && e.d.Shared.Shared()
}

// state is what the validity rules of R-BAS-020 are judged against, now: the link's view of reachability, the
// history start and the feed log.
func (e *engine) state() answers.State { return e.d.Link.AnswerState(e.now()) }

// get returns the usable answer of a kind and key, or nil. An answer that fails a rule is dropped. A copy in memory
// that fails a rule does not hide the shared store: another replica may have obtained the answer again since, and
// with Valkey the replicas share their answers (R-BAS-034, Q-BAS-153).
func (s *answerStore) get(ctx context.Context, kind answers.Kind, key string) *answerVal {
	mk := memKey(kind, key)
	m := s.e.d.Metrics.AnswersTotal
	reason, found := answers.Usable, false
	if v, ok := s.mem.get(mk); ok {
		found = true
		if reason = s.judge(mk, v); reason == answers.Usable {
			m.WithLabelValues(string(kind), metrics.AnswerHit).Inc()
			return v
		}
	}
	if v, ok := s.fromShared(ctx, kind, mk); ok {
		found = true
		if reason = s.judge(mk, v); reason == answers.Usable {
			m.WithLabelValues(string(kind), metrics.AnswerHit).Inc()
			return v
		}
	}
	switch {
	case !found:
		m.WithLabelValues(string(kind), metrics.AnswerMiss).Inc()
	case reason == answers.Revoked:
		m.WithLabelValues(string(kind), metrics.AnswerDropped).Inc()
	default:
		m.WithLabelValues(string(kind), metrics.AnswerExpired).Inc()
	}
	return nil
}

// held returns the usable answer of a kind and key that this replica's memory holds, or nil: the shared store is not asked and nothing
// is counted.
func (s *answerStore) held(kind answers.Kind, key string) *answerVal {
	if v, ok := s.mem.get(memKey(kind, key)); ok && s.e.state().Usable(v.Answer) {
		return v
	}
	return nil
}

// judge applies the validity rules to an answer and drops it from memory when it fails one.
func (s *answerStore) judge(mk string, v *answerVal) answers.Reason {
	r := s.e.state().Check(v.Answer)
	if r != answers.Usable {
		s.mem.remove(mk)
	}
	return r
}

// fromShared reads a signed record from the shared store and puts the answer into memory.
func (s *answerStore) fromShared(ctx context.Context, kind answers.Kind, mk string) (*answerVal, bool) {
	if !s.e.sharedEnabled() {
		return nil, false
	}
	rec, ok, err := s.e.d.Shared.Answers.Get(ctx, sharedKind(kind), hashKey(mk))
	if err != nil || !ok {
		return nil, false
	}
	var v answerVal
	if json.Unmarshal(rec, &v) != nil || v.Kind != kind {
		s.e.d.Metrics.AnswersTotal.WithLabelValues(string(kind), metrics.AnswerBadSignature).Inc()
		_ = s.e.d.Shared.Answers.Delete(ctx, sharedKind(kind), hashKey(mk))
		return nil, false
	}
	if s.mem.put(mk, &v, v.cost()) {
		s.count(kind, 1)
	}
	return &v, true
}

// put keeps an answer, in memory and, with Valkey, as a signed record. The answer is judged by its own times
// at every use, so the order in which an answer and a feed entry arrive does not matter (R-BAS-020).
func (s *answerStore) put(ctx context.Context, kind answers.Kind, key string, v *answerVal) {
	v.Kind = kind
	mk := memKey(kind, key)
	if s.mem.put(mk, v, v.cost()) {
		s.count(kind, 1)
	}
	if !s.e.sharedEnabled() {
		return
	}
	payload, err := json.Marshal(v)
	if err != nil {
		return
	}
	ttl := s.e.cfg.Answers.Period + s.e.cfg.Answers.GracePeriod
	_ = s.e.d.Shared.Answers.Put(ctx, sharedKind(kind), hashKey(mk), payload, ttl)
}

// putInvalid keeps the answer that a credential is invalid and reports whether no such answer was kept that is still usable, in one
// step: of rejections of one credential at the same moment one is the first (R-BAS-036, Q-BAS-600). The replica's memory decides among
// its own requests; with Valkey the replica's first writes the record, and the record it replaced decides among the replicas. A
// repeat writes no record: the first one's write may still be on its way and would then find the repeat's, so that neither counted.
// While Valkey fails the replica's first counts.
func (s *answerStore) putInvalid(ctx context.Context, key string, v *answerVal) (first bool) {
	v.Kind = answers.Credential
	mk := memKey(answers.Credential, key)
	old, had, stored := s.mem.swap(mk, v, v.cost())
	if stored {
		s.count(answers.Credential, 1)
	}
	if had && s.usableInvalid(old) {
		return false
	}
	if !s.e.sharedEnabled() {
		return true
	}
	payload, err := json.Marshal(v)
	if err != nil {
		return true
	}
	ttl := s.e.cfg.Answers.Period + s.e.cfg.Answers.GracePeriod
	rec, ok, err := s.e.d.Shared.Answers.Swap(ctx, shared.AnswerCredential, hashKey(mk), payload, ttl)
	if err != nil || !ok {
		return true
	}
	var replaced answerVal
	return json.Unmarshal(rec, &replaced) != nil || !s.usableInvalid(&replaced)
}

// usableInvalid reports whether a kept answer says that its credential is invalid and may still be used.
func (s *answerStore) usableInvalid(v *answerVal) bool {
	return v.Kind == answers.Credential && v.Subject.Kind == iface.SubjectInvalid && s.e.state().Usable(v.Answer)
}

// drop removes one answer this replica holds, and its signed record.
func (s *answerStore) drop(ctx context.Context, kind answers.Kind, key string) {
	mk := memKey(kind, key)
	if _, ok := s.mem.get(mk); !ok {
		return
	}
	s.mem.remove(mk)
	if s.e.sharedEnabled() {
		_ = s.e.d.Shared.Answers.Delete(ctx, sharedKind(kind), hashKey(mk))
	}
}

func (s *answerStore) credential(ctx context.Context, credKey string) *answerVal {
	return s.get(ctx, answers.Credential, credKey)
}

func shapeKey(credKey, repo string) string { return credKey + "|" + repo }

// shape returns the usable shape answer under a credential key. The request flow asks shapeFor, which knows where the anonymous
// caller's stands.
func (s *answerStore) shape(ctx context.Context, credKey, repo string) *answerVal {
	return s.get(ctx, answers.Shape, shapeKey(credKey, repo))
}

// shapeFor returns the usable shape answer of the request's caller on its repository, or nil. For the anonymous caller it is the one
// every anonymous caller shares, and only where there is none the refusal of the request's own address (keepShape). The shared one is
// asked first, so a repository the anonymous caller reads costs one look-up.
func (e *engine) shapeFor(ctx context.Context, q *rq) *answerVal {
	v := e.answers.shape(ctx, q.cred.key, q.repo)
	if v == nil && q.cred.anonymous {
		v = e.answers.shape(ctx, anonymousAt(q.addr), q.repo)
	}
	return v
}

// keepShape keeps a shape answer of a caller from the address addr. The anonymous caller's none is kept for that address alone: what an
// anonymous caller is answered on a repository it may not read depends on the requests of its own address (R-BAS-019, Q-BAS-560).
// A none that finds a usable answer the anonymous callers share, and not a newer one, says that the repository was narrowed: what they
// share on it ends with that answer (dropAnonymous), and every address asks again.
func (e *engine) keepShape(ctx context.Context, cred credential, addr, repo string, v *answerVal) {
	if !cred.anonymous || v.Read != iface.ReadNone {
		e.answers.put(ctx, answers.Shape, shapeKey(cred.key, repo), v)
		return
	}
	e.answers.put(ctx, answers.Shape, shapeKey(anonymousAt(addr), repo), v)
	if cur := e.answers.shape(ctx, cred.key, repo); cur != nil && !cur.ObtainedAt.After(v.ObtainedAt) {
		e.answers.drop(ctx, answers.Shape, shapeKey(cred.key, repo))
		e.answers.dropAnonymous(repo, v.ObtainedAt)
	}
}

// dropAnonymous ends what this replica holds for every anonymous caller of a repository beside the shape: the URL and package answers
// and the copies of documents obtained no later than at. The refusals kept per address stay. It walks every answer, so it runs only
// where a shared answer ended, which no request for a repository nobody may read brings about. What another replica holds or wrote to
// the shared store, and what this one holds where no shared shape stood, ends with the grants entry of the narrowing (R-BAS-020 rule 3).
func (s *answerStore) dropAnonymous(repo string, at time.Time) {
	s.dropWhere(func(a answers.Answer) bool {
		return a.Repository == repo && a.TokenID == "" && a.Kind != answers.Shape && !a.ObtainedAt.After(at)
	})
}

func urlKey(credKey, cacheKey string) string { return credKey + "|" + cacheKey }

func (s *answerStore) url(ctx context.Context, credKey, cacheKey string) *answerVal {
	return s.get(ctx, answers.URL, urlKey(credKey, cacheKey))
}

// packageKey is the key of a package answer (R-BAS-084): <credential key>|<projectKey>/<repoKey>|<package>. A
// repository's name holds no "|", so the key splits one way only, whatever the package's name holds.
func packageKey(credKey, repo, pkg string) string { return credKey + "|" + repo + "|" + pkg }

func (s *answerStore) pkg(ctx context.Context, credKey, repo, pkg string) *answerVal {
	return s.get(ctx, answers.Package, packageKey(credKey, repo, pkg))
}

// identity returns the facts of a subject that tie an answer to the feed's entries and to the token's expiry.
func identity(sub iface.Subject) (tokenID, principalID string, exp *time.Time) {
	if sub.Kind == iface.SubjectLink {
		return sub.TokenID, sub.PrincipalID, nil // the link's ID and its creator's, which a token and a principal entry name (R-BAS-139)
	}
	if sub.Kind != iface.SubjectToken {
		return "", "", nil
	}
	return sub.TokenID, sub.PrincipalID, sub.ExpiresAt
}

// answerBase returns the part of an answer the validity rules read, for a credential that turned out to be sub.
func answerBase(kind answers.Kind, o time.Time, sub iface.Subject, repo string) answers.Answer {
	id, pid, exp := identity(sub)
	a := answers.Answer{Kind: kind, ObtainedAt: o, TokenID: id, PrincipalID: pid, TokenExpiresAt: exp, Repository: repo}
	a.Invalid = kind == answers.Credential && sub.Kind == iface.SubjectInvalid
	if sub.Kind == iface.SubjectToken && sub.Limits != nil {
		a.Rules = sub.Limits.Rules // a rule entry of the feed names one of them (Q-BAS-553, Q-BAS-555)
	}
	return a
}

// Drop implements [link.AnswerSink]: the entries of one feed page delete the answers they match from the
// replica's memory and, best effort, from the shared store (R-BAS-026), in one pass over the answers however
// many entries the page holds (Q-BAS-126). The validity rules hold whether or not anything is deleted here, so a
// failure to delete costs memory only.
func (s *answerStore) Drop(entries []iface.FeedEntry) {
	m := newEntryMatcher(entries)
	if m.empty() {
		return
	}
	s.dropWhere(m.matches)
}

// entryMatcher is what a set of feed entries makes unusable (R-BAS-015, rule 3 of R-BAS-020): the token,
// principal or rule of an answer is named; a grants entry stales every shape, package and URL answer; a content entry stales
// the URL answers of the repositories it names, not their package answers, which only ever serve fresh entries
// (Q-BAS-249). A settings entry invalidates no answer.
type entryMatcher struct {
	tokens, principals, repos, rules map[string]struct{}
	grants                           bool
}

func newEntryMatcher(entries []iface.FeedEntry) entryMatcher {
	m := entryMatcher{tokens: map[string]struct{}{}, principals: map[string]struct{}{}, repos: map[string]struct{}{}, rules: map[string]struct{}{}}
	for _, e := range entries {
		switch e.Kind {
		case iface.FeedToken:
			for _, id := range e.Tokens {
				m.tokens[id] = struct{}{}
			}
		case iface.FeedPrincipal:
			for _, id := range e.Principals {
				m.principals[id] = struct{}{}
			}
		case iface.FeedGrants:
			m.grants = true
		case iface.FeedContent:
			for _, r := range e.Repositories {
				m.repos[r] = struct{}{}
			}
		case iface.FeedRule:
			for _, id := range e.Rules {
				m.rules[id] = struct{}{}
			}
		}
	}
	return m
}

func (m entryMatcher) empty() bool {
	return !m.grants && len(m.tokens) == 0 && len(m.principals) == 0 && len(m.repos) == 0 && len(m.rules) == 0
}

func (m entryMatcher) matches(a answers.Answer) bool {
	if _, ok := m.tokens[a.TokenID]; ok && a.TokenID != "" {
		return true
	}
	if _, ok := m.principals[a.PrincipalID]; ok && a.PrincipalID != "" {
		return true
	}
	for _, id := range a.Rules {
		if _, ok := m.rules[id]; ok {
			return true
		}
	}
	if m.grants && (a.Kind == answers.Shape || a.Kind == answers.URL || a.Kind == answers.Package) {
		return true
	}
	if a.Kind == answers.URL {
		if _, ok := m.repos[a.Repository]; ok {
			return true
		}
	}
	return false
}

// dropWhere deletes the answers and private copies the predicate selects from memory, and their records from
// the shared store in the background (best effort, bounded by a timeout).
func (s *answerStore) dropWhere(drop func(answers.Answer) bool) {
	type rec struct {
		kind shared.AnswerKind
		key  string
	}
	var gone []rec
	shared := s.e.sharedEnabled()
	s.mem.retain(func(k lruKey, v *answerVal) bool {
		if !drop(v.Answer) {
			return true
		}
		if shared { // a string per deleted answer: only for a record that exists
			gone = append(gone, rec{sharedKind(v.Kind), k.hex()})
		}
		return false
	})
	s.e.priv.retain(func(_ lruKey, d *privDoc) bool { return !drop(d.Answer) })
	if len(gone) == 0 {
		return
	}
	s.e.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), sharedDropTimeout)
		defer cancel()
		for _, g := range gone {
			_ = s.e.d.Shared.Answers.Delete(ctx, g.kind, g.key)
		}
	})
}

// sharedDropTimeout bounds the deletion of shared records after a feed entry.
const sharedDropTimeout = 5 * time.Second

// DropAll implements [link.AnswerSink]: a reset of the feed deletes every answer.
func (s *answerStore) DropAll() { s.dropWhere(func(answers.Answer) bool { return true }) }

// prune drops what no answer can use any more: answers past the period and the grace period.
func (s *answerStore) prune(now time.Time) {
	limit := s.e.cfg.Answers.Period + s.e.cfg.Answers.GracePeriod
	s.mem.retain(func(_ lruKey, v *answerVal) bool { return now.Before(v.ObtainedAt.Add(limit)) })
}

// negEntry is a 404 marked absent, kept per cache key (R-BAS-024).
type negEntry struct {
	Repository string    `json:"repository"`
	StoredAt   time.Time `json:"storedAt"`
	Refusal    refusal   `json:"refusal"`
}

func (e *engine) negGet(ctx context.Context, cacheKey string) *negEntry {
	if e.cfg.Cache.NegativeMaxEntries == 0 {
		return nil
	}
	n, ok := e.neg.get(cacheKey)
	if !ok && e.sharedEnabled() {
		n, ok = e.negFromShared(ctx, cacheKey)
	}
	if !ok {
		return nil
	}
	if !e.now().Before(n.StoredAt.Add(e.cfg.Cache.NegativePeriod)) {
		e.neg.remove(cacheKey)
		return nil
	}
	return n
}

func (e *engine) negFromShared(ctx context.Context, cacheKey string) (*negEntry, bool) {
	h := hashKey(cacheKey)
	rec, ok, err := e.d.Shared.Answers.Get(ctx, shared.AnswerNegative, h)
	if err != nil || !ok {
		return nil, false
	}
	var n negEntry
	if json.Unmarshal(rec, &n) != nil {
		_ = e.d.Shared.Answers.Delete(ctx, shared.AnswerNegative, h)
		return nil, false
	}
	e.neg.put(cacheKey, &n, n.cost())
	return &n, true
}

func (e *engine) negPut(ctx context.Context, cacheKey string, n *negEntry) {
	if e.cfg.Cache.NegativeMaxEntries == 0 {
		return
	}
	e.neg.put(cacheKey, n, n.cost())
	if !e.sharedEnabled() {
		return
	}
	payload, err := json.Marshal(n)
	if err != nil {
		return
	}
	_ = e.d.Shared.Answers.Put(ctx, shared.AnswerNegative, hashKey(cacheKey), payload, e.cfg.Cache.NegativePeriod)
}

// privDoc is the last copy of a document filtered for one caller (R-BAS-023): memory only, never written to
// the cache backend or to the shared store. Answer carries the identity and the time of the last validation,
// so the rules of R-BAS-020 decide whether the copy may be served while the main installation is unreachable and, for the
// anonymous caller, within the metadata period without a request (R-BAS-094).
type privDoc struct {
	answers.Answer
	Status int
	Header http.Header
	Body   []byte
	ETag   string
	// Transfer is what [cache.Entry.Transfer] is of a shared document.
	Transfer bool
	// Download is the SHA-256 of Body, hex, where the main installation counted the answer as a download, and empty otherwise: a serve
	// of the copy is reported with it, as one of a counted entry is (R-BAS-059).
	Download string
	// Signature is what [cache.Entry.Signature] is of a shared document; kept for the anonymous caller's copies only.
	Signature string
}

func privKey(credKey, cacheKey string) string { return credKey + "|" + cacheKey }

// privGet returns the caller's private copy of a document; it is served without validation only while the main
// installation is unreachable, and only while its answer rules hold.
func (e *engine) privGet(credKey, cacheKey string) *privDoc {
	d, ok := e.priv.get(privKey(credKey, cacheKey))
	if !ok {
		return nil
	}
	return d
}

func (e *engine) privPut(credKey, cacheKey string, d *privDoc) {
	if e.cfg.Cache.PrivateDocumentsMaxBytes == 0 {
		return
	}
	e.priv.put(privKey(credKey, cacheKey), d, d.cost())
}

func (e *engine) privUsable(d *privDoc) bool {
	return e.state().Usable(d.Answer)
}
