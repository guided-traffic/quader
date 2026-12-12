package uploads

import (
	"errors"
	"fmt"

	"github.com/guided-traffic/quader/internal/errs"
)

// errTooLarge says that a request would raise the received count above the session's bound.
var errTooLarge = errors.New("the upload exceeds the maximum size")

// boundBy is what sets a session's bound, so that its refusal names what raises it (R-STOR-117).
type boundBy int

const (
	// bySession is storage.uploads.max_size.
	bySession boundBy = iota
	// byRepository is the repository's storage.maxUploadSize.
	byRepository
	// byParts is the most parts of the session's part size a multipart upload has.
	byParts
	// byDeclared is the length the session's start declared.
	byDeclared
)

// sizeBound is the most bytes a session may receive and what sets that number.
type sizeBound struct {
	bytes int64
	by    boundBy
}

// bound is the most bytes the session may receive: storage.uploads.max_size, the repository's limit when it is smaller, never more than
// the session's parts can hold, whatever the configuration was when the session started, and never more than its start declared
// (R-STOR-117). A remote's fill is bounded by its remote's limit, which its fetch holds it to, and the parts alone (R-STOR-114,
// R-STOR-118).
func (s *Service) bound(r row, limit int64) sizeBound {
	b := sizeBound{bytes: s.maxSize, by: bySession}
	if r.Fill {
		b.bytes = 0
	}
	if limit > 0 && (b.bytes <= 0 || limit < b.bytes) {
		b = sizeBound{bytes: limit, by: byRepository}
	}
	if ceiling := r.PartSize * maxParts; b.bytes <= 0 || b.bytes > ceiling {
		b = sizeBound{bytes: ceiling, by: byParts}
	}
	if r.Declared > 0 && r.Declared < b.bytes {
		b = sizeBound{bytes: r.Declared, by: byDeclared}
	}
	return b
}

// refusal is the 413 of a session that would receive more than b: it names the bound in bytes and the setting that raises it, or the
// declaration the client made.
func (b sizeBound) refusal() error {
	var text string
	switch b.by {
	case byDeclared:
		text = fmt.Sprintf("The upload exceeds the length its start declared, %d bytes.", b.bytes)
	case byRepository:
		text = fmt.Sprintf("The upload exceeds %d bytes, the maximum upload size of this repository; its setting storage.maxUploadSize raises it.", b.bytes)
	case byParts:
		text = fmt.Sprintf("The upload exceeds %d bytes, the most %d parts of storage.uploads.part_size hold; an operator raises storage.uploads.part_size.", b.bytes, maxParts)
	default:
		text = fmt.Sprintf("The upload exceeds %d bytes, the maximum size of an upload session; an operator raises storage.uploads.max_size.", b.bytes)
	}
	return errs.E(errs.TooLarge, errs.CodeUploadTooLarge, text, errs.WithCause(errTooLarge))
}
