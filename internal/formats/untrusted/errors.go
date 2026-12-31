package untrusted

import (
	"errors"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
)

// CodeRefused is the code of content that the helpers refuse because of its
// structure: ambiguous or forbidden (R-ARCH-028). A bound that is crossed answers
// with errs.CodeTooLarge.
const CodeRefused = errs.CodeContentRefused

// TooLarge is the error of a bound crossed: a Limits field, a declared size, an
// entry count or a ratio (413).
func TooLarge(detail string, opts ...errs.Option) *errs.Error {
	return errs.E(errs.TooLarge, errs.CodeTooLarge, detail, opts...)
}

// ErrWindow is under the TooLarge error of a decompression that would hold more memory than its reader was allowed, whatever the stream
// decompresses to: a header declares a window or dictionary past the bound, or, in a stream read by need ([NewZstdReaderByNeed]), the
// content reaches back further (R-DEB-039; malware-scanning.md R-MAL-007).
var ErrWindow = errors.New("the window of the compressed stream is past its bound")

// ErrFilter is under the refusal of an xz stream whose blocks use another filter than LZMA2, or one before it: `xz -d` reads it, Quader's
// reader does not. Every other refusal of a stream is of one that is not valid.
var ErrFilter = errors.New("the xz stream uses a filter that is not read")

// ErrThroughLink is under the refusal of an archive that holds an entry a client would write through one of the archive's own links
// ([ContainedSymlinks]): what the client then has on its disk is not what Quader read (Q-ARCH-1597). Its text ends the sentence of a
// format that prints the whole chain.
var ErrThroughLink = errors.New("a client would write through the link")

// CopiesDiffer is under the refusal of an archive that holds a file twice with other content each time ([EqualCopies]), for a format that
// says what helps. Its text ends the sentence of a format that prints the whole chain.
type CopiesDiffer struct {
	// Name is the file's name as the archive spells it.
	Name string
}

func (*CopiesDiffer) Error() string { return "a client may take either copy" }

// windowTooLarge is the refusal of a stream whose decoder would hold need bytes of memory, more than limit; need is 0 where the decoder
// does not say how much.
func windowTooLarge(detail string, limit, need int64) *errs.Error {
	return errs.E(errs.TooLarge, errs.CodeTooLarge, detail, errs.WithCause(ErrWindow),
		errs.WithBound(errs.BoundDecoderWindowBytes, limit, max(need, limit+1)))
}

// Refused is the error of a structure the helpers will not read: duplicate names,
// link entries, a document type declaration, names that two readers resolve
// differently, a document that is not well-formed (422).
func Refused(detail string, opts ...errs.Option) *errs.Error {
	return errs.E(errs.Unprocessable, CodeRefused, detail, opts...)
}

// IsTooLarge reports whether err is a bound crossed (413).
func IsTooLarge(err error) bool {
	var e *errs.Error
	return errors.As(err, &e) && e.Kind == errs.TooLarge
}

// IsRefused reports whether err is a refused structure (422).
func IsRefused(err error) bool {
	var e *errs.Error
	return errors.As(err, &e) && e.Kind == errs.Unprocessable
}

// PropertyUnread ends the property by which a remote repository marks a stored file an upload would refuse, below the format's property
// prefix; the contract names it as formats.PropertyUnread (storage.md Q-STOR-2210). It stands here so that a data port, which must not
// import the contract, writes the same key.
const PropertyUnread = "unread"

// PropertyUnreadBy ends the property beside [PropertyUnread] that says which release and which limits of a reader refused the file last. The
// job that reads a marked file again writes it, no fill does (storage.md Q-STOR-8750).
const PropertyUnreadBy = "unreadBy"

// UnreadCode is the value of [PropertyUnread] for what an upload's reader or check returned: the code of a refusal of the file's content,
// which a second read repeats, and errs.CodeReadTimedOut for a file the reader did not get through in its time, whatever code the format
// answers that with. ok is false for nil and any other failure (a store that is unavailable, the end of the context, a defect), which
// marks nothing.
func UnreadCode(err error) (code string, ok bool) {
	e, is := errs.As(err)
	if !is || NoRoom(err) {
		return "", false
	}
	if IsTimeUp(err) {
		return errs.CodeReadTimedOut, true
	}
	switch e.Kind {
	case errs.Invalid, errs.Unprocessable, errs.TooLarge, errs.Conflict:
		return e.Code, true
	}
	return "", false
}

// NoRoom reports whether err is the refusal of the replica's memory guard, 503 server_busy (R-ARCH-028): it says nothing of the file, so it
// reaches the client as it is and is never read as a refusal of the file, a mark of it or a fact it lacks.
func NoRoom(err error) bool {
	e, ok := errs.As(err)
	return ok && e.Kind == errs.Unavailable && e.Code == errs.CodeServerBusy
}

// UploadWouldBeRefused is the refusal of a copy that would bring a file an upload into the target refuses: 422 upload_would_be_refused
// with the file and the reason, the first sentence the catalogue of codes says of the upload's code. The general code of a bound is worded
// here: the catalogue's sentence is of a request, which a copy has none of.
func UploadWouldBeRefused(file, code string) *errs.Error {
	reason := "Quader's reader refuses it with " + code + "."
	if code == errs.CodeTooLarge {
		reason = "The file crosses a bound of Quader's reader."
	} else if c, ok := errs.Lookup(code); ok {
		if reason, _, ok = strings.Cut(c.Detail, ". "); ok {
			reason += "."
		}
	}
	return UploadRefusedBecause(file, reason)
}

// UploadRefusedBecause is [UploadWouldBeRefused] for a check of the copy itself, whose reason is a sentence.
func UploadRefusedBecause(file, reason string) *errs.Error {
	return errs.E(errs.Unprocessable, errs.CodeUploadWouldBeRefused, "An upload of "+file+" would be refused: "+reason)
}
