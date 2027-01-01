package proxy

import (
	"bytes"
	"encoding/hex"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/limits"
	"github.com/guided-traffic/quader/internal/repository"
)

// withheldTail is the part of an artifact no client gets until
// the whole body has been verified and its entry has committed (R-REPO-041), or only verified
// when its address fixes the digest (R-REPO-078 rule 2).
const withheldTail = 64 << 10

// verdict is the outcome of comparing the announced digests with the computed ones.
type verdict uint8

const (
	verdictOK verdict = iota
	verdictMismatch
	verdictMissing
)

// binding reports whether the announced digests decide for a request (R-REPO-041):
// the policies verify-if-available and require compare them, ignore and pass-through
// do not, and a format that addresses by digest always does.
func binding(policy string, always bool) bool {
	if always {
		return true
	}
	return policy == repository.ChecksumVerifyIfAvailable || policy == repository.ChecksumRequire
}

// Held reports whether the artifact's bytes are compared with a digest the upstream announced before anything of them is stored: one was
// announced, and it binds. What the metadata say of a file that is not held need not be true of its bytes.
func (rq Request) Held() bool {
	return !rq.Expected.Empty() && binding(rq.Remote.Settings.Integrity.ChecksumPolicy, rq.AlwaysVerify)
}

// admitsDigests refuses a request before any byte is fetched when the policy
// require finds no announced SHA-256 or stronger digest (R-REPO-041), unless the
// format's own fill check binds the artifact (Request.FormatChecked).
func admitsDigests(rq Request) bool {
	return rq.Remote.Settings.Integrity.ChecksumPolicy != repository.ChecksumRequire || rq.Expected.Strong() || rq.FormatChecked
}

// verify compares the digests the upstream announced with those computed while the
// body was spooled.
func verify(rq Request, got blob.Digests) verdict {
	if !rq.Held() {
		return verdictOK
	}
	want := rq.Expected
	if len(want.SHA256) > 0 && !bytes.Equal(want.SHA256, got.SHA256[:]) {
		return verdictMismatch
	}
	if len(want.SHA512) > 0 && !bytes.Equal(want.SHA512, got.SHA512[:]) {
		return verdictMismatch
	}
	if len(want.SHA1) > 0 && !bytes.Equal(want.SHA1, got.SHA1[:]) {
		return verdictMismatch
	}
	if len(want.MD5) > 0 && !bytes.Equal(want.MD5, got.MD5[:]) {
		return verdictMismatch
	}
	return verdictOK
}

// heldTo is what verify held a body to before its commit (items.CommitSpec.Verified): the announced digests where they bind, nothing
// where none was announced or the policy compares none. The format's commit hook reads it as CommitEvent.Verified, so that what it
// records of a check is the check this fill passed, not a document it reads again after another request refreshed it
// (formats/rubygems.md Q-GEMS-55).
func heldTo(rq Request) items.Expected {
	if !binding(rq.Remote.Settings.Integrity.ChecksumPolicy, rq.AlwaysVerify) {
		return items.Expected{}
	}
	return expectedOf(rq.Expected)
}

// expectedOf is the announced digests as the item store takes them.
func expectedOf(d Digests) items.Expected {
	return items.Expected{SHA256: d.SHA256, SHA512: d.SHA512, SHA1: d.SHA1, MD5: d.MD5}
}

// announcedJSON is the announced digests as the audit events name them.
func announcedJSON(d Digests) map[string]string {
	out := map[string]string{}
	if len(d.SHA256) > 0 {
		out["sha256"] = hex.EncodeToString(d.SHA256)
	}
	if len(d.SHA512) > 0 {
		out["sha512"] = hex.EncodeToString(d.SHA512)
	}
	if len(d.SHA1) > 0 {
		out["sha1"] = hex.EncodeToString(d.SHA1)
	}
	if len(d.MD5) > 0 {
		out["md5"] = hex.EncodeToString(d.MD5)
	}
	return out
}

// storedMatches reports whether the announced digests agree with a stored blob's, for
// the check that keeps an artifact immutable (R-REPO-041).
func storedMatches(want Digests, have blob.Digests) bool {
	return verify(Request{AlwaysVerify: true, Expected: want}, have) == verdictOK
}

