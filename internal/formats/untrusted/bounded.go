package untrusted

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/workmem"
)

// effective is l with every unset field at its default: a reader never runs
// unbounded because a caller passed a zero Limits.
func effective(l Limits) Limits { return DefaultLimits().Tighten(l) }

// Context returns ctx with the deadline of l (R-ARCH-028: a 30 s context
// deadline covers the whole inspection). The end of that time is a bound of the
// reader: [Ended] answers it as a refusal, apart from the end of the request
// (Q-ARCH-159670). A wait for room in the replica's memory ends with ctx, not
// with that time ([workmem.WaitUntil]), and a read whose time passed because it
// waited is no refusal either (Q-ARCH-169330). The caller cancels it.
func (l Limits) Context(ctx context.Context) (context.Context, context.CancelFunc) {
	return PassContext(ctx, effective(l).Deadline)
}

// PassContext is [Limits.Context] for a pass that keeps nothing, with its format's own time, which may lie past the default as the bounds
// of [PassBounds] may.
func PassContext(ctx context.Context, d time.Duration) (context.Context, context.CancelFunc) {
	timed, cancel := context.WithTimeoutCause(ctx, d, timeUp(d))
	return workmem.WaitUntil(timed, ctx), cancel
}

// timeUp is the refusal of a read that took longer than d. It does not wrap context.DeadlineExceeded, which a format takes for the end of
// the request.
func timeUp(d time.Duration) error {
	secs := max(int64(math.Ceil(d.Seconds())), 1)
	return TooLarge(fmt.Sprintf("reading it did not end within %g s", d.Seconds()), errs.WithBound(errs.BoundReadSeconds, secs, secs))
}

// waitCounts is how long the charges of a read take together before its time is not the file's alone. Charges that find room at once stay
// far below it.
const waitCounts = 10 * time.Millisecond

// Ended is why a reader stops: nil while ctx lives, the refusal of a file that was not read within its time when the time
// [Limits.Context] gave has passed, and ctx.Err() for every other end, a shorter time of the caller's included. A read that waited for
// room in the replica's memory while that time ran ends with the memory guard's refusal ([NoRoom]): how long the file takes is not known.
// A reader returns it in place of ctx.Err().
func Ended(ctx context.Context) error {
	err := ctx.Err()
	if err == nil {
		return nil
	}
	cause := context.Cause(ctx)
	switch {
	case !IsTimeUp(cause):
		return err
	case workmem.Waited(ctx) >= waitCounts:
		return errs.E(errs.Unavailable, errs.CodeServerBusy, "The replica's memory had no room for the read in time; retry.",
			errs.WithRetryAfter(time.Second))
	}
	return cause
}

// IsTimeUp reports whether err is, or wraps, the refusal of a file that was not read within its time ([Limits.Context]).
func IsTimeUp(err error) bool {
	b, ok := errs.BoundOf(err)
	return ok && b.Key == errs.BoundReadSeconds
}

// Interrupted is ctx.Err() when the request ended, or whatever else called the reader, and the guard's refusal when the read waited for
// room past its time ([Ended]); nil while ctx lives or when only the reader's own time is up. A format asks it before it maps a reader's
// error to a refusal of the file: what an interrupted reader says of the file is not to be believed.
func Interrupted(ctx context.Context) error {
	if err := Ended(ctx); !IsTimeUp(err) {
		return err
	}
	return nil
}

// EndedBy is the end of ctx as the error of a read that failed with err, and nil where the read failed for another reason: a refusal
// given before the reader's time was up is not replaced by the time.
func EndedBy(ctx context.Context, err error) error {
	if IsTimeUp(context.Cause(ctx)) && !IsTimeUp(err) && !errors.Is(err, context.DeadlineExceeded) {
		if NoRoom(err) {
			return err
		}
		return nil
	}
	return Ended(ctx)
}

// Limit wraps r so that reading more than max bytes fails with TooLarge instead
// of ending quietly the way io.LimitReader does: a truncated document must not
// parse as a shorter one.
func Limit(r io.Reader, max int64) io.Reader { return &limitReader{r: r, left: max, max: max} }

type limitReader struct {
	r    io.Reader
	left int64
	max  int64
}

func (l *limitReader) Read(p []byte) (int, error) {
	if l.left < 0 {
		return 0, l.over()
	}
	if int64(len(p)) > l.left+1 {
		p = p[:l.left+1] // one byte over is how an excess is noticed
	}
	n, err := l.r.Read(p)
	l.left -= int64(n)
	if l.left < 0 {
		return n - 1, l.over()
	}
	return n, err
}

func (l *limitReader) over() error { return contentTooLarge(l.max) }

func contentTooLarge(max int64) error {
	return TooLarge(fmt.Sprintf("the content is larger than %d bytes", max), errs.WithBound(errs.BoundReadBytes, max, max+1))
}

// ReadAll reads r to its end and fails with TooLarge when it holds more than max
// bytes. It never holds more than max plus one read.
func ReadAll(r io.Reader, max int64) ([]byte, error) { return io.ReadAll(Limit(r, max)) }

// WithContext wraps r so that a read after ctx ended fails with [Ended]: a
// reader of a spool or of a generator has no connection that would notice.
func WithContext(ctx context.Context, r io.Reader) io.Reader { return &ctxReader{ctx: ctx, r: r} }

type ctxReader struct {
	ctx context.Context
	r   io.Reader
}

func (c *ctxReader) Read(p []byte) (int, error) {
	if err := Ended(c.ctx); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}
