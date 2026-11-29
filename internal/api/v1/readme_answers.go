package v1

import (
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/cache"
)

// CacheReadmeAnswers names the replica's cache of rendered README answers.
const CacheReadmeAnswers = "api_readme_answers"

const (
	// readmeAnswersBytes bounds the cache: 32 MiB holds thousands of typical READMEs and at least 32 at the HTML limit of 1 MiB.
	readmeAnswersBytes = 32 << 20
	// readmeAnswersTTL bounds an entry's age. The key is content-addressed, so this only bounds how long a fallback answer (a
	// rendering that ran over its time) is served before the next request renders again.
	readmeAnswersTTL = 15 * time.Minute
)

// ReadmeAnswers keeps the rendered README answers of a replica by their tag (R-API-029, Q-API-167). The tag hashes the source, its
// kind, the renderer version and the image policy, so an entry never goes stale and no change invalidates it. Concurrent misses of
// one tag render once. A nil ReadmeAnswers renders every request.
type ReadmeAnswers struct {
	c     *cache.Cache[string, []byte]
	mu    sync.Mutex
	calls map[string]*readmeCall
}

type readmeCall struct {
	done chan struct{}
	body []byte
}

// NewReadmeAnswers registers the cache in r.
func NewReadmeAnswers(r *cache.Registry) *ReadmeAnswers {
	return &ReadmeAnswers{
		c: cache.Register(r, CacheReadmeAnswers, cache.Options[string, []byte]{
			MaxBytes: readmeAnswersBytes, SafetyTTL: readmeAnswersTTL,
			Weigh: func(k string, b []byte) int64 { return int64(len(k) + len(b)) },
		}),
		calls: map[string]*readmeCall{},
	}
}

// answer returns the answer of tag: the cached one, the one a concurrent request is rendering, or what render returns, which is
// then cached.
func (a *ReadmeAnswers) answer(tag string, render func() []byte) []byte {
	if a == nil {
		return render()
	}
	if b, ok := a.c.Get(tag); ok {
		return b
	}
	a.mu.Lock()
	if c, ok := a.calls[tag]; ok {
		a.mu.Unlock()
		<-c.done
		return c.body
	}
	c := &readmeCall{done: make(chan struct{})}
	a.calls[tag] = c
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		delete(a.calls, tag)
		a.mu.Unlock()
		close(c.done)
	}()
	c.body = render()
	if c.body != nil {
		a.c.Set(tag, c.body)
	}
	return c.body
}