// stream is the leader's own client during a fetch whose file it cannot read from the spool: a staged one without a window that waits for
// it, or one that is passed through (arriving.go has the others). The body goes to it while it is
// fetched, at the client's pace, except for the last withheldTail bytes, which are released only by finish
// after the verification and the commit (the verification alone where the address fixes the
// digest, R-REPO-078 rule 2). A client that goes away, or stalls, stops
// receiving and never stops the fetch (R-REPO-026 "detached fetch").
//
// The status line goes out with the first byte that is not withheld. A body that
// ends inside the withheld tail therefore has not started a response, and the
// caller answers it from the stored entry, with Range, conditionals and the strong
// ETag, or with a clean error.
type stream struct {
	mu      sync.Mutex
	w       http.ResponseWriter
	ctl     *http.ResponseController
	header  http.Header
	hold    []byte
	begun   bool
	started bool
	dead    bool
	// done is set by finish: every byte went out.
	done bool
	// charge is the leader's charge of the download limits: what the stream writes was counted as uncached bytes where it was
	// read, so the counting writer around the response passes it uncounted and unpaced (R-LIM-006). Nil counts nothing.
	charge *limits.Charge
	// now is the clock; from is when the body began, and waited how long the fetch stood in the client's writes since.
	now    func() time.Time
	from   time.Time
	waited time.Duration
}

func newStream(w http.ResponseWriter, now func() time.Time) *stream {
	return &stream{w: w, ctl: http.NewResponseController(w), now: now}
}

// begin fixes the headers of the response: the upstream's media type and, when it
// announced one, its length, then what more sets (nil sets nothing).
func (s *stream) begin(contentType string, length int64, cacheStatus string, more func(http.Header)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.header = http.Header{}
	if contentType != "" {
		s.header.Set("Content-Type", contentType)
	}
	if length >= 0 {
		s.header.Set("Content-Length", strconv.FormatInt(length, 10))
	}
	s.header.Set("Cache-Status", cacheStatus)
	if more != nil {
		more(s.header)
	}
	s.begun = true
	s.from = s.now()
}

// Write takes a chunk of the body. It never fails: a client that went away is
// dropped and the fetch goes on.
func (s *stream) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.dead || !s.begun {
		return len(p), nil
	}
	s.hold = append(s.hold, p...)
	if n := len(s.hold) - withheldTail; n > 0 {
		if !s.flushLocked(s.hold[:n]) {
			s.dead = true
			s.hold = nil
			return len(p), nil
		}
		s.hold = append(s.hold[:0], s.hold[n:]...)
	}
	return len(p), nil
}

// flushLocked writes b, and reports false for a client that did not take it: the server's stall timeout bounds the write, so a client that
// takes nothing does not hold the fetch for longer (architecture.md R-ARCH-005).
func (s *stream) flushLocked(b []byte) bool {
	if !s.started {
		h := s.w.Header()
		for k, v := range s.header {
			h[k] = v
		}
		s.w.WriteHeader(http.StatusOK)
		s.started = true
	}
	s.charge.BeginStream()
	began := s.now()
	_, err := s.w.Write(b)
	s.waited += s.now().Sub(began)
	s.charge.EndStream()
	return err == nil
}

// slowed says that the fetch waited for the client for more than half of the time since the body began; false for a fetch without a
// stream or whose stream has not begun.
func (s *stream) slowed() bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.begun && s.waited > s.now().Sub(s.from)/2
}

// finish releases the withheld tail after the entry has committed, or at verification when the address fixes the digest (R-REPO-078
// rule 2), and flushes it, so that the client has its last byte while the handler still waits for the flight. It reports whether the
// client received a complete response; false with started==false means no byte went out and the caller serves the entry itself. A
// second call does nothing.
func (s *stream) finish() (complete bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.done {
		return true
	}
	if s.dead || !s.begun {
		return false
	}
	if !s.flushLocked(s.hold) {
		s.dead = true
		return false
	}
	_ = s.ctl.Flush()
	s.hold = nil
	s.done = true
	return true
}

// detach ends the client's share before its handler returns: nothing is written to
// the response afterwards.
func (s *stream) detach() {
	s.mu.Lock()
	s.dead = true
	s.hold = nil
	s.mu.Unlock()
}

// state tells the handler what happened to its response: started (the status line
// is out), done (complete).
func (s *stream) state() (started, done bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.started, s.done
}
