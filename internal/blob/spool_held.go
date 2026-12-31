package blob

import (
	"strings"
	"time"

	"github.com/google/uuid"
)

// spoolKind is what holds room on the spool, the label kind of quader_spool_used_bytes (storage.md R-STOR-004).
type spoolKind uint8

const (
	heldUpload spoolKind = iota // a body a client sends, or a file Quader writes itself
	heldFetch                   // a body Quader fetches ([IngestOptions].Fill)
	heldWindow                  // what the readers of a staged file have before them ([Window])
	heldOther                   // files another component writes on the volume ([Hold])
	spoolKinds                  // how many there are
)

var spoolKindNames = [spoolKinds]string{heldUpload: "upload", heldFetch: "fetch", heldWindow: "window", heldOther: "other"}

// bodyKind is the kind of a spooled body.
func bodyKind(fill bool) spoolKind {
	if fill {
		return heldFetch
	}
	return heldUpload
}

// count changes what the spool holds of kind by n bytes and exports it. The free space is what the probe of the volume answered; one that
// failed leaves the last answer in the gauge. The caller holds mu.
func (s *Spool) count(kind spoolKind, n int64, free uint64, ferr error) {
	s.reserved += n
	s.held[kind] += n
	s.room.setUsed(s.held)
	if ferr == nil {
		s.room.setFree(free)
	}
}

// warn logs, at most once a minute, that the budget is above its warning level: what holds it by kind, and the caller that holds most
// where that is half of it or more. The caller holds mu.
func (s *Spool) warn() {
	if s.max <= 0 || s.reserved*100/s.max < int64(s.warnPercent) || time.Since(s.warnedAt) <= time.Minute {
		return
	}
	s.warnedAt = time.Now()
	args := []any{"reserved_bytes", s.reserved, "max_bytes", s.max, "warn_percent", s.warnPercent}
	for kind, n := range s.held {
		args = append(args, spoolKindNames[kind]+"_bytes", n)
	}
	var most string
	for c, n := range s.byCaller {
		if n > s.byCaller[most] {
			most = c
		}
	}
	if n := s.byCaller[most]; n > 0 && n >= s.reserved-n {
		args = append(args, "caller", loggedCaller(most), "caller_bytes", n)
	}
	s.log.Warn("spool budget is above its warning level", args...)
}

// loggedCaller is the key of a caller as the log has it: the ID of its principal or token, and of every other key only what kind of
// caller it is (anonymous, certificate), never the address or the name behind it.
func loggedCaller(key string) string {
	if _, err := uuid.Parse(key); err == nil || key == AnonymousUploader {
		return key
	}
	if kind, _, ok := strings.Cut(key, ":"); ok {
		return kind
	}
	return "other"
}
